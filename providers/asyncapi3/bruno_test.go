package asyncapi3_test

import (
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/export/bruno"
	"mokapi/providers/asyncapi3"
	"mokapi/schema/json/generator"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// exportBruno parses the AsyncAPI document and returns the exported collection as YAML,
// the way a user sees it.
func exportBruno(t *testing.T, spec, baseUrl string) string {
	t.Helper()
	generator.Seed(1234567)

	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(spec), &cfg))
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())), &dynamictest.Reader{}))

	c, err := cfg.ExportBruno(asyncapi3.BrunoExportOptions{BaseUrl: baseUrl})
	require.NoError(t, err)

	b, err := yaml.Marshal(c)
	require.NoError(t, err)
	return string(b)
}

func TestConfig_ExportBruno_Info(t *testing.T) {
	t.Run("info and contact", func(t *testing.T) {
		s := exportBruno(t, `asyncapi: 3.0.0
info:
  title: WebSocket Chat API
  version: 1.0.0
  description: Chat for everyone
  contact:
    name: Support
    email: support@foo.bar
    url: https://foo.bar
`, "localhost")

		require.Equal(t, `opencollection: 1.0.0
info:
    name: WebSocket Chat API
    summary: Chat for everyone
    version: 1.0.0
    authors:
        - name: Support
          email: support@foo.bar
          url: https://foo.bar
bundled: true
`, s)
	})
}

func TestConfig_ExportBruno_Environments(t *testing.T) {
	testcases := []struct {
		name     string
		servers  string
		baseUrl  string
		expected string
	}{
		{
			name:    "only ws and wss servers, title first, slugged",
			baseUrl: "localhost",
			servers: `
  local:
    host: localhost:8000
    protocol: ws
    title: Local Chat
  secure:
    host: chat.example.com
    protocol: WSS
    description: Production
  broker:
    host: localhost:9092
    protocol: kafka
`,
			expected: `config:
    environments:
        - name: local-chat
          variables:
            - name: baseUrl
              value: ws://localhost:8000
        - name: production
          description: Production
          variables:
            - name: baseUrl
              value: wss://chat.example.com
request:
    variables:
        - name: baseUrl
          value: ws://localhost:8000
`,
		},
		{
			name:    "name is derived from url",
			baseUrl: "localhost",
			servers: `
  local:
    host: localhost:8000
    protocol: ws
`,
			expected: `config:
    environments:
        - name: localhost-8000
          variables:
            - name: baseUrl
              value: ws://localhost:8000
request:
    variables:
        - name: baseUrl
          value: ws://localhost:8000
`,
		},
		{
			name:    "pathname is appended",
			baseUrl: "localhost",
			servers: `
  local:
    host: localhost:8000
    pathname: /v1
    protocol: ws
    title: Local
`,
			expected: `config:
    environments:
        - name: local
          variables:
            - name: baseUrl
              value: ws://localhost:8000/v1
request:
    variables:
        - name: baseUrl
          value: ws://localhost:8000/v1
`,
		},
		{
			name:    "host without hostname is completed with base url, port is kept",
			baseUrl: "foo.bar:3000",
			servers: `
  default:
    host: ':80'
    protocol: ws
    title: Default
  other:
    host: ':8080'
    protocol: ws
    title: Other
`,
			expected: `config:
    environments:
        - name: default
          variables:
            - name: baseUrl
              value: ws://foo.bar:80
        - name: other
          variables:
            - name: baseUrl
              value: ws://foo.bar:8080
request:
    variables:
        - name: baseUrl
          value: ws://foo.bar:80
`,
		},
		{
			name:    "no ws server",
			baseUrl: "localhost",
			servers: `
  broker:
    host: localhost:9092
    protocol: kafka
`,
			expected: ``,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := exportBruno(t, `asyncapi: 3.0.0
info:
  title: foo
servers:`+tc.servers, tc.baseUrl)

			require.Equal(t, `opencollection: 1.0.0
info:
    name: foo
`+tc.expected+`bundled: true
`, s)
		})
	}
}

