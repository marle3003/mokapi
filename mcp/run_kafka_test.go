package mcp_test

import (
	"context"
	"io"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/mcp"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/runtime"
	"mokapi/runtime/runtimetest"
	"mokapi/schema/json/generator"
	jsonSchema "mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestService_Run_Kafka(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		app  *runtime.App
		test func(t *testing.T, s *mcp.Service)
	}{
		{
			name: "get Kafka APIs",
			app: runtimetest.NewKafkaApp(
				asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "", ""),
				),
				asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("bar", "", ""),
				),
			),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApis()`,
					},
				)
				require.NoError(t, err)
				require.Equal(t, []mcp.ApiSummary{
					{Name: "bar", Type: "kafka"},
					{Name: "foo", Type: "kafka"},
				}, r.Result)
			},
		},
		{
			name: "get Kafka API",
			app: runtimetest.NewKafkaApp(
				asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "", ""),
					asyncapi3test.WithServer("bar", "kafka", "foo.bar", asyncapi3test.WithServerDescription("server description")),
				),
				asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("bar", "", ""),
				),
			),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo')`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, &mcp.Kafka{}, r.Result)
				k := r.Result.(*mcp.Kafka)
				require.Equal(t, "foo", k.Name)
				require.Equal(t, "kafka", k.Type)
				require.Equal(t, []mcp.Broker{{Name: "bar", Host: "foo.bar", Description: "server description"}}, k.Brokers)
			},
		},
		{
			name: "get topics",
			app: runtimetest.NewKafkaApp(
				asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "", ""),
					asyncapi3test.WithChannel("channel-1",
						asyncapi3test.WithChannelTitle("title-1"),
						asyncapi3test.WithChannelSummary("channel-1 summary"),
					),
					asyncapi3test.WithChannel("channel-2",
						asyncapi3test.WithChannelTitle("title-2"),
					),
				),
				asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("bar", "", ""),
				),
			),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo').getTopics()`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, []mcp.TopicSummary{}, r.Result)
				topics := r.Result.([]mcp.TopicSummary)
				require.Len(t, topics, 2)
				require.Equal(t, "channel-1", topics[0].Name)
				require.Equal(t, "title-1", topics[0].Title)
				require.Equal(t, "channel-1 summary", topics[0].Summary)
				require.Equal(t, "channel-2", topics[1].Name)
				require.Equal(t, "title-2", topics[1].Title)
				require.Equal(t, "", topics[1].Summary)
			},
		},
		{
			name: "get topic",
			app: func() *runtime.App {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithMessageName("msg-name-1"),
					asyncapi3test.WithMessageTitle("msg-title-1"),
					asyncapi3test.WithMessageSummary("msg-summary-1"),
					asyncapi3test.WithMessageDescription("msg-description-1"),
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)

				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithChannelTitle("title-1"),
					asyncapi3test.WithChannelSummary("channel-1 summary"),
					asyncapi3test.WithChannelDescription("description"),
					asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}),
				)

				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationTitle("op-title-1"),
							asyncapi3test.WithOperationSummary("op-summary-1"),
							asyncapi3test.WithOperationDescription("op-description-1"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
						asyncapi3test.WithOperation("consume",
							asyncapi3test.WithOperationAction("receive"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
					),
				)
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo').getTopic('channel-1')`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, mcp.Topic{}, r.Result)
				topic := r.Result.(mcp.Topic)
				require.Equal(t, "channel-1", topic.Name)
				require.Equal(t, "title-1", topic.Title)
				require.Equal(t, "channel-1 summary", topic.Summary)
				require.Equal(t, "description", topic.Description)
				require.Len(t, topic.Operations, 2)

				require.Equal(t, "receive", topic.Operations[0].Action)

				require.Equal(t, "send", topic.Operations[1].Action)
				require.Equal(t, "op-title-1", topic.Operations[1].Title)
				require.Equal(t, "op-summary-1", topic.Operations[1].Summary)
				require.Equal(t, "op-description-1", topic.Operations[1].Description)
				require.Len(t, topic.Operations[1].Messages, 1)
				require.Equal(t, "msg-name-1", topic.Operations[1].Messages[0].Name)
				require.Equal(t, "msg-title-1", topic.Operations[1].Messages[0].Title)
				require.Equal(t, "msg-summary-1", topic.Operations[1].Messages[0].Summary)
				require.Equal(t, "msg-description-1", topic.Operations[1].Messages[0].Description)
				require.Equal(t, "application/json", topic.Operations[1].Messages[0].ContentType)
				require.IsType(t, &jsonSchema.Schema{}, topic.Operations[1].Messages[0].Payload)
				payload := topic.Operations[1].Messages[0].Payload.(*jsonSchema.Schema)
				require.Equal(t, "object", payload.Type.String())
			},
		},
		{
			name: "get topic operation not define any message",
			app: func() *runtime.App {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithMessageName("msg-name-1"),
					asyncapi3test.WithMessageTitle("msg-title-1"),
					asyncapi3test.WithMessageSummary("msg-summary-1"),
					asyncapi3test.WithMessageDescription("msg-description-1"),
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)

				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithChannelTitle("title-1"),
					asyncapi3test.WithChannelSummary("channel-1 summary"),
					asyncapi3test.WithChannelDescription("description"),
					asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}),
				)

				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationTitle("op-title-1"),
							asyncapi3test.WithOperationSummary("op-summary-1"),
							asyncapi3test.WithOperationDescription("op-description-1"),
							asyncapi3test.WithOperationChannel(ch),
						),
					),
				)
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo').getTopic('channel-1')`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, mcp.Topic{}, r.Result)
				topic := r.Result.(mcp.Topic)
				require.Equal(t, "channel-1", topic.Name)
				require.Equal(t, "title-1", topic.Title)
				require.Equal(t, "channel-1 summary", topic.Summary)
				require.Equal(t, "description", topic.Description)
				require.Len(t, topic.Operations, 1)

				require.Equal(t, "send", topic.Operations[0].Action)
				require.Equal(t, "op-title-1", topic.Operations[0].Title)
				require.Equal(t, "op-summary-1", topic.Operations[0].Summary)
				require.Equal(t, "op-description-1", topic.Operations[0].Description)
				require.Len(t, topic.Operations[0].Messages, 1)
				require.Equal(t, "msg-name-1", topic.Operations[0].Messages[0].Name)
				require.Equal(t, "msg-title-1", topic.Operations[0].Messages[0].Title)
				require.Equal(t, "msg-summary-1", topic.Operations[0].Messages[0].Summary)
				require.Equal(t, "msg-description-1", topic.Operations[0].Messages[0].Description)
				require.Equal(t, "application/json", topic.Operations[0].Messages[0].ContentType)
				require.IsType(t, &jsonSchema.Schema{}, topic.Operations[0].Messages[0].Payload)
				payload := topic.Operations[0].Messages[0].Payload.(*jsonSchema.Schema)
				require.Equal(t, "object", payload.Type.String())
			},
		},
		{
			name: "get topic operation with empty messages list has no message",
			app: func() *runtime.App {
				msg := asyncapi3test.NewMessage(asyncapi3test.WithMessageName("msg-name-1"))
				ch := asyncapi3test.NewChannel(
					asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}),
				)

				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationChannel(ch),
							// AsyncAPI 3.1.0: an explicit empty list is not the same as an omitted one
							func(o *asyncapi3.Operation) { o.Messages = []*asyncapi3.MessageRef{} },
						),
					),
				)
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo').getTopic('channel-1')`,
					},
				)
				require.NoError(t, err)
				topic := r.Result.(mcp.Topic)
				require.Len(t, topic.Operations, 1)
				require.Empty(t, topic.Operations[0].Messages)
			},
		},
		{
			name: "get topic ignores operation without channel",
			app: func() *runtime.App {
				ch := asyncapi3test.NewChannel()

				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("noChannel",
							asyncapi3test.WithOperationAction("receive"),
						),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationChannel(ch),
						),
					),
				)
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo').getTopic('channel-1')`,
					},
				)
				require.NoError(t, err)
				topic := r.Result.(mcp.Topic)
				require.Len(t, topic.Operations, 1)
				require.Equal(t, "send", topic.Operations[0].Action)
			},
		},
		{
			name: "consume from topic",
			app: func() *runtime.App {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithMessageName("msg-name-1"),
					asyncapi3test.WithMessageTitle("msg-title-1"),
					asyncapi3test.WithMessageSummary("msg-summary-1"),
					asyncapi3test.WithMessageDescription("msg-description-1"),
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)

				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithChannelTitle("title-1"),
					asyncapi3test.WithChannelSummary("channel-1 summary"),
					asyncapi3test.WithChannelDescription("description"),
					asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}),
				)

				app := runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationTitle("op-title-1"),
							asyncapi3test.WithOperationSummary("op-summary-1"),
							asyncapi3test.WithOperationDescription("op-description-1"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
						asyncapi3test.WithOperation("consume",
							asyncapi3test.WithOperationAction("receive"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
					),
				)

				_, err := app.Kafka.Get("foo").Store.Topic("channel-1").Partition(0).Write(
					kafka.RecordBatch{
						Records: []*kafka.Record{
							{
								Offset:  0,
								Time:    time.Time{},
								Key:     kafka.NewBytes([]byte("foo")),
								Value:   kafka.NewBytes([]byte(`{"foo":"bar"}`)),
								Headers: nil,
							},
						},
					},
				)
				require.NoError(t, err)

				return app
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `mokapi.getApi('foo').getTopic('channel-1').consume(0, 0, 10)`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, []mcp.KafkaRecord{}, r.Result)
				records := r.Result.([]mcp.KafkaRecord)
				require.Len(t, records, 1)
				require.Equal(t, int64(0), records[0].Offset)
				require.Equal(t, "foo", records[0].Key)
				require.Equal(t, `{"foo":"bar"}`, records[0].Value)

				r, err = s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `const topic = mokapi.getApi('foo').getTopic('channel-1')
const p0 = topic.partitions.find(p => p.index === 0);
let lastMessage = null
if (p0 && p0.offset > 0) {
    lastMessage = topic.consume(0, p0.offset - 1, 1);
}
lastMessage
`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, []mcp.KafkaRecord{}, r.Result)
				records = r.Result.([]mcp.KafkaRecord)
				require.Len(t, records, 1)
				require.Equal(t, int64(0), records[0].Offset)
				require.Equal(t, "foo", records[0].Key)
				require.Equal(t, `{"foo":"bar"}`, records[0].Value)
			},
		},
		{
			name: "produce into topic",
			app: func() *runtime.App {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithMessageName("msg-name-1"),
					asyncapi3test.WithMessageTitle("msg-title-1"),
					asyncapi3test.WithMessageSummary("msg-summary-1"),
					asyncapi3test.WithMessageDescription("msg-description-1"),
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)

				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithChannelTitle("title-1"),
					asyncapi3test.WithChannelSummary("channel-1 summary"),
					asyncapi3test.WithChannelDescription("description"),
					asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}),
				)

				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationTitle("op-title-1"),
							asyncapi3test.WithOperationSummary("op-summary-1"),
							asyncapi3test.WithOperationDescription("op-description-1"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
						asyncapi3test.WithOperation("consume",
							asyncapi3test.WithOperationAction("receive"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
					),
				)
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				r, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `const t = mokapi.getApi('foo').getTopic('channel-1')
t.produce(0, {foo: 'bar'}, 'foo');
t`,
					},
				)
				require.NoError(t, err)
				require.IsType(t, mcp.Topic{}, r.Result)
				topic := r.Result.(mcp.Topic)
				require.Len(t, topic.Partitions, 1)
				require.Equal(t, int64(1), topic.Partitions[0].Offset)
			},
		},
		{
			name: "produce into topic but invalid message",
			app: func() *runtime.App {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithMessageName("msg-name-1"),
					asyncapi3test.WithMessageTitle("msg-title-1"),
					asyncapi3test.WithMessageSummary("msg-summary-1"),
					asyncapi3test.WithMessageDescription("msg-description-1"),
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(
						schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")),
						),
					),
				)

				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithChannelTitle("title-1"),
					asyncapi3test.WithChannelSummary("channel-1 summary"),
					asyncapi3test.WithChannelDescription("description"),
					asyncapi3test.UseMessage("foo", &asyncapi3.MessageRef{Value: msg}),
				)

				return runtimetest.NewKafkaApp(
					asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("foo", "", ""),
						asyncapi3test.AddChannel("channel-1", ch),
						asyncapi3test.WithOperation("publish",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationTitle("op-title-1"),
							asyncapi3test.WithOperationSummary("op-summary-1"),
							asyncapi3test.WithOperationDescription("op-description-1"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
						asyncapi3test.WithOperation("consume",
							asyncapi3test.WithOperationAction("receive"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
					),
				)
			}(),
			test: func(t *testing.T, s *mcp.Service) {
				_, err := s.GetRunResponse(
					context.Background(),
					mcp.RunInput{
						Code: `const t = mokapi.getApi('foo').getTopic('channel-1')
t.produce(0, { foo: 123 }, 'foo');
t`,
					},
				)
				require.EqualError(t, err, `message validation failed:

Validation error count 1:
	- #/foo/type: invalid type, expected string but got integer

To create a valid payload:
1. Select a message from operation.messages
2. Generate example data:

   const value = mokapi.fake(message.payload)

3. Modify only the required fields if needed.`)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			generator.Seed(123456)

			s := mcp.NewService(tc.app)
			tc.test(t, s)
		})
	}
}

