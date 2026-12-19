package asyncapi3_test

import (
	"encoding/json"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestChannel_UnmarshalJSON(t *testing.T) {
	testcases := []struct {
		name string
		data string
		test func(t *testing.T, cfg *asyncapi3.Channel, err error)
	}{
		{
			name: "tags",
			data: `{ "tags": [ { "name": "foo", "description": "bar" } ] }`,
			test: func(t *testing.T, cfg *asyncapi3.Channel, err error) {
				require.NoError(t, err)
				require.Len(t, cfg.Tags, 1)
				require.Equal(t, "foo", cfg.Tags[0].Value.Name)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var ch *asyncapi3.Channel
			err := json.Unmarshal([]byte(tc.data), &ch)
			tc.test(t, ch, err)
		})
	}
}

func TestChannel_UnmarshalYAML(t *testing.T) {
	testcases := []struct {
		name string
		data string
		test func(t *testing.T, cfg *asyncapi3.Channel, err error)
	}{
		{
			name: "tags",
			data: `
tags:
  - name: foo
    description: bar
`,
			test: func(t *testing.T, cfg *asyncapi3.Channel, err error) {
				require.NoError(t, err)
				require.Len(t, cfg.Tags, 1)
				require.Equal(t, "foo", cfg.Tags[0].Value.Name)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var ch *asyncapi3.Channel
			err := yaml.Unmarshal([]byte(tc.data), &ch)
			tc.test(t, ch, err)
		})
	}
}

func TestChannel_Marshal(t *testing.T) {
	testcases := []struct {
		name string
		s    *asyncapi3.ChannelRef
		json string
		yaml string
		test func(t *testing.T, json, yaml string, err error)
	}{
		{
			name: "ref",
			s: &asyncapi3.ChannelRef{
				Reference: dynamic.Reference[*asyncapi3.ChannelRef]{
					Ref: "/foo",
				},
			},
			test: func(t *testing.T, json, yaml string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"$ref":"/foo"}`, json)
				require.Equal(t, "$ref: /foo\n", yaml)
			},
		},
		{
			name: "value",
			s: &asyncapi3.ChannelRef{
				Value: &asyncapi3.Channel{
					Description: "foo",
				},
			},
			test: func(t *testing.T, json, yaml string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"description":"foo"}`, json)
				require.Equal(t, "description: foo\n", yaml)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			jb, err := json.Marshal(tc.s)
			if err != nil {
				tc.test(t, "", "", err)
			}
			yb, err := yaml.Marshal(tc.s)
			tc.test(t, string(jb), string(yb), err)
		})
	}
}

