package openapi

import (
	"mokapi/runtime/events/eventstest"
	"strings"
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
		l.publishTo(eh, NewRequestTraits().WithName("api"))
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
