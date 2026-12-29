package store_test

import (
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema/schematest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWillMessage(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, s *store.Store, eh *eventstest.Handler)
	}{
		{
			name: "will is delivered to subscriber but not retained when retain flag is not set",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				device := newClient("device", s)
				defer device.close()
				connectWithWill(device, "foo", []byte("bar"), false)
				observer := newClient("observer", s)
				defer observer.close()
				observer.connect()
				subscribe(observer, "foo")

				disconnectWithWill(t, device)

				pub := receive(t, observer)
				require.Equal(t, "foo", pub.Topic)
				require.Equal(t, []byte("bar"), pub.Data)

				topic, ok := s.Topic("foo")
				require.True(t, ok)
				require.Nil(t, topic.Retained)

				late := newClient("late", s)
				defer late.close()
				late.connect()
				subscribe(late, "foo")
				requireNoMessage(t, late)
			},
		},
		{
			name: "will with retain flag is retained",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				device := newClient("device", s)
				defer device.close()
				connectWithWill(device, "foo", []byte("bar"), true)

				disconnectWithWill(t, device)

				topic, ok := s.Topic("foo")
				require.True(t, ok)
				require.NotNil(t, topic.Retained)
				require.Equal(t, []byte("bar"), topic.Retained.Data)

				late := newClient("late", s)
				defer late.close()
				late.connect()
				subscribe(late, "foo")
				pub := receive(t, late)
				require.Equal(t, "foo", pub.Topic)
				require.Equal(t, []byte("bar"), pub.Data)
			},
		},
		{
			name: "retained will with empty payload removes the retained message",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				publisher := newClient("publisher", s)
				defer publisher.close()
				publisher.connect()
				publishRetained(publisher, "foo", []byte("old"))
				device := newClient("device", s)
				defer device.close()
				connectWithWill(device, "foo", []byte{}, true)

				disconnectWithWill(t, device)

				topic, ok := s.Topic("foo")
				require.True(t, ok)
				require.Nil(t, topic.Retained)
			},
		},
		{
			name: "will without retain flag keeps an existing retained message",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				publisher := newClient("publisher", s)
				defer publisher.close()
				publisher.connect()
				publishRetained(publisher, "foo", []byte("old"))
				device := newClient("device", s)
				defer device.close()
				connectWithWill(device, "foo", []byte("bar"), false)

				disconnectWithWill(t, device)

				topic, ok := s.Topic("foo")
				require.True(t, ok)
				require.NotNil(t, topic.Retained)
				require.Equal(t, []byte("old"), topic.Retained.Data)
			},
		},
		{
			name: "will on topic with parameter is accepted and delivered",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithChannel("sensors/{sensorId}/status",
						asyncapi3test.WithParameter("sensorId", &asyncapi3.Parameter{}),
					),
				))
				device := newClient("device", s)
				defer device.close()
				rr := device.send(&mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: device.clientCtx.ClientId,
						WillFlag: true,
						Topic:    "sensors/1234z/status",
						Message:  []byte("offline"),
					},
					Context: device.ctx,
				})
				require.Equal(t, mqtt.Success, rr.Message.Payload.(*mqtt.ConnectResponse).ReasonCode)
				observer := newClient("observer", s)
				defer observer.close()
				observer.connect()
				subscribe(observer, "sensors/1234z/status")

				disconnectWithWill(t, device)

				pub := receive(t, observer)
				require.Equal(t, "sensors/1234z/status", pub.Topic)
				require.Equal(t, []byte("offline"), pub.Data)
			},
		},
		{
			name: "will with invalid payload is neither delivered nor retained",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test-server", "", ""),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithMessage("bar", asyncapi3test.WithPayload(schematest.New("integer"))),
					),
				))
				device := newClient("device", s)
				defer device.close()
				connectWithWill(device, "foo", []byte("not a number"), true)
				observer := newClient("observer", s)
				defer observer.close()
				observer.connect()
				subscribe(observer, "foo")

				disconnectWithWill(t, device)

				requireNoMessage(t, observer)
				topic, ok := s.Topic("foo")
				require.True(t, ok)
				require.Nil(t, topic.Retained)
				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
				require.Len(t, evts, 1, "the rejected will is logged")
				require.NotEmpty(t, evts[0].Data.(*store.LogMessage).Error)
			},
		},
		{
			name: "will is logged as message of the disconnected client",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				device := newClient("device", s)
				defer device.close()
				connectWithWill(device, "foo", []byte("bar"), true)

				disconnectWithWill(t, device)

				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
				require.Len(t, evts, 1)
				msg := evts[0].Data.(*store.LogMessage)
				require.Equal(t, "foo", msg.Topic)
				require.Equal(t, "device", msg.ClientId)
				require.True(t, msg.Retain)
				require.Equal(t, "bar", msg.Message.Value)
			},
		},
		{
			name: "disconnect with will reason but without will does not panic",
			test: func(t *testing.T, s *store.Store, eh *eventstest.Handler) {
				device := newClient("device", s)
				defer device.close()
				device.connect()

				disconnectWithWill(t, device)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			eh := &eventstest.Handler{}
			s := store.New(
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("test-server", "", ""), asyncapi3test.WithChannel("foo")),
				enginetest.NewEngine(),
				eh,
				monitor.NewMqtt(),
			)
			defer s.Close()

			tc.test(t, s, eh)
		})
	}
}