func TestConfig_ExportBruno_NoServers(t *testing.T) {
	s := exportBruno(t, `asyncapi: 3.0.0
info:
  title: foo
`, "localhost")
	require.NotContains(t, s, "config:")
	require.NotContains(t, s, "request:")
}

func TestConfig_ExportBruno_Channels(t *testing.T) {
	testcases := []struct {
		name     string
		channels string
		expected string
	}{
		{
			name: "channels are sorted by key, name is title, key",
			channels: `
  b:
    address: /b
  a:
    title: First
    address: /a
`,
			expected: `items:
    - info:
        name: First
        type: websocket
        seq: 1
      websocket:
        url: '{{baseUrl}}/a'
    - info:
        name: b
        type: websocket
        seq: 2
      websocket:
        url: '{{baseUrl}}/b'
`,
		},
		{
			name: "channel without address and channel of other protocol are skipped",
			channels: `
  noAddress:
    title: No address
  kafkaTopic:
    address: orders
    servers:
      - $ref: '#/servers/broker'
  chat:
    address: /chat
    servers:
      - $ref: '#/servers/local'
`,
			expected: `items:
    - info:
        name: chat
        type: websocket
        seq: 1
      websocket:
        url: '{{baseUrl}}/chat'
`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := exportBruno(t, `asyncapi: 3.0.0
info:
  title: foo
servers:
  local:
    host: localhost:8000
    protocol: ws
    title: Local
  broker:
    host: localhost:9092
    protocol: kafka
channels:`+tc.channels, "localhost")

			require.Contains(t, s, tc.expected)
		})
	}
}

func TestConfig_ExportBruno_Parameters(t *testing.T) {
	testcases := []struct {
		name       string
		address    string
		parameters string
		expected   string
	}{
		{
			name:       "example",
			address:    "/chats/{roomId}",
			parameters: "roomId: { examples: [general, random], default: other, enum: [x] }",
			expected:   "{{baseUrl}}/chats/general",
		},
		{
			name:       "default",
			address:    "/chats/{roomId}",
			parameters: "roomId: { default: other, enum: [x] }",
			expected:   "{{baseUrl}}/chats/other",
		},
		{
			name:       "enum",
			address:    "/chats/{roomId}",
			parameters: "roomId: { enum: [x, y] }",
			expected:   "{{baseUrl}}/chats/x",
		},
		{
			name:       "placeholder is kept",
			address:    "/chats/{roomId}",
			parameters: "roomId: { description: the room }",
			expected:   "{{baseUrl}}/chats/{roomId}",
		},
		{
			name:       "parameter not defined",
			address:    "/chats/{roomId}/users/{userId}",
			parameters: "roomId: { examples: [general] }",
			expected:   "{{baseUrl}}/chats/general/users/{userId}",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := exportBruno(t, `asyncapi: 3.0.0
info:
  title: foo
channels:
  chat:
    address: '`+tc.address+`'
    parameters:
      `+tc.parameters+`
`, "localhost")

			require.Contains(t, s, "url: '"+tc.expected+"'")
		})
	}
}

func TestConfig_ExportBruno_QueryAndHeaders(t *testing.T) {
	testcases := []struct {
		name     string
		bindings string
		expected string
	}{
		{
			name: "examples in order",
			bindings: `
        query:
          type: object
          properties:
            token: { type: string, examples: [abc] }
            lang: { type: string, examples: [en] }
        headers:
          type: object
          properties:
            X-Client: { type: string, examples: [bruno] }`,
			expected: `      websocket:
        url: '{{baseUrl}}/chat?token=abc&lang=en'
        headers:
            - name: X-Client
              value: bruno
`,
		},
		{
			name: "generated value",
			bindings: `
        query:
          type: object
          properties:
            limit: { type: integer, minimum: 5, maximum: 5 }
        headers:
          type: object
          properties:
            X-Count: { type: integer, minimum: 7, maximum: 7 }`,
			expected: `      websocket:
        url: '{{baseUrl}}/chat?limit=5'
        headers:
            - name: X-Count
              value: "7"
`,
		},
		{
			name: "array value is joined and escaped",
			bindings: `
        query:
          type: object
          properties:
            tags: { type: array, items: { type: string, enum: ['a b'] }, minItems: 2, maxItems: 2 }
            'user name': { type: string, examples: ['a&b'] }`,
			expected: `url: '{{baseUrl}}/chat?tags=a+b%2Ca+b&user+name=a%26b'`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := exportBruno(t, `asyncapi: 3.0.0
info:
  title: foo
channels:
  chat:
    address: /chat
    bindings:
      ws:`+tc.bindings+`
`, "localhost")

			require.Contains(t, s, tc.expected)
		})
	}
}

