package runtime_test

import (
	mqttstore "mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/search"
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
