package dynamic_test

import (
	"mokapi/config/dynamic"
	"mokapi/providers/openapi"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLooksLikeSpec(t *testing.T) {
	registerSpecTypes(t)

	testcases := []struct {
		name string
		text string
		want bool
	}{
		{name: "YAML", text: "openapi: 3.0.0\n", want: true},
		{name: "broken YAML", text: "info:\n  title\nopenapi: 3.0.0\n a: 1\n", want: true},
		{name: "quoted YAML key", text: "'asyncapi': 3.0.0\n", want: true},
		{name: "double quoted YAML key", text: "\"ldap\" : 1\n", want: true},
		{name: "BOM and CRLF", text: "\ufeffinfo:\r\n  title: x\r\nmail:\r\n", want: true},
		{name: "unsupported version", text: "asyncapi: 1.2.0\n a: 1\n", want: true},
		{name: "JSON in one line", text: `{"info":{"title":"a"},"openapi":"3.0.0"`, want: true},
		{name: "broken JSON after comments", text: "// x\n/* y */\n{\n \"openapi\" : \"3.0.0\",,\n}", want: true},
		{name: "JSON with unterminated string", text: "{\"a\": \"b,\n\"openapi\": \"3.0.0\"}", want: true},
		{name: "YAML nested deeper", text: "info:\n  openapi: 3.0.0\n"},
		{name: "JSON nested deeper", text: `{"info": {"openapi": "3.0.0"}}`},
		{name: "YAML comment", text: "# openapi: 3.0.0\na: 1\n"},
		{name: "JSON comment", text: "{\n // \"openapi\": 1\n /* \"ldap\": 1 */\n}"},
		{name: "JSON string value", text: `{"a": "openapi", "b": "\"ldap\": 1"}`},
		{name: "YAML string", text: "a: \"openapi: 3.0.0\"\n"},
		{name: "YAML block scalar", text: "a: |\n  openapi: 3.0.0\n"},
		{name: "no key", text: "openapi:3.0.0\nopenapis: 1\n"},
		{name: "example in markdown", text: "# Mocks\n\n```yaml\nopenapi: 3.0.0\n```\n"},
		{name: "tsconfig.json", text: "{\n  // comment\n  \"compilerOptions\": {\"target\": \"es5\"}\n}"},
		{name: "Helm template", text: "{{- if .Values.enabled }}\nkind: ConfigMap\ndata:\n  openapi: 3\n{{- end }}\n"},
		{name: "Helm template with key", text: "{{- if .x }}\nopenapi: 3.0.0\n{{- end }}\n", want: true},
		{name: "empty", text: ""},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, dynamic.LooksLikeSpec([]byte(tc.text)))
		})
	}
}

func TestIsRegisteredType(t *testing.T) {
	registerSpecTypes(t)

	require.True(t, dynamic.IsRegisteredType(&openapi.Config{}))
	require.False(t, dynamic.IsRegisteredType(openapi.Config{}))
	require.False(t, dynamic.IsRegisteredType("text"))
	require.False(t, dynamic.IsRegisteredType(nil))
}
