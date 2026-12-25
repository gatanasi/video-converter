package conversion

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testJobID = "test"

func noDownload(context.Context, string) error { return nil }

// storeWithJobIn returns a store with one job in the given state, and the context of the job's
// worker, if it has one.
func storeWithJobIn(t *testing.T, state State) (*Store, context.Context) {
	t.Helper()
	store := NewStore()
	job := newTestJob(testJobID, "in.mkv", "out.mp4")
	if state == StateDownloading {
		job.Download = noDownload
	}
	require.NoError(t, store.Enqueue(job))

	var ctx context.Context
	if state != StateQueued {
		ctx, _, _ = store.next()
	}
	switch state {
	case StateFinalizing, StateDone:
		require.True(t, store.advance(testJobID, StateRunning, StateFinalizing))
		if state == StateDone {
			require.NoError(t, store.finish(testJobID, func() error { return nil }))
		}
	case StateFailed:
		require.True(t, store.fail(testJobID, "it broke"))
	case StateAborted:
		_, _, err := store.abort(testJobID)
		require.NoError(t, err)
	}
	require.Equal(t, state, statusOf(t, store, testJobID).State)
	return store, ctx
}

func statusOf(t *testing.T, store *Store, id string) Status {
	t.Helper()
	status, ok := store.Status(id)
	require.True(t, ok)
	return status
}

func TestStore_ActiveMeansNotEnded(t *testing.T) {
	for state, wantActive := range map[State]bool{
		StateQueued: true, StateDownloading: true, StateRunning: true, StateFinalizing: true,
		StateDone: false, StateFailed: false, StateAborted: false,
	} {
		store, _ := storeWithJobIn(t, state)
		assert.Len(t, store.Active(), map[bool]int{true: 1}[wantActive], "%s", state)
		assert.Equal(t, !wantActive, state.Terminal(), "%s", state)
	}
}

func TestStore_ActiveJobsAreInOrderOfCreation(t *testing.T) {
	store := NewStore()
	var want []string
	for i := range 20 {
		id := fmt.Sprintf("job-%d", i)
		want = append(want, id)
		require.NoError(t, store.Enqueue(Job{ID: id}))
	}
	_, _, _ = store.next()

	var got []string
	for _, status := range store.Active() {
		got = append(got, status.ID)
	}
	assert.Equal(t, want, got)
}

func TestStore_AbortInEveryState(t *testing.T) {
	for _, state := range []State{StateQueued, StateDownloading, StateRunning, StateFinalizing} {
		t.Run(string(state), func(t *testing.T) {
			store, ctx := storeWithJobIn(t, state)

			_, wasQueued, err := store.abort(testJobID)

			require.NoError(t, err)
			assert.Equal(t, state == StateQueued, wasQueued)
			want := Status{ID: testJobID, FileName: "out.mp4", Format: "mp4", Quality: "test",
				State: StateAborted, Error: "Conversion aborted by user"}
			assert.Equal(t, want, statusOf(t, store, testJobID))
			if ctx != nil {
				assert.Error(t, ctx.Err(), "the worker was not interrupted")
			}

			// The worker may not have noticed yet. Whatever it reports now is too late.
			store.setProgress(testJobID, 50)
			assert.False(t, store.advance(testJobID, state, StateFinalizing))
			assert.False(t, store.fail(testJobID, "exit status 255"))
			assert.ErrorIs(t, store.finish(testJobID, func() error {
				t.Error("published an aborted job")
				return nil
			}), ErrEnded)
			assert.Equal(t, want, statusOf(t, store, testJobID))

			// The next job is the one queued after it.
			require.NoError(t, store.Enqueue(Job{ID: "next"}))
			_, job, ok := store.next()
			require.True(t, ok)
			assert.Equal(t, "next", job.ID)
		})
	}

	for _, state := range []State{StateDone, StateFailed, StateAborted} {
		t.Run(string(state), func(t *testing.T) {
			store, _ := storeWithJobIn(t, state)
			before := statusOf(t, store, testJobID)

			_, _, err := store.abort(testJobID)

			assert.ErrorIs(t, err, ErrEnded)
			assert.Equal(t, before, statusOf(t, store, testJobID))
		})
	}

	t.Run("unknown job", func(t *testing.T) {
		_, _, err := NewStore().abort(testJobID)
		assert.ErrorIs(t, err, ErrNotFound)
	})
}

