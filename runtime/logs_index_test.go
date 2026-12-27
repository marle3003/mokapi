package runtime_test

import (
	"context"
	"fmt"
	"io"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	mqttstore "mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/search"
	"mokapi/safe"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// The title of a log entry is cut to 50 characters, its whole text must still be found.
func TestIndex_LogEntryText(t *testing.T) {
	app := newReloadApp(t)
	hook := runtime.NewLogHook(app.Events)

	longMessage := "the order was rejected because the customer reference is unknown, see the invoice"
	require.NoError(t, hook.Fire(&logrus.Entry{
		Level:   logrus.WarnLevel,
		Message: longMessage,
		Data:    logrus.Fields{"namespace": "http"},
	}))

	var r search.Result
	var err error
	waitSearchIndex(t, func() bool {
		r, err = app.Search(search.Request{QueryText: "invoice", Limit: 10})
		require.NoError(t, err)
		return len(r.Results) == 1
	})
	require.Equal(t, "Event", r.Results[0].Type)
	require.Equal(t, "warning: the order was rejected because the customer ref...", r.Results[0].Title)
	require.Equal(t, []string{"the order was rejected because the customer reference is unknown, see the <mark>invoice</mark>"}, r.Results[0].Fragments)
	require.Equal(t, "http", r.Results[0].Params["traits.namespace"])
}

func TestIndex_BrokerMessagePayload(t *testing.T) {
	testcases := []struct {
		name      string
		namespace string
		data      events.EventData
	}{
		{
			name:      "MQTT",
			namespace: "mqtt",
			data:      &mqttstore.LogMessage{Topic: "sensors", Message: &mqttstore.LogValue{Value: "temperature 21"}},
		},
		{
			name:      "WebSocket",
			namespace: "websocket",
			data:      &websocket.MessageLog{Channel: "chat", Message: &websocket.LogValue{Value: "temperature 21"}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := newReloadApp(t)
			traits := events.NewTraits().WithNamespace(tc.namespace).WithName("foo")
			app.Events.SetStore(10, traits)
			require.NoError(t, app.Events.Push(tc.data, traits))

			var r search.Result
			var err error
			waitSearchIndex(t, func() bool {
				r, err = app.Search(search.Request{QueryText: "temperature", Limit: 10})
				require.NoError(t, err)
				return len(r.Results) == 1
			})
			require.Equal(t, []string{"<mark>temperature</mark> 21"}, r.Results[0].Fragments)
		})
	}
}

// logEntry is a log line as logrus gives it to a hook.
func logEntry(base *logrus.Entry, message string) *logrus.Entry {
	entry := base.WithField("namespace", "http")
	entry.Level = logrus.InfoLevel
	entry.Message = message
	return entry
}

func TestLogHook_LogOnlyLines(t *testing.T) {
	newApp := func(t *testing.T) *runtime.App {
		logrus.SetOutput(io.Discard)
		app := runtime.New(&static.Config{
			Api:   static.Api{Search: static.Search{Enabled: true, InMemory: true}},
			Event: static.Event{Store: map[string]static.Store{"default": {Size: 3}}},
		}, &dynamictest.Reader{})
		pool := safe.NewPool(context.Background())
		app.Start(pool)
		t.Cleanup(pool.Stop)
		return app
	}

	t.Run("line is stored", func(t *testing.T) {
		app := newApp(t)
		hook := runtime.NewLogHook(app.Events)
		require.NoError(t, hook.Fire(logEntry(logrus.NewEntry(logrus.New()), "warmup of the cache")))

		require.Len(t, app.Events.GetEvents(events.NewTraits().With("type", "log")), 1)
	})

	t.Run("line of LogOnly is not stored", func(t *testing.T) {
		app := newApp(t)
		hook := runtime.NewLogHook(app.Events)
		require.NoError(t, hook.Fire(logEntry(events.LogOnly(), "processing HTTP request GET http://localhost/pets")))

		require.Empty(t, app.Events.GetEvents(events.NewTraits().With("type", "log")))
	})

	t.Run("log entry of a script is found after more lines than the store holds", func(t *testing.T) {
		app := newApp(t)
		hook := runtime.NewLogHook(app.Events)
		require.NoError(t, hook.Fire(logEntry(logrus.NewEntry(logrus.New()), "script says hello")))
		for i := 0; i < 10; i++ {
			require.NoError(t, hook.Fire(logEntry(events.LogOnly(), fmt.Sprintf("processing HTTP request GET /pets/%d", i))))
		}

		var r search.Result
		waitSearchIndex(t, func() bool {
			var err error
			r, err = app.Search(search.Request{QueryText: "hello", Limit: 10})
			require.NoError(t, err)
			return len(r.Results) == 1
		})
		require.Equal(t, "info: script says hello", r.Results[0].Title)
	})
}