func connectWithWill(c *client, topic string, data []byte, retain bool) {
	c.send(&mqtt.Message{
		Payload: &mqtt.ConnectRequest{
			ClientId:   c.clientCtx.ClientId,
			WillFlag:   true,
			WillRetain: retain,
			Topic:      topic,
			Message:    data,
		},
		Context: c.ctx,
	})
}

// disconnectWithWill turns a panic of the store into a test failure, so that
// the remaining cases still run.
func disconnectWithWill(t *testing.T, c *client) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("disconnect panicked: %v", r)
		}
	}()
	c.send(&mqtt.Message{
		Payload: &mqtt.DisconnectRequest{Reason: mqtt.DisconnectWithWillMessage},
		Context: c.ctx,
	})
}

func receive(t *testing.T, c *client) *mqtt.PublishRequest {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(time.Second))
	res := &mqtt.Message{}
	require.NoError(t, res.Read(c.conn, c.clientCtx))
	return res.Payload.(*mqtt.PublishRequest)
}

func requireNoMessage(t *testing.T, c *client) {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	res := &mqtt.Message{}
	err := res.Read(c.conn, c.clientCtx)
	require.True(t, os.IsTimeout(err), "no message expected, got: %v", err)
}

// newWillStore returns a store with an observer that is subscribed to "foo".
func newWillStore(t *testing.T) (*store.Store, *client, *eventstest.Handler) {
	return newWillStoreWith(t, enginetest.NewEngine(), 0)
}

func newWillStoreWith(t *testing.T, emitter common.EventEmitter, observerVersion byte) (*store.Store, *client, *eventstest.Handler) {
	eh := &eventstest.Handler{}
	s := store.New(asyncapi3test.NewConfig(asyncapi3test.WithInfo("test-server", "", ""),
		asyncapi3test.WithChannel("foo"), asyncapi3test.WithChannel("second")),
		emitter, eh, monitor.NewMqtt())
	t.Cleanup(s.Close)
	observer := newClient("observer", s)
	t.Cleanup(observer.close)
	observer.clientCtx.ProtocolVersion = observerVersion
	observer.connect()
	subscribe(observer, "foo")
	return s, observer, eh
}

