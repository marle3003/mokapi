package store_test

import (
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestDisconnect_Session verifies which sessions the store keeps after the client sent DISCONNECT or
// the connection was lost.
// MQTT 3.1.1 3.1.2.4: with CleanSession=1 the session lasts as long as the network connection.
// MQTT 5 3.1.2.11.2: a Session Expiry Interval of 0 (the default) ends the session when the
// connection closes, whatever Clean Start says.
func TestDisconnect_Session(t *testing.T) {
	testcases := []struct {
		name        string
		connect     *mqtt.ConnectRequest
		wantSession bool
	}{
		{
			name:        "MQTT 3.1.1 CleanSession=1 ends the session",
			connect:     &mqtt.ConnectRequest{Version: 4, CleanSession: true},
			wantSession: false,
		},
		{
			name:        "MQTT 3.1.1 CleanSession=0 keeps the session",
			connect:     &mqtt.ConnectRequest{Version: 4, CleanSession: false},
			wantSession: true,
		},
		{
			name:        "MQTT 5 Clean Start with expiry 0 ends the session",
			connect:     &mqtt.ConnectRequest{Version: 5, CleanSession: true},
			wantSession: false,
		},
		{
			name:        "MQTT 5 without Clean Start and expiry 0 ends the session",
			connect:     &mqtt.ConnectRequest{Version: 5, CleanSession: false},
			wantSession: false,
		},
		{
			name: "MQTT 5 with expiry above 0 keeps the session",
			connect: &mqtt.ConnectRequest{Version: 5, CleanSession: true,
				Properties: mqtt.Properties{mqtt.SessionExpiryInterval: int32(60)}},
			wantSession: true,
		},
	}

	endings := []struct {
		name string
		end  func(s *store.Store, c *client)
	}{
		{name: "DISCONNECT", end: func(_ *store.Store, c *client) { disconnect(c, mqtt.DisconnectNormal) }},
		{name: "connection lost", end: func(s *store.Store, c *client) { s.ConnectionClosed(c.clientCtx, nil) }},
		{name: "keep alive timeout", end: func(s *store.Store, c *client) { s.ConnectionClosed(c.clientCtx, mqtt.ErrKeepAliveTimeout) }},
		{name: "Mokapi stops", end: func(s *store.Store, c *client) { s.ConnectionClosed(c.clientCtx, mqtt.ErrServerClosed) }},
		{name: "server removed", end: func(s *store.Store, c *client) { s.ConnectionClosed(c.clientCtx, mqtt.ErrServerRemoved) }},
	}

	for _, tc := range testcases {
		for _, ending := range endings {
			t.Run(tc.name+", "+ending.name, func(t *testing.T) {
				s := newQosStore(t, time.Second)
				c := newClient("device", s)
				defer c.close()
				tc.connect.ClientId = "device"
				// the server sets the version of the connection when it reads the CONNECT
				c.clientCtx.ProtocolVersion = tc.connect.Version
				c.send(&mqtt.Message{Payload: tc.connect, Context: c.ctx})
				c.subscribe("/foo/bar", 1)
				require.Len(t, s.Clients(), 1)

				ending.end(s, c)

				if tc.wantSession {
					require.Len(t, s.Clients(), 1)
				} else {
					require.Empty(t, s.Clients())
				}
			})
		}
	}
}

func disconnect(c *client, reason mqtt.DisconnectReason) {
	c.send(&mqtt.Message{Payload: &mqtt.DisconnectRequest{Reason: reason}, Context: c.ctx})
}

func TestDisconnect_StaleDisconnectKeepsReconnectedSession(t *testing.T) {
	s := newQosStore(t, time.Second)
	old := newClient("device", s)
	defer old.close()
	old.connectWith(true)
	reconnected := newClient("device", s)
	defer reconnected.close()
	reconnected.connectWith(true)

	disconnect(old, mqtt.DisconnectNormal)

	require.Len(t, s.Clients(), 1)
	reconnected.subscribe("/foo/bar", 0)
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.connect()
	publishRetained(publisher, "/foo/bar", []byte("hi"))
	require.Equal(t, []byte("hi"), receive(t, reconnected).Data)
}

func TestDisconnect_WillIsPublishedWhenCleanSessionEnds(t *testing.T) {
	s := newQosStore(t, time.Second)
	observer := newClient("observer", s)
	defer observer.close()
	observer.connect()
	observer.subscribe("/foo/bar", 0)
	device := newClient("device", s)
	defer device.close()
	device.clientCtx.ProtocolVersion = 5
	device.send(&mqtt.Message{
		Payload: &mqtt.ConnectRequest{
			ClientId: "device", Version: 5, CleanSession: true, WillFlag: true,
			Topic: "/foo/bar", Message: []byte("gone"),
		},
		Context: device.ctx,
	})

	disconnect(device, mqtt.DisconnectWithWillMessage)

	require.Equal(t, []byte("gone"), receive(t, observer).Data)
	require.Len(t, s.Clients(), 1, "only the observer is left")
}

func TestDisconnect_UnknownClientDoesNotPanic(t *testing.T) {
	s := newQosStore(t, time.Second)
	stranger := newClient("stranger", s)
	defer stranger.close()

	require.NotPanics(t, func() { disconnect(stranger, mqtt.DisconnectNormal) })
}

func TestDisconnect_CleanSessionReceivesNothingAfterwards(t *testing.T) {
	s := newQosStore(t, time.Second)
	device := newClient("device", s)
	defer device.close()
	device.connectWith(true)
	device.subscribe("/foo/bar", 1)
	disconnect(device, mqtt.DisconnectNormal)

	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.connect()
	publisher.publishAt("/foo/bar", 1, 1, false)

	device.requireNothingReceived(t)
}

func TestDisconnect_FailureOfTheRequestEvent(t *testing.T) {
	testcases := []struct {
		name    string
		end     func(s *store.Store, device *client)
		failure *events.Failure
	}{
		{
			name: "by the client",
			end:  func(_ *store.Store, device *client) { disconnect(device, mqtt.DisconnectNormal) },
		},
		{
			name:    "by the server",
			end:     func(s *store.Store, device *client) { s.PacketTooLarge(device.clientCtx, 2048, 1200) },
			failure: events.Rejected("packet size 2048 exceeds maximumPacketSize 1200 of server "),
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			eh := &eventstest.Handler{}
			s := newQosStoreWith(t, time.Second, enginetest.NewEngine(), eh)
			device := newClient("device", s)
			defer device.close()
			device.connect()

			tc.end(s, device)

			evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
			require.Len(t, evts, 2)
			require.Equal(t, tc.failure, evts[1].Data.(events.FailureReporter).Failure())
		})
	}
}
