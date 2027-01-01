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
	avro "mokapi/schema/avro/schema"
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
				require.Equal(t, "1 validation error:\n\t- /: invalid type, expected string but got number (type)", wr.Records[0].BatchIndexErrorMessage)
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
			name: "schemaId in payload and no value",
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
							Key: kafka.NewBytes([]byte("key-foo")),
						},
					},
				})
				require.NoError(t, err)
				require.Equal(t, kafka.InvalidRecord, wr.ErrorCode)
				require.Equal(t, "invalid json format: unexpected end of JSON input", wr.ErrorMessage)

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				l := e[0].Data.(*store.KafkaMessageLog)
				require.Equal(t, wr.ErrorMessage, l.Error)
				require.Equal(t, 0, l.SchemaId)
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
				require.Equal(t, "invalid header: 1 validation error:\n\t- /: integer 64 is less than minimum value of 100 (minimum)", wr.Records[0].BatchIndexErrorMessage)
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
				require.Equal(t, "1 validation error:\n\t- /: required properties are missing: bar (required)", wr.Records[0].BatchIndexErrorMessage)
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

func TestValidation_Violations(t *testing.T) {
	root := ""
	headers := asyncapi3test.WithHeaders(schematest.New("object",
		schematest.WithProperty("foo", schematest.New("integer")),
		schematest.WithProperty("bar", schematest.New("integer")),
		schematest.WithRequired("foo"),
	))
	header := func(key string, value ...byte) kafka.RecordHeader {
		return kafka.RecordHeader{Key: key, Value: value}
	}

	testcases := []struct {
		name    string
		message []asyncapi3test.MessageOptions
		record  *kafka.Record
		error   string
		// violations without their messages if these come from a library
		violations []events.ValidationError
	}{
		{
			name: "value has no location",
			message: []asyncapi3test.MessageOptions{
				asyncapi3test.WithContentType("application/json"),
				asyncapi3test.WithPayload(schematest.New("object", schematest.WithProperty("price", schematest.New("number")))),
			},
			record: &kafka.Record{Value: kafka.NewBytes([]byte(`{"price":"1"}`))},
			error:  "1 validation error:\n\t- /price: invalid type, expected number but got string (type)",
			violations: []events.ValidationError{{
				Path: new("/price"), Keyword: "type", Message: "invalid type, expected number but got string",
			}},
		},
		{
			name: "value is malformed JSON",
			message: []asyncapi3test.MessageOptions{
				asyncapi3test.WithContentType("application/json"),
				asyncapi3test.WithPayload(schematest.New("string")),
			},
			record: &kafka.Record{Value: kafka.NewBytes([]byte(`hello`))},
			error:  "invalid json format: invalid character 'h' looking for beginning of value",
			violations: []events.ValidationError{{
				Message: "invalid json format: invalid character 'h' looking for beginning of value",
			}},
		},
		{
			name: "Avro value",
			message: []asyncapi3test.MessageOptions{
				asyncapi3test.WithContentType("avro/binary"),
				asyncapi3test.WithPayloadMulti("application/vnd.apache.avro;version=1.9.0",
					&asyncapi3.AvroRef{Schema: &avro.Schema{Type: []any{"string"}}}),
			},
			record:     &kafka.Record{Value: kafka.NewBytes([]byte{0x10})},
			violations: []events.ValidationError{{}},
		},
		{
			name:    "key",
			message: []asyncapi3test.MessageOptions{asyncapi3test.WithKey(schematest.New("integer"))},
			record:  &kafka.Record{Key: kafka.NewBytes([]byte(`foo`))},
			error:   "invalid key: 1 validation error:\n\t- /: invalid type, expected integer but got string (type)",
			violations: []events.ValidationError{{
				Location: "message.key", Path: &root, Keyword: "type", Message: "invalid type, expected integer but got string",
			}},
		},
		{
			name:    "header value",
			message: []asyncapi3test.MessageOptions{headers},
			record:  &kafka.Record{Headers: []kafka.RecordHeader{header("foo", 1), header("bar", 1, 2, 3)}},
			error:   "invalid header: invalid header bar: expected integer got: [1 2 3]",
			violations: []events.ValidationError{{
				Location: "message.header.bar", Message: "invalid header bar: expected integer got: [1 2 3]",
			}},
		},
		{
			name: "header violates schema",
			message: []asyncapi3test.MessageOptions{asyncapi3test.WithHeaders(schematest.New("object",
				schematest.WithProperty("foo", schematest.New("integer", schematest.WithMinimum(100)))))},
			record: &kafka.Record{Headers: []kafka.RecordHeader{header("foo", 64)}},
			error:  "invalid header: 1 validation error:\n\t- /: integer 64 is less than minimum value of 100 (minimum)",
			violations: []events.ValidationError{{
				Location: "message.header.foo", Path: &root, Keyword: "minimum", Message: "integer 64 is less than minimum value of 100",
			}},
		},
		{
			name:    "required header is missing",
			message: []asyncapi3test.MessageOptions{headers},
			record:  &kafka.Record{},
			error:   "invalid header: required property 'foo' is missing in header",
			violations: []events.ValidationError{{
				Location: "message.header.foo", Message: "required property 'foo' is missing in header",
			}},
		},
		{
			name: "header not allowed",
			message: []asyncapi3test.MessageOptions{asyncapi3test.WithHeaders(schematest.New("object",
				schematest.WithProperty("foo", schematest.New("integer")),
				schematest.WithFreeForm(false),
			))},
			record: &kafka.Record{Headers: []kafka.RecordHeader{header("foo", 1), header("b", 1), header("a", 1)}},
			error:  "invalid header: additional headers not allowed: [b a]",
			violations: []events.ValidationError{{
				Location: "message.header.b", Message: "additional headers not allowed: [b a]",
			}},
		},
		{
			name: "header sent twice",
			message: []asyncapi3test.MessageOptions{asyncapi3test.WithHeaders(schematest.New("object",
				schematest.WithProperty("foo", schematest.New("integer")),
				schematest.WithFreeForm(false),
			))},
			record: &kafka.Record{Headers: []kafka.RecordHeader{header("foo", 1), header("foo", 2)}},
			error:  "invalid header: additional headers not allowed: []",
			violations: []events.ValidationError{{
				Location: "message.header", Message: "additional headers not allowed: []",
			}},
		},
		{
			name: "Avro header",
			message: []asyncapi3test.MessageOptions{func(m *asyncapi3.Message) {
				m.Headers = &asyncapi3.SchemaRef{Value: &asyncapi3.AvroRef{Schema: &avro.Schema{
					Type:   []any{"record"},
					Fields: []*avro.Schema{{Name: "foo", Type: []any{"string"}}},
				}}}
			}},
			record:     &kafka.Record{Headers: []kafka.RecordHeader{header("foo", 0x10)}},
			violations: []events.ValidationError{{Location: "message.header.foo"}},
		},
		{
			name: "schema id can't be read",
			message: []asyncapi3test.MessageOptions{
				asyncapi3test.WithKafkaMessageBinding(asyncapi3.KafkaMessageBinding{SchemaIdLocation: "payload"}),
			},
			record: &kafka.Record{Value: kafka.NewBytes([]byte{0})},
			error:  "read schemaId failed: EOF",
		},
		{
			name: "schema id is incomplete",
			message: []asyncapi3test.MessageOptions{
				asyncapi3test.WithKafkaMessageBinding(asyncapi3.KafkaMessageBinding{SchemaIdLocation: "payload"}),
			},
			record: &kafka.Record{Value: kafka.NewBytes([]byte{0, 0, 0})},
			error:  "read schemaId failed; expected 4 bytes but read 2 bytes",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			sm := &events.StoreManager{}
			sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))
			s := store.New(asyncapi3test.NewConfig(
				asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("foo", tc.message...)),
			), enginetest.NewEngine(), sm, monitor.NewKafka())

			wr, err := s.Topic("foo").Partition(0).Write(kafka.RecordBatch{Records: []*kafka.Record{tc.record}})

			require.NoError(t, err)
			require.Equal(t, kafka.InvalidRecord, wr.ErrorCode)
			e := sm.GetEvents(events.NewTraits())
			require.Len(t, e, 1)
			l := e[0].Data.(*store.KafkaMessageLog)
			require.Equal(t, wr.ErrorMessage, l.Error)
			if tc.error != "" {
				require.Equal(t, tc.error, l.Error)
			} else if len(tc.violations) > 0 {
				// the message comes from the Avro parser
				require.NotEmpty(t, l.ValidationErrors)
				tc.violations[0].Message = l.ValidationErrors[0].Message
				require.Contains(t, l.Error, tc.violations[0].Message)
			}
			require.Equal(t, tc.violations, l.ValidationErrors)
		})
	}
}

