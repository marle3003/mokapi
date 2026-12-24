package store_test

import (
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	opSchema "mokapi/providers/openapi/schema"
	opSchematest "mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidation(t *testing.T) {
	testcases := []struct {
		name string
		cfg  *asyncapi3.Config
		test func(t *testing.T, s *store.Store, sm *events.StoreManager)
	}{
		{
			name: "value validation disabled",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayload(schematest.New("string")),
						asyncapi3test.WithContentType("application/json"),
					),
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{
						Partitions:            1,
						ValueSchemaValidation: new(false),
					}),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Key:   kafka.NewBytes([]byte("key-foo")),
							Value: kafka.NewBytes([]byte("foo")),
						},
						{
							Key:   kafka.NewBytes([]byte("key-bar")),
							Value: kafka.NewBytes([]byte("bar")),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)
				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 2)
				// latest message is first
				require.Equal(t,
					&store.KafkaMessageLog{
						Topic:     "foo",
						Offset:    1,
						Key:       &store.LogValue{Value: "", Binary: []byte("key-bar")},
						Message:   &store.LogValue{Value: "", Binary: []byte("bar")},
						SchemaId:  0,
						MessageId: "foo",
						Partition: 0,
						Headers:   map[string]*store.LogValue{},
						Deleted:   false,
						Api:       "test",
					},
					e[0].Data.(*store.KafkaMessageLog))
				require.Equal(t,
					&store.KafkaMessageLog{
						Topic:     "foo",
						Offset:    0,
						Key:       &store.LogValue{Value: "", Binary: []byte("key-foo")},
						Message:   &store.LogValue{Value: "", Binary: []byte("foo")},
						SchemaId:  0,
						MessageId: "foo",
						Partition: 0,
						Headers:   map[string]*store.LogValue{},
						Deleted:   false,
						Api:       "test",
					},
					e[1].Data.(*store.KafkaMessageLog))
			},
		},
		{
			name: "value invalid",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayload(schematest.New("string")),
						asyncapi3test.WithContentType("application/json"),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Value: kafka.NewBytes([]byte("123")),
						},
					},
				})
				require.NoError(t, err)
				require.Equal(t, "Validation error count 1:\n\t- #/type: invalid type, expected string but got number", wr.Records[0].BatchIndexErrorMessage)
				require.Len(t, wr.Records, 1)
			},
		},
		{
			name: "key validation disabled",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithKey(schematest.New("integer")),
					),
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{
						KeySchemaValidation: new(false),
						Partitions:          1,
					}),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Key: kafka.NewBytes([]byte("foo")),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, []byte("foo"), e[0].Data.(*store.KafkaMessageLog).Key.Binary)
			},
		},
		{
			name: "value and key invalid when binding does not set validation",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayload(schematest.New("string")),
						asyncapi3test.WithKey(schematest.New("integer")),
						asyncapi3test.WithContentType("application/json"),
					),
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 1}),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Key:   kafka.NewBytes([]byte("foo")),
							Value: kafka.NewBytes([]byte("123")),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 1)
				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, wr.Records[0].BatchIndexErrorMessage, e[0].Data.(*store.KafkaMessageLog).Error)
			},
		},
		{
			name: "validating value and key",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayload(schematest.New("string")),
						asyncapi3test.WithKey(schematest.New("string")),
					),
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{
						KeySchemaValidation:   new(true),
						ValueSchemaValidation: new(true),
						Partitions:            1,
					}),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Key:   kafka.NewBytes([]byte("12")),
							Value: kafka.NewBytes([]byte("\"foo\"")),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, `"12"`, e[0].Data.(*store.KafkaMessageLog).Key.Value)
				require.Equal(t, `"foo"`, e[0].Data.(*store.KafkaMessageLog).Message.Value)
			},
		},
		{
			name: "schemaId in payload",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayload(schematest.New("string")),
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithKafkaMessageBinding(asyncapi3.KafkaMessageBinding{
							SchemaIdLocation:        "payload",
							SchemaIdPayloadEncoding: "4",
						}),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Value: kafka.NewBytes([]byte{0, 0, 0, 0, 1, '"', 'f', 'o', 'o', '"'}),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, 1, e[0].Data.(*store.KafkaMessageLog).SchemaId)
			},
		},
		{
			name: "header not valid",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithHeaders(schematest.New("object",
							schematest.WithProperty("foo", schematest.New("integer", schematest.WithMinimum(100))))),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Headers: []kafka.RecordHeader{{Key: "foo", Value: []byte{64}}},
						},
					},
				})
				require.NoError(t, err)
				require.Equal(t, "invalid key: Validation error count 1:\n\t- #/minimum: integer 64 is less than minimum value of 100", wr.Records[0].BatchIndexErrorMessage)
				require.Len(t, wr.Records, 1)
			},
		},
		{
			name: "xml valid",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayloadOpenAPI(opSchematest.New(
							"object",
							opSchematest.WithXml(&opSchema.Xml{Name: "foo"}),
							opSchematest.WithProperty("bar", opSchematest.New("number"))),
						),
						asyncapi3test.WithContentType("application/xml"),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Value: kafka.NewBytes([]byte("<foo><bar>123</bar></foo>")),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, "<foo><bar>123</bar></foo>", e[0].Data.(*store.KafkaMessageLog).Message.Value)
			},
		},
		{
			name: "xml invalid",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayloadOpenAPI(
							opSchematest.New(
								"object",
								opSchematest.WithXml(&opSchema.Xml{Name: "foo"}),
								opSchematest.WithProperty("bar", opSchematest.New("number")),
								opSchematest.WithRequired("bar"),
							),
						),
						asyncapi3test.WithContentType("application/xml"),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Value: kafka.NewBytes([]byte("<foo></foo>")),
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 1)
				require.Equal(t, "Validation error count 1:\n\t- #/required: required properties are missing: bar", wr.Records[0].BatchIndexErrorMessage)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			sm := &events.StoreManager{}
			sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))

			s := store.New(tc.cfg, enginetest.NewEngine(), sm, monitor.NewKafka())
			tc.test(t, s, sm)
		})
	}
}

