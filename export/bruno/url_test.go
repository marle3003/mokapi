package bruno

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveURL(t *testing.T) {
	testcases := []struct {
		name          string
		rawURL        string
		baseUrl       string
		defaultScheme string
		expected      string
		err           string
	}{
		{name: "no base url keeps url", rawURL: "ws://:8080", expected: "ws://:8080"},
		{name: "host is completed", rawURL: "/api", baseUrl: "foo.bar", defaultScheme: "http", expected: "http://foo.bar/api"},
		{name: "scheme of base url is ignored", rawURL: "/api", baseUrl: "https://foo.bar", defaultScheme: "http", expected: "http://foo.bar/api"},
		{name: "port of server is kept", rawURL: "ws://:8080", baseUrl: "foo.bar:80", defaultScheme: "ws", expected: "ws://foo.bar:8080"},
		{name: "port of base url", rawURL: "/api", baseUrl: "foo.bar:9000", defaultScheme: "http", expected: "http://foo.bar:9000/api"},
		{name: "path of base url is joined", rawURL: "/api", baseUrl: "foo.bar/path", defaultScheme: "http", expected: "http://foo.bar/path/api"},
		{name: "server with hostname is not changed", rawURL: "ws://example.com:8000/chat", baseUrl: "foo.bar", defaultScheme: "ws", expected: "ws://example.com:8000/chat"},
		{name: "trailing slash is removed", rawURL: "/", baseUrl: "foo.bar", defaultScheme: "http", expected: "http://foo.bar"},
		{name: "invalid base url", rawURL: "/api", baseUrl: "http://", err: "invalid baseUrl: invalid base url \"http://\": no hostname"},
		{name: "invalid server url", rawURL: "http://[::1", baseUrl: "foo.bar", err: "missing ']' in host"},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ResolveURL(tc.rawURL, tc.baseUrl, tc.defaultScheme)
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.expected, s)
		})
	}
}
