package dynamic_test

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/openapi"
	"mokapi/version"
	"testing"

	"github.com/stretchr/testify/require"
)

// The header of a specification (`openapi`, `asyncapi`, ...) can stand anywhere on the top level,
// e.g. last in a JSON file with sorted keys.
func TestParse_HeaderPosition(t *testing.T) {
	dynamic.Register("openapi", dynamic.AnyVersion, &openapi.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool { return v.Major == 3 }, &asyncapi3.Config{})
	t.Cleanup(dynamic.Reset)

	const info = `"info": {"title": "x", "version": "1"}`

	testcases := []struct {
		name string
		file string
		raw  string
		// hint is the data a reparse starts with, nil for the first load
		hint any
		// want is the type of the specification, nil if the file isn't one
		want any
	}{
		// header after a member that isn't a string
		{name: "after object", file: "api.json", raw: `{` + info + `, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "after array", file: "api.json", raw: `{"servers": [], "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "after number", file: "api.json", raw: `{"x": 1, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "after bool", file: "api.json", raw: `{"x": true, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "last with sorted keys", file: "api.json", raw: `{"components": {}, ` + info + `, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "asyncapi last with sorted keys", file: "api.json", raw: `{"channels": {}, ` + info + `, "asyncapi": "3.0.0"}`, want: &asyncapi3.Config{}},
		{name: "no file extension", file: "api", raw: `{` + info + `, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "template", file: "api.json.tmpl", raw: `{` + info + `, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "template without file extension", file: "api.tmpl", raw: `{` + info + `, "openapi": "3.0.0"}`, want: &openapi.Config{}},

		// controls
		{name: "after null", file: "api.json", raw: `{"x": null, "openapi": "3.0.0"}`, want: &openapi.Config{}},
		{name: "with existing data", file: "api.json", raw: `{` + info + `, "openapi": "3.0.0"}`, hint: &openapi.Config{}, want: &openapi.Config{}},
		{name: "header first", file: "api.json", raw: `{"openapi": "3.0.0", ` + info + `}`, want: &openapi.Config{}},
		{name: "only strings before", file: "api.json", raw: `{"a": "b", "openapi": "3.0.0", ` + info + `}`, want: &openapi.Config{}},
		{name: "same content as yaml", file: "api.yaml", raw: "info:\n  title: x\n  version: '1'\nopenapi: 3.0.0\n", want: &openapi.Config{}},
		{name: "without header", file: "api.json", raw: `{` + info + `}`},
		{name: "header only in nested object", file: "api.json", raw: `{"x": {"openapi": "3.0.0"}, ` + info + `}`},
		{name: "unsupported version, header first", file: "api.json", raw: `{"asyncapi": "1.0.0", ` + info + `}`},
		{name: "unsupported version, header last", file: "api.json", raw: `{` + info + `, "asyncapi": "1.0.0"}`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := newSpecFile(tc.file, tc.raw)
			err := dynamic.ParseAs(c, tc.hint, &dynamictest.Reader{})
			require.NoError(t, err)

			if tc.want == nil {
				require.Nil(t, c.Data())
				return
			}
			require.NotNil(t, c.Data(), "the header isn't recognized")
			require.IsType(t, tc.want, c.Data())
		})
	}
}

// A header that isn't a string is an error that names the field, wherever the header stands.
// With the header last the position is the line of the header, not the one of the first member.
func TestParse_HeaderWithoutString(t *testing.T) {
	registerSpecTypes(t)

	testcases := []struct {
		name    string
		header  string
		message string
	}{
		{name: "number", header: `"openapi": 3.0`, message: "field 'openapi' expected type string, but got number"},
		{name: "number of asyncapi", header: `"asyncapi": 3.0`, message: "schema error at field 'asyncapi': expected type string, got number (3)"},
		{name: "array", header: `"openapi": ["3.0.0"]`, message: "field 'openapi' expected type string, but got array"},
		{name: "object", header: `"openapi": {"a": "b"}`, message: "field 'openapi' expected type string, but got object"},
		{name: "bool", header: `"openapi": true`, message: "field 'openapi' expected type string, but got bool"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			first := newSpecFile("api.json", "{\n  "+tc.header+",\n  \"info\": {}\n}")
			message, line := describe(t, first, &dynamictest.Reader{})
			require.Equal(t, tc.message, message)
			require.Equal(t, 2, line)

			last := newSpecFile("api.json", "{\n  \"info\": {},\n  \"paths\": {},\n  "+tc.header+"\n}")
			message, line = describe(t, last, &dynamictest.Reader{})
			require.Equal(t, tc.message, message)
			require.Equal(t, 4, line)
		})
	}
}

// null as header behaves like an empty string, wherever it stands.
func TestParse_HeaderNull(t *testing.T) {
	registerSpecTypes(t)

	for _, raw := range []string{`{"openapi": null, "info": {}}`, `{"info": {}, "openapi": null}`} {
		c := newSpecFile("api.json", raw)
		require.NoError(t, dynamic.Parse(c, &dynamictest.Reader{}))
		require.IsType(t, &openapi.Config{}, c.Data())
	}
}
