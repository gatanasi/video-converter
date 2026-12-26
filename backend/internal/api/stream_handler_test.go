package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gatanasi/video-converter/internal/conversion"
	"github.com/gatanasi/video-converter/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamClient is an open event stream. While it is paused, the server's writes block, like
// those to a client that does not read.
type streamClient struct {
	*httptest.ResponseRecorder // For the headers only
	t                          *testing.T
	disconnect                 context.CancelFunc
	ended                      chan struct{}
	paused                     sync.Mutex

	mu   sync.Mutex
	body bytes.Buffer
}

func (c *streamClient) Write(p []byte) (int, error) {
	c.paused.Lock()
	defer c.paused.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.body.Write(p)
}

func (a *liveAPI) openStream() *streamClient {
	a.t.Helper()
	ctx, cancel := context.WithCancel(a.t.Context())
	client := &streamClient{ResponseRecorder: httptest.NewRecorder(), t: a.t, disconnect: cancel, ended: make(chan struct{})}
	go func() {
		defer close(client.ended)
		a.mux.ServeHTTP(client, httptest.NewRequestWithContext(ctx, http.MethodGet, RouteActiveConversionsStream, nil))
	}()
	a.t.Cleanup(func() {
		cancel()
		<-client.ended
	})
	return client
}

// received returns the status events for one job so far.
func (c *streamClient) received(id string) []models.ConversionStatusResponse {
	c.t.Helper()
	c.mu.Lock()
	body := c.body.String()
	c.mu.Unlock()

	statuses := []models.ConversionStatusResponse{}
	for message := range strings.SplitSeq(body, "\n\n") {
		data, isStatus := strings.CutPrefix(message, "event: status\ndata: ")
		if !isStatus {
			continue
		}
		var event struct {
			Type         string
			ConversionID string
			Status       models.ConversionStatusResponse
		}
		require.NoError(c.t, json.Unmarshal([]byte(data), &event))
		assert.Equal(c.t, "status", event.Type)
		assert.Equal(c.t, event.ConversionID, event.Status.ID)
		if event.ConversionID == id {
			statuses = append(statuses, event.Status)
		}
	}
	return statuses
}

// activeIDs waits for the first event, which lists the jobs that were active at the start.
func (c *streamClient) activeIDs() []string {
	c.t.Helper()
	var data string
	require.Eventually(c.t, func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		first, _, complete := strings.Cut(c.body.String(), "\n\n")
		data = first
		return complete
	}, waitLimit, time.Millisecond, "the stream never started")

	data, isFirst := strings.CutPrefix(data, "event: connection_established\ndata: ")
	require.True(c.t, isFirst, "the stream started with %q", data)
	var event struct{ ActiveIDs []string }
	require.NoError(c.t, json.Unmarshal([]byte(data), &event))
	return event.ActiveIDs
}

func (c *streamClient) waitForEnd(id string) []models.ConversionStatusResponse {
	c.t.Helper()
	require.Eventually(c.t, func() bool {
		events := c.received(id)
		return len(events) > 0 && events[len(events)-1].Complete
	}, waitLimit, time.Millisecond, "the stream never said that job %s ended", id)
	return c.received(id)
}

func TestStream_ShowsActiveJobsAndTheirChanges(t *testing.T) {
	live := startLiveAPI(t)
	ended := live.upload()
	live.waitForSuccess(ended)
	running, release := holdJobIn(live, "ffmpeg")
	queued := live.upload()

	stream := live.openStream()
	assert.Equal(t, []string{running, queued}, stream.activeIDs())
	require.Eventually(t, func() bool { return len(stream.received(queued)) > 0 }, waitLimit, time.Millisecond)
	assert.Equal(t, []models.ConversionStatusResponse{live.status(running)}, stream.received(running))
	assert.Equal(t, []models.ConversionStatusResponse{live.status(queued)}, stream.received(queued))
	assert.Empty(t, stream.received(ended))

	live.abort(queued)
	events := stream.waitForEnd(queued)
	assert.Equal(t, live.status(queued), events[len(events)-1])

	release()
	events = stream.waitForEnd(running)
	assert.Equal(t, live.status(running), events[len(events)-1])
	assert.Equal(t, "done", events[len(events)-1].State)

	stream.disconnect()
	select {
	case <-stream.ended:
	case <-time.After(waitLimit):
		t.Fatal("the stream outlived its client")
	}
}

// A client compares the list with the jobs that it shows, so it also needs to know that there are none.
func TestStream_StartsWithEmptyList(t *testing.T) {
	stream := startLiveAPI(t).openStream()
	assert.Equal(t, []string{}, stream.activeIDs())
}

// A client that reads too slowly may miss progress, but not how a job ended.
func TestStream_SlowClientStillSeesHowJobEnds(t *testing.T) {
	live := startLiveAPI(t)
	live.tools.replace("ffprobe", `echo '{"format": {"duration": "1000"}}'`)
	live.tools.replace("ffmpeg", fmt.Sprintf(`while [ -e '%s' ]; do sleep 0.01; done
echo "converted video" > "$last"
for i in 1 2 3 4 5 6 7 8 9; do for j in 0 1 2 3 4 5 6 7 8 9; do echo "out_time_us=$i${j}000000"; done; done`,
		live.tools.holdFile("ffmpeg")))
	id, release := holdJobIn(live, "ffmpeg")
	stream := live.openStream()
	require.Eventually(t, func() bool { return len(stream.received(id)) > 0 }, waitLimit, time.Millisecond)

	stream.paused.Lock()
	release()
	live.waitForSuccess(id)
	stream.paused.Unlock()

	events := stream.waitForEnd(id)
	assert.Equal(t, "done", events[len(events)-1].State)
	assert.Less(t, len(events), 20, "the backlog of progress was not merged")
	for i, event := range events[1:] {
		assert.GreaterOrEqual(t, event.Progress, events[i].Progress, "an older event came later")
	}
}

// At shutdown the jobs fail and the streams end at almost the same time.
func TestStream_SendsWhatIsLeftWhenItEnds(t *testing.T) {
	env := newHandlerTestEnv(t)
	require.NoError(t, env.store.Enqueue(conversion.Job{ID: "a"}))
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	for range 20 { // The handler may notice either one first
		res := httptest.NewRecorder()
		env.handler.ActiveConversionsStreamHandler(res, httptest.NewRequestWithContext(ended, http.MethodGet, RouteActiveConversionsStream, nil))
		assert.Contains(t, res.Body.String(), `"conversionId":"a"`)
	}
}

func TestWriteStreamEvent(t *testing.T) {
	status := conversion.Status{ID: "a", FileName: "clip.mp4", Format: "mp4", Quality: "high",
		State: conversion.StateFailed, Error: "it broke"}

	for name, tt := range map[string]struct {
		event conversion.Event
		want  string
	}{
		"status": {conversion.Event{Status: status}, `{"type":"status","conversionId":"a","status":{"id":"a",` +
			`"fileName":"clip.mp4","state":"failed","progress":0,"complete":true,"error":"it broke","format":"mp4","quality":"high"}}`},
		"removed": {conversion.Event{Status: status, Removed: true}, `{"type":"removed","conversionId":"a"}`},
	} {
		res := httptest.NewRecorder()
		require.NoError(t, writeStreamEvent(res, res, tt.event))
		assert.Equal(t, fmt.Sprintf("event: %s\ndata: %s\n\n", name, tt.want), res.Body.String())
	}
}
