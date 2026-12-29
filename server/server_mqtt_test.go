package server_test

import (
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	"mokapi/schema/json/schema"
	"mokapi/server"
	"mokapi/try"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestMqttServer(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		test func(t *testing.T, m *server.MqttManager)
	}{
		{
			name: "TestMqttServer",
			test: func(t *testing.T, m *server.MqttManager) {
				port := try.GetFreePort()
				addr := fmt.Sprintf("127.0.0.1:%v", port)
				c := asyncapi3test.NewConfig(
					asyncapi3test.WithTitle("foo"),
					asyncapi3test.WithServer("mqtt12", "mqtt", addr),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithPayload(
								&schema.Schema{Type: schema.Types{"string"}},
							),
						),
					),
				)

				m.UpdateConfig(dynamic.ConfigEvent{Config: dynamictest.NewConfig(c, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.yml")}))})

				// wait for mqtt start
				time.Sleep(500 * time.Millisecond)

				client := mqtttest.NewClient(addr)
				defer client.Close()
				_, err := client.Send(&mqtt.Message{
					Header:  &mqtt.Header{Type: mqtt.CONNECT},
					Payload: &mqtt.ConnectRequest{},
				})
				require.NoError(t, err)
			},
		},
		{
			name: "kafka topic should not be available",
			test: func(t *testing.T, m *server.MqttManager) {
				port := try.GetFreePort()
				addr := fmt.Sprintf("127.0.0.1:%v", port)
				cfg := asyncapi3test.NewConfig(
					asyncapi3test.WithTitle("foo"),
					asyncapi3test.WithServer("mqtt12", "mqtt", addr),
					asyncapi3test.WithServer("kafka", "kafka", fmt.Sprintf("127.0.0.1:%v", try.GetFreePort())),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithPayload(
								&schema.Schema{Type: schema.Types{"string"}},
							),
						),
						asyncapi3test.AssignToServer("#/servers/mqtt12"),
					),
					asyncapi3test.WithChannel("bar",
						asyncapi3test.WithMessage("bar",
							asyncapi3test.WithPayload(
								&schema.Schema{Type: schema.Types{"string"}},
							),
						),
						asyncapi3test.AssignToServer("#/servers/kafka"),
					),
				)
				c := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.yml")}))
				err := cfg.Parse(c, &dynamictest.Reader{})
				require.NoError(t, err)

				m.UpdateConfig(dynamic.ConfigEvent{Config: c})

				// wait for mqtt start
				time.Sleep(500 * time.Millisecond)

				client := mqtttest.NewClient(addr)
				defer client.Close()
				msg, err := client.Send(&mqtt.Message{
					Header:  &mqtt.Header{Type: mqtt.CONNECT},
					Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 5, ClientId: "client"},
				})
				require.NoError(t, err)
				require.IsType(t, &mqtt.ConnectResponse{}, msg.Payload)
				require.Equal(t, mqtt.Success.Code, msg.Payload.(*mqtt.ConnectResponse).ReasonCode.Code)

				msg, err = client.Send(&mqtt.Message{
					Header:  &mqtt.Header{Type: mqtt.PUBLISH, QoS: 1},
					Payload: &mqtt.PublishRequest{Topic: "bar", MessageId: uint16(123)},
				})
				require.NoError(t, err)
				require.IsType(t, &mqtt.PublishResponse{}, msg.Payload)
				require.Equal(t, mqtt.TopicNameInvalid, msg.Payload.(*mqtt.PublishResponse).ReasonCode)
			},
		},
		{
			name: "server binding is enforced: CONNACK announces the limit and a large packet ends the connection",
			test: func(t *testing.T, m *server.MqttManager) {
				port := try.GetFreePort()
				addr := fmt.Sprintf("127.0.0.1:%v", port)
				limit := 100
				cfg := asyncapi3test.NewConfig(
					asyncapi3test.WithTitle("foo"),
					asyncapi3test.WithServer("broker", "mqtt", addr, asyncapi3test.WithMqttServerBinding(
						asyncapi3.MqttServerBindings{MaximumPacketSize: &limit},
					)),
					asyncapi3test.WithChannel("foo"),
				)
				c := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.yml")}))
				require.NoError(t, cfg.Parse(c, &dynamictest.Reader{}))
				m.UpdateConfig(dynamic.ConfigEvent{Config: c})
				time.Sleep(500 * time.Millisecond)

				client := mqtttest.NewClient(addr)
				defer client.Close()
				msg, err := client.Send(&mqtt.Message{
					Header:  &mqtt.Header{Type: mqtt.CONNECT},
					Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 5, ClientId: "client"},
				})
				require.NoError(t, err)
				connack := msg.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.Success.Code, connack.ReasonCode.Code)
				require.Equal(t, int32(limit), connack.Properties[mqtt.MaximumPacketSize])

				msg, err = client.Send(&mqtt.Message{
					Header:  &mqtt.Header{Type: mqtt.PUBLISH},
					Payload: &mqtt.PublishRequest{Topic: "foo", Data: make([]byte, 2*limit)},
				})
				require.NoError(t, err)
				require.Equal(t, mqtt.DisconnectPacketTooLarge, msg.Payload.(*mqtt.DisconnectRequest).Reason)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := server.NewMqttManager(nil, runtime.New(&static.Config{}, &dynamictest.Reader{}))
			defer m.Stop()

			tc.test(t, m)
		})
	}
}

