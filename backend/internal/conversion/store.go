package conversion

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
)

var (
	// ErrStopped is returned for new jobs once the converter is stopped.
	ErrStopped = errors.New("the converter is stopped")
	// ErrQueueFull is returned for new jobs while too many others are waiting.
	ErrQueueFull = errors.New("the conversion queue is full")
	// ErrNotFound is returned for a job that the store does not know.
	ErrNotFound = errors.New("no such job")
	// ErrEnded is returned for a job that is already in a terminal state.
	ErrEnded = errors.New("the job has already ended")
)

// Store owns the state of all jobs, including the queue. Every change of a job is a method that
// takes effect as a whole, and everybody else only gets copies or a job's ID.
type Store struct {
	mu       sync.Mutex // Guards everything below, including the jobs
	jobs     map[string]*job
	queue    []*job     // The jobs in StateQueued, oldest first
	wake     *sync.Cond // Tells waiting workers that queue or stopped has changed
	stopped  bool
	created  int // Number of jobs so far
	reserved int // Number of held places

	subscriptions map[*Subscription]struct{}
}

type job struct {
	Job
	number   int // Position in the order of creation
	state    State
	progress float64
	err      string
	cancel   context.CancelFunc // Interrupts the worker that has the job; nil while it is queued
}

// NewStore creates an empty store.
func NewStore() *Store {
	s := &Store{jobs: make(map[string]*job), subscriptions: make(map[*Subscription]struct{})}
	s.wake = sync.NewCond(&s.mu)
	return s
}

// Enqueue adds a job that gets its input with Job.Download. The job then belongs to the store and
// its workers. An upload has to go through Reserve, because only that enforces MaxQueuedUploads.
func (s *Store) Enqueue(description Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkRoom(); err != nil {
		return err
	}
	s.enqueue(description)
	return nil
}

// Place is a place in the queue that is kept free for an upload that is still arriving.
type Place struct {
	store *Store
	held  bool // Guarded by store.mu
}

// Reserve makes sure that there is room for one more upload before it is transferred. The caller
// has to Release the place when it is done, whether or not it used it.
func (s *Store) Reserve() (*Place, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkRoom(); err != nil {
		return nil, err
	}
	uploads := s.reserved
	for _, j := range s.queue {
		if j.Download == nil {
			uploads++
		}
	}
	if uploads >= constants.MaxQueuedUploads {
		return nil, ErrQueueFull
	}
	s.reserved++
	return &Place{store: s, held: true}, nil
}

// Enqueue puts the job of the upload in the reserved place. It fails only if the converter was
// stopped in the meantime. The input file then still belongs to the caller.
func (p *Place) Enqueue(description Job) error {
	p.store.mu.Lock()
	defer p.store.mu.Unlock()
	if p.store.stopped {
		return ErrStopped
	}
	p.release()
	p.store.enqueue(description)
	return nil
}

// Release gives the place back, unless a job has taken it.
func (p *Place) Release() {
	p.store.mu.Lock()
	defer p.store.mu.Unlock()
	p.release()
}

// Status returns the current status of a job, or false if there is no such job.
func (s *Store) Status(id string) (Status, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return Status{}, false
	}
	return j.status(), true
}

// Active returns the status of all jobs that have not ended, oldest first.
func (s *Store) Active() []Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active()
}

// next waits for a queued job and gives it to the calling worker, or returns false once the
// store is stopped. ctx is cancelled when the worker should give up the job. Until the worker
// has removed the input file, it is the only one that touches the job's files.
func (s *Store) next() (ctx context.Context, description Job, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.queue) == 0 && !s.stopped {
		s.wake.Wait()
	}
	if s.stopped {
		return nil, Job{}, false
	}

	j := s.queue[0]
	s.queue = slices.Delete(s.queue, 0, 1)
	ctx, j.cancel = context.WithCancel(context.Background())
	j.state = StateRunning
	if j.Download != nil {
		j.state = StateDownloading
	}
	s.publish(Event{Status: j.status()})
	return ctx, j.Job, true
}

// advance moves a job from one state to the next. It returns false if the job is not in state
// from any more because it was aborted or interrupted.
func (s *Store) advance(id string, from, to State) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok || j.state != from {
		return false
	}
	j.state = to
	s.publish(Event{Status: j.status()})
	return true
}

