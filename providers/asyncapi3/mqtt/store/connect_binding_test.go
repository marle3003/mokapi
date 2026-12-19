package store_test

import (
	"io"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema/schematest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

// brokerWithLastWill is a server binding that requires the will home/status with QoS 1 and no retain.
func brokerWithLastWill() asyncapi3.MqttServerBindings {
	return asyncapi3.MqttServerBindings{
		MaximumPacketSize: intPtr(1200),
		LastWill:          &asyncapi3.MqttLastWill{Topic: "home/status", Qos: intPtr(1), Retain: boolPtr(false)},
	}
}

func statusChannel() asyncapi3test.ConfigOptions {
	return asyncapi3test.WithChannel("home/status",
		asyncapi3test.WithMessage("status", asyncapi3test.WithPayload(schematest.New("string", schematest.WithEnum([]any{"online", "offline"})))),
	)
}

type connectResult struct {
	response *mqtt.ConnectResponse
	closed   bool
	ctx      *mqtt.ClientContext
}

// connectAt sends a CONNECT over a connection that the broker sees on serverAddress.
func connectAt(s *store.Store, serverAddress string, connect *mqtt.ConnectRequest) connectResult {
	rr := mqtttest.NewRecorder()
	ctx, conn := mqtttest.NewTestClientContext()
	defer conn.Close()
	client := mqtt.ClientFromContext(ctx)
	client.ServerAddress = serverAddress

	s.ServeMessage(rr, &mqtt.Message{Payload: connect, Context: ctx})

	res := connectResult{ctx: client}
	if rr.Message != nil {
		res.response = rr.Message.Payload.(*mqtt.ConnectResponse)
	}
	// Close() closes the client side of the pipe, the server side then reads EOF
	_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	_, err := conn.Read(make([]byte, 1))
	res.closed = err == io.EOF
	return res
}

func TestConnect_ServerBinding(t *testing.T) {
	newStore := func(opts ...asyncapi3test.ConfigOptions) (*store.Store, *eventstest.Handler) {
		eh := &eventstest.Handler{}
		cfg := asyncapi3test.NewConfig(append([]asyncapi3test.ConfigOptions{asyncapi3test.WithInfo("api", "", ""), statusChannel(), asyncapi3test.WithChannel("home/other")}, opts...)...)
		s := store.New(cfg, enginetest.NewEngine(), eh, monitor.NewMqtt())
		t.Cleanup(s.Close)
		return s, eh
	}
	broker := asyncapi3test.WithServer("broker", "mqtt", "localhost:1883", asyncapi3test.WithMqttServerBinding(brokerWithLastWill()))
	will := func(topic string, qos byte, retain bool, payload string) *mqtt.ConnectRequest {
		return &mqtt.ConnectRequest{Version: 5, ClientId: "c1", WillFlag: true, Topic: topic, WillQoS: qos, WillRetain: retain, Message: []byte(payload)}
	}

	rejections := []struct {
		name    string
		connect *mqtt.ConnectRequest
		code    mqtt.Code
		text    string
	}{
		{"missing will", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"}, mqtt.ErrImplementationSpecific,
			"last will is required by binding of server broker"},
		{"will topic", will("home/other", 1, false, "offline"), mqtt.ErrTopicNameInvalid,
			"will topic 'home/other' does not match lastWill topic 'home/status' of server broker"},
		{"will qos", will("home/status", 2, false, "offline"), mqtt.ErrImplementationSpecific,
			"will qos 2 exceeds lastWill qos 1 of server broker"},
		{"will retain", will("home/status", 1, true, "offline"), mqtt.ErrImplementationSpecific,
			"will retain is not allowed by lastWill of server broker"},
		{"will payload", will("home/status", 1, false, "broken"), mqtt.ErrPayloadFormatInvalid, "will payload: "},
	}
	for _, tc := range rejections {
		t.Run("MQTT 5 "+tc.name+" is rejected without a session", func(t *testing.T) {
			s, eh := newStore(broker)

			res := connectAt(s, "127.0.0.1:1883", tc.connect)

			require.NotNil(t, res.response)
			require.Equal(t, tc.code, res.response.ReasonCode)
			require.Contains(t, res.response.Properties.ReasonString(), tc.text)
			require.True(t, res.closed, "the server closes the connection after a CONNACK with an error code")
			require.Empty(t, s.Clients(), "a rejected CONNECT leaves no session")
			log := requireConnectLog(t, eh)
			require.Equal(t, tc.code, log.ReasonCode)
			require.Contains(t, log.Error, tc.text)
		})
		t.Run("MQTT 3.1.1 "+tc.name+" closes the connection without CONNACK", func(t *testing.T) {
			s, eh := newStore(broker)
			connect := *tc.connect
			connect.Version = 4

			res := connectAt(s, "127.0.0.1:1883", &connect)

			require.Nil(t, res.response, "no CONNACK for MQTT 3.1.1")
			require.True(t, res.closed)
			require.Empty(t, s.Clients())
			log := requireConnectLog(t, eh)
			require.Equal(t, tc.code, log.ReasonCode)
			require.Contains(t, log.Error, tc.text)
		})
	}

	t.Run("a rejected CONNECT does not act on the session of its client id", func(t *testing.T) {
		s, eh := newStore(broker)
		accepted := connectAt(s, "127.0.0.1:1883", will("home/status", 1, false, "offline"))
		require.Equal(t, mqtt.Success, accepted.response.ReasonCode)

		rejected := connectAt(s, "127.0.0.1:1883", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})

		require.True(t, rejected.closed)
		require.Empty(t, rejected.ctx.ClientId, "later packets on the closed connection find no session")
		require.Len(t, s.Clients(), 1)
		evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request").With("clientId", "c1"))
		require.Len(t, evts, 2, "the request log names the client for the accepted and the rejected CONNECT")
	})

	t.Run("valid will is accepted and CONNACK announces the maximum packet size", func(t *testing.T) {
		s, _ := newStore(broker)

		res := connectAt(s, "127.0.0.1:1883", will("home/status", 1, false, "offline"))

		require.Equal(t, mqtt.Success, res.response.ReasonCode)
		require.Equal(t, int32(1200), res.response.Properties[mqtt.MaximumPacketSize])
		require.Len(t, s.Clients(), 1)
	})

	t.Run("will with lower QoS is accepted", func(t *testing.T) {
		s, _ := newStore(broker)

		res := connectAt(s, "127.0.0.1:1883", will("home/status", 0, false, "offline"))

		require.Equal(t, mqtt.Success, res.response.ReasonCode)
	})

	t.Run("MQTT 3.1.1 CONNACK has no properties but is accepted", func(t *testing.T) {
		s, _ := newStore(broker)
		c := will("home/status", 1, false, "offline")
		c.Version = 4

		res := connectAt(s, "127.0.0.1:1883", c)

		require.Equal(t, mqtt.Success, res.response.ReasonCode)
	})

	t.Run("binding without lastWill and maximumPacketSize checks nothing", func(t *testing.T) {
		s, _ := newStore(asyncapi3test.WithServer("open", "mqtt", "localhost:1883"))

		res := connectAt(s, "127.0.0.1:1883", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})

		require.Equal(t, mqtt.Success, res.response.ReasonCode)
		require.Nil(t, res.response.Properties[mqtt.MaximumPacketSize])
	})

	t.Run("two servers on different ports, the port of the connection decides", func(t *testing.T) {
		s, _ := newStore(broker, asyncapi3test.WithServer("open", "mqtt", "localhost:1884"))

		strict := connectAt(s, "127.0.0.1:1883", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})
		open := connectAt(s, "[::1]:1884", &mqtt.ConnectRequest{Version: 5, ClientId: "c2"})

		require.Equal(t, mqtt.ErrImplementationSpecific, strict.response.ReasonCode)
		require.Equal(t, mqtt.Success, open.response.ReasonCode)
	})

	t.Run("a single MQTT server applies if no port matches (Docker port mapping)", func(t *testing.T) {
		s, _ := newStore(broker, asyncapi3test.WithServer("kafka", "kafka", "localhost:9092"))

		res := connectAt(s, "172.17.0.2:49152", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})

		require.Equal(t, mqtt.ErrImplementationSpecific, res.response.ReasonCode)
	})

	t.Run("several MQTT servers without a matching port check nothing", func(t *testing.T) {
		s, _ := newStore(broker, asyncapi3test.WithServer("other", "mqtt", "localhost:1884"))

		res := connectAt(s, "172.17.0.2:49152", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})

		require.Equal(t, mqtt.Success, res.response.ReasonCode)
		require.Nil(t, res.response.Properties[mqtt.MaximumPacketSize])
	})

	t.Run("server host without port is port 1883", func(t *testing.T) {
		s, _ := newStore(asyncapi3test.WithServer("broker", "mqtt", "localhost", asyncapi3test.WithMqttServerBinding(brokerWithLastWill())),
			asyncapi3test.WithServer("open", "mqtt", "localhost:1884"))

		res := connectAt(s, "127.0.0.1:1883", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})

		require.Equal(t, mqtt.ErrImplementationSpecific, res.response.ReasonCode)
	})

	t.Run("no servers check nothing", func(t *testing.T) {
		s, _ := newStore()

		res := connectAt(s, "127.0.0.1:1883", &mqtt.ConnectRequest{Version: 5, ClientId: "c1"})

		require.Equal(t, mqtt.Success, res.response.ReasonCode)
	})
}

