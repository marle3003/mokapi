package runtime

import (
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/runtime/monitor"
	"testing"

	"github.com/stretchr/testify/require"
)

type connectionObserverStub struct {
	ctx    *mqtt.ClientContext
	reason error
	calls  int
}

func (s *connectionObserverStub) ServeMessage(mqtt.MessageWriter, *mqtt.Message) {}

func (s *connectionObserverStub) ConnectionClosed(ctx *mqtt.ClientContext, reason error) {
	s.ctx, s.reason, s.calls = ctx, reason, s.calls+1
}

func TestMqttHandler_ForwardsConnectionClosed(t *testing.T) {
	ctx, conn := mqtttest.NewTestClientContext()
	defer conn.Close()
	client := mqtt.ClientFromContext(ctx)

	t.Run("next handler observes connections", func(t *testing.T) {
		next := &connectionObserverStub{}
		handler := &MqttHandler{Mqtt: monitor.NewMqtt(), next: next}

		observer, ok := mqtt.Handler(handler).(mqtt.ConnectionObserver)
		require.True(t, ok, "the handler must keep the hook of the store")
		observer.ConnectionClosed(client, mqtt.ErrKeepAliveTimeout)

		require.Equal(t, 1, next.calls)
		require.Same(t, client, next.ctx)
		require.ErrorIs(t, next.reason, mqtt.ErrKeepAliveTimeout)
	})

	t.Run("next handler without the interface", func(t *testing.T) {
		handler := &MqttHandler{Mqtt: monitor.NewMqtt(), next: mqtt.HandlerFunc(func(mqtt.MessageWriter, *mqtt.Message) {})}

		require.NotPanics(t, func() { handler.ConnectionClosed(client, nil) })
	})
}
