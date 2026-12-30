package dynamic_test

import (
	"errors"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func registerSpecTypes(t *testing.T) {
	dynamic.Register("openapi", dynamic.AnyVersion, &openapi.Config{})
	dynamic.Register("asyncapi", dynamic.AnyVersion, &asyncapi3.Config{})
	dynamic.Register("ldap", dynamic.AnyVersion, &directory.Config{})
	dynamic.Register("mail", dynamic.AnyVersion, &mail.Config{})
	t.Cleanup(dynamic.Reset)
}

func newSpecFile(url, raw string) *dynamic.Config {
	return dynamictest.NewConfig(nil,
		dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl(url))),
		dynamictest.WithRaw([]byte(raw)),
	)
}

func describe(t *testing.T, c *dynamic.Config, r dynamic.Reader) (string, int) {
	err := dynamic.Parse(c, r)
	require.Error(t, err)
	return dynamic.DescribeError(err, c.Info)
}

func TestDescribeError(t *testing.T) {
	registerSpecTypes(t)

	testcases := []struct {
		name    string
		file    string
		raw     string
		message string
		// jsonV2 is the message if encoding/json is backed by its v2 implementation (GOEXPERIMENT=jsonv2),
		// empty if it is the same
		jsonV2 string
		line   int
	}{
		{
			name:    "yaml scanner error",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\ninfo:\n  title: x\n  foo\n  version: 1\n",
			message: "could not find expected ':'",
			line:    4,
		},
		{
			name:    "yaml tab",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\ninfo:\n\ttitle: x\n",
			message: "found character that cannot start any token",
			line:    3,
		},
		{
			name:    "yaml unterminated string names the line where it starts",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\ninfo:\n  title: 'x\n\n\n",
			message: "found unexpected end of stream",
			line:    3,
		},
		{
			name:    "yaml parser error is one line off in yaml.v3",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\ninfo: [a, b\npaths: {}\n",
			message: "did not find expected ',' or ']'",
			line:    2,
		},
		{
			name:    "yaml parser error in a mapping that starts on the first line",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\n- a\n",
			message: "did not find expected key",
			line:    2,
		},
		{
			name:    "yaml parser error on the first line has no line in yaml.v3",
			file:    "api.yaml",
			raw:     "openapi: [,]\n",
			message: "did not find expected node content",
			line:    1,
		},
		{
			name:    "yaml unknown anchor has no position",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\nx: *foo\n",
			message: "unknown anchor 'foo' referenced",
		},
		{
			name:    "several yaml type errors",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\ninfo:\n  title: [a]\n  version: {a: b}\n",
			message: "cannot unmarshal !!seq into string\ncannot unmarshal !!map into string",
			line:    3,
		},
		{
			name:    "error of a custom YAML unmarshaler with position",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\npaths:\n  /a:\n    get:\n      responses:\n        abc:\n          description: x\n",
			message: "invalid http status code 'abc': only valid HTTP status codes, default or range (1XX, 2XX,...) are allowed",
			line:    6,
		},
		{
			name:    "error of a custom YAML unmarshaler without position",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\npaths:\n  /a:\n    get:\n      responses: foo\n",
			message: "expected openapi.Responses map, got !!str",
		},
		{
			name:    "validation by the parser hook",
			file:    "mail.yaml",
			raw:     "mail: 1\ninfo:\n  description: x\n",
			message: "mail configuration missing title",
		},
		{
			name:    "template has no line",
			file:    "api.yaml.tmpl",
			raw:     "openapi: 3.0.0\n a: 1\n",
			message: "mapping values are not allowed in this context",
		},
		{
			name:    "template that can't be rendered",
			file:    "api.yaml.tmpl",
			raw:     "openapi: 3.0.0\n{{",
			message: "unable to render template: unclosed action",
		},
		{
			name:    "JSON syntax error after blank lines",
			file:    "api.json",
			raw:     "\n\n\n{\n \"openapi\": \"3.0.0\",\n \"info\": {\n  \"title\" 1\n }}",
			message: "invalid character '1' after object key",
			line:    7,
		},
		{
			name:    "JSON line break in a string",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0\n\"}",
			message: "invalid character '\\n' in string literal",
			jsonV2:  "invalid character '\\n' in string",
			line:    2,
		},
		{
			name:    "JSON ends too early",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"info\": {\n  \"title\": \"a\"\n\n",
			message: "unexpected end of JSON input",
			line:    4,
		},
		{
			name:    "JSON file is empty",
			file:    "api.json",
			raw:     "\n",
			message: "unexpected end of JSON input",
		},
		{
			name:    "nested JSON field",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"info\": {\n  \"title\": 12\n }\n}",
			message: "schema error at field 'info.title': expected type string, got number (12)",
			line:    4,
		},
		{
			name:    "nested JSON field after blank lines",
			file:    "api.json",
			raw:     "\n\n{\n \"openapi\": \"3.0.0\",\n \"info\": {\n  \"title\": 12\n }\n}",
			message: "schema error at field 'info.title': expected type string, got number (12)",
			line:    6,
		},
		{
			name: "JSON field below custom unmarshalers",
			file: "api.json",
			raw: "{\n \"openapi\": \"3.0.0\",\n \"paths\": {\n  \"/a\": {\n   \"get\": {\n    \"responses\": {\n" +
				"     \"200\": {\n      \"description\": 12\n }}}}}}",
			message: "schema error at field 'paths.200.description': expected type string, got number (12)",
			line:    8,
		},
		{
			name: "JSON field below the standard library",
			file: "api.json",
			raw: "{\n \"openapi\": \"3.0.0\",\n \"paths\": {\n  \"/a\": {\n   \"get\": {\n    \"parameters\": [\n" +
				"     {\n      \"name\": 12\n }]}}}}",
			message: "field 'paths./a.get.parameters.0.name' expected type string, but got number",
			line:    8,
		},
		{
			name:    "JSON value on its own line",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"info\": {\n  \"title\":\n  {}\n }\n}",
			message: "schema error at field 'info.title': expected string, got an object",
			line:    5,
		},
		{
			name:    "JSON array element",
			file:    "ldap.json",
			raw:     "{\n \"ldap\": \"1\",\n \"files\": [\n  \"a\",\n  2\n ]\n}",
			message: "field 'files.1' expected type string, but got number",
			line:    5,
		},
		{
			name:    "JSON array element behind nested values",
			file:    "ldap.json",
			raw:     "{\n \"ldap\": \"1\",\n \"x\": {\"a\": [1, {\"b\": 2}], \"c\": []},\n \"files\": [\n  \"a\",\n  \"b\",\n  {}\n ]\n}",
			message: "field 'files.2' expected type string, but got object",
			line:    7,
		},
		{
			name:    "JSON field after null and a boolean in arrays",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"components\": {\n  \"schemas\": {\n   \"A\": {\n    \"enum\": [\"a\", null],\n    \"example\": [true],\n    \"title\": 12\n }}}}",
			message: "schema error at field 'components.schemas.A.title': expected type string, got number (12)",
			line:    8,
		},
		{
			name:    "JSON null in the type of a schema",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"components\": {\n  \"schemas\": {\n   \"A\": {\n    \"type\": [\"string\",\n     null]\n }}}}",
			message: "schema error at field 'components.schemas.A.type[1]': expected type string, got null",
			line:    7,
		},
		{
			name:    "JSON null as the type of a schema",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"components\": {\n  \"schemas\": {\n   \"A\": {\n    \"type\": null\n }}}}",
			message: "schema error at field 'components.schemas.A.type': expected type string or array, got null",
			line:    6,
		},
		{
			name:    "YAML null in the type of a schema",
			file:    "api.yaml",
			raw:     "openapi: 3.0.0\ncomponents:\n  schemas:\n    A:\n      type: [string, null]\n",
			message: "expected type string, got null",
		},
		{
			name:    "error of a custom JSON unmarshaler",
			file:    "api.json",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"paths\": {\n  \"/a\": {\n   \"get\": {\n    \"responses\": {\n     \"abc\": {}\n }}}}}",
			message: "schema error at field 'paths': invalid http status code 'abc': only valid HTTP status codes, default or range (1XX, 2XX,...) are allowed",
			line:    7,
		},
		{
			name:    "broken JSON specification without extension",
			file:    "api",
			raw:     "{\n \"openapi\": \"3.0.0\",\n \"info\": 1\n}",
			message: "schema error at field 'info': expected type object, got number (1)",
			line:    3,
		},
		{
			name:    "broken YAML specification with unknown extension",
			file:    "api.txt",
			raw:     "openapi: 3.0.0\n a: 1\n",
			message: "mapping values are not allowed in this context",
			line:    2,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			message, line := describe(t, newSpecFile("file:///mocks/"+tc.file, tc.raw), &dynamictest.Reader{})

			if tc.jsonV2 != "" && message == tc.jsonV2 {
				message = tc.message
			}
			require.Equal(t, tc.message, message)
			require.Equal(t, tc.line, line)
		})
	}
}

