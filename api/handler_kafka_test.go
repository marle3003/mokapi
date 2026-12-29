package api_test

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/api"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/kafka/heartbeat"
	"mokapi/kafka/kafkatest"
	"mokapi/media"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/providers/openapi/openapitest"
	openapi "mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	avro "mokapi/schema/avro/schema"
	"mokapi/schema/json/schema/schematest"
	"mokapi/try"
	"net/http"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestHandler_Kafka(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name         string
		app          func() *runtime.App
		requestUrl   string
		responseBody string
	}{
		{
			name: "get services",
			app: func() *runtime.App {
				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "bar", "1.0"),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","description":"bar","version":"1.0","type":"kafka","metrics":{"messages_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get kafka services",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithContact("mokapi", "https://mokapi.io", "info@mokapi.io"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				app.Http.Add(dynamictest.NewConfig(openapitest.NewConfig("3.0",
					openapitest.WithInfo("foo", "bar", "1.0"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("http.yaml")})))
				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka",
			responseBody: `[{"name":"foo","description":"bar","contact":{"name":"mokapi","url":"https://mokapi.io","email":"info@mokapi.io"},"version":"1.0","type":"kafka","metrics":{"messages_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get kafka services with contact",
			app: func() *runtime.App {
				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithContact("foo", "https://foo.bar", "foo@bar.com"),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"test","contact":{"name":"foo","url":"https://foo.bar","email":"foo@bar.com"},"version":"1.0","type":"kafka","metrics":{"messages_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get cluster info",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = try.MustTime("2023-12-27T13:01:30+00:00")

				_, _ = app.Kafka.Add(cfg, enginetest.NewEngine())
				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"mokapi","host":":9092","protocol":"kafka","title":"Mokapi Default Broker","summary":"Automatically added broker because no Kafka servers are defined in the AsyncAPI spec"}],"configs":[{"id":"64613435-3062-6462-3033-316532633233","url":"file://foo.yml","provider":"test","time":"2023-12-27T13:01:30Z"}]}`,
		},
		{
			name: "get cluster with contact",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "bar", "1.0"),
						asyncapi3test.WithContact("foo", "https://foo.bar", "foo@bar.com"),
					),
					&store.Store{},
				)))
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","contact":{"name":"foo","url":"https://foo.bar","email":"foo@bar.com"}}`,
		},
		{
			name: "get cluster with server",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "bar", "1.0"),
						asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("bar")),
						asyncapi3test.WithServer("bar", "mqtt", "foo.bar", asyncapi3test.WithServerDescription("bar")),
					),
					&store.Store{},
				)))
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"foo","host":"foo.bar","protocol":"kafka","description":"bar"}]}`,
		},
		{
			name: "get cluster with server and tags",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "bar", "1.0"),
						asyncapi3test.WithServer("foo", "kafka", "foo.bar",
							asyncapi3test.WithServerDescription("bar"),
							asyncapi3test.WithServerTags(asyncapi3.Tag{
								Name:        "env:test",
								Description: "This environment is for running internal tests",
							}),
						)),
					&store.Store{},
				)))
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"foo","host":"foo.bar","protocol":"kafka","description":"bar","tags":[{"name":"env:test","description":"This environment is for running internal tests"}]}]}`,
		},
		{
			name: "get cluster info with one Kafka topic and one MQTT topic",
			app: func() *runtime.App {
				c := asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithChannelSummary("bar"),
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithPayload(schematest.New("string")),
							asyncapi3test.WithContentType("application/json"),
						),
					),
					asyncapi3test.WithServer("bar", "mqtt", "foo.bar"),
					asyncapi3test.WithChannel("bar",
						asyncapi3test.AssignToServer("#/servers/bar"),
					),
				)
				s := store.New(c, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())

				return runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(c, s)))
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","topics":[{"name":"foo","summary":"bar","metrics":{"messages_total":0,"message_timestamp":0}}]}`,
		},
		{
			name: "get cluster info with topic and tag",
			app: func() *runtime.App {
				c := asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithChannelTag("env:test", "bar"),
					),
					asyncapi3test.WithChannel("bar", asyncapi3test.WithChannelAddress("bar-1")),
				)
				s := store.New(c, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())

				app := runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(c, s)))

				app.Monitor.Kafka.Messages.WithLabel("foo", "foo").Add(1)
				app.Monitor.Kafka.LastMessage.WithLabel("foo", "foo").Set(2)
				app.Monitor.Kafka.Messages.WithLabel("foo", "bar-1").Add(10)
				app.Monitor.Kafka.LastMessage.WithLabel("foo", "bar-1").Set(11)

				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","topics":[{"name":"bar-1","metrics":{"messages_total":10,"message_timestamp":11}},{"name":"foo","tags":[{"name":"env:test","description":"bar"}],"metrics":{"messages_total":1,"message_timestamp":2}}]}`,
		},
		{
			name: "get topic and multi schema format",
			app: func() *runtime.App {
				c := asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithChannelDescription("bar"),
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithPayloadMulti("foo", schematest.New("string")),
							asyncapi3test.WithContentType("application/json"),
						),
					),
				)
				s := store.New(c, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())

				return runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(c, s)))
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo/channels/foo",
			responseBody: `{"name":"foo","description":"bar","messages":{"foo":{"name":"foo","payload":{"format":"foo","schema":{"type":"string"}},"contentType":"application/json"}},"metrics":{"messages_total":0,"message_timestamp":0}}`,
		},
		{
			name: "get topic and avro payload read from a spec",
			app: func() *runtime.App {
				c := asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithChannelDescription("bar"),
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithPayloadMulti("application/vnd.apache.avro;version=1.9.0", &asyncapi3.AvroRef{
								Schema: &avro.Schema{Type: []interface{}{"string"}},
							}),
							asyncapi3test.WithContentType("application/json"),
						),
					),
				)
				s := store.New(c, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())

				return runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(c, s)))
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo/channels/foo",
			responseBody: `{"name":"foo","description":"bar","messages":{"foo":{"name":"foo","payload":{"format":"application/vnd.apache.avro;version=1.9.0","schema":{"type":"string"}},"contentType":"application/json"}},"metrics":{"messages_total":0,"message_timestamp":0}}`,
		},
		{
			name: "get cluster info with group",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				app.Kafka.Set("foo", getKafkaInfoWithGroup(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "kafka", "foo.bar"),
				),
					"foo",
					store.PreparingRebalance,
					&store.Generation{
						Id:                 3,
						Protocol:           "range",
						LeaderId:           "",
						RebalanceTimeoutMs: 0,
					},
				))
				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"foo","host":"foo.bar","protocol":"kafka"}],"groups":[{"name":"foo","generation":3,"state":"PreparingRebalance","protocol":"range","members":0,"metrics":{"rebalance_timestamp":0}}]}`,
		},
		{
			name: "get group",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				app.Kafka.Set("foo", getKafkaInfoWithGroup(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "kafka", "foo.bar"),
				),
					"foo",
					store.PreparingRebalance,
					&store.Generation{
						Id:                 3,
						Protocol:           "range",
						LeaderId:           "",
						RebalanceTimeoutMs: 0,
					},
				))
				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo/groups/foo",
			responseBody: `{"name":"foo","generation":3,"state":"PreparingRebalance","protocol":"range","members":null,"leader":"","topics":null,"metrics":{"rebalance_timestamp":0}}`,
		},
		{
			name: "get group without generation",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				app.Kafka.Set("foo", getKafkaInfoWithGroup(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "kafka", "foo.bar"),
				),
					"foo",
					store.PreparingRebalance,
					nil,
				))
				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo/groups/foo",
			responseBody: `{"name":"foo","generation":-1,"state":"PreparingRebalance","protocol":"","members":null,"leader":"","topics":null,"metrics":{"rebalance_timestamp":0}}`,
		},
		{
			name: "get specific with group containing members",
			app: func() *runtime.App {
				mustTime := func(s string) time.Time {
					t1, err := time.Parse(time.RFC3339, s)
					if err != nil {
						panic(err)
					}
					return t1
				}

				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				app.Kafka.Set("foo", getKafkaInfoWithGroup(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "kafka", "foo.bar"),
				),
					"foo",
					store.PreparingRebalance,
					&store.Generation{
						Id:                 3,
						Protocol:           "range",
						LeaderId:           "m1",
						RebalanceTimeoutMs: 0,
						Members: map[string]*store.Member{
							"m1": {
								Client:     newClientContext("192.168.0.100", "client1", "mokapi", "1.0", mustTime("2024-04-22T15:04:05+07:00")),
								Partitions: map[string][]int{"topic": {1, 2, 5}},
							},
							"m2": {
								Client:     newClientContext("192.168.0.200", "client2", "mokapi", "1.0", mustTime("2024-04-22T15:04:10+07:00")),
								Partitions: map[string][]int{"topic": {3, 4, 6}},
							},
						},
					},
				))

				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo/groups/foo",
			responseBody: `{"name":"foo","generation":3,"state":"PreparingRebalance","protocol":"range","members":[{"name":"m1","clientId":"client1","addr":"192.168.0.100","software":"mokapi 1.0","heartbeat":"2024-04-22T15:04:05+07:00","partitions":{"topic":[1,2,5]}},{"name":"m2","clientId":"client2","addr":"192.168.0.200","software":"mokapi 1.0","heartbeat":"2024-04-22T15:04:10+07:00","partitions":{"topic":[3,4,6]}}],"leader":"m1","topics":null,"metrics":{"rebalance_timestamp":0}}`,
		},
		{
			name: "get channel with openapi schema",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				app.Kafka.Set("foo", getKafkaInfo(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithChannelDescription("bar"),
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithPayloadMulti("foo", openapi.New("string")),
							asyncapi3test.WithContentType("application/json"),
						),
					),
				)))
				return app
			},
			requestUrl:   "http://foo.api/api/services/kafka/foo/channels/foo",
			responseBody: `{"name":"foo","description":"bar","messages":{"foo":{"name":"foo","payload":{"format":"foo","schema":{"type":"string"}},"contentType":"application/json"}},"metrics":{"messages_total":0,"message_timestamp":0}}`,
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

func TestHandler_KafkaAPI(t *testing.T) {
	testcases := []struct {
		name string
		app  func() *runtime.App
		test func(t *testing.T, app *runtime.App, h http.Handler)
	}{
		{
			name: "get kafka topics but empty",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`[]`),
				)
			},
		},
		{
			name: "get kafka topics with one topic",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.WithChannel("topic-1",
						asyncapi3test.WithChannelDescription("foobar"),
						asyncapi3test.WithMessage("foo"),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`[{"name":"topic-1","metrics":{"messages_total":0,"message_timestamp":0}}]`),
				)
			},
		},
		{
			name: "get specific kafka channel",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.WithChannel("topic-1",
						asyncapi3test.WithChannelDescription("foobar"),
						asyncapi3test.WithMessage("foo"),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/channels/topic-1",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"name":"topic-1","description":"foobar","messages":{"foo":{"name":"foo","payload":null,"contentType":"application/json"}},"metrics":{"messages_total":0,"message_timestamp":0}}`),
				)
			},
		},
		{
			name: "get specific kafka topic but not found",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.WithChannel("topic-1",
						asyncapi3test.WithChannelDescription("foobar"),
						asyncapi3test.WithMessage("foo"),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/foo",
					nil,
					"",
					h,
					try.HasStatusCode(404),
				)
			},
		},
		{
			name: "produce kafka message into topic",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("string"),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1",
					map[string]string{"Content-Type": "application/json"},
					`{
"records": [{"key": "foo", "value": "bar"}]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"offsets":[{"partition":0,"offset":0}]}`),
				)

				s := app.Kafka.Get("foo").Store
				b, errCode := s.Topic("topic-1").Partitions[0].Read(0, 100)
				require.Equal(t, kafka.None, errCode)
				require.Equal(t, "foo", string(kafka.Read(b.Records[0].Key)))
				require.Equal(t, `"bar"`, string(kafka.Read(b.Records[0].Value)))

				require.Equal(t, float64(1), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())
			},
		},
		{
			name: "produce kafka message into topic using binary",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.WithChannel("topic-1",
						asyncapi3test.WithChannelDescription("foobar"),
						asyncapi3test.WithMessage("foo"),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1",
					map[string]string{"Content-Type": "application/vnd.mokapi.kafka.binary+json"},
					`{
"records": [{"key": "foo", "value": "YmFy"}]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"offsets":[{"partition":0,"offset":0}]}`),
				)

				s := app.Kafka.Get("foo").Store
				b, errCode := s.Topic("topic-1").Partitions[0].Read(0, 100)
				require.Equal(t, kafka.None, errCode)
				require.Equal(t, "foo", string(kafka.Read(b.Records[0].Key)))
				require.Equal(t, "bar", string(kafka.Read(b.Records[0].Value)))

				require.Equal(t, float64(1), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())
			},
		},
		{
			name: "produce invalid kafka message into topic",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("string"),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1",
					map[string]string{"Content-Type": "application/json"},
					`{
"records": [{"key": "foo", "value": 123 }]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.KafkaProduceResponse
						_ = json.Unmarshal([]byte(body), &data)
						require.Equal(t, api.KafkaProduceResponse{
							Offsets: []api.KafkaRecordResult{
								{
									Partition: -1,
									Offset:    -1,
									Error:     "message validation failed:\n\nValidation error count 1:\n\t- #/type: invalid type, expected string but got number",
								},
							},
						}, data)
					}),
				)

				require.Equal(t, float64(0), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())
			},
		},
		{
			name: "get kafka partitions",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.WithChannel("topic-1",
						asyncapi3test.WithChannelDescription("foobar"),
						asyncapi3test.WithMessage("foo"),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`[{"id":0,"startOffset":0,"offset":0,"segments":0}]`),
				)
			},
		},
		{
			name: "get specific kafka partition",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.WithChannel("topic-1",
						asyncapi3test.WithChannelDescription("foobar"),
						asyncapi3test.WithMessage("foo"),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"id":0,"startOffset":0,"offset":0,"segments":0}`),
				)
			},
		},
		{
			name: "produce kafka message into specific partition",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0",
					map[string]string{"Content-Type": "application/json"},
					`{
"records": [{"key": "foo", "value": {"foo": "bar"}}]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"offsets":[{"partition":0,"offset":0}]}`),
				)

				s := app.Kafka.Get("foo").Store
				b, errCode := s.Topic("topic-1").Partitions[0].Read(0, 100)
				require.Equal(t, kafka.None, errCode)
				require.Equal(t, "foo", string(kafka.Read(b.Records[0].Key)))
				require.Equal(t, `{"foo":"bar"}`, string(kafka.Read(b.Records[0].Value)))

				require.Equal(t, float64(1), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())
				p := app.Kafka.Get("foo").Store.Topic("topic-1").Partition(0)
				require.Equal(t, `{"foo":"bar"}`, string(kafka.Read(p.Segments[p.ActiveSegment].Log[0].Data.Value)))
			},
		},
		{
			name: "produce kafka message into specific partition using XML",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/xml"),
					asyncapi3test.WithPayloadOpenAPI(
						openapi.New("object",
							openapi.WithProperty("foo", openapi.New("string")),
						),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0",
					map[string]string{"Content-Type": "application/json"},
					`{
"records": [{"key": "foo", "value": {"foo": "bar"}}]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"offsets":[{"partition":0,"offset":0}]}`),
				)

				s := app.Kafka.Get("foo").Store
				b, errCode := s.Topic("topic-1").Partitions[0].Read(0, 100)
				require.Equal(t, kafka.None, errCode)
				require.Equal(t, "foo", string(kafka.Read(b.Records[0].Key)))
				require.Equal(t, `<data><foo>bar</foo></data>`, string(kafka.Read(b.Records[0].Value)))

				require.Equal(t, float64(1), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0/offsets",
					map[string]string{"Accept": "application/xml"},
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.BodyContains(`[{"offset":0,"key":"foo","value":"<data><foo>bar</foo></data>","partition":0}]`),
				)
			},
		},
		{
			name: "produce kafka message into specific partition using plain XML string",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/xml"),
					asyncapi3test.WithPayloadOpenAPI(
						openapi.New("object",
							openapi.WithProperty("foo", openapi.New("string")),
						),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0",
					map[string]string{"Content-Type": "application/vnd.mokapi.kafka.xml+json"},
					`{
"records": [{"key": "foo", "value": "<data><foo>bar</foo></data>"}]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"offsets":[{"partition":0,"offset":0}]}`),
				)

				s := app.Kafka.Get("foo").Store
				b, errCode := s.Topic("topic-1").Partitions[0].Read(0, 100)
				require.Equal(t, kafka.None, errCode)
				require.Equal(t, "foo", string(kafka.Read(b.Records[0].Key)))
				require.Equal(t, `<data><foo>bar</foo></data>`, string(kafka.Read(b.Records[0].Value)))

				require.Equal(t, float64(1), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())
			},
		},
		{
			name: "produce invalid kafka message into specific partition using plain XML string",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/xml"),
					asyncapi3test.WithPayloadOpenAPI(
						openapi.New("object",
							openapi.WithProperty("foo", openapi.New("string")),
							openapi.WithFreeForm(false),
						),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodPost,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0",
					map[string]string{"Content-Type": "application/vnd.mokapi.kafka.xml+json"},
					`{
"records": [{"key": "foo", "value": "<data><yuh>bar</yuh></data>"}]
}`,
					h,
					try.HasStatusCode(http.StatusOK),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.KafkaProduceResponse
						_ = json.Unmarshal([]byte(body), &data)
						require.Equal(t, api.KafkaProduceResponse{
							Offsets: []api.KafkaRecordResult{
								{
									Partition: -1,
									Offset:    -1,
									Error:     "Validation error count 1:\n\t- #/additionalProperties: property 'yuh' not defined and the schema does not allow additional properties",
								},
							},
						}, data)
					}),
				)

				require.Equal(t, float64(0), app.Monitor.Kafka.Messages.WithLabel("foo", "topic-1").Value())
			},
		},
		{
			name: "get records",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())

				c := store.NewClient(app.Kafka.Get("foo").Store, app.Monitor.Kafka)
				ct := media.ParseContentType("application/json")
				res, err := c.Write("topic-1", []store.Record{
					{
						Key:   "foo",
						Value: map[string]any{"value": "bar"},
					},
				}, ct)
				if err != nil {
					panic(err)
				}
				if len(res) > 0 && res[0].Error != "" {
					panic(res[0].Error)
				}

				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0/offsets",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`[{"offset":0,"key":"foo","value":"{\"value\":\"bar\"}","partition":0}]`),
				)
			},
		},
		{
			name: "get specific record",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)
				ch := asyncapi3test.NewChannel(asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}))

				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("broker-1", "kafka", "localhost:9092"),
					asyncapi3test.AddChannel("topic-1", ch),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())

				c := store.NewClient(app.Kafka.Get("foo").Store, app.Monitor.Kafka)
				ct := media.ParseContentType("application/json")
				_, _ = c.Write("topic-1", []store.Record{
					{
						Key:   "foo",
						Value: map[string]any{"value": "bar"},
					},
				}, ct)

				return app
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/topic-1/partitions/0/offsets/0",
					map[string]string{"Accept": "application/json"},
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"offset":0,"key":"foo","value":{"value":"bar"},"partition":0}`),
				)
			},
		},
		{
			name: "export to AsyncAPI.json",
			app: func() *runtime.App {
				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.WithChannel("foo"),
					),
				)
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/asyncapi.json",
					map[string]string{"Accept": "application/json"},
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody("{\"asyncapi\":\"3.0.0\",\"info\":{\"title\":\"foo\"},\"defaultContentType\":\"application/json\",\"servers\":{\"mokapi\":{\"host\":\":9092\",\"title\":\"Mokapi Default Broker\",\"summary\":\"Automatically added broker because no Kafka servers are defined in the AsyncAPI spec\",\"protocol\":\"kafka\"}},\"channels\":{\"foo\":{\"bindings\":{}}}}"),
				)
			},
		},
		{
			name: "export to OpenAPI.yaml",
			app: func() *runtime.App {
				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.WithChannel("foo"),
					),
				)
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/asyncapi.yaml",
					map[string]string{"Accept": "application/json"},
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody("asyncapi: 3.0.0\ninfo:\n  title: foo\ndefaultContentType: application/json\nservers:\n  mokapi:\n    host: :9092\n    title: Mokapi Default Broker\n    summary: Automatically added broker because no Kafka servers are defined in the AsyncAPI spec\n    protocol: kafka\nchannels:\n  foo:\n    bindings: {}\n"),
				)
			},
		},
		{
			name: "export AsyncAPI of a server with variables",
			app: func() *runtime.App {
				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.UseServer("dev", &asyncapi3.ServerRef{Value: &asyncapi3.Server{
							Host:     "localhost:{port}",
							Protocol: "kafka",
							Variables: map[string]*asyncapi3.ServerVariableRef{
								"port": {
									Reference: dynamic.Reference[*asyncapi3.ServerVariableRef]{Ref: "#/components/serverVariables/port"},
									Value:     &asyncapi3.ServerVariable{Default: "9092"},
								},
								"stage": {Value: &asyncapi3.ServerVariable{Default: "dev"}},
							},
						}}),
					),
				)
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/asyncapi.json",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"asyncapi":"3.0.0","info":{"title":"foo"},"defaultContentType":"application/json","servers":{"dev":{"host":"localhost:{port}","protocol":"kafka","variables":{"port":{"$ref":"#/components/serverVariables/port"},"stage":{"default":"dev"}}}},"components":{"serverVariables":{"port":{"default":"9092"}}}}`),
				)
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/asyncapi.yaml",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`asyncapi: 3.0.0
info:
  title: foo