// messagesOf returns the exported message variants of the only channel as "title:selected:type:data".
func messagesOf(t *testing.T, spec string) []string {
	t.Helper()
	generator.Seed(1234567)

	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(spec), &cfg))
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())), &dynamictest.Reader{}))

	c, err := cfg.ExportBruno(asyncapi3.BrunoExportOptions{BaseUrl: "localhost"})
	require.NoError(t, err)
	require.Len(t, c.Items, 1)

	var result []string
	for _, m := range c.Items[0].(bruno.WebSocketItem).WebSocket.Message {
		result = append(result, fmt.Sprintf("%s:%v:%s:%s", m.Title, m.Selected, m.Message.Type, m.Message.Data))
	}
	return result
}

func TestConfig_ExportBruno_Messages(t *testing.T) {
	const channel = `asyncapi: 3.0.0
info:
  title: foo
channels:
  chat:
    address: /chat
    messages:
      a: { title: A, payload: { type: string, examples: [one] } }
      b: { name: nameB, payload: { type: string, examples: [two] } }
      c: { payload: { type: string, examples: [three] } }
`
	testcases := []struct {
		name       string
		operations string
		extra      string
		expected   []string
	}{
		{
			name: "operation with listed messages in list order",
			operations: `
operations:
  op:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/channels/chat/messages/c'
      - $ref: '#/channels/chat/messages/a'
`,
			expected: []string{"c:true:json:\"three\"", "A:false:json:\"one\""},
		},
		{
			name: "operation without messages uses all channel messages sorted by key",
			operations: `
operations:
  op:
    action: receive
    channel: { $ref: '#/channels/chat' }
`,
			expected: []string{"A:true:json:\"one\"", "nameB:false:json:\"two\"", "c:false:json:\"three\""},
		},
		{
			name: "operation with empty messages list contributes no message",
			operations: `
operations:
  op:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages: []
`,
			expected: nil,
		},
		{
			name: "operation with empty messages list next to one with omitted messages",
			operations: `
operations:
  a-none:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages: []
  b-listed:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/channels/chat/messages/c'
`,
			expected: []string{"c:true:json:\"three\""},
		},
		{
			name: "two receive operations sorted by key, message used twice appears once",
			operations: `
operations:
  second:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/channels/chat/messages/c'
      - $ref: '#/channels/chat/messages/a'
  first:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/channels/chat/messages/a'
`,
			expected: []string{"A:true:json:\"one\"", "c:false:json:\"three\""},
		},
		{
			name: "send operation is ignored",
			operations: `
operations:
  notify:
    action: send
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/channels/chat/messages/c'
  op:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/channels/chat/messages/a'
`,
			expected: []string{"A:true:json:\"one\""},
		},
		{
			name: "only send operation gets no message",
			operations: `
operations:
  notify:
    action: send
    channel: { $ref: '#/channels/chat' }
`,
			expected: nil,
		},
		{
			name:       "no operation uses all channel messages sorted by key",
			operations: ``,
			expected:   []string{"A:true:json:\"one\"", "nameB:false:json:\"two\"", "c:false:json:\"three\""},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, messagesOf(t, channel+tc.operations))
		})
	}
}