func TestMqttManager_PortIsBoundWhenUpdateConfigReturns(t *testing.T) {
	m := server.NewMqttManager(nil, runtime.New(&static.Config{}, &dynamictest.Reader{}))
	defer m.Stop()

	requireBoundWhenUpdateReturns(t, func(port int) { m.UpdateConfig(mqttConfigEvent(port)) })
}

func TestMqttManager_BindErrorIsLoggedAndServerStaysRegistered(t *testing.T) {
	m := server.NewMqttManager(nil, runtime.New(&static.Config{}, &dynamictest.Reader{}))
	defer m.Stop()

	requireBindErrorIsLoggedAndServerStaysRegistered(t,
		func(port int) { m.UpdateConfig(mqttConfigEvent(port)) },
		func(port int) string { return fmt.Sprintf("listen tcp :%d: bind: address already in use", port) },
		func(port int) string {
			return fmt.Sprintf("adding new MQTT broker 'mqtt' on port %d to 'foo'", port)
		},
	)
}

func mqttConfigEvent(port int) dynamic.ConfigEvent {
	cfg := asyncapi3test.NewConfig(
		asyncapi3test.WithTitle("foo"),
		asyncapi3test.WithServer("mqtt", "mqtt", fmt.Sprintf("127.0.0.1:%d", port)),
	)
	return dynamic.ConfigEvent{Config: dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.yml")}))}
}

func TestMqttManager_DeleteRemovesConfigAndStopsServer(t *testing.T) {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	m := server.NewMqttManager(nil, app)
	defer m.Stop()

	port := try.GetFreePort()
	e := mqttConfigEvent(port)
	m.UpdateConfig(e)
	require.NotNil(t, app.Mqtt.Get("foo"))

	e.Event = dynamic.Delete
	require.NotPanics(t, func() { m.UpdateConfig(e) })

	require.Nil(t, app.Mqtt.Get("foo"), "config must be removed from the MQTT store")
	requirePortClosed(t, port)
}

func TestMqttManager_DeleteDoesNotTouchKafkaClusterWithSameName(t *testing.T) {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	m := server.NewMqttManager(nil, app)
	defer m.Stop()

	kafkaCfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
		asyncapi3test.WithTitle("foo"),
		asyncapi3test.WithServer("kafka", "kafka", fmt.Sprintf("127.0.0.1:%d", try.GetFreePort())),
	), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yml")}))
	_, err := app.Kafka.Add(kafkaCfg, nil)
	require.NoError(t, err)

	port := try.GetFreePort()
	e := mqttConfigEvent(port)
	m.UpdateConfig(e)
	e.Event = dynamic.Delete
	require.NotPanics(t, func() { m.UpdateConfig(e) })

	require.NotNil(t, app.Kafka.Get("foo"))
	require.NotNil(t, app.Kafka.Get("foo").Config(), "kafka config must survive a MQTT delete")
	require.Nil(t, app.Mqtt.Get("foo"), "config must be removed from the MQTT store")
	requirePortClosed(t, port)
}

func requirePortClosed(t *testing.T, port int) {
	conn, err := net.Dial("tcp", fmt.Sprintf("localhost:%d", port))
	if err == nil {
		_ = conn.Close()
	}
	require.Error(t, err, "port must be closed after delete")
}

func TestMqttManager_DeleteOfUnknownConfigDoesNotPanic(t *testing.T) {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	m := server.NewMqttManager(nil, app)
	defer m.Stop()

	e := mqttConfigEvent(try.GetFreePort())
	e.Event = dynamic.Delete

	require.NotPanics(t, func() { m.UpdateConfig(e) })
}