func TestChannel_GetMessageByPayload_EmptyEntries(t *testing.T) {
	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info: {title: foo, version: '1.0'}
channels:
  orders:
    messages:
      empty:
      order:
        name: order
operations:
  empty:
  noChannel:
    action: send
  send:
    action: send
    channel:
      $ref: '#/channels/orders'
`), &cfg))
	c := dynamictest.NewConfig(cfg)
	require.NoError(t, cfg.Parse(c, &dynamictest.Reader{}))

	m, err := cfg.Channels["orders"].Value.GetMessageByPayload(nil)
	require.NoError(t, err)
	require.Equal(t, "order", m.Name)
}

func TestChannel_GetMessage(t *testing.T) {
	testcases := []struct {
		name string
		ch   *asyncapi3.Channel
		id   string
		test func(t *testing.T, msg *asyncapi3.Message, err error)
	}{
		{
			name: "found by key",
			ch: asyncapi3test.NewChannel(
				asyncapi3test.WithMessage("orderCreated", asyncapi3test.WithMessageName("created")),
				asyncapi3test.WithMessage("orderDeleted", asyncapi3test.WithMessageName("deleted")),
			),
			id: "orderDeleted",
			test: func(t *testing.T, msg *asyncapi3.Message, err error) {
				require.NoError(t, err)
				require.Equal(t, "deleted", msg.Name)
			},
		},
		{
			name: "unknown id names the address of the channel",
			ch: asyncapi3test.NewChannel(
				asyncapi3test.WithChannelAddress("orders"),
				asyncapi3test.WithChannelName("ordersChannel"),
				asyncapi3test.WithMessage("orderCreated"),
			),
			id: "orderCreatd",
			test: func(t *testing.T, msg *asyncapi3.Message, err error) {
				require.EqualError(t, err, "message 'orderCreatd' not found in channel 'orders'")
				require.Nil(t, msg)
			},
		},
		{
			name: "unknown id names the key of the channel if it has no address",
			ch: asyncapi3test.NewChannel(
				asyncapi3test.WithChannelName("ordersChannel"),
			),
			id: "orderCreated",
			test: func(t *testing.T, msg *asyncapi3.Message, err error) {
				require.EqualError(t, err, "message 'orderCreated' not found in channel 'ordersChannel'")
			},
		},
		{
			name: "message reference without value is not found",
			ch: asyncapi3test.NewChannel(
				asyncapi3test.WithChannelAddress("orders"),
				asyncapi3test.UseMessage("unresolved", &asyncapi3.MessageRef{}),
			),
			id: "unresolved",
			test: func(t *testing.T, msg *asyncapi3.Message, err error) {
				require.EqualError(t, err, "message 'unresolved' not found in channel 'orders'")
			},
		},
		{
			name: "nil entry is not found",
			ch: asyncapi3test.NewChannel(
				asyncapi3test.WithChannelAddress("orders"),
				asyncapi3test.UseMessage("empty", nil),
			),
			id: "empty",
			test: func(t *testing.T, msg *asyncapi3.Message, err error) {
				require.EqualError(t, err, "message 'empty' not found in channel 'orders'")
			},
		},
		{
			name: "message without payload",
			ch: asyncapi3test.NewChannel(
				asyncapi3test.WithMessage("ping"),
			),
			id: "ping",
			test: func(t *testing.T, msg *asyncapi3.Message, err error) {
				require.NoError(t, err)
				require.NotNil(t, msg)
				require.Nil(t, msg.Payload)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			msg, err := tc.ch.GetMessage(tc.id)
			tc.test(t, msg, err)
		})
	}
}

const operationsYaml = `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload:
          type: string
      cancelled:
        payload:
          type: string
operations:
  f-receive-all:
    action: receive
    channel:
      $ref: '#/channels/orders'
  e-send-created:
    action: send
    channel:
      $ref: '#/channels/orders'
    messages:
      - $ref: '#/channels/orders/messages/created'
  d-send-all:
    action: send
    channel:
      $ref: '#/channels/orders'
  c-send-all:
    action: send
    channel:
      $ref: '#/channels/orders'
  b-send-created:
    action: send
    channel:
      $ref: '#/channels/orders'
    messages:
      - $ref: '#/channels/orders/messages/created'
  a-send-all:
    action: send
    channel:
      $ref: '#/channels/orders'
`

func parseOperationsConfig(t *testing.T, s string, unmarshal func([]byte, any) error) *asyncapi3.Config {
	t.Helper()
	var cfg *asyncapi3.Config
	require.NoError(t, unmarshal([]byte(s), &cfg))
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())), &dynamictest.Reader{}))
	return cfg
}

func TestChannel_OperationFor(t *testing.T) {
	asJson := func(t *testing.T) string {
		// keep the order of the operations: re-encode through yaml.Node
		var n yaml.Node
		require.NoError(t, yaml.Unmarshal([]byte(operationsYaml), &n))
		return nodeToJson(t, &n)
	}

	formats := map[string]func(t *testing.T) *asyncapi3.Config{
		"yaml": func(t *testing.T) *asyncapi3.Config {
			return parseOperationsConfig(t, operationsYaml, func(b []byte, v any) error { return yaml.Unmarshal(b, v) })
		},
		"json": func(t *testing.T) *asyncapi3.Config {
			return parseOperationsConfig(t, asJson(t), func(b []byte, v any) error { return json.Unmarshal(b, v) })
		},
	}

	for format, load := range formats {
		t.Run(format, func(t *testing.T) {
			cfg := load(t)
			ch := cfg.Channels["orders"].Value
			created := ch.Messages["created"].Value
			cancelled := ch.Messages["cancelled"].Value

			// send before receive, then document order (names are in reverse alphabetical order)
			require.Same(t, cfg.Operations["e-send-created"].Value, ch.OperationFor(created))
			require.Same(t, cfg.Operations["d-send-all"].Value, ch.OperationFor(cancelled))
			// unknown message: all operations of the channel
			require.Same(t, cfg.Operations["e-send-created"].Value, ch.OperationFor(nil))
		})
	}
}

func nodeToJson(t *testing.T, doc *yaml.Node) string {
	t.Helper()
	var sb strings.Builder
	var write func(n *yaml.Node)
	write = func(n *yaml.Node) {
		switch n.Kind {
		case yaml.DocumentNode:
			write(n.Content[0])
		case yaml.MappingNode:
			sb.WriteString("{")
			for i := 0; i < len(n.Content); i += 2 {
				if i > 0 {
					sb.WriteString(",")
				}
				k, _ := json.Marshal(n.Content[i].Value)
				sb.Write(k)
				sb.WriteString(":")
				write(n.Content[i+1])
			}
			sb.WriteString("}")
		case yaml.SequenceNode:
			sb.WriteString("[")
			for i, c := range n.Content {
				if i > 0 {
					sb.WriteString(",")
				}
				write(c)
			}
			sb.WriteString("]")
		default:
			v, _ := json.Marshal(n.Value)
			sb.Write(v)
		}
	}
	write(doc)
	return sb.String()
}

func TestChannel_OperationFor_Cases(t *testing.T) {
	t.Run("no operation", func(t *testing.T) {
		cfg := parseOperationsConfig(t, `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload:
          type: string
`, func(b []byte, v any) error { return yaml.Unmarshal(b, v) })
		ch := cfg.Channels["orders"].Value
		require.Nil(t, ch.OperationFor(ch.Messages["created"].Value))
		require.Nil(t, ch.OperationFor(nil))
	})

	t.Run("operations of other channels and messages are ignored", func(t *testing.T) {
		cfg := parseOperationsConfig(t, `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload:
          type: string
      cancelled:
        payload:
          type: string
  other:
    messages:
      foo:
        payload:
          type: string
operations:
  other-op:
    action: send
    channel:
      $ref: '#/channels/other'
  cancel-only:
    action: send
    channel:
      $ref: '#/channels/orders'
    messages:
      - $ref: '#/channels/orders/messages/cancelled'
`, func(b []byte, v any) error { return yaml.Unmarshal(b, v) })
		ch := cfg.Channels["orders"].Value
		require.Nil(t, ch.OperationFor(ch.Messages["created"].Value))
		require.Same(t, cfg.Operations["cancel-only"].Value, ch.OperationFor(ch.Messages["cancelled"].Value))
		require.Same(t, cfg.Operations["cancel-only"].Value, ch.OperationFor(nil))
	})

	t.Run("merged configs: file order, then document order", func(t *testing.T) {
		load := func(ops string) *asyncapi3.Config {
			return parseOperationsConfig(t, `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload:
          type: string
operations:
`+ops, func(b []byte, v any) error { return yaml.Unmarshal(b, v) })
		}
		op := func(name string) string {
			return "  " + name + ":\n    action: send\n    channel:\n      $ref: '#/channels/orders'\n"
		}
		base := load(op("z-base"))
		patch1 := load(op("y-patch1-first") + op("x-patch1-second"))
		patch2 := load(op("a-patch2"))

		base.Patch(patch1)
		base.Patch(patch2)

		ch := base.Channels["orders"].Value
		require.Equal(t, "z-base", operationName(base, ch.OperationFor(nil)))

		delete(base.Operations, "z-base")
		require.Equal(t, "y-patch1-first", operationName(base, ch.OperationFor(nil)))

		delete(base.Operations, "y-patch1-first")
		require.Equal(t, "x-patch1-second", operationName(base, ch.OperationFor(nil)))

		delete(base.Operations, "x-patch1-second")
		require.Equal(t, "a-patch2", operationName(base, ch.OperationFor(nil)))
	})
}

func operationName(cfg *asyncapi3.Config, op *asyncapi3.Operation) string {
	for name, ref := range cfg.Operations {
		if ref.Value == op {
			return name
		}
	}
	return ""
}

func TestChannel_OperationFor_MergedMessageFilter(t *testing.T) {
	channels := `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload:
          type: string
      cancelled:
        payload:
          type: string
`
	unmarshal := func(b []byte, v any) error { return yaml.Unmarshal(b, v) }
	base := parseOperationsConfig(t, channels, unmarshal)
	patch := parseOperationsConfig(t, channels+`operations:
  cancel-only:
    action: send
    channel:
      $ref: '#/channels/orders'
    messages:
      - $ref: '#/channels/orders/messages/cancelled'
`, unmarshal)

	base.Patch(patch)

	ch := base.Channels["orders"].Value
	require.Same(t, base.Operations["cancel-only"].Value, ch.OperationFor(ch.Messages["cancelled"].Value))
	require.Nil(t, ch.OperationFor(ch.Messages["created"].Value))
}

// loadAsYamlAndJson parses the document as YAML and as JSON (with the key order of the YAML).
func loadAsYamlAndJson(t *testing.T, doc string) map[string]*asyncapi3.Config {
	t.Helper()
	var n yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(doc), &n))
	return map[string]*asyncapi3.Config{
		"yaml": parseOperationsConfig(t, doc, func(b []byte, v any) error { return yaml.Unmarshal(b, v) }),
		"json": parseOperationsConfig(t, nodeToJson(t, &n), func(b []byte, v any) error { return json.Unmarshal(b, v) }),
	}
}

// Names are in reverse alphabetical order, so the document order is the only thing that
// can explain the result.
func TestChannel_GetMessageByPayload_DocumentOrder(t *testing.T) {
	const header = `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      zeta:
        payload: {type: string}
      alpha:
        payload: {type: string}
`

	testcases := []struct {
		name       string
		doc        string
		expectedId string
	}{
		{
			name:       "no operations: message order",
			doc:        header,
			expectedId: "zeta",
		},
		{
			name: "operation without messages: message order of the channel",
			doc: header + `
operations:
  receive-all:
    action: receive
    channel: {$ref: '#/channels/orders'}
`,
			expectedId: "zeta",
		},
		{
			name: "send before receive",
			doc: header + `
operations:
  receive-zeta:
    action: receive
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/zeta'}]
  send-alpha:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/alpha'}]
`,
			expectedId: "alpha",
		},
		{
			name: "operation order before message order",
			doc: header + `
operations:
  second-in-alphabet:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/alpha'}]
  first-in-alphabet:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/zeta'}]
`,
			expectedId: "alpha",
		},
		{
			name: "messages of the operation in listed order",
			doc: header + `
operations:
  send:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages:
      - $ref: '#/channels/orders/messages/alpha'
      - $ref: '#/channels/orders/messages/zeta'
`,
			expectedId: "alpha",
		},
		{
			name: "order of components.messages does not count",
			doc: `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      zeta: {$ref: '#/components/messages/zeta'}
      alpha: {$ref: '#/components/messages/alpha'}
components:
  messages:
    alpha:
      payload: {type: string}
    zeta:
      payload: {type: string}
`,
			expectedId: "zeta",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for format, cfg := range loadAsYamlAndJson(t, tc.doc) {
				t.Run(format, func(t *testing.T) {
					ch := cfg.Channels["orders"].Value
					// repeated, because map iteration is random
					for i := 0; i < 50; i++ {
						msg, err := ch.GetMessageByPayload("foo")
						require.NoError(t, err)
						require.Equal(t, tc.expectedId, ch.MessageId(msg))
					}
				})
			}
		})
	}
}

func TestChannel_GetMessageByPayload_SkipsMessagesThatDontMatch(t *testing.T) {
	doc := `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      number:
        payload: {type: integer}
      text:
        payload: {type: string}
`
	for format, cfg := range loadAsYamlAndJson(t, doc) {
		t.Run(format, func(t *testing.T) {
			ch := cfg.Channels["orders"].Value
			msg, err := ch.GetMessageByPayload("foo")
			require.NoError(t, err)
			require.Equal(t, "text", ch.MessageId(msg))

			_, err = ch.GetMessageByPayload(true)
			require.ErrorContains(t, err, "message validation failed")
		})
	}
}

func TestChannel_GetMessageByPayload_RawBytes(t *testing.T) {
	doc := `
asyncapi: "3.0.0"
channels:
  readings:
    messages:
      reading:
        contentType: application/json
        payload:
          type: object
          required: [value]
          properties:
            value: {type: integer}
  note:
    messages:
      note:
        contentType: text/plain
        payload: {type: string}
`
	cfg := loadAsYamlAndJson(t, doc)["yaml"]

	t.Run("json", func(t *testing.T) {
		ch := cfg.Channels["readings"].Value
		msg, err := ch.GetMessageByPayload([]byte(`{"value": 12}`))
		require.NoError(t, err)
		require.Equal(t, "reading", ch.MessageId(msg))

		_, err = ch.GetMessageByPayload([]byte(`{"value": "x"}`))
		require.Error(t, err)
		_, err = ch.GetMessageByPayload([]byte(`not json`))
		require.ErrorContains(t, err, "invalid json format")
	})

	t.Run("text", func(t *testing.T) {
		ch := cfg.Channels["note"].Value
		msg, err := ch.GetMessageByPayload([]byte("hello"))
		require.NoError(t, err)
		require.Equal(t, "note", ch.MessageId(msg))
	})
}

func TestChannel_GetMessageByPayload_WithoutPayloadSchema(t *testing.T) {
	cfg := loadAsYamlAndJson(t, `
asyncapi: "3.0.0"
channels:
  empty: {}
  schemaless:
    messages:
      any: {}
`)["yaml"]

	t.Run("channel without messages", func(t *testing.T) {
		msg, err := cfg.Channels["empty"].Value.GetMessageByPayload("foo")
		require.NoError(t, err)
		require.Nil(t, msg)
	})

	t.Run("message without payload accepts everything", func(t *testing.T) {
		ch := cfg.Channels["schemaless"].Value
		msg, err := ch.GetMessageByPayload([]byte("anything"))
		require.NoError(t, err)
		require.Equal(t, "any", ch.MessageId(msg))
	})
}

func TestChannel_MessageId(t *testing.T) {
	cfg := loadAsYamlAndJson(t, operationsYaml)["yaml"]
	ch := cfg.Channels["orders"].Value

	require.Equal(t, "created", ch.MessageId(ch.Messages["created"].Value))
	require.Equal(t, "", ch.MessageId(&asyncapi3.Message{}))
	require.Equal(t, "", ch.MessageId(nil))
}

// AsyncAPI 3.1.0: an omitted operation.messages means all messages of the channel,
// an explicit empty list means the operation has no messages.
func TestChannel_OperationFor_EmptyMessages(t *testing.T) {
	const header = `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload: {type: string}
operations:
`
	testcases := []struct {
		name       string
		operations string
		expected   string // key of the operation, empty if none
	}{
		{
			name: "messages omitted covers all channel messages",
			operations: `
  omitted:
    action: send
    channel: {$ref: '#/channels/orders'}
`,
			expected: "omitted",
		},
		{
			name: "messages empty list covers no message",
			operations: `
  empty:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: []
`,
			expected: "",
		},
		{
			name: "messages empty list is skipped in favor of an operation that covers the message",
			operations: `
  a-empty:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: []
  b-listed:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/created'}]
`,
			expected: "b-listed",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for format, cfg := range loadAsYamlAndJson(t, header+tc.operations) {
				t.Run(format, func(t *testing.T) {
					ch := cfg.Channels["orders"].Value
					op := ch.OperationFor(ch.Messages["created"].Value)
					if tc.expected == "" {
						require.Nil(t, op)
					} else {
						require.Same(t, cfg.Operations[tc.expected].Value, op)
					}
				})
			}
		})
	}
}

func TestChannel_GetMessageByPayload_EmptyOperationMessages(t *testing.T) {
	const header = `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      number:
        payload: {type: integer}
      text:
        payload: {type: string}
operations:
`
	testcases := []struct {
		name       string
		operations string
		value      any
		expectedId string
	}{
		{
			name: "empty list adds no channel messages: only the listed message is a candidate",
			operations: `
  a-none:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: []
  b-number:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/number'}]
`,
			value:      "foo", // would match "text" if the empty list were treated as all messages
			expectedId: "",
		},
		{
			name: "omitted list adds all channel messages",
			operations: `
  a-all:
    action: send
    channel: {$ref: '#/channels/orders'}
  b-number:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: [{$ref: '#/channels/orders/messages/number'}]
`,
			value:      "foo",
			expectedId: "text",
		},
		{
			name: "only empty lists: falls back to the channel messages",
			operations: `
  none:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: []
`,
			value:      "foo",
			expectedId: "text",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for format, cfg := range loadAsYamlAndJson(t, header+tc.operations) {
				t.Run(format, func(t *testing.T) {
					ch := cfg.Channels["orders"].Value
					msg, err := ch.GetMessageByPayload(tc.value)
					if tc.expectedId == "" {
						require.Error(t, err)
						require.Nil(t, msg)
						return
					}
					require.NoError(t, err)
					require.Equal(t, tc.expectedId, ch.MessageId(msg))
				})
			}
		})
	}
}

// An unknown message (nil) matches every operation of the channel, so bindings of an
// operation with messages: [] still apply (MQTT qos/retain for unknown messages).
func TestChannel_OperationFor_UnknownMessageMatchesEmptyMessagesOperation(t *testing.T) {
	const doc = `
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      created:
        payload: {type: string}
operations:
  empty:
    action: send
    channel: {$ref: '#/channels/orders'}
    messages: []
`
	for format, cfg := range loadAsYamlAndJson(t, doc) {
		t.Run(format, func(t *testing.T) {
			ch := cfg.Channels["orders"].Value
			require.Same(t, cfg.Operations["empty"].Value, ch.OperationFor(nil))
		})
	}
}

func TestConfig_MatchChannel(t *testing.T) {
	const doc = `
asyncapi: "3.0.0"
servers:
  ws:
    host: localhost:8080
    protocol: ws
  broker:
    host: localhost:9092
    protocol: kafka
channels:
  zRoom:
    address: /rooms/{room}
    parameters:
      room: {}
  aRoom:
    address: /rooms/{name}
    parameters:
      name: {}
  lobby:
    address: /rooms/lobby
  keyOnly: {}
  orders:
    address: /orders
    servers:
      - $ref: '#/servers/broker'
`
	cfg := loadAsYamlAndJson(t, doc)["yaml"]

	testcases := []struct {
		name     string
		path     string
		protocol string
		channel  string // key of the expected channel, empty if none
		params   map[string]string
	}{
		{name: "literal wins over parameterized", path: "/rooms/lobby", protocol: "ws", channel: "lobby"},
		{name: "parameters are extracted", path: "/rooms/room1", protocol: "ws", channel: "aRoom", params: map[string]string{"name": "room1"}},
		{name: "channel without address is served at its key", path: "keyOnly", protocol: "ws", channel: "keyOnly"},
		{name: "no match", path: "/unknown", protocol: "ws"},
		{name: "channel of another protocol is not available", path: "/orders", protocol: "ws"},
		{name: "channel is available for its protocol", path: "/orders", protocol: "kafka", channel: "orders"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			// parameterized channels are matched in a fixed order, not in map order
			for i := 0; i < 20; i++ {
				ch, params, ok := cfg.MatchChannel(tc.path, tc.protocol)
				if tc.channel == "" {
					require.False(t, ok)
					require.Nil(t, ch)
					return
				}
				require.True(t, ok)
				require.Same(t, cfg.Channels[tc.channel].Value, ch)
				require.Equal(t, tc.params, params)
			}
		})
	}
}

func TestChannel_MessageCandidates(t *testing.T) {
	const header = `
asyncapi: "3.0.0"
channels:
  room:
    messages:
      zeta:
        payload: {type: string}
      alpha:
        payload: {type: integer}
      beta:
        payload: {type: boolean}
`

	type candidate struct{ operation, message string }

	testcases := []struct {
		name       string
		operations string
		action     string
		expected   []candidate
	}{
		{
			name: "operation lists its messages",
			operations: `
operations:
  onSay:
    action: receive
    channel: {$ref: '#/channels/room'}
    messages: [{$ref: '#/channels/room/messages/alpha'}]
`,
			action:   "receive",
			expected: []candidate{{"onSay", "alpha"}},
		},
		{
			name: "only operations with the action count",
			operations: `
operations:
  sendIt:
    action: send
    channel: {$ref: '#/channels/room'}
    messages: [{$ref: '#/channels/room/messages/zeta'}]
  onSay:
    action: receive
    channel: {$ref: '#/channels/room'}
    messages: [{$ref: '#/channels/room/messages/alpha'}]
`,
			action:   "send",
			expected: []candidate{{"sendIt", "zeta"}},
		},
		{
			name: "operations and messages in document order",
			operations: `
operations:
  second:
    action: send
    channel: {$ref: '#/channels/room'}
    messages: [{$ref: '#/channels/room/messages/zeta'}, {$ref: '#/channels/room/messages/alpha'}]
  first:
    action: send
    channel: {$ref: '#/channels/room'}
    messages: [{$ref: '#/channels/room/messages/beta'}]
`,
			action:   "send",
			expected: []candidate{{"second", "zeta"}, {"second", "alpha"}, {"first", "beta"}},
		},
		{
			name: "operation without messages covers all channel messages",
			operations: `
operations:
  sendAll:
    action: send
    channel: {$ref: '#/channels/room'}
`,
			action:   "send",
			expected: []candidate{{"sendAll", "zeta"}, {"sendAll", "alpha"}, {"sendAll", "beta"}},
		},
		{
			name: "operation with an empty message list has no candidates",
			operations: `
operations:
  sendNone:
    action: send
    channel: {$ref: '#/channels/room'}
    messages: []
`,
			action:   "send",
			expected: nil,
		},
		{
			name: "no operation for the action",
			operations: `
operations:
  onSay:
    action: receive
    channel: {$ref: '#/channels/room'}
`,
			action:   "send",
			expected: nil,
		},
		{
			name:     "channel without operations falls back to all messages",
			action:   "receive",
			expected: []candidate{{"", "zeta"}, {"", "alpha"}, {"", "beta"}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for format, cfg := range loadAsYamlAndJson(t, header+tc.operations) {
				t.Run(format, func(t *testing.T) {
					ch := cfg.Channels["room"].Value
					var actual []candidate
					for _, c := range ch.MessageCandidates(tc.action) {
						require.Same(t, ch.Messages[c.MessageId].Value, c.Message)
						actual = append(actual, candidate{c.Operation, c.MessageId})
					}
					require.Equal(t, tc.expected, actual)
				})
			}
		})
	}
}
