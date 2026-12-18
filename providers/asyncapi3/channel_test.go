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
