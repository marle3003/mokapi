package openapi

import (
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHttpStreamEvent_Title(t *testing.T) {
	testcases := []struct {
		name  string
		event HttpStreamEvent
		title string
	}{
		{
			name:  "event name of a server-sent event",
			event: HttpStreamEvent{Event: "chunk", Data: "hello"},
			title: "chunk",
		},
		{
			name:  "data if there is no event name",
			event: HttpStreamEvent{Data: "hello"},
			title: "hello",
		},
		{
			name:  "start of long data",
			event: HttpStreamEvent{Data: strings.Repeat("a", 150)},
			title: strings.Repeat("a", 100),
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.title, tc.event.Title())
		})
	}
}

func TestHttpLog_PublishStream(t *testing.T) {
	newLog := func(eh *eventstest.Handler) *HttpLog {
		l := &HttpLog{Request: &HttpRequestLog{Url: "http://localhost/chat"}}
		l.publishTo(eh, NewRequestTraits().WithName("api"), events.Begin(""))
		return l
	}

	t.Run("without publisher nothing happens", func(t *testing.T) {
		var l *HttpLog
		l.publish()
		l.publishOpen()
		l.publishMessage(HttpStreamEvent{Data: "hello"})
		l.republish()

		l = &HttpLog{}
		l.publish()
		l.publishMessage(HttpStreamEvent{Data: "hello"})
	})

	t.Run("publishOpen publishes the log as open", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := newLog(eh)

		l.publishOpen()

		require.Len(t, eh.Events, 1)
		require.True(t, eh.Events[0].Data.(*HttpLog).Open)
		require.Equal(t, TypeRequest, eh.Events[0].Traits.Get("type"))
	})

	t.Run("message is dropped before the log is published", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := newLog(eh)

		l.publishMessage(HttpStreamEvent{Index: 1, Data: "hello"})

		require.Empty(t, eh.Events)
	})

	t.Run("message is linked to the log by the stream id", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := newLog(eh)
		l.publishOpen()

		l.publishMessage(HttpStreamEvent{Index: 1, Data: "hello"})

		require.Len(t, eh.Events, 2)
		msg := eh.Events[1]
		require.Equal(t, eh.Events[0].Id, msg.Traits.Get("streamId"))
		require.Equal(t, TypeStreamMessage, msg.Traits.Get("type"))
		require.Equal(t, "api", msg.Traits.GetName())
		require.Equal(t, "hello", msg.Data.(*HttpStreamEvent).Data)
	})

	t.Run("message does not change the traits of the log", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := newLog(eh)
		l.publishOpen()

		l.publishMessage(HttpStreamEvent{Index: 1, Data: "hello"})

		require.Equal(t, TypeRequest, eh.Events[0].Traits.Get("type"))
		require.Empty(t, eh.Events[0].Traits.Get("streamId"))
	})

	t.Run("data over the body limit is cut and marked", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := newLog(eh)
		l.publishOpen()

		l.publishMessage(HttpStreamEvent{Index: 1, Data: strings.Repeat("a", defaultBodyLimit+1)})

		msg := eh.Events[1].Data.(*HttpStreamEvent)
		require.Len(t, msg.Data, defaultBodyLimit)
		require.True(t, msg.Truncated)
	})

	t.Run("publish pushes only once", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := newLog(eh)

		l.publish()
		l.publish()

		require.Len(t, eh.Events, 1)
	})
}

func TestHttpLog_Trace(t *testing.T) {
	t.Run("adding a step to a nil log does nothing", func(t *testing.T) {
		var l *HttpLog
		l.addTrace(TraceStep{Kind: TraceOperation})
	})

	t.Run("steps keep their order", func(t *testing.T) {
		l := &HttpLog{}

		l.addTrace(TraceStep{Kind: TraceOperation})
		l.addTrace(TraceStep{Kind: TraceStatus})

		require.Equal(t, []TraceStep{{Kind: TraceOperation}, {Kind: TraceStatus}}, l.Snapshot().Trace)
	})

	t.Run("snapshot is not changed by steps added later", func(t *testing.T) {
		l := &HttpLog{}
		l.addTrace(TraceStep{Kind: TraceOperation})

		snapshot := l.Snapshot()
		l.addTrace(TraceStep{Kind: TraceStatus})

		require.Len(t, snapshot.Trace, 1)
		require.Len(t, l.Snapshot().Trace, 2)
	})

	t.Run("a step added to the snapshot does not reach the log", func(t *testing.T) {
		l := &HttpLog{Trace: make([]TraceStep, 1, 10)}

		snapshot := l.Snapshot()
		snapshot.Trace = append(snapshot.Trace, TraceStep{Kind: TraceStatus})

		require.Len(t, l.Snapshot().Trace, 1)
	})

	t.Run("steps can be added while the log is read", func(t *testing.T) {
		l := &HttpLog{}
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				l.addTrace(TraceStep{Kind: TraceHandler})
			}
		}()

		seen := 0
		for i := 0; i < 200; i++ {
			n := len(l.Snapshot().Trace)
			require.GreaterOrEqual(t, n, seen)
			seen = n
		}
		wg.Wait()
		require.Len(t, l.Snapshot().Trace, 200)
	})
}

func TestHttpLog_EventId(t *testing.T) {
	t.Run("nil log and log without publisher have none", func(t *testing.T) {
		var nilLog *HttpLog
		require.Empty(t, nilLog.eventId())
		require.Empty(t, (&HttpLog{}).eventId())
	})

	t.Run("is the id of the origin", func(t *testing.T) {
		origin := events.Begin("")
		l := &HttpLog{}
		l.publishTo(&eventstest.Handler{}, NewRequestTraits(), origin)

		require.Equal(t, origin.Id, l.eventId())
	})
}
