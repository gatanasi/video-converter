package conversion

import "slices"

// Event tells a subscriber about a change of a job.
type Event struct {
	Status  Status
	Removed bool // The store has forgotten the job, some time after it ended
}

// Subscription delivers the changes of all jobs to one subscriber, in the order in which they
// happened. A subscriber can be as slow as it likes: it then gets only the latest status of
// each job, but never misses how a job ended.
type Subscription struct {
	store   *Store
	ready   chan struct{} // Holds a value after pending was filled
	pending []Event       // Not taken yet, oldest first; guarded by store.mu
}

// Subscribe creates a subscription that starts with the status of every active job. The caller
// has to Close it.
func (s *Store) Subscribe() *Subscription {
	s.mu.Lock()
	defer s.mu.Unlock()
	subscription := &Subscription{store: s, ready: make(chan struct{}, 1)}
	for _, status := range s.active() {
		subscription.add(Event{Status: status})
	}
	s.subscriptions[subscription] = struct{}{}
	return subscription
}

// Close ends the delivery of events.
func (s *Subscription) Close() {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	delete(s.store.subscriptions, s)
}

// Ready returns a channel that receives a value when there is something to Take.
func (s *Subscription) Ready() <-chan struct{} { return s.ready }

// Take returns the events since the last call, if there are any.
func (s *Subscription) Take() []Event {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	events := s.pending
	s.pending = nil
	return events
}

// add needs the caller to hold store.mu. That is what keeps the events of a job in order.
func (s *Subscription) add(event Event) {
	i := slices.IndexFunc(s.pending, func(pending Event) bool { return pending.Status.ID == event.Status.ID })
	if i >= 0 && !event.Removed {
		s.pending[i] = event // Nothing is lost: a status contains everything about the job
		return
	}
	s.pending = append(s.pending, event)
	select {
	case s.ready <- struct{}{}:
	default: // The subscriber has not reacted to the last value yet
	}
}