func TestValidation_Header(t *testing.T) {
	testcases := []struct {
		name string
		cfg  *asyncapi3.Config
		test func(t *testing.T, s *store.Store, sm *events.StoreManager)
	}{
		{
			name: "header int but schema is string",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithHeaders(schematest.New("object",
							schematest.WithProperty("foo", schematest.New("string")))),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Headers: []kafka.RecordHeader{{Key: "foo", Value: []byte{1, 0, 0, 0}}},
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, "\u0001\u0000\u0000\u0000", e[0].Data.(*store.KafkaMessageLog).Headers["foo"].Value)
			},
		},
		{
			name: "header int",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithHeaders(schematest.New("object",
							schematest.WithProperty("foo", schematest.New("integer")))),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Headers: []kafka.RecordHeader{{Key: "foo", Value: []byte{1, 0, 0, 0}}},
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, "1", e[0].Data.(*store.KafkaMessageLog).Headers["foo"].Value)
			},
		},
		{
			name: "header not defined in schema",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo"),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Headers: []kafka.RecordHeader{{Key: "foo", Value: []byte{1, 0, 0, 0}}},
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, []byte{1, 0, 0, 0}, e[0].Data.(*store.KafkaMessageLog).Headers["foo"].Binary)
			},
		},
		{
			name: "float",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithHeaders(schematest.New("object",
							schematest.WithProperty("foo", schematest.New("number")))),
					),
				),
			),
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager) {
				p := s.Topic("foo").Partition(0)
				wr, err := p.Write(kafka.RecordBatch{
					Records: []*kafka.Record{
						{
							Headers: []kafka.RecordHeader{{Key: "foo", Value: []byte{119, 16, 73, 64}}},
						},
					},
				})
				require.NoError(t, err)
				require.Len(t, wr.Records, 0)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				require.Equal(t, "3.141629934310913", e[0].Data.(*store.KafkaMessageLog).Headers["foo"].Value)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			sm := &events.StoreManager{}
			sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))

			s := store.New(tc.cfg, enginetest.NewEngine(), sm, monitor.NewKafka())
			tc.test(t, s, sm)
		})
	}
}
