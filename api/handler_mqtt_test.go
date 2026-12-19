package api_test

import (
	"fmt"
	"io"
	"mokapi/api"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	"mokapi/try"
	"net/http"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestHandler_Mqtt(t *testing.T) {
	logrus.SetOutput(io.Discard)

	mustTime := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}

	testcases := []struct {
		name         string
		app          func() *runtime.App
		requestUrl   string
		responseBody string
	}{
		{
			name: "get services",
			app: func() *runtime.App {
				return runtimetest.NewApp(
					runtimetest.WithMqtt(
						asyncapi3test.NewConfig(
							asyncapi3test.WithInfo("foo", "bar", "1.0"),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","description":"bar","version":"1.0","type":"mqtt","metrics":{"messages_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get MQTT services",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Mqtt.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "mqtt", "1.0"),
					asyncapi3test.WithContact("mokapi", "https://mokapi.io", "info@mokapi.io"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("mqtt.yaml")})), enginetest.NewEngine())
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "kafka", "1.0"),
					asyncapi3test.WithContact("mokapi", "https://mokapi.io", "info@mokapi.io"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			requestUrl:   "http://foo.api/api/services/mqtt",
			responseBody: `[{"name":"foo","description":"mqtt","contact":{"name":"mokapi","url":"https://mokapi.io","email":"info@mokapi.io"},"version":"1.0","type":"mqtt","metrics":{"messages_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get specific",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")

				_, _ = app.Mqtt.Add(cfg, enginetest.NewEngine())
				return app
			},
			requestUrl:   "http://foo.api/api/services/mqtt/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"mokapi","host":":1883","protocol":"mqtt","title":"Mokapi Default Broker","summary":"Automatically added broker because no servers are defined in the AsyncAPI spec","description":""}],"configs":[{"id":"64613435-3062-6462-3033-316532633233","url":"file://foo.yml","provider":"test","time":"2023-12-27T13:01:30Z"}]}`,
		},
		{
			name: "channels with metrics",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("bar", "mqtt", "foo.bar"),
					asyncapi3test.WithChannel("channel1"),
					asyncapi3test.WithChannel("channel2"),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")

				app.Monitor.Mqtt.Messages.WithLabel("foo", "channel1").Add(1)
				app.Monitor.Mqtt.Messages.WithLabel("foo", "channel2").Add(2)
				app.Monitor.Mqtt.LastMessage.WithLabel("foo", "channel1").Set(1234)
				app.Monitor.Mqtt.LastMessage.WithLabel("foo", "channel2").Set(7890)

				_, err := app.Mqtt.Add(cfg, enginetest.NewEngine())
				require.NoError(t, err)

				return app
			},
			requestUrl:   "http://foo.api/api/services/mqtt/foo/topics",
			responseBody: `[{"name":"channel1","metrics":{"messages_total":1,"message_timestamp":1234}},{"name":"channel2","metrics":{"messages_total":2,"message_timestamp":7890}}]`,
		},
		{
			name: "channels with assigned server",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				addr := fmt.Sprintf(":%v", try.GetFreePort())

				mqtt := asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "mqtt", addr),
					asyncapi3test.WithServer("bar", "kafka", "foo.bar"),
					asyncapi3test.WithChannel("channel1",
						asyncapi3test.AssignToServer("#/servers/foo"),
					),
					asyncapi3test.WithChannel("channel2",
						asyncapi3test.AssignToServer("#/servers/bar"),
					),
				)

				cfg := dynamictest.NewConfig(mqtt, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")
				err := mqtt.Parse(cfg, &dynamictest.Reader{})
				require.NoError(t, err)

				_, err = app.Mqtt.Add(cfg, enginetest.NewEngine())
				require.NoError(t, err)

				return app
			},
			requestUrl:   "http://foo.api/api/services/mqtt/foo/topics",
			responseBody: `[{"name":"channel1","metrics":{"messages_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "topic with parameter",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				addr := fmt.Sprintf(":%v", try.GetFreePort())
				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "mqtt", addr),
					asyncapi3test.WithChannel("sensors/{sensorId}/data",
						asyncapi3test.WithParameter("sensorId", &asyncapi3.Parameter{}),
					),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")

				mi, err := app.Mqtt.Add(cfg, enginetest.NewEngine())
				require.NoError(t, err)
				_, ok := mi.Store.Topic("sensors/1234z/data")
				require.True(t, ok)

				app.Monitor.Mqtt.Messages.WithLabel("foo", "sensors/{sensorId}/data", "sensors/1234z/data").Add(1)
				app.Monitor.Mqtt.LastMessage.WithLabel("foo", "sensors/{sensorId}/data", "sensors/1234z/data").Set(1234)

				return app
			},
			requestUrl:   "http://foo.api/api/services/mqtt/foo/topics",
			responseBody: `[{"name":"sensors/{sensorId}/data","parameters":["sensorId"],"instances":[{"name":"sensors/1234z/data","parameters":{"sensorId":"1234z"},"metrics":{"messages_total":1,"message_timestamp":1234}}],"metrics":{"messages_total":1,"message_timestamp":1234}}]`,
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := api.New(tc.app(), static.Api{})

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(tc.responseBody))
		})
	}
}

func TestHandler_Mqtt_Metrics(t *testing.T) {
	testcases := []struct {
		name         string
		app          *runtime.App
		requestUrl   string
		responseBody string
		addMetrics   func(monitor *monitor.Monitor)
	}{
		{
			name:         "service list with metric",
			app:          runtimetest.NewApp(runtimetest.WithMqttInfo("foo", getMqttInfo(asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"))))),
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","version":"1.0","type":"mqtt","metrics":{"messages_total":1,"message_timestamp":12345678}}]`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Mqtt.Messages.WithLabel("foo", "topic").Add(1)
				monitor.Mqtt.LastMessage.WithLabel("foo", "topic").Set(12345678)
			},
		},
		{
			name: "cluster with metric",
			app: runtimetest.NewApp(
				runtimetest.WithMqttInfo("foo", getMqttInfo(
					asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"),
						asyncapi3test.WithChannel("channel-1"),
					),
				))),
			requestUrl:   "http://foo.api/api/services/mqtt/foo",
			responseBody: `{"name":"foo","version":"1.0","topics":[{"name":"channel-1","metrics":{"messages_total":1,"message_timestamp":12345678}}]}`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Mqtt.Messages.WithLabel("foo", "channel-1").Add(1)
				monitor.Mqtt.LastMessage.WithLabel("foo", "channel-1").Set(12345678)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := api.New(tc.app, static.Api{})
			tc.addMetrics(tc.app.Monitor)

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(tc.responseBody))
		})
	}
}

