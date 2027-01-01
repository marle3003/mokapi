package api_test

import (
	"mokapi/api"
	"mokapi/config/static"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/runtimetest"
	"mokapi/try"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func newProfileApi(title string, required ...string) *openapi.Config {
	return openapitest.NewConfig("3.0",
		openapitest.WithInfo(title, "1.0", ""),
		openapitest.WithServer("/api/v1", ""),
		openapitest.WithPath("/profile", openapitest.WithOperation("get",
			openapitest.WithQueryParam("id", true, openapitest.WithParamSchema(schematest.New("integer"))),
			openapitest.WithResponse(200,
				openapitest.WithContent("application/json", openapitest.WithSchema(
					schematest.New("object",
						schematest.WithProperty("name", schematest.New("string")),
						schematest.WithProperty("email", schematest.New("string")),
						schematest.WithRequired(required...))))))))
}

const validateUrl = "http://foo.api/api/services/http/validate"

func TestHandler_Http_Validate(t *testing.T) {
	jsonHeader := map[string]string{"Content-Type": "application/json"}

	testcases := []struct {
		name   string
		app    func() *runtime.App
		method string
		body   string
		status int
		result string
	}{
		{
			name: "valid pair",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API", "name"))
			},
			body: `{
				"request": { "method": "get", "url": "/api/v1/profile?id=1" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":\"Jane\"}" }
			}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[]}`,
		},
		{
			name: "invalid pair",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API", "name", "email"))
			},
			body: `{
				"request": { "method": "GET", "url": "/api/v1/profile" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":\"Jane\"}" }
			}`,
			status: 200,
			result: `{"valid":false,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[
				{"location":"request.query.id","message":"parameter is required"},
				{"location":"response.body","schema":"#/required","path":"","keyword":"required","message":"required properties are missing: email"}
			]}`,
		},
		{
			name: "no operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API"))
			},
			body:   `{"request":{"method":"GET","url":"/api/v1/unknown"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"no operation found for GET /api/v1/unknown"}]}`,
		},
		{
			name: "no http api",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp()
			},
			body:   `{"request":{"method":"GET","url":"/api/v1/profile"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"no operation found for GET /api/v1/profile"}]}`,
		},
		{
			name: "operation is found in the second api",
			app: func() *runtime.App {
				other := openapitest.NewConfig("3.0", openapitest.WithInfo("Other API", "1.0", ""),
					openapitest.WithPath("/other", openapitest.WithOperation("get", openapitest.WithResponse(200))))
				return runtimetest.NewHttpApp(newProfileApi("Profile API"), other)
			},
			body:   `{"request":{"method":"GET","url":"/other"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Other API","method":"GET","path":"/other"},"errors":[]}`,
		},
		{
			name: "ambiguous without api",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API v2"), newProfileApi("Profile API"))
			},
			body:   `{"request":{"method":"GET","url":"/api/v1/profile?id=1"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"ambiguous operation: GET /api/v1/profile?id=1 matches the APIs 'Profile API', 'Profile API v2'. Set 'api' to select one."}]}`,
		},
		{
			name: "api selects one of two matching apis",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API v2"), newProfileApi("Profile API"))
			},
			body:   `{"api":"Profile API v2","request":{"method":"GET","url":"/api/v1/profile?id=1"},"response":{"statusCode":200,"body":"{}"}}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Profile API v2","method":"GET","path":"/profile"},"errors":[]}`,
		},
		{
			name: "api does not contain the operation",
			app: func() *runtime.App {
				other := openapitest.NewConfig("3.0", openapitest.WithInfo("Other API", "1.0", ""))
				return runtimetest.NewHttpApp(newProfileApi("Profile API"), other)
			},
			body:   `{"api":"Other API","request":{"method":"GET","url":"/api/v1/profile"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"no operation found for GET /api/v1/profile"}]}`,
		},
		{
			name: "unknown api",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API"))
			},
			body:   `{"api":"foo","request":{"method":"GET","url":"/api/v1/profile"},"response":{"statusCode":200}}`,
			status: 404,
			result: `{"message":"api 'foo' not found"}`,
		},
		{
			name: "api without config snapshot",
			app: func() *runtime.App {
				return runtimetest.NewApp(func(app *runtime.App) { app.Http.Set("foo", runtime.NewHttpInfo(nil)) })
			},
			body:   `{"api":"foo","request":{"method":"GET","url":"/api/v1/profile"},"response":{"statusCode":200}}`,
			status: 404,
			result: `{"message":"api 'foo' not found"}`,
		},
		{
			name: "api without config snapshot is skipped without api name",
			app: func() *runtime.App {
				return runtimetest.NewApp(
					runtimetest.WithHttp(newProfileApi("Profile API")),
					func(app *runtime.App) { app.Http.Set("foo", runtime.NewHttpInfo(nil)) },
				)
			},
			body:   `{"request":{"method":"GET","url":"/api/v1/profile?id=1"},"response":{"statusCode":200,"body":"{}"}}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[]}`,
		},
		{
			name:   "invalid JSON",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			body:   `{`,
			status: 400,
			result: `{"message":"invalid JSON: unexpected EOF"}`,
		},
		{
			name:   "missing request",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			body:   `{"response":{"statusCode":200}}`,
			status: 400,
			result: `{"message":"request is required"}`,
		},
		{
			name:   "missing response",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			body:   `{"request":{"method":"GET","url":"/"}}`,
			status: 400,
			result: `{"message":"response is required"}`,
		},
		{
			name:   "missing method",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			body:   `{"request":{"url":"/"},"response":{"statusCode":200}}`,
			status: 400,
			result: `{"message":"request.method is required"}`,
		},
		{
			name:   "missing url",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			body:   `{"request":{"method":"GET"},"response":{"statusCode":200}}`,
			status: 400,
			result: `{"message":"request.url is required"}`,
		},
		{
			name:   "missing statusCode",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			body:   `{"request":{"method":"GET","url":"/"},"response":{}}`,
			status: 400,
			result: `{"message":"response.statusCode is required"}`,
		},
		{
			name:   "invalid url",
			app:    func() *runtime.App { return runtimetest.NewHttpApp(newProfileApi("Profile API")) },
			body:   `{"request":{"method":"GET","url":"http://[::1"},"response":{"statusCode":200}}`,
			status: 400,
			result: `{"message":"invalid request.url: invalid url: parse \"http://[::1\": missing ']' in host"}`,
		},
		{
			name: "partialResponse skips missing required properties and is echoed",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API", "name", "email"))
			},
			body: `{
				"partialResponse": true,
				"request": { "method": "GET", "url": "/api/v1/profile?id=1" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":\"Jane\"}" }
			}`,
			status: 200,
			result: `{"valid":true,"partialResponse":true,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[]}`,
		},
		{
			name: "partialResponse still reports a wrong type",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API", "name", "email"))
			},
			body: `{
				"partialResponse": true,
				"request": { "method": "GET", "url": "/api/v1/profile?id=1" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":42}" }
			}`,
			status: 200,
			result: `{"valid":false,"partialResponse":true,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[
				{"location":"response.body","schema":"#/name/type","path":"/name","keyword":"type","message":"invalid type, expected string but got number"}
			]}`,
		},
		{
			name: "partialResponse still reports a missing required response header",
			app: func() *runtime.App {
				required := true
				return runtimetest.NewHttpApp(openapitest.NewConfig("3.0",
					openapitest.WithInfo("Profile API", "1.0", ""),
					openapitest.WithServer("/api/v1", ""),
					openapitest.WithPath("/profile", openapitest.WithOperation("get",
						openapitest.WithResponse(200,
							openapitest.UseResponseHeaderRef("X-Request-Id", &openapi.HeaderRef{Value: &openapi.Header{
								Parameter: openapi.Parameter{Name: "X-Request-Id", Required: &required, Schema: schematest.New("string")},
							}}),
							openapitest.WithContent("application/json", openapitest.WithSchema(
								schematest.New("object", schematest.WithProperty("name", schematest.New("string"))))))))))
			},
			body: `{
				"partialResponse": true,
				"request": { "method": "GET", "url": "/api/v1/profile" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":\"Jane\"}" }
			}`,
			status: 200,
			result: `{"valid":false,"partialResponse":true,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[
				{"location":"response.header.X-Request-Id","message":"parameter is required"}
			]}`,
		},
		{
			name: "partialResponse validates the request strictly",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API", "name", "email"))
			},
			body: `{
				"partialResponse": true,
				"request": { "method": "GET", "url": "/api/v1/profile" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":\"Jane\"}" }
			}`,
			status: 200,
			result: `{"valid":false,"partialResponse":true,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[
				{"location":"request.query.id","message":"parameter is required"}
			]}`,
		},
		{
			name: "partialResponse false is not echoed",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API", "name", "email"))
			},
			body: `{
				"partialResponse": false,
				"request": { "method": "GET", "url": "/api/v1/profile?id=1" },
				"response": { "statusCode": 200, "headers": { "Content-Type": "application/json" }, "body": "{\"name\":\"Jane\"}" }
			}`,
			status: 200,
			result: `{"valid":false,"operation":{"api":"Profile API","method":"GET","path":"/profile"},"errors":[
				{"location":"response.body","schema":"#/required","path":"","keyword":"required","message":"required properties are missing: email"}
			]}`,
		},
		{
			name: "partialResponse is echoed without operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API"))
			},
			body:   `{"partialResponse":true,"request":{"method":"GET","url":"/api/v1/unknown"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":false,"partialResponse":true,"errors":[{"location":"operation","message":"no operation found for GET /api/v1/unknown"}]}`,
		},
		{
			name: "partialResponse is echoed for ambiguous operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(newProfileApi("Profile API v2"), newProfileApi("Profile API"))
			},
			body:   `{"partialResponse":true,"request":{"method":"GET","url":"/api/v1/profile?id=1"},"response":{"statusCode":200}}`,
			status: 200,
			result: `{"valid":false,"partialResponse":true,"errors":[{"location":"operation","message":"ambiguous operation: GET /api/v1/profile?id=1 matches the APIs 'Profile API', 'Profile API v2'. Set 'api' to select one."}]}`,
		},
		{
			name:   "GET is not allowed",
			app:    func() *runtime.App { return runtimetest.NewHttpApp() },
			method: http.MethodGet,
			status: 405,
			result: `{"message":"method GET is not allowed"}`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			method := tc.method
			if method == "" {
				method = http.MethodPost
			}
			h := api.New(tc.app(), static.Api{})
			try.Handler(t, method, validateUrl, jsonHeader, tc.body, h,
				try.HasStatusCode(tc.status),
				try.HasHeader("Content-Type", "application/json"),
				try.AssertBody(func(t *testing.T, body string) {
					require.JSONEq(t, tc.result, body)
				}))
		})
	}
}

func TestHandler_Http_Validate_HasNoSideEffects(t *testing.T) {
	app := runtimetest.NewHttpApp(newProfileApi("Profile API"))
	h := api.New(app, static.Api{})

	try.Handler(t, http.MethodPost, validateUrl, nil,
		`{"request":{"method":"GET","url":"/api/v1/profile?id=1"},"response":{"statusCode":200}}`, h,
		try.HasStatusCode(200))

	require.Empty(t, app.Events.GetEvents(events.NewTraits()))
	require.Equal(t, 0.0, app.Monitor.Http.RequestCounter.Sum(metrics.NewQuery()))
	require.Equal(t, 0.0, app.Monitor.Http.RequestErrorCounter.Sum(metrics.NewQuery()))
}