func TestTopic_Consume(t *testing.T) {
	logrus.SetOutput(io.Discard)

	app := runtimetest.NewKafkaApp(
		asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("foo", "", ""),
			asyncapi3test.WithChannel("channel-1"),
		),
	)
	_, err := app.Kafka.Get("foo").Store.Topic("channel-1").Partition(0).Write(kafka.RecordBatch{Records: []*kafka.Record{
		{Key: kafka.NewBytes([]byte("k0")), Value: kafka.NewBytes([]byte("v0"))},
		{Key: kafka.NewBytes([]byte("k1")), Value: kafka.NewBytes([]byte("v1")),
			Headers: []kafka.RecordHeader{{Key: "h", Value: []byte("x")}}},
		{Key: kafka.NewBytes([]byte("k2")), Value: kafka.NewBytes([]byte("v2"))},
	}})
	require.NoError(t, err)

	s := mcp.NewService(app)
	r, err := s.GetRunResponse(context.Background(), mcp.RunInput{Code: `mokapi.getApi('foo').getTopic('channel-1')`})
	require.NoError(t, err)
	topic := r.Result.(mcp.Topic)

	testcases := []struct {
		name   string
		start  int64
		limit  int
		offset []int64
	}{
		{name: "from start", start: 0, limit: 10, offset: []int64{0, 1, 2}},
		{name: "from middle", start: 1, limit: 10, offset: []int64{1, 2}},
		{name: "limit", start: 0, limit: 2, offset: []int64{0, 1}},
		{name: "start at tail", start: 3, limit: 10, offset: []int64{}},
		{name: "start after tail", start: 99, limit: 10, offset: []int64{}},
		{name: "start before head", start: -1, limit: 10, offset: []int64{}},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			records, err := topic.Consume(0, tc.start, tc.limit)
			require.NoError(t, err)
			offsets := []int64{}
			for _, rec := range records {
				offsets = append(offsets, rec.Offset)
			}
			require.Equal(t, tc.offset, offsets)
			if len(records) > 1 && tc.start <= 1 {
				require.Equal(t, map[string]string{"h": "x"}, records[1-int(tc.start)].Headers)
			}
		})
	}

	_, err = topic.Consume(5, 0, 10)
	require.EqualError(t, err, "partition '5' not found")
}