defaultContentType: application/json
servers:
  dev:
    host: localhost:{port}
    protocol: kafka
    variables:
      port:
        $ref: '#/components/serverVariables/port'
      stage:
        default: dev
components:
  serverVariables:
    port:
      default: "9092"
`),
				)
			},
		},
		{
			name: "export AsyncAPI of unknown cluster",
			app: func() *runtime.App {
				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
					),
				)
			},
			test: func(t *testing.T, app *runtime.App, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/unknown/asyncapi.yaml",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusNotFound),
				)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			app := tc.app()
			h := api.New(app, static.Api{})
			tc.test(t, app, h)
		})
	}
}

func TestHandler_Kafka_NotFound(t *testing.T) {
	h := api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{})

	try.Handler(t,
		http.MethodGet,
		"http://foo.api/api/services/kafka/foo",
		nil,
		"",
		h,
		try.HasStatusCode(404))
}

func TestHandler_Kafka_Metrics(t *testing.T) {
	testcases := []struct {
		name         string
		app          *runtime.App
		requestUrl   string
		responseBody string
		addMetrics   func(monitor *monitor.Monitor)
	}{
		{
			name:         "service list with metric",
			app:          runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", getKafkaInfo(asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"))))),
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","version":"1.0","type":"kafka","metrics":{"messages_total":1,"message_timestamp":12345678}}]`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Kafka.Messages.WithLabel("foo", "topic").Add(1)
				monitor.Kafka.LastMessage.WithLabel("foo", "topic").Set(12345678)
			},
		},
		{
			name: "cluster with metric",
			app: runtimetest.NewApp(
				runtimetest.WithKafkaInfo("foo", getKafkaInfo(
					asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"),
						asyncapi3test.WithChannel("foo"),
					),
				))),
			requestUrl:   "http://foo.api/api/services/kafka/foo",
			responseBody: `{"name":"foo","version":"1.0","topics":[{"name":"foo","metrics":{"messages_total":1,"message_timestamp":12345678}}]}`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Kafka.Messages.WithLabel("foo", "foo").Add(1)
				monitor.Kafka.LastMessage.WithLabel("foo", "foo").Set(12345678)
			},
		},
		{
			name: "group with metric",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				app.Kafka.Set("foo", getKafkaInfoWithGroup(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "kafka", "foo.bar"),
				),
					"group-1",
					store.PreparingRebalance,
					&store.Generation{
						Id:                 3,
						Protocol:           "range",
						LeaderId:           "",
						RebalanceTimeoutMs: 0,
					},
				))
				return app
			}(),
			requestUrl:   "http://foo.api/api/services/kafka/foo/groups/group-1",
			responseBody: `{"name":"group-1","generation":3,"state":"PreparingRebalance","protocol":"range","members":null,"leader":"","topics":null,"metrics":{"rebalance_timestamp":12345678,"topics":{"topic-foo":[{"partition":0,"consumer_group_lag":123,"consumer_group_commit":11}]}}}`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Kafka.Lags.WithLabel("foo", "group-1", "topic-foo", "0").Set(123)
				monitor.Kafka.Commits.WithLabel("foo", "group-1", "topic-foo", "0").Set(11)
				monitor.Kafka.LastRebalancing.WithLabel("foo", "group-1").Set(12345678)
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

