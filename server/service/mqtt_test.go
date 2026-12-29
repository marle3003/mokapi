package service_test

import (
	"fmt"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/server/service"
	"mokapi/try"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMqttBroker(t *testing.T) {
	t.Parallel()
	port := try.GetFreePort()
	addr := fmt.Sprintf("127.0.0.1:%v", port)
	called := false
	handler := mqtt.HandlerFunc(func(rw mqtt.MessageWriter, req *mqtt.Message) {
		called = true
		_ = rw.Write(&mqtt.Message{
			Header: &mqtt.Header{
				Type: mqtt.CONNACK,
			},
			Payload: &mqtt.ConnectResponse{
				SessionPresent: false,
				ReasonCode:     mqtt.Success,
			},
		})
	})
	b := service.NewMqttBroker(fmt.Sprintf("%v", port), handler)
	require.NoError(t, b.Start())
	defer b.Stop()

	client := mqtttest.Client{Addr: addr}
	defer client.Close()
	_, err := client.Send(&mqtt.Message{
		// The DUP, QoS, and RETAIN flags are not used in the CONNECT message.
		Header: &mqtt.Header{
			Type: mqtt.CONNECT,
		},
		Payload: &mqtt.ConnectRequest{
			Protocol:     "MQTT",
			Version:      4,
			CleanSession: true,
			KeepAlive:    60,
			ClientId:     "client-foo",
		},
		Context: nil,
	})
	require.NoError(t, err)
	require.True(t, called, "handler should be called")
	require.Equal(t, fmt.Sprintf(":%v", port), b.Addr())
}

func newMqttBroker(port string) *service.MqttBroker {
	return service.NewMqttBroker(port, mqtt.HandlerFunc(func(rw mqtt.MessageWriter, req *mqtt.Message) {}))
}

func TestMqttBroker_Start_PortIsBoundWhenStartReturns(t *testing.T) {
	requirePortIsBoundWhenStartReturns(t, newMqttBroker)
}

func TestMqttBroker_Start_ReturnsErrorWhenPortIsInUse(t *testing.T) {
	requireStartReturnsErrorWhenPortIsInUse(t, newMqttBroker)
}

func TestMqttBroker_Stop_FreesPort(t *testing.T) {
	requireStopFreesPort(t, newMqttBroker)
}

type connectionRecorder struct {
	closed chan error
}

func (r *connectionRecorder) ServeMessage(mqtt.MessageWriter, *mqtt.Message) {}

func (r *connectionRecorder) ConnectionClosed(_ *mqtt.ClientContext, reason error) {
	r.closed <- reason
}

func TestMqttBroker_EndOfConnections(t *testing.T) {
	testcases := []struct {
		name   string
		end    func(b *service.MqttBroker)
		reason error
	}{
		{name: "Stop", end: (*service.MqttBroker).Stop, reason: mqtt.ErrServerClosed},
		{name: "Remove", end: (*service.MqttBroker).Remove, reason: mqtt.ErrServerRemoved},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			port := try.GetFreePort()
			recorder := &connectionRecorder{closed: make(chan error, 1)}
			b := service.NewMqttBroker(fmt.Sprintf("%v", port), recorder)
			require.NoError(t, b.Start())
			defer b.Stop()

			conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%v", port))
			require.NoError(t, err)
			defer conn.Close()
			// the server learns about the connection only with a packet
			_, err = conn.Write([]byte{0xC0, 0x00})
			require.NoError(t, err)
			time.Sleep(100 * time.Millisecond)

			tc.end(b)

			select {
			case reason := <-recorder.closed:
				require.ErrorIs(t, reason, tc.reason)
			case <-time.After(2 * time.Second):
				t.Fatal("handler was not told about the end of the connection")
			}
			ln, err := net.Listen("tcp", fmt.Sprintf(":%v", port))
			require.NoError(t, err, "the port is free again")
			_ = ln.Close()
		})
	}
}