// Otherwise the worker could report the interruption as a failure of ffmpeg.
func TestStore_AbortIsRecordedBeforeWorkerIsInterrupted(t *testing.T) {
	store, ctx := storeWithJobIn(t, StateRunning)
	seen := make(chan Status)
	context.AfterFunc(ctx, func() {
		status, _ := store.Status(testJobID)
		seen <- status
	})

	_, _, err := store.abort(testJobID)

	require.NoError(t, err)
	assert.Equal(t, StateAborted, (<-seen).State)
}

func TestStore_FinishAndAbortExcludeEachOther(t *testing.T) {
	store, _ := storeWithJobIn(t, StateFinalizing)
	aborted := make(chan error, 1)

	err := store.finish(testJobID, func() error {
		go func() {
			_, _, err := store.abort(testJobID)
			aborted <- err
		}()
		select {
		case err := <-aborted:
			t.Error("the job was aborted while its video was being published")
			aborted <- err
		case <-time.After(50 * time.Millisecond): // Enough for an abort that does not have to wait
		}
		return nil
	})

	require.NoError(t, err)
	assert.ErrorIs(t, <-aborted, ErrEnded)
	assert.Equal(t, StateDone, statusOf(t, store, testJobID).State)
}

func TestStore_FailedPublishDoesNotEndJob(t *testing.T) {
	store, _ := storeWithJobIn(t, StateFinalizing)
	cause := errors.New("disk full")

	assert.ErrorIs(t, store.finish(testJobID, func() error { return cause }), cause)

	assert.Equal(t, StateFinalizing, statusOf(t, store, testJobID).State)
	assert.True(t, store.fail(testJobID, "Failed to save"))
}

func TestStore_ProgressStaysBelowDone(t *testing.T) {
	store, _ := storeWithJobIn(t, StateRunning)
	for set, want := range map[float64]float64{-5: 0, 42.5: 42.5, 250: constants.ProgressMaxBeforeCompletion} {
		store.setProgress(testJobID, set)
		assert.InDelta(t, want, statusOf(t, store, testJobID).Progress, 0.001)
	}

	require.True(t, store.advance(testJobID, StateRunning, StateFinalizing))
	require.NoError(t, store.finish(testJobID, func() error { return nil }))
	assert.InDelta(t, 100, statusOf(t, store, testJobID).Progress, 0.001)
}

func TestStore_QueueIsBounded(t *testing.T) {
	store := NewStore()
	for i := range constants.MaxQueuedJobs {
		require.NoError(t, store.Enqueue(Job{ID: fmt.Sprint(i)}))
	}
	assert.ErrorIs(t, store.Enqueue(Job{ID: "one too many"}), ErrQueueFull)

	// Both of these leave the queue.
	_, _, err := store.abort("500")
	require.NoError(t, err)
	_, _, _ = store.next()
	assert.NoError(t, store.Enqueue(Job{ID: "a"}))
	assert.NoError(t, store.Enqueue(Job{ID: "b"}))
	assert.ErrorIs(t, store.Enqueue(Job{ID: "c"}), ErrQueueFull)
}

// An upload is on the disk while it waits. A video on Google Drive is not.
func TestStore_WaitingUploadsAreLimited(t *testing.T) {
	store := NewStore()
	for i := range constants.MaxQueuedUploads - 1 {
		require.NoError(t, store.Enqueue(Job{ID: fmt.Sprintf("upload-%d", i)}))
	}
	last, err := store.Reserve()
	require.NoError(t, err)

	_, err = store.Reserve()
	assert.ErrorIs(t, err, ErrQueueFull, "an upload that is still arriving has to count too")
	for i := range 2 * constants.MaxQueuedUploads {
		require.NoError(t, store.Enqueue(Job{ID: fmt.Sprintf("drive-%d", i), Download: noDownload}))
	}

	last.Release()
	place, err := store.Reserve()
	require.NoError(t, err, "downloads must not take the places of uploads")
	require.NoError(t, place.Enqueue(Job{ID: "last"}))
	_, err = store.Reserve()
	assert.ErrorIs(t, err, ErrQueueFull)

	_, job, _ := store.next()
	require.Equal(t, "upload-0", job.ID)
	_, err = store.Reserve()
	assert.NoError(t, err, "an upload that is being converted does not wait any more")
}