func getMqttInfo(config *asyncapi3.Config) *runtime.MqttInfo {
	return runtime.NewMqttInfo(config, store.New(config, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt()))
}

func TestHandler_Mqtt_ServiceItems(t *testing.T) {
	parsed := func(cfg *asyncapi3.Config) *asyncapi3.Config {
		require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())), &dynamictest.Reader{}))
		return cfg
	}

	testcases := []struct {
		name   string
		config *asyncapi3.Config
		items  string
	}{
		{
			name: "topics with tags sorted by name",
			config: asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithChannel("sensors/humidity"),
				asyncapi3test.WithChannel("sensors/temperature",
					asyncapi3test.WithChannelTag("sensors", "Sensor data"),
					asyncapi3test.WithChannelTag("indoor", ""),
				),
			),
			items: `[{"name":"sensors/humidity"},{"name":"sensors/temperature","tags":["sensors","indoor"]}]`,
		},
		{
			name: "parameterized address is resolved",
			config: asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithChannel("channel1",
					asyncapi3test.WithChannelAddress("sensors/{sensorId}/data"),
					asyncapi3test.WithParameter("sensorId", &asyncapi3.Parameter{}),
				),
			),
			items: `[{"name":"sensors/{sensorId}/data"}]`,
		},
		{
			name: "channel of another protocol is excluded",
			config: parsed(asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithServer("mosquitto", "mqtt", "foo.bar"),
				asyncapi3test.WithServer("broker", "kafka", "foo.bar"),
				asyncapi3test.WithChannel("sensors", asyncapi3test.AssignToServer("#/servers/mosquitto")),
				asyncapi3test.WithChannel("orders", asyncapi3test.AssignToServer("#/servers/broker")),
			)),
			items: `[{"name":"sensors"}]`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.New(runtimetest.NewApp(runtimetest.WithMqttInfo("foo", getMqttInfo(tc.config))), static.Api{})

			try.Handler(t,
				http.MethodGet,
				"http://foo.api/api/services",
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasBody(`[{"name":"foo","version":"1.0","type":"mqtt","metrics":{"messages_total":0,"message_timestamp":0},"items":`+tc.items+`}]`))
		})
	}
}