// The will belongs to the network connection (MQTT 3.1.1 3.1.2.5): it comes from the CONNECT of this
// connection and is discarded when it was published or the client sent a DISCONNECT.
func TestWill_BelongsToConnection(t *testing.T) {
	t.Run("reconnect without will discards the old will", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		device := newClient("device", s)
		defer device.close()
		connectWithWill(device, "foo", []byte("bar"), false)
		device.send(&mqtt.Message{Payload: &mqtt.DisconnectRequest{}, Context: device.ctx})

		again := newClient("device", s)
		defer again.close()
		again.connect()
		disconnectWithWill(t, again)

		requireNoMessage(t, observer)
	})

	t.Run("DISCONNECT of an old connection doesn't publish the will of the new one", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		old := newClient("device", s)
		defer old.close()
		old.connect()
		device := newClient("device", s)
		defer device.close()
		connectWithWill(device, "foo", []byte("bar"), false)

		disconnectWithWill(t, old)

		requireNoMessage(t, observer)
	})

	t.Run("the end of an old connection doesn't publish the will of the new one", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		old := newClient("device", s)
		defer old.close()
		old.connect()
		device := newClient("device", s)
		defer device.close()
		connectWithWill(device, "foo", []byte("bar"), false)

		s.ConnectionClosed(old.clientCtx, nil)

		requireNoMessage(t, observer)
		require.Len(t, s.Clients(), 2, "the new session is still there")
	})
}

// The will is published when the connection ends without a DISCONNECT of the client
// (MQTT 3.1.1 3.1.2.5), at most once.
func TestWill_EndOfConnection(t *testing.T) {
	testcases := []struct {
		name     string
		reason   error
		wantWill bool
	}{
		{name: "client is gone", reason: nil, wantWill: true},
		{name: "keep alive timeout", reason: mqtt.ErrKeepAliveTimeout, wantWill: true},
		{name: "server removed by a reload", reason: mqtt.ErrServerRemoved, wantWill: true},
		{name: "Mokapi stops", reason: mqtt.ErrServerClosed, wantWill: false},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, observer, _ := newWillStore(t)
			device := newClient("device", s)
			defer device.close()
			connectWithWill(device, "foo", []byte("offline"), false)

			s.ConnectionClosed(device.clientCtx, tc.reason)

			if tc.wantWill {
				require.Equal(t, []byte("offline"), receive(t, observer).Data)
			} else {
				requireNoMessage(t, observer)
			}
		})
	}

	t.Run("is published once", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		device := newClient("device", s)
		defer device.close()
		connectWithWill(device, "foo", []byte("offline"), false)

		s.ConnectionClosed(device.clientCtx, nil)
		s.ConnectionClosed(device.clientCtx, nil)

		require.Equal(t, []byte("offline"), receive(t, observer).Data)
		requireNoMessage(t, observer)
	})

	t.Run("the hook after a DISCONNECT doesn't publish it again", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		device := newClient("device", s)
		defer device.close()
		connectWithWill(device, "foo", []byte("offline"), false)

		disconnectWithWill(t, device)
		s.ConnectionClosed(device.clientCtx, nil)

		require.Equal(t, []byte("offline"), receive(t, observer).Data)
		requireNoMessage(t, observer)
	})

	t.Run("a connection that never connected is ignored", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		stranger := newClient("", s)
		defer stranger.close()

		require.NotPanics(t, func() { s.ConnectionClosed(stranger.clientCtx, nil) })

		requireNoMessage(t, observer)
	})

	t.Run("a client without will", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		device := newClient("device", s)
		defer device.close()
		device.connect()

		s.ConnectionClosed(device.clientCtx, nil)

		requireNoMessage(t, observer)
	})
}

func TestWill_AfterDisconnect(t *testing.T) {
	testcases := []struct {
		name     string
		version  byte
		reason   mqtt.DisconnectReason
		wantWill bool
	}{
		{name: "MQTT 3.1.1 DISCONNECT has no reason", version: 4, reason: mqtt.DisconnectNormal},
		{name: "MQTT 5 normal disconnection", version: 5, reason: mqtt.DisconnectNormal},
		{name: "MQTT 5 disconnect with will message", version: 5, reason: mqtt.DisconnectWithWillMessage, wantWill: true},
		{name: "MQTT 5 unspecified error", version: 5, reason: 0x80, wantWill: true},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, observer, _ := newWillStore(t)
			device := newClient("device", s)
			defer device.close()
			device.clientCtx.ProtocolVersion = tc.version
			connectWithWill(device, "foo", []byte("offline"), false)

			disconnect(device, tc.reason)
			s.ConnectionClosed(device.clientCtx, nil)

			if tc.wantWill {
				require.Equal(t, []byte("offline"), receive(t, observer).Data)
			} else {
				requireNoMessage(t, observer)
			}
		})
	}
}