func TestMaxPacketSize(t *testing.T) {
	newStore := func(opts ...asyncapi3test.ConfigOptions) *store.Store {
		s := store.New(asyncapi3test.NewConfig(append([]asyncapi3test.ConfigOptions{asyncapi3test.WithInfo("api", "", "")}, opts...)...),
			enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt())
		t.Cleanup(s.Close)
		return s
	}
	ctxAt := func(addr string) *mqtt.ClientContext {
		ctx, conn := mqtttest.NewTestClientContext()
		t.Cleanup(func() { _ = conn.Close() })
		c := mqtt.ClientFromContext(ctx)
		c.ServerAddress = addr
		return c
	}
	broker := asyncapi3test.WithServer("broker", "mqtt", "localhost:1883", asyncapi3test.WithMqttServerBinding(brokerWithLastWill()))

	t.Run("limit of the server binding", func(t *testing.T) {
		require.Equal(t, 1200, newStore(broker).MaxPacketSize(ctxAt("127.0.0.1:1883")))
	})
	t.Run("no limit without maximumPacketSize", func(t *testing.T) {
		s := newStore(asyncapi3test.WithServer("open", "mqtt", "localhost:1883"))
		require.Equal(t, 0, s.MaxPacketSize(ctxAt("127.0.0.1:1883")))
	})
	t.Run("no limit without servers", func(t *testing.T) {
		require.Equal(t, 0, newStore().MaxPacketSize(ctxAt("127.0.0.1:1883")))
	})
	t.Run("server of another port", func(t *testing.T) {
		s := newStore(broker, asyncapi3test.WithServer("open", "mqtt", "localhost:1884"))
		require.Equal(t, 0, s.MaxPacketSize(ctxAt("127.0.0.1:1884")))
		require.Equal(t, 0, s.MaxPacketSize(ctxAt("127.0.0.1:5000")))
	})
	t.Run("a config update changes the limit", func(t *testing.T) {
		s := newStore(broker)
		s.Update(asyncapi3test.NewConfig(asyncapi3test.WithInfo("api", "", ""), asyncapi3test.WithServer("broker", "mqtt", "localhost:1883")))
		require.Equal(t, 0, s.MaxPacketSize(ctxAt("127.0.0.1:1883")))
	})

	t.Run("packet too large is logged as DISCONNECT with the reason and the error", func(t *testing.T) {
		eh := &eventstest.Handler{}
		s := store.New(asyncapi3test.NewConfig(asyncapi3test.WithInfo("api", "", ""), broker), enginetest.NewEngine(), eh, monitor.NewMqtt())
		defer s.Close()
		c := ctxAt("127.0.0.1:1883")
		c.ClientId = "big"

		s.PacketTooLarge(c, 2048, 1200)

		evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request"))
		require.Len(t, evts, 1)
		entry := evts[0].Data.(*store.RequestLogEvent)
		require.Equal(t, mqtt.DISCONNECT, entry.Type)
		req := entry.Request.(*store.DisconnectRequest)
		require.Equal(t, mqtt.DisconnectPacketTooLarge, req.Reason)
		require.Equal(t, "packet size 2048 exceeds maximumPacketSize 1200 of server broker", req.Error)
	})
}

func requireConnectLog(t *testing.T, eh *eventstest.Handler) store.ConnectResponse {
	t.Helper()
	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request"))
	require.Len(t, evts, 1)
	entry := evts[0].Data.(*store.RequestLogEvent)
	require.Equal(t, mqtt.CONNECT, entry.Type)
	return entry.Response.(store.ConnectResponse)
}