func TestMqttManager_DeleteOfInfoWithoutConfigSnapshot(t *testing.T) {
	e := mqttConfigEvent(try.GetFreePort())
	cfg := e.Config.Data().(*asyncapi3.Config)
	st := store.New(cfg, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt())
	defer st.Close()
	app := runtimetest.NewApp(runtimetest.WithMqttInfo("foo", runtime.NewMqttInfo(nil, st)))
	m := server.NewMqttManager(nil, app)
	defer m.Stop()

	e.Event = dynamic.Delete
	require.NotPanics(t, func() { m.UpdateConfig(e) })

	require.Nil(t, app.Mqtt.Get("foo"))
}

// willRecorder is the event emitter of a service: it sees every message that is published, also the
// will of a client.
type willRecorder struct {
	common.EventEmitter
	m      sync.Mutex
	values []string
}

func (r *willRecorder) EmitMqtt(_ string, evt *common.MqttMessageEvent) []*common.Action {
	r.m.Lock()
	defer r.m.Unlock()
	r.values = append(r.values, evt.Value)
	return nil
}

func (r *willRecorder) published() []string {
	r.m.Lock()
	defer r.m.Unlock()
	return slices.Clone(r.values)
}

// mqttConfigEventOn is a service "foo" with one MQTT server per address.
func mqttConfigEventOn(addrs ...string) dynamic.ConfigEvent {
	opts := []asyncapi3test.ConfigOptions{asyncapi3test.WithTitle("foo"), asyncapi3test.WithChannel("foo")}
	for i, addr := range addrs {
		opts = append(opts, asyncapi3test.WithServer(fmt.Sprintf("mqtt%d", i), "mqtt", addr))
	}
	cfg := asyncapi3test.NewConfig(opts...)
	return dynamic.ConfigEvent{Config: dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.yml")}))}
}

// connectWithWill connects a MQTT 3.1.1 client that has a will for the topic "foo".
func connectWithWill(t *testing.T, addr, clientId string) *mqtttest.Client {
	client := mqtttest.NewClient(addr)
	t.Cleanup(client.Close)
	_, err := client.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 4, ClientId: clientId, CleanSession: true,
			WillFlag: true, Topic: "foo", Message: []byte("gone")},
	})
	require.NoError(t, err)
	return client
}

func subscribeToFoo(t *testing.T, addr string) *mqtttest.Client {
	client := mqtttest.NewClient(addr)
	t.Cleanup(client.Close)
	_, err := client.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 4, ClientId: "subscriber", CleanSession: true},
	})
	require.NoError(t, err)
	_, err = client.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.SUBSCRIBE, QoS: 1},
		Payload: &mqtt.SubscribeRequest{MessageId: 1, Topics: []mqtt.SubscribeTopic{{Name: "foo"}}},
	})
	require.NoError(t, err)
	return client
}

func TestMqttManager_ReloadThatRemovesAServerPublishesWillOfItsClients(t *testing.T) {
	recorder := &willRecorder{}
	m := server.NewMqttManager(recorder, runtime.New(&static.Config{}, &dynamictest.Reader{}))
	defer m.Stop()
	removed := fmt.Sprintf("127.0.0.1:%d", try.GetFreePort())
	kept := fmt.Sprintf("127.0.0.1:%d", try.GetFreePort())
	m.UpdateConfig(mqttConfigEventOn(removed, kept))
	connectWithWill(t, removed, "device")
	subscriber := subscribeToFoo(t, kept)

	m.UpdateConfig(mqttConfigEventOn(kept))

	msg, err := subscriber.Recv()
	require.NoError(t, err, "the subscriber on the other server gets the will")
	require.Equal(t, []byte("gone"), msg.Payload.(*mqtt.PublishRequest).Data)
}

func TestMqttManager_NoWillWhenMokapiStopsOrServiceIsRemoved(t *testing.T) {
	testcases := []struct {
		name string
		end  func(m *server.MqttManager, e dynamic.ConfigEvent)
	}{
		{name: "service is removed", end: func(m *server.MqttManager, e dynamic.ConfigEvent) {
			e.Event = dynamic.Delete
			m.UpdateConfig(e)
		}},
		{name: "Mokapi stops", end: func(m *server.MqttManager, _ dynamic.ConfigEvent) { m.Stop() }},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &willRecorder{}
			m := server.NewMqttManager(recorder, runtime.New(&static.Config{}, &dynamictest.Reader{}))
			defer m.Stop()
			addr := fmt.Sprintf("127.0.0.1:%d", try.GetFreePort())
			e := mqttConfigEventOn(addr)
			m.UpdateConfig(e)
			device := connectWithWill(t, addr, "device")

			tc.end(m, e)

			// the connection is closed by the broker, the end of the connection is handled in the background
			_, err := device.Recv()
			require.Error(t, err)
			time.Sleep(300 * time.Millisecond)
			require.Empty(t, recorder.published())
		})
	}
}