func TestHandler_Kafka_Topic_Parameter(t *testing.T) {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	addr := fmt.Sprintf(":%v", try.GetFreePort())
	cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("foo", "bar", "1.0"),
		asyncapi3test.WithServer("foo", "kafka", addr),
		asyncapi3test.WithChannel("orders.{region}.{eventType}",
			asyncapi3test.WithParameter("region", &asyncapi3.Parameter{}),
			asyncapi3test.WithParameter("eventType", &asyncapi3.Parameter{}),
		),
	), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
	cfg.Info.Time = try.MustTime("2023-12-27T13:01:30+00:00")

	mi, err := app.Kafka.Add(cfg, enginetest.NewEngine())
	require.NoError(t, err)
	_, err = mi.NewTopic("orders.eu.created", mi.Brokers()[0])
	require.NoError(t, err)

	app.Monitor.Kafka.Messages.WithLabel("foo", "orders.{region}.{eventType}", "orders.eu.created").Add(1)
	app.Monitor.Kafka.LastMessage.WithLabel("foo", "orders.{region}.{eventType}", "orders.eu.created").Set(1234)

	h := api.New(app, static.Api{})

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "get service",
			test: func(t *testing.T) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(fmt.Sprintf(`{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"foo","host":"%v","protocol":"kafka"}],"topics":[{"name":"orders.{region}.{eventType}","parameters":["eventType","region"],"instances":[{"name":"orders.eu.created","parameters":{"eventType":"created","region":"eu"},"metrics":{"messages_total":0,"message_timestamp":0}}],"metrics":{"messages_total":1,"message_timestamp":1234}}],"configs":[{"id":"64613435-3062-6462-3033-316532633233","url":"file://foo.yml","provider":"test","time":"2023-12-27T13:01:30Z"}]}`, addr)),
				)
			},
		},
		{
			name: "get channel",
			test: func(t *testing.T) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/channels/orders.{region}.{eventType}",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"name":"orders.{region}.{eventType}","parameters":["eventType","region"],"instances":[{"name":"orders.eu.created","parameters":{"eventType":"created","region":"eu"},"metrics":{"messages_total":1,"message_timestamp":1234}}],"metrics":{"messages_total":1,"message_timestamp":1234}}`),
				)
			},
		},
		{
			name: "get topic using template name",
			test: func(t *testing.T) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/orders.{region}.{eventType}",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusNotFound),
				)
			},
		},
		{
			name: "get topic",
			test: func(t *testing.T) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/services/kafka/foo/topics/orders.eu.created",
					nil,
					"",
					h,
					try.HasStatusCode(http.StatusOK),
					try.HasBody(`{"name":"orders.eu.created","parameters":{"eventType":"created","region":"eu"},"bindings":{"partitions":1,"valueSchemaValidation":true,"keySchemaValidation":true},"partitions":[{"id":0,"startOffset":0,"offset":0,"segments":0}],"metrics":{"messages_total":1,"message_timestamp":1234}}`),
				)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