func TestValidation_NoValueWithSchemaIdInPayload(t *testing.T) {
	testcases := []struct {
		name    string
		channel []asyncapi3test.ChannelOptions
	}{
		{
			name: "value validation disabled",
			channel: []asyncapi3test.ChannelOptions{
				asyncapi3test.WithMessage("foo",
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKafkaMessageBinding(asyncapi3.KafkaMessageBinding{SchemaIdLocation: "payload"}),
				),
				asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 1, ValueSchemaValidation: new(false)}),
			},
		},
		{
			name: "no payload schema",
			channel: []asyncapi3test.ChannelOptions{
				asyncapi3test.WithMessage("foo",
					asyncapi3test.WithKafkaMessageBinding(asyncapi3.KafkaMessageBinding{SchemaIdLocation: "payload"}),
				),
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			sm := &events.StoreManager{}
			sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))
			s := store.New(asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo", tc.channel...)),
				enginetest.NewEngine(), sm, monitor.NewKafka())
			defer s.Close()

			wr, err := s.Topic("foo").Partition(0).Write(kafka.RecordBatch{
				Records: []*kafka.Record{{Key: kafka.NewBytes([]byte("key-foo"))}},
			})

			require.NoError(t, err)
			require.Equal(t, kafka.None, wr.ErrorCode)
			require.Equal(t, int64(1), s.Topic("foo").Partition(0).Offset())
			e := sm.GetEvents(events.NewTraits())
			require.Len(t, e, 1)
			require.Equal(t, 0, e[0].Data.(*store.KafkaMessageLog).SchemaId)
		})
	}
}

// the messages of a channel have no order, the reason of a rejected record has to be stable anyway
func TestValidation_SameReasonForSameRecord(t *testing.T) {
	cfg := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
		asyncapi3test.WithMessage("a", asyncapi3test.WithContentType("application/json"), asyncapi3test.WithPayload(schematest.New("string"))),
		asyncapi3test.WithMessage("b", asyncapi3test.WithContentType("application/json"), asyncapi3test.WithPayload(schematest.New("boolean"))),
	))

	for range 20 {
		s := store.New(cfg, enginetest.NewEngine(), &events.StoreManager{}, monitor.NewKafka())

		wr, err := s.Topic("foo").Partition(0).Write(kafka.RecordBatch{Records: []*kafka.Record{{Value: kafka.NewBytes([]byte("12"))}}})

		require.NoError(t, err)
		require.Equal(t, "1 validation error:\n\t- /: invalid type, expected boolean but got number (type)", wr.ErrorMessage)
	}
}