func TestConfig_ExportBruno_MessageFromComponents(t *testing.T) {
	require.Equal(t, []string{"Component:true:json:\"x\"", "Titled:false:json:\"y\""}, messagesOf(t, `asyncapi: 3.0.0
info:
  title: foo
channels:
  chat:
    address: /chat
operations:
  op:
    action: receive
    channel: { $ref: '#/channels/chat' }
    messages:
      - $ref: '#/components/messages/Component'
      - $ref: '#/components/messages/Other'
components:
  messages:
    Component:
      payload: { type: string, examples: [x] }
    Other:
      title: Titled
      payload: { type: string, examples: [y] }
`))
}

func TestConfig_ExportBruno_Payload(t *testing.T) {
	testcases := []struct {
		name     string
		message  string
		defaults string
		expected []string
	}{
		{
			name: "examples payload from yaml",
			message: `
        title: Msg
        payload: { type: object, properties: { text: { type: string } } }
        examples:
          - name: first
            payload:
              text: hello
          - payload:
              text: other
`,
			expected: []string{`Msg:true:json:{"text":"hello"}`},
		},
		{
			name: "string example is used as is",
			message: `
        title: Msg
        contentType: text/plain
        payload: { type: string }
        examples:
          - payload: hello
`,
			expected: []string{`Msg:true:text:hello`},
		},
		{
			name: "example without payload falls back to generated data",
			message: `
        title: Msg
        payload: { type: integer, minimum: 3, maximum: 3 }
        examples:
          - name: no payload
`,
			expected: []string{`Msg:true:json:3`},
		},
		{
			name: "generated json",
			message: `
        title: Msg
        payload:
          type: object
          required: [id]
          properties:
            id: { type: integer, minimum: 4, maximum: 4 }
`,
			expected: []string{`Msg:true:json:{"id":4}`},
		},
		{
			name: "generated xml",
			message: `
        title: Msg
        contentType: application/xml
        payload:
          type: object
          xml: { name: item }
          required: [id]
          properties:
            id: { type: integer, minimum: 4, maximum: 4 }
`,
			expected: []string{"Msg:true:xml:<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<data><id>4</id></data>"},
		},
		{
			name: "text plain",
			message: `
        title: Msg
        contentType: text/plain
        payload: { type: string, enum: [hello] }
`,
			expected: []string{`Msg:true:text:hello`},
		},
		{
			name:     "default content type of the document",
			defaults: "defaultContentType: application/xml\n",
			message: `
        title: Msg
        payload:
          type: object
          xml: { name: item }
          required: [id]
          properties:
            id: { type: integer, minimum: 4, maximum: 4 }
`,
			expected: []string{"Msg:true:xml:<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<data><id>4</id></data>"},
		},
		{
			name: "json content type with suffix",
			message: `
        title: Msg
        contentType: application/vnd.api+json
        payload: { type: integer, minimum: 3, maximum: 3 }
`,
			expected: []string{`Msg:true:json:3`},
		},
		{
			name: "avro schema",
			message: `
        title: Msg
        payload:
          schemaFormat: application/vnd.apache.avro;version=1.9.0
          schema:
            type: record
            name: User
            fields:
              - name: kind
                type:
                  type: enum
                  name: Kind
                  symbols: [A]
`,
			expected: []string{`Msg:true:json:{"kind":"A"}`},
		},
		{
			name: "openapi schema",
			message: `
        title: Msg
        payload:
          schemaFormat: application/vnd.oai.openapi;version=3.0.0
          schema: { type: integer, minimum: 3, maximum: 3 }
`,
			expected: []string{`Msg:true:json:3`},
		},
		{
			name: "binary content type is skipped",
			message: `
        title: Msg
        contentType: application/octet-stream
        payload: { type: string }
`,
			expected: nil,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got := messagesOf(t, `asyncapi: 3.0.0
info:
  title: foo
`+tc.defaults+`channels:
  chat:
    address: /chat
    messages:
      msg:`+tc.message)

			require.Equal(t, tc.expected, got)
		})
	}
}