func Test_IsAsyncApiConfig(t *testing.T) {
	v2 := &asyncapi3.Config{Info: asyncapi3.Info{Name: "foo"}}
	_, ok := runtime.IsAsyncApiConfig(dynamictest.NewConfig(v2))
	require.True(t, ok)

}

func getKafkaInfo(config *asyncapi3.Config) *runtime.KafkaInfo {
	return runtime.NewKafkaInfo(config, store.New(config, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka()))
}

func getKafkaInfoWithGroup(config *asyncapi3.Config, name string, state store.GroupState, generation *store.Generation) *runtime.KafkaInfo {
	s := store.New(config, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())
	g := s.GetOrCreateGroup(name, &store.Broker{})
	g.SetState(state)
	g.SetGeneration(generation)
	return runtime.NewKafkaInfo(config, s)
}

func newClientContext(addr, clientId, softwareName, softwareVersion string, heartbeat time.Time) *kafka.ClientContext {
	c := &kafka.ClientContext{
		Addr:                  addr,
		ClientSoftwareName:    softwareName,
		ClientSoftwareVersion: softwareVersion,
	}
	c.SetClientId(clientId)
	c.SetHeartbeat(heartbeat)
	return c
}

func TestHandler_Kafka_ServiceItems(t *testing.T) {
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
				asyncapi3test.WithChannel("shipments"),
				asyncapi3test.WithChannel("orders",
					asyncapi3test.WithChannelTag("orders", "Order events"),
					asyncapi3test.WithChannelTag("billing", ""),
				),
			),
			items: `[{"name":"orders","tags":["orders","billing"]},{"name":"shipments"}]`,
		},
		{
			name: "address is resolved",
			config: asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithChannel("channel1", asyncapi3test.WithChannelAddress("order-created")),
			),
			items: `[{"name":"order-created"}]`,
		},
		{
			name: "parameterized address is resolved",
			config: asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithChannel("channel1",
					asyncapi3test.WithChannelAddress("orders.{region}"),
					asyncapi3test.WithParameter("region", &asyncapi3.Parameter{}),
				),
			),
			items: `[{"name":"orders.{region}"}]`,
		},
		{
			name: "channel of another protocol is excluded",
			config: parsed(asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithServer("broker", "kafka", "foo.bar"),
				asyncapi3test.WithServer("mosquitto", "mqtt", "foo.bar"),
				asyncapi3test.WithChannel("orders", asyncapi3test.AssignToServer("#/servers/broker")),
				asyncapi3test.WithChannel("sensors", asyncapi3test.AssignToServer("#/servers/mosquitto")),
			)),
			items: `[{"name":"orders"}]`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.New(runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", getKafkaInfo(tc.config))), static.Api{})

			try.Handler(t,
				http.MethodGet,
				"http://foo.api/api/services",
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasBody(`[{"name":"foo","version":"1.0","type":"kafka","metrics":{"messages_total":0,"message_timestamp":0},"items":`+tc.items+`}]`))
		})
	}
}

