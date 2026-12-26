package conversion

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatanasi/video-converter/internal/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func statesOf(events []Event) map[string]State {
	states := make(map[string]State)
	for _, event := range events {
		states[event.Status.ID] = event.Status.State
	}
	return states
}

func TestSubscription_StartsWithActiveJobs(t *testing.T) {
	store := NewStore()
	for _, id := range []string{"done", "running", "queued"} {
		require.NoError(t, store.Enqueue(Job{ID: id}))
	}
	_, _, _ = store.next()
	require.True(t, store.fail("done", "it broke"))
	_, _, _ = store.next()

	subscription := store.Subscribe()
	defer subscription.Close()

	<-subscription.Ready()
	var got []Status
	for _, event := range subscription.Take() {
		got = append(got, event.Status)
	}
	assert.Equal(t, store.Active(), got)
	assert.Empty(t, subscription.Take())
}

func TestSubscription_MergesWhatWasNotTaken(t *testing.T) {
	const jobs = 100 // Far more than any reasonable buffer
	store := NewStore()
	subscription := store.Subscribe()
	defer subscription.Close()

	for i := range jobs {
		require.NoError(t, store.Enqueue(Job{ID: fmt.Sprint(i)}))
	}
	want := make(map[string]State)
	for i := range jobs {
		_, job, _ := store.next()
		for progress := range 50 {
			store.setProgress(job.ID, float64(progress))
		}
		want[job.ID] = StateRunning
		if i%2 == 0 {
			store.fail(job.ID, "it broke")
			want[job.ID] = StateFailed
		}
	}

	<-subscription.Ready()
	events := subscription.Take()
	assert.Len(t, events, jobs)
	assert.Equal(t, want, statesOf(events))
	assert.InDelta(t, 49, events[1].Status.Progress, 0.001, "the latest progress counts")

	store.fail("1", "it broke")
	<-subscription.Ready()
	assert.Equal(t, map[string]State{"1": StateFailed}, statesOf(subscription.Take()))
}

func TestSubscription_CloseEndsDelivery(t *testing.T) {
	store := NewStore()
	subscription := store.Subscribe()
	subscription.Close()
	subscription.Close()

	require.NoError(t, store.Enqueue(Job{ID: testJobID}))

	assert.Empty(t, subscription.Take())
	assert.Empty(t, store.subscriptions)
}

// watch follows a subscription until done is closed, checks that events are in order, and
// returns the last status of every job. It pauses before each look at the subscription.
func watch(t *testing.T, subscription *Subscription, pause time.Duration, done <-chan struct{}) map[string]Status {
	step := map[State]int{StateQueued: 1, StateDownloading: 2, StateRunning: 3, StateFinalizing: 4,
		StateDone: 5, StateFailed: 5, StateAborted: 5}
	last := make(map[string]Status)

	for open := true; open; {
		select {
		case <-subscription.Ready():
		case <-done:
			open = false
		}
		time.Sleep(pause)
		for _, event := range subscription.Take() {
			before, now := last[event.Status.ID], event.Status
			assert.False(t, before.State.Terminal(), "%s: %s came after %s", now.ID, now.State, before.State)
			assert.GreaterOrEqual(t, step[now.State], step[before.State], "%s: %s came after %s", now.ID, now.State, before.State)
			if now.State == StateRunning {
				assert.GreaterOrEqual(t, now.Progress, before.Progress, "%s: old progress came later", now.ID)
			}
			last[now.ID] = now
		}
	}
	return last
}

// A subscriber that is still showing a job when it is forgotten can stop doing so. That must not
// hide how the job ended.
func TestSubscription_ReportsForgottenJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, _ := storeWithJobIn(t, StateRunning)
		slow, fast := store.Subscribe(), store.Subscribe()
		defer slow.Close()
		defer fast.Close()

		require.True(t, store.fail(testJobID, "it broke"))
		ended := Event{Status: statusOf(t, store, testJobID)}
		assert.Equal(t, []Event{ended}, fast.Take())

		time.Sleep(constants.EndedJobRetention)
		synctest.Wait()
		removed := Event{Status: ended.Status, Removed: true}
		assert.Equal(t, []Event{removed}, fast.Take())
		assert.Equal(t, []Event{ended, removed}, slow.Take())
	})
}