func TestService_Run_Kafka_ConfigRemoved(t *testing.T) {
	logrus.SetOutput(io.Discard)

	// an info whose last file was removed has no config snapshot (nil), but keeps its broker store
	t.Run("info without config is not found by getApi", func(t *testing.T) {
		app := runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(nil, &store.Store{})))
		s := mcp.NewService(app)

		r, err := s.GetRunResponse(context.Background(), mcp.RunInput{Code: `mokapi.getApi('foo')`})

		require.NoError(t, err)
		require.Nil(t, r.Result)
	})

	t.Run("info without config is skipped by getApis", func(t *testing.T) {
		app := runtimetest.NewApp(
			runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(nil, &store.Store{})),
			runtimetest.WithKafka(asyncapi3test.NewConfig(asyncapi3test.WithInfo("bar", "", ""))),
		)
		s := mcp.NewService(app)

		r, err := s.GetRunResponse(context.Background(), mcp.RunInput{Code: `mokapi.getApis()`})

		require.NoError(t, err)
		require.Equal(t, []mcp.ApiSummary{{Name: "bar", Type: "kafka"}}, r.Result)
	})

	t.Run("API removed while the object is in use returns not found", func(t *testing.T) {
		app := runtimetest.NewApp()
		file := dynamictest.NewConfig(asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""), asyncapi3test.WithChannel("bar")), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
		_, err := app.Kafka.Add(file, enginetest.NewEngine())
		require.NoError(t, err)
		r, err := mcp.NewService(app).GetRunResponse(context.Background(), mcp.RunInput{Code: `mokapi.getApi('foo')`})
		require.NoError(t, err)
		k := r.Result.(*mcp.Kafka)

		app.Kafka.Remove(file)

		require.NotPanics(t, func() {
			_, err = k.GetTopics()
			require.EqualError(t, err, "kafka API 'foo' not found")

			_, err = k.GetTopic("bar")
			require.EqualError(t, err, "kafka API 'foo' not found")
		})
	})
}