func TestWill_Message(t *testing.T) {
	t.Run("QoS and retain flag", func(t *testing.T) {
		s, observer, eh := newWillStore(t)
		device := newClient("device", s)
		defer device.close()
		device.send(&mqtt.Message{
			Payload: &mqtt.ConnectRequest{ClientId: "device", WillFlag: true, WillQoS: 1, WillRetain: true,
				Topic: "foo", Message: []byte("offline")},
			Context: device.ctx,
		})

		s.ConnectionClosed(device.clientCtx, nil)

		require.Equal(t, []byte("offline"), receive(t, observer).Data)
		topic, _ := s.Topic("foo")
		require.Equal(t, []byte("offline"), topic.Retained.Data)
		evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
		require.Len(t, evts, 1)
		msg := evts[0].Data.(*store.LogMessage)
		require.Equal(t, byte(1), msg.QoS)
		require.True(t, msg.Retain)
		require.Equal(t, "device", msg.ClientId)
	})

	t.Run("MQTT 5 properties", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		observer.clientCtx.ProtocolVersion = 5
		device := newClient("device", s)
		defer device.close()
		expiry := uint32(60)
		device.send(&mqtt.Message{
			Payload: &mqtt.ConnectRequest{ClientId: "device", Version: 5, WillFlag: true, Topic: "foo", Message: []byte("offline"),
				WillProperties: mqtt.PublishProperties{
					ContentType:           "text/plain",
					ResponseTopic:         "answers",
					CorrelationData:       []byte("42"),
					MessageExpiryInterval: &expiry,
				}},
			Context: device.ctx,
		})

		s.ConnectionClosed(device.clientCtx, nil)

		props := receive(t, observer).Properties
		require.Equal(t, "text/plain", props.ContentType)
		require.Equal(t, "answers", props.ResponseTopic)
		require.Equal(t, []byte("42"), props.CorrelationData)
		require.Equal(t, uint32(60), *props.MessageExpiryInterval)
	})

	t.Run("a handler can publish itself", func(t *testing.T) {
		var s *store.Store
		var handlerErr error
		emitter := &handlerEmitter{onMqtt: func(evt *common.MqttMessageEvent) {
			if evt.Topic == "foo" {
				_, handlerErr = s.Publish(&mqtt.PublishRequest{Topic: "second", Data: []byte("seen")}, store.PublishArgs{Retain: true})
			}
		}}
		var observer *client
		s, observer, _ = newWillStoreWith(t, emitter, 0)
		device := newClient("device", s)
		defer device.close()
		connectWithWill(device, "foo", []byte("offline"), false)

		done := make(chan struct{})
		go func() { s.ConnectionClosed(device.clientCtx, nil); close(done) }()

		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("deadlock: publish from within a handler did not return")
		}
		require.NoError(t, handlerErr)
		require.Equal(t, []byte("offline"), receive(t, observer).Data)
		second, _ := s.Topic("second")
		require.Equal(t, "seen", string(second.Retained.Data))
	})
}

func TestWill_KeepAliveTimeoutIsLogged(t *testing.T) {
	s, _, eh := newWillStore(t)
	device := newClient("device", s)
	defer device.close()
	device.connect()

	s.ConnectionClosed(device.clientCtx, mqtt.ErrKeepAliveTimeout)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request").With("clientId", "device"))
	require.Len(t, evts, 2, "connect and disconnect")
	req := evts[1].Data.(*store.RequestLogEvent)
	require.Equal(t, mqtt.DISCONNECT, req.Type)
	require.Equal(t, mqtt.DisconnectKeepAliveTimeout, req.Request.(*store.DisconnectRequest).Reason)
	require.Contains(t, req.Failure().Reason, "keep alive")
}

func TestWill_PlainConnectionLossIsNotLogged(t *testing.T) {
	s, _, eh := newWillStore(t)
	device := newClient("device", s)
	defer device.close()
	device.connect()

	s.ConnectionClosed(device.clientCtx, nil)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request").With("clientId", "device"))
	require.Len(t, evts, 1, "only the connect")
}