// Workers, aborting users, and fast and slow subscribers all use the store at once. Run it with
// -race.
func TestStore_ConcurrentUse(t *testing.T) {
	const jobs = 300
	store := NewStore()
	id := func(i int) string { return fmt.Sprintf("job-%d", i) }

	done := make(chan struct{})
	var watchers sync.WaitGroup
	seen := make([]map[string]Status, 3)
	for i := range seen {
		subscription := store.Subscribe()
		defer subscription.Close()
		watchers.Go(func() { seen[i] = watch(t, subscription, time.Duration(i)*time.Millisecond, done) })
	}

	var published sync.Map
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for {
				_, job, ok := store.next()
				if !ok {
					return
				}
				if job.Download != nil {
					store.advance(job.ID, StateDownloading, StateRunning)
				}
				for progress := range 5 {
					store.setProgress(job.ID, float64(progress*20))
				}
				if rand.IntN(4) == 0 {
					store.fail(job.ID, "it broke")
				}
				store.advance(job.ID, StateRunning, StateFinalizing)
				_ = store.finish(job.ID, func() error {
					_, again := published.LoadOrStore(job.ID, true)
					assert.False(t, again, "%s was published twice", job.ID)
					return nil
				})
			}
		})
	}

	var aborts atomic.Int32
	var users sync.WaitGroup
	users.Go(func() {
		for i := range jobs {
			job := Job{ID: id(i)}
			if i%2 == 0 {
				job.Download = noDownload
			}
			assert.NoError(t, store.Enqueue(job))
		}
	})
	for range 2 {
		users.Go(func() {
			for range jobs {
				if _, _, err := store.abort(id(rand.IntN(jobs))); err == nil {
					aborts.Add(1)
				}
				for _, status := range store.Active() {
					assert.False(t, status.State.Terminal())
				}
			}
		})
	}
	users.Wait()
	require.Eventually(t, func() bool { return len(store.Active()) == 0 }, waitLimit, pollInterval)
	store.stop("stopped")
	workers.Wait()
	close(done)
	watchers.Wait()

	var aborted int32
	for i := range jobs {
		status := statusOf(t, store, id(i))
		require.True(t, status.State.Terminal())
		_, wasPublished := published.Load(status.ID)
		assert.Equal(t, status.State == StateDone, wasPublished, "%s is %s", status.ID, status.State)
		if status.State == StateAborted {
			aborted++
		}
		for i, last := range seen {
			assert.Equal(t, status, last[status.ID], "subscriber %d missed how the job ended", i)
		}
	}
	assert.Equal(t, aborts.Load(), aborted, "an accepted abort was overwritten")
}

func TestStore_ForgetsEndedJobs(t *testing.T) {
	for _, state := range []State{StateDone, StateFailed, StateAborted} {
		t.Run(string(state), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, _ := storeWithJobIn(t, state)
				require.NoError(t, store.Enqueue(Job{ID: "active"}))

				time.Sleep(constants.EndedJobRetention - time.Second)
				assert.Equal(t, state, statusOf(t, store, testJobID).State)

				time.Sleep(2 * time.Second)
				_, exists := store.Status(testJobID)
				assert.False(t, exists)
				_, _, err := store.abort(testJobID)
				assert.ErrorIs(t, err, ErrNotFound)

				time.Sleep(100 * constants.EndedJobRetention)
				assert.Equal(t, StateQueued, statusOf(t, store, "active").State, "only ended jobs may be forgotten")
				assert.Len(t, store.jobs, 1)
			})
		})
	}
}