// setProgress updates the progress of a running job. 100% is only for jobs that are done.
func (s *Store) setProgress(id string, percentage float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	percentage = min(max(percentage, 0), constants.ProgressMaxBeforeCompletion)
	if j, ok := s.jobs[id]; ok && j.state == StateRunning && j.progress != percentage {
		j.progress = percentage
		s.publish(Event{Status: j.status()})
	}
}

// finish calls publish to make the video of a finalizing job available, and marks the job done.
// Nobody can see or abort the job in between: either abort comes first and publish is not
// called, or abort finds a job that is done. publish has to be quick, because it blocks the
// store. If it fails, the job stays as it is.
func (s *Store) finish(id string, publish func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok || j.state != StateFinalizing {
		return ErrEnded
	}
	if err := publish(); err != nil {
		return err
	}
	j.progress = 100
	s.end(j, StateDone, "")
	return nil
}

// fail ends a job with an error message. It returns false if the job had already ended.
func (s *Store) fail(id, message string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok || j.state.Terminal() {
		return false
	}
	s.end(j, StateFailed, message)
	return true
}

// abort ends a job on behalf of the user, whatever it is doing. wasQueued tells the caller that
// no worker has the job, so that the caller has to remove its input.
func (s *Store) abort(id string) (description Job, wasQueued bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return Job{}, false, ErrNotFound
	}
	if j.state.Terminal() {
		return Job{}, false, ErrEnded
	}

	wasQueued = j.state == StateQueued
	if wasQueued {
		s.queue = slices.DeleteFunc(s.queue, func(queued *job) bool { return queued == j })
	}
	s.end(j, StateAborted, "Conversion aborted by user")
	return j.Job, wasQueued, nil
}

// stop refuses new jobs, releases the waiting workers and fails all jobs with message. Only jobs
// that are finalizing may still be finished, because their videos are complete. It returns the
// jobs that no worker has, so that the caller can remove their inputs.
func (s *Store) stop(message string) (queued []Job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	s.wake.Broadcast()

	for _, j := range s.queue {
		queued = append(queued, j.Job)
	}
	s.queue = nil
	for _, j := range s.jobs {
		if j.state == StateFinalizing {
			j.cancel()
		} else if !j.state.Terminal() {
			s.end(j, StateFailed, message)
		}
	}
	return queued
}

// forget removes a job that ended a while ago.
func (s *Store) forget(j *job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, j.ID)
	s.publish(Event{Status: j.status(), Removed: true})
}

// The methods below need the caller to hold mu.

func (s *Store) checkRoom() error {
	if s.stopped {
		return ErrStopped
	}
	if len(s.queue)+s.reserved >= constants.MaxQueuedJobs {
		return ErrQueueFull
	}
	return nil
}

func (p *Place) release() {
	if p.held {
		p.held = false
		p.store.reserved--
	}
}

func (s *Store) enqueue(description Job) {
	s.created++
	j := &job{Job: description, number: s.created, state: StateQueued}
	s.jobs[j.ID] = j
	s.queue = append(s.queue, j)
	s.wake.Signal()
	s.publish(Event{Status: j.status()})
}

// end moves a job to a terminal state. The state is set before the worker is interrupted, so
// that the worker cannot mistake the interruption for a failure.
func (s *Store) end(j *job, state State, message string) {
	j.state = state
	j.err = message
	if state != StateDone {
		j.progress = 0
	}
	if j.cancel != nil {
		j.cancel()
	}
	s.publish(Event{Status: j.status()})
	time.AfterFunc(constants.EndedJobRetention, func() { s.forget(j) })
}

func (s *Store) active() []Status {
	var jobs []*job
	for _, j := range s.jobs {
		if !j.state.Terminal() {
			jobs = append(jobs, j)
		}
	}
	slices.SortFunc(jobs, func(a, b *job) int { return cmp.Compare(a.number, b.number) })

	statuses := make([]Status, len(jobs))
	for i, j := range jobs {
		statuses[i] = j.status()
	}
	return statuses
}

func (j *job) status() Status {
	return Status{
		ID:       j.ID,
		FileName: filepath.Base(j.OutputPath),
		Format:   j.TargetFormat,
		Quality:  j.Quality.Name,
		State:    j.state,
		Progress: j.progress,
		Error:    j.err,
	}
}

func (s *Store) publish(event Event) {
	for subscription := range s.subscriptions {
		subscription.add(event)
	}
}