func TestHandler_Mqtt_ConfigRemovedWhileRequestIsRunning(t *testing.T) {
	// an info whose last file was removed has no config snapshot (nil)
	newApp := func() *runtime.App {
		return runtimetest.NewApp(
			runtimetest.WithMqtt(asyncapi3test.NewConfig(asyncapi3test.WithInfo("bar", "", "1.0"))),
			runtimetest.WithMqttInfo("foo", &runtime.MqttInfo{}),
		)
	}

	t.Run("service list skips it", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services",
			nil,
			"",
			api.New(newApp(), static.Api{}),
			try.HasStatusCode(200),
			try.HasBody(`[{"name":"bar","version":"1.0","type":"mqtt","metrics":{"messages_total":0,"message_timestamp":0}}]`))
	})

	t.Run("cluster returns 404", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/mqtt/foo",
			nil,
			"",
			api.New(newApp(), static.Api{}),
			try.HasStatusCode(404))
	})

	t.Run("topics return 404", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/mqtt/foo/topics",
			nil,
			"",
			api.New(newApp(), static.Api{}),
			try.HasStatusCode(404))
	})
}

func TestHandler_Mqtt_ExportAsyncApi(t *testing.T) {
	newHandler := func(opts ...runtimetest.Options) http.Handler {
		return api.New(runtimetest.NewApp(opts...), static.Api{})
	}
	mqttSpec := func() *asyncapi3.Config {
		return asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "mqtt service", "1.0"))
	}
	kafkaSpec := func() *asyncapi3.Config {
		return asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "kafka service", "1.0"))
	}

	t.Run("export as yaml returns the mqtt spec", func(t *testing.T) {
		h := newHandler(runtimetest.WithMqtt(mqttSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/mqtt/foo/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains("description: mqtt service"))
	})

	t.Run("export as json returns the mqtt spec", func(t *testing.T) {
		h := newHandler(runtimetest.WithMqtt(mqttSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/mqtt/foo/asyncapi.json", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains("\"description\":\"mqtt service\""))
	})

	t.Run("kafka service with the same name does not shadow the mqtt service", func(t *testing.T) {
		h := newHandler(runtimetest.WithKafka(kafkaSpec()), runtimetest.WithMqtt(mqttSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/mqtt/foo/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains("description: mqtt service"))
	})

	t.Run("kafka service is not exported as mqtt service", func(t *testing.T) {
		h := newHandler(runtimetest.WithKafka(kafkaSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/mqtt/foo/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusNotFound))
	})

	t.Run("unknown service is not found", func(t *testing.T) {
		h := newHandler(runtimetest.WithMqtt(mqttSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/mqtt/unknown/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusNotFound))
	})
}

const mqttBindingsSpec = `
asyncapi: 3.0.0
info:
  title: foo
  version: "1.0"
servers:
  broker:
    host: localhost:1883
    protocol: mqtt
    bindings:
      mqtt:
        clientId: dashboard
        keepAlive: 60
        bindingVersion: 0.2.0
channels:
  temperature:
    address: home/temperature
    messages:
      reading:
        contentType: application/json
        bindings:
          mqtt:
            contentType: application/json
            responseTopic: home/temperature/ack
            bindingVersion: 0.2.0
      plain: {}
operations:
  receiveReading:
    action: receive
    channel:
      $ref: '#/channels/temperature'
  publishReading:
    action: send
    channel:
      $ref: '#/channels/temperature'
    bindings:
      mqtt:
        qos: 1
        retain: true
        messageExpiryInterval: 60
`

func newMqttBindingsApp(t *testing.T) *runtime.App {
	t.Helper()
	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(mqttBindingsSpec), &cfg))
	c := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
	require.NoError(t, cfg.Parse(c, &dynamictest.Reader{}))

	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	_, err := app.Mqtt.Add(c, enginetest.NewEngine())
	require.NoError(t, err)
	return app
}

func TestHandler_Mqtt_Bindings(t *testing.T) {
	logrus.SetOutput(io.Discard)

	t.Run("server lists the server binding as configs", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/mqtt/foo",
			nil,
			"",
			api.New(newMqttBindingsApp(t), static.Api{}),
			try.HasStatusCode(200),
			try.BodyContains(`"configs":{"bindingVersion":"0.2.0","clientId":"dashboard","keepAlive":60}`))
	})

	t.Run("topic lists operations and message bindings", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/mqtt/foo/topics",
			nil,
			"",
			api.New(newMqttBindingsApp(t), static.Api{}),
			try.HasStatusCode(200),
			try.HasBody(`[{"name":"home/temperature","messages":{"plain":{"name":"plain","payload":null,"contentType":"application/json"},"reading":{"name":"reading","payload":null,"contentType":"application/json","bindings":{"bindingVersion":"0.2.0","contentType":"application/json","responseTopic":"home/temperature/ack"}}},"operations":[{"name":"publishReading","action":"send","bindings":{"messageExpiryInterval":60,"qos":1,"retain":true}},{"name":"receiveReading","action":"receive"}],"metrics":{"messages_total":0,"message_timestamp":0}}]`))
	})
}