func TestDescribeError_ReferencedFile(t *testing.T) {
	registerSpecTypes(t)

	c := newSpecFile("file:///mocks/api.yaml", "openapi: 3.0.0\npaths:\n  /a:\n    $ref: './path.yaml'\n")
	ref := newSpecFile("file:///mocks/path.yaml", "get:\n  a: b\n   c: d\n")
	reader := &dynamictest.Reader{Data: map[string]*dynamic.Config{"file:///mocks/path.yaml": ref}}

	message, line := describe(t, c, reader)

	require.Equal(t, "parse path '/a' failed: resolve reference 'file:///mocks/path.yaml' failed: mapping values are not allowed in this context", message)
	require.Equal(t, 0, line)
}

func TestParse_ErrorKeepsItsTextAndCause(t *testing.T) {
	registerSpecTypes(t)

	testcases := []struct {
		name  string
		file  string
		raw   string
		error string
		check func(t *testing.T, err error)
	}{
		{
			name:  "yaml",
			file:  "api.yaml",
			raw:   "openapi: 3.0.0\ninfo:\n  title: [a]\n",
			error: "yaml: unmarshal errors:\n  line 3: cannot unmarshal !!seq into string",
			check: func(t *testing.T, err error) {
				var te *yaml.TypeError
				require.ErrorAs(t, err, &te)
			},
		},
		{
			name:  "JSON text names the line of the file",
			file:  "api.json",
			raw:   "{\n \"openapi\": \"3.0.0\",\n \"info\": {\n  \"title\": 12\n }\n}",
			error: "schema error at field 'info.title': expected type string, got number (12) at line 4, column 11",
			check: func(t *testing.T, err error) {
				var se *dynamic.SourceError
				require.True(t, errors.As(err, &se))
				require.Equal(t, "file:///mocks/api.json", se.Path)
				require.Equal(t, 4, se.Line)
				require.Equal(t, 12, se.Column)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := dynamic.Parse(newSpecFile("file:///mocks/"+tc.file, tc.raw), &dynamictest.Reader{})

			require.EqualError(t, err, tc.error)
			tc.check(t, err)
		})
	}
}

func TestDescribeError_Script(t *testing.T) {
	info := dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///mocks/orders.ts"))
	err := &dynamic.SourceError{
		Path: "file:///mocks/orders.ts", Line: 3, Column: 7, Message: "boom",
		Err: errors.New("script error: boom: /mocks/orders.ts:3:7"),
	}

	message, line := dynamic.DescribeError(err, info)

	require.Equal(t, "boom", message)
	require.Equal(t, 3, line)
}

func TestFormatError(t *testing.T) {
	var v struct{ A string }
	err := dynamic.UnmarshalJSON([]byte("{\n\"a\": 1}"), &v)

	require.EqualError(t, dynamic.FormatError(err), "schema error at field 'a': expected type string, got number (1)")
	require.EqualError(t, dynamic.FormatError(errors.New("other")), "other")
}