func TestHandler_Kafka_ConfigRemovedWhileRequestIsRunning(t *testing.T) {
	// an info whose last file was removed has no config snapshot (nil), but keeps its broker store
	newApp := func() *runtime.App {
		cfg := asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", "1.0"), asyncapi3test.WithChannel("topic-1"))
		s := store.New(cfg, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())
		s.GetOrCreateGroup("group-1", &store.Broker{})
		s.ServeMessage(kafkatest.NewRecorder(), kafkatest.NewRequest("client1", 4, &heartbeat.Request{GroupId: "group-1"}))

		return runtimetest.NewApp(
			runtimetest.WithKafka(asyncapi3test.NewConfig(asyncapi3test.WithInfo("bar", "", "1.0"))),
			runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(nil, s)),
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
			try.HasBody(`[{"name":"bar","version":"1.0","type":"kafka","metrics":{"messages_total":0,"message_timestamp":0}}]`))
	})

	notFound := []struct {
		name string
		url  string
	}{
		{name: "cluster", url: "/api/services/kafka/foo"},
		{name: "channel", url: "/api/services/kafka/foo/channels/topic-1"},
		{name: "topics", url: "/api/services/kafka/foo/topics"},
		{name: "topic", url: "/api/services/kafka/foo/topics/topic-1"},
		{name: "partitions", url: "/api/services/kafka/foo/topics/topic-1/partitions"},
		{name: "partition", url: "/api/services/kafka/foo/topics/topic-1/partitions/0"},
		{name: "messages", url: "/api/services/kafka/foo/topics/topic-1/partitions/0/offsets"},
		{name: "message", url: "/api/services/kafka/foo/topics/topic-1/partitions/0/offsets/0"},
		{name: "group", url: "/api/services/kafka/foo/groups/group-1"},
		{name: "AsyncAPI export as json", url: "/api/services/kafka/foo/asyncapi.json"},
		{name: "AsyncAPI export as yaml", url: "/api/services/kafka/foo/asyncapi.yaml"},
	}
	for _, tc := range notFound {
		t.Run(tc.name+" returns 404", func(t *testing.T) {
			try.Handler(t,
				http.MethodGet,
				"http://foo.api"+tc.url,
				nil,
				"",
				api.New(newApp(), static.Api{}),
				try.HasStatusCode(404))
		})
	}

	t.Run("client is still served from the broker store", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/kafka/foo/clients/client1",
			nil,
			"",
			api.New(newApp(), static.Api{}),
			try.HasStatusCode(200))
	})

	t.Run("produce is still served by the broker store", func(t *testing.T) {
		try.Handler(t,
			http.MethodPost,
			"http://foo.api/api/services/kafka/foo/topics/topic-1",
			map[string]string{"Content-Type": "application/json"},
			`{"records": [{"key": "foo", "value": "bar"}]}`,
			api.New(newApp(), static.Api{}),
			try.HasStatusCode(200),
			try.HasBody(`{"offsets":[{"partition":0,"offset":0}]}`))
	})
}
