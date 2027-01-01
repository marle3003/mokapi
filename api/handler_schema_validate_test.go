package api

import (
	"encoding/json"
	"mokapi/config/static"
	"mokapi/runtime"
	"mokapi/runtime/monitor"
	"mokapi/try"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandler_Schema_Validate(t *testing.T) {
	testcases := []struct {
		name string
		app  *runtime.App
		fn   func(t *testing.T, h http.Handler, app *runtime.App)
	}{
		{
			name: "string",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["string"]}, "data":"\"foo\"", "contentType": "application/json" }`,
					h,
					try.HasBody(""),
					try.HasStatusCode(204),
				)
			},
		},
		{
			name: "object",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } } }, "data":"{\"foo\": \"bar\" }", "contentType": "application/json" }`,
					h,
					try.HasBody(""),
					try.HasStatusCode(204),
				)
			},
		},
		{
			name: "object invalid",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] }, "bar":{ "type": ["integer"] } } }, "data":"{\"foo\": 12, \"bar\": \"text\" }", "contentType": "application/json" }`,
					h,
					try.HasBody(`[{"path":"/foo","keyword":"type","message":"invalid type, expected string but got number"},{"path":"/bar","keyword":"type","message":"invalid type, expected integer but got string"}]`),
					try.HasStatusCode(400),
				)
			},
		},
		{
			name: "error message contains a backslash",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": "string", "pattern": "^\\d+$"}, "data":"\"x\"", "contentType": "application/json" }`,
					h,
					try.HasBody(`[{"path":"","keyword":"pattern","message":"string 'x' does not match regex pattern '^\\d+$'"}]`),
					try.HasStatusCode(400),
				)
			},
		},
		{
			name: "object xml",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } }, "xml": { "name": "root" } }, "data":"<root><foo>bar</foo></root>", "format": "application/vnd.oai.openapi;version=3.0.0", "contentType": "application/xml" }`,
					h,
					try.HasBody(""),
					try.HasStatusCode(204),
				)
			},
		},
		{
			name: "object xml with empty element that is not in the schema",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } }, "additionalProperties": false }, "data":"<root><extra/></root>", "format": "application/vnd.oai.openapi;version=3.0.0", "contentType": "application/xml" }`,
					h,
					try.HasStatusCode(400),
					try.HasBody(`[{"path":"/extra","keyword":"additionalProperties","message":"property 'extra' not defined and the schema does not allow additional properties"}]`),
				)
			},
		},
		{
			name: "object with additionalProperty=false contains one not defined properties",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } }, "additionalProperties": false }, "data":"{ \"foo\":\"bar\", \"foo2\": \"val\" }", "contentType": "application/json" }`,
					h,
					try.HasStatusCode(400),
					try.HasBody(`[{"path":"/foo2","keyword":"additionalProperties","message":"property 'foo2' not defined and the schema does not allow additional properties"}]`),
				)
			},
		},
		{
			name: "object with additionalProperty=false contains two not defined properties",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } }, "additionalProperties": false }, "data":"{ \"foo\":\"bar\", \"foo2\": \"val\", \"foo3\": \"val\" }", "contentType": "application/json" }`,
					h,
					try.HasStatusCode(400),
					try.HasBody(`[{"path":"/foo2","keyword":"additionalProperties","message":"property 'foo2' not defined and the schema does not allow additional properties"},{"path":"/foo3","keyword":"additionalProperties","message":"property 'foo3' not defined and the schema does not allow additional properties"}]`),
				)
			},
		},
		{
			name: "object with additionalProperty=false but match number of properties",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } }, "additionalProperties": false }, "data":"{\"foo2\": \"val\" }", "contentType": "application/json" }`,
					h,
					try.HasStatusCode(400),
					try.HasBody(`[{"path":"/foo2","keyword":"additionalProperties","message":"property 'foo2' not defined and the schema does not allow additional properties"}]`),
				)
			},
		},
		{
			name: "JSON schema contains reference and the value",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": { "$ref": "#/components/schemas/Foo", "type": ["object"], "properties": { "foo":{ "type": ["string"] } } }, "data":"{\"foo\": 123 }", "contentType": "application/json" }`,
					h,
					try.HasBody(`[{"path":"/foo","keyword":"type","message":"invalid type, expected string but got number"}]`),
					try.HasStatusCode(400),
				)
			},
		},
		{
			name: "OpenAPI schema contains reference and the value",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "format": "application/vnd.oai.openapi+json;version=3.0.0", "schema": { "$ref": "#/components/schemas/Foo", "type": ["object"], "properties": { "foo":{ "type": ["string"] } } }, "data":"{\"foo\": 123 }", "contentType": "application/json" }`,
					h,
					try.HasBody(`[{"path":"/foo","keyword":"type","message":"invalid type, expected string but got number"}]`),
					try.HasStatusCode(400),
				)
			},
		},
		{
			name: "validating xml but send json data",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": ["object"], "properties": { "foo":{ "type": ["string"] } }, "xml": { "name": "root" } }, "data":"{\"foo\":\"bar\"}", "format": "application/vnd.oai.openapi;version=3.0.0", "contentType": "application/xml" }`,
					h,
					try.HasBody(`[{"message":"input does not appear to be valid XML"}]`),
					try.HasStatusCode(400),
				)
			},
		},
		{
			name: "the path of XML uses the property names of the schema",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": "object", "properties": { "identifier": { "type": "string", "minLength": 5, "xml": { "name": "id" } } }, "xml": { "name": "root" } }, "data":"<root><id>abc</id></root>", "format": "application/vnd.oai.openapi;version=3.0.0", "contentType": "application/xml" }`,
					h,
					try.HasBody(`[{"path":"/identifier","keyword":"minLength","message":"string 'abc' is less than minimum of 5"}]`),
					try.HasStatusCode(400),
				)
			},
		},
		{
			name: "all violations are returned, also more than 20",
			app: &runtime.App{
				Monitor: monitor.New(),
			},
			fn: func(t *testing.T, h http.Handler, app *runtime.App) {
				data := "[" + strings.Repeat("true,", 20) + "true]"
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/schema/validate",
					nil,
					`{ "schema": {"type": "array", "items": {"type": "string"}}, "data":"`+data+`", "contentType": "application/json" }`,
					h,
					try.AssertBody(func(t *testing.T, body string) {
						var violations []map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &violations))
						require.Len(t, violations, 21)
						require.Equal(t, "/20", violations[20]["path"])
					}),
					try.HasStatusCode(400),
				)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			h := New(tc.app, static.Api{})
			tc.fn(t, h, tc.app)
		})
	}
}
