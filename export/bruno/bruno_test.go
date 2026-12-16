package bruno

import (
	"mokapi/version"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestBruno_MarshalYAML(t *testing.T) {
	testcases := []struct {
		name string
		c    Collection
		test func(t *testing.T, s string, err error)
	}{
		{
			name: "empty",
			c:    Collection{Version: &version.Version{Major: 1}},
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `opencollection: 1.0.0
bundled: false
`, s)
			},
		},
		{
			name: "with info",
			c: Collection{
				Version: &version.Version{Major: 1},
				Info: Info{
					Name:    "name",
					Summary: "summary",
					Version: "1.0",
				},
			},
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `opencollection: 1.0.0
info:
    name: name
    summary: summary
    version: "1.0"
bundled: false
`, s)
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := yaml.Marshal(tc.c)
			tc.test(t, string(b), err)
		})
	}
}

func TestWebSocketItem_MarshalYAML(t *testing.T) {
	testcases := []struct {
		name     string
		item     WebSocketItem
		expected string
	}{
		{
			name: "without message",
			item: WebSocketItem{
				Info:      &WebSocketInfo{Name: "chat", Type: "websocket", Sequence: 1},
				WebSocket: &WebSocketDetail{Url: "{{baseUrl}}/chat"},
			},
			expected: `info:
    name: chat
    type: websocket
    seq: 1
websocket:
    url: '{{baseUrl}}/chat'
`,
		},
		{
			name: "one message variant with header",
			item: WebSocketItem{
				Info: &WebSocketInfo{Name: "chat", Type: "websocket", Sequence: 1},
				WebSocket: &WebSocketDetail{
					Url:     "{{baseUrl}}/chat?token=abc",
					Headers: []HttpRequestHeader{{Name: "X-Client", Value: "bruno"}},
					Message: []WebSocketMessageVariant{
						{Title: "Chat message", Selected: true, Message: WebSocketMessage{Type: "json", Data: `{"text":"hi"}`}},
					},
				},
			},
			expected: `info:
    name: chat
    type: websocket
    seq: 1
websocket:
    url: '{{baseUrl}}/chat?token=abc'
    headers:
        - name: X-Client
          value: bruno
    message:
        - title: Chat message
          selected: true
          message:
            type: json
            data: '{"text":"hi"}'
`,
		},
		{
			name: "two message variants",
			item: WebSocketItem{
				Info: &WebSocketInfo{Name: "chat", Type: "websocket", Sequence: 2},
				WebSocket: &WebSocketDetail{
					Url: "{{baseUrl}}/chat",
					Message: []WebSocketMessageVariant{
						{Title: "a", Selected: true, Message: WebSocketMessage{Type: "text", Data: "hello"}},
						{Title: "b", Message: WebSocketMessage{Type: "xml", Data: "<a/>"}},
					},
				},
			},
			expected: `info:
    name: chat
    type: websocket
    seq: 2
websocket:
    url: '{{baseUrl}}/chat'
    message:
        - title: a
          selected: true
          message:
            type: text
            data: hello
        - title: b
          selected: false
          message:
            type: xml
            data: <a/>
`,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := yaml.Marshal(tc.item)
			require.NoError(t, err)
			require.Equal(t, tc.expected, string(b))
		})
	}
}

func TestMessageType(t *testing.T) {
	testcases := []struct {
		contentType string
		expected    string
	}{
		{"application/json", "json"},
		{"application/vnd.api+json", "json"},
		{"application/json; charset=utf-8", "json"},
		{"application/xml", "xml"},
		{"application/soap+xml", "xml"},
		{"text/xml", "xml"},
		{"text/plain", "text"},
		{"application/octet-stream", "text"},
	}
	for _, tc := range testcases {
		t.Run(tc.contentType, func(t *testing.T) {
			require.Equal(t, tc.expected, MessageType(tc.contentType))
		})
	}
}
