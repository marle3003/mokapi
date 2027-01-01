package store_test

import (
	engine "mokapi/engine/common"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogMessage_Size(t *testing.T) {
	t.Run("message, properties and handler logs", func(t *testing.T) {
		l := &store.LogMessage{
			Topic:      "sensors/1",                                                                                     // 9
			Message:    &store.LogValue{Value: "21.5", Binary: []byte("21.5")},                                          // 8
			MessageId:  "m-1",                                                                                           // 3
			Api:        "Sensors",                                                                                       // 7
			ClientId:   "c1",                                                                                            // 2
			Properties: &store.LogProperties{ContentType: "text/plain", ResponseTopic: "reply", CorrelationData: "abc"}, // 10+5+3
			Actions:    []*engine.Action{{Logs: []engine.Log{{Level: "info", Message: "hi"}}}},                          // 6
			Error:      "no",                                                                                            // 2
			Validation: events.Validation{ValidationErrors: []events.ValidationError{{Keyword: "type", Message: "no"}}}, // 4+2
		}
		require.Equal(t, 9+8+3+7+2+18+6+2+6, l.Size())
	})

	t.Run("message without payload and properties", func(t *testing.T) {
		require.Equal(t, len("a/b"), (&store.LogMessage{Topic: "a/b"}).Size())
	})
}

func TestRequestLogEvent_Size(t *testing.T) {
	t.Run("name of the API", func(t *testing.T) {
		require.Equal(t, len("Sensors"), (&store.RequestLogEvent{Api: "Sensors"}).Size())
	})

	t.Run("connect with credentials and will message", func(t *testing.T) {
		l := &store.RequestLogEvent{
			Api: "Sensors", // 7
			Request: &store.ConnectRequest{
				Username: "alice",                                               // 5
				Password: "secret",                                              // 6
				Message:  &store.PublishMessage{Topic: "will", Message: "gone"}, // 8
			},
		}
		require.Equal(t, 7+5+6+8, l.Size())
	})

	t.Run("connect without will message", func(t *testing.T) {
		l := &store.RequestLogEvent{Request: &store.ConnectRequest{Username: "bob"}}
		require.Equal(t, 3, l.Size())
	})

	t.Run("subscribe topics", func(t *testing.T) {
		l := &store.RequestLogEvent{Request: &store.SubscribeRequest{Topics: []store.SubscribeTopic{{Name: "a/b"}, {Name: "c"}}}}
		require.Equal(t, 4, l.Size())
	})

	t.Run("disconnect error", func(t *testing.T) {
		l := &store.RequestLogEvent{Request: &store.DisconnectRequest{Error: "keep alive"}}
		require.Equal(t, 10, l.Size())
	})

	t.Run("without request", func(t *testing.T) {
		require.Equal(t, 0, (&store.RequestLogEvent{}).Size())
	})
}
