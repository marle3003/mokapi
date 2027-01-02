package api

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	"mokapi/try"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHandler_Http(t *testing.T) {
	mustTime := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}

	testcases := []struct {
		name         string
		app          func() *runtime.App
		contentType  string
		requestUrl   string
		responseBody string
	}{
		{
			name: "get http services",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0", openapitest.WithInfo("foo", "1.0", "bar")),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","description":"bar","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http services sorted by name",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0", openapitest.WithInfo("charlie", "1.0", "")),
					openapitest.NewConfig("3.0.0", openapitest.WithInfo("alpha", "1.0", "")),
					openapitest.NewConfig("3.0.0", openapitest.WithInfo("bravo", "1.0", "")),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"alpha","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}},{"name":"bravo","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}},{"name":"charlie","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "summary takes precedence over description",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "1.0", "bar"),
						openapitest.WithSummary("summary"),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","description":"summary","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}`,
		},
		{
			name: "get http services with contact",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithContact("foo", "https://foo.bar", "foo@bar.com")),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","contact":{"name":"foo","url":"https://foo.bar","email":"foo@bar.com"},"type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get specific http service",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0", openapitest.WithInfo("foo", "1.0", "bar")),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0"`,
		},
		{
			name: "get http service info",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				cfg := dynamictest.NewConfig(openapitest.NewConfig("3.0.0",
					openapitest.WithInfo("foo", "1.0", "bar"),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")
				app.Http.Add(cfg)
				return app
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"url":"/","description":""}],"configs":[{"id":"64613435-3062-6462-3033-316532633233","url":"file://foo.yml","provider":"test","time":"2023-12-27T13:01:30Z"}]}`,
		},
		{
			name: "get http service contact",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithContact("foo", "http://foo.bar", "foo@bar.com"),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","contact":{"name":"foo","url":"http://foo.bar","email":"foo@bar.com"}`,
		},
		{
			name: "get http service server",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithServer("https://foo.bar", "a foo description"),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"https://foo.bar","description":"a foo description"}]`,
		},
		{
			name: "get http service with deprecated operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithOperation("get", openapitest.WithOperationInfo("", "", "", true)),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[{"method":"get","path":"/foo","deprecated":true,"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http service with streaming operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/feed",
							openapitest.WithOperation("get",
								openapitest.WithResponse(http.StatusOK, openapitest.WithContent("text/event-stream")),
							),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"/","description":""}],"paths":[{"path":"/feed","status":"valid","operations":[{"method":"get","deprecated":false,"streaming":true,"status":"valid"`,
		},
		{
			name: "get http service without streaming operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithOperation("get",
								openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
							),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"/","description":""}],"paths":[{"path":"/foo","status":"valid","operations":[{"method":"get","deprecated":false,"status":"valid","metrics"`,
		},
		{
			name: "get http service with parameters",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithPathErrors(openapi.Error{Message: "error"}),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"/","description":""}],"paths":[{"path":"/foo/{bar}","status":"invalid","errors":[{"message":"error"}]}]`,
		},
		{
			name: "webhooks are sorted by name and list their operations",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithWebhook("petDeleted", openapitest.WithOperation("post")),
						openapitest.WithWebhook("newPet",
							openapitest.WithPathInfo("path summary", "path description"),
							openapitest.WithOperation("put", openapitest.WithOperationInfo("replaced", "", "petReplaced", true), openapitest.WithOperationTags("pets")),
							openapitest.WithOperation("post", openapitest.WithOperationInfo("created", "a pet was created", "petCreated", false)),
						),
					),
				)
			},
			requestUrl: "http://foo.api/api/services/http/foo",
			responseBody: `"webhooks":[` +
				`{"name":"newPet","summary":"path summary","description":"path description","operations":[` +
				`{"method":"post","summary":"created","description":"a pet was created","operationId":"petCreated","deprecated":false},` +
				`{"method":"put","summary":"replaced","operationId":"petReplaced","deprecated":true,"tags":["pets"]}]},` +
				`{"name":"petDeleted","operations":[{"method":"post","deprecated":false}]}]`,
		},
		{
			name: "get webhook operations sorted by name and method",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithWebhook("petDeleted", openapitest.WithOperation("post")),
						openapitest.WithWebhook("newPet",
							openapitest.WithOperation("put"),
							openapitest.WithOperation("post",
								openapitest.WithOperationInfo("created", "a pet was created", "petCreated", false),
								openapitest.WithQueryParam("event", true),
								openapitest.WithResponse(http.StatusAccepted, openapitest.WithResponseDescription("received")),
							),
						),
					),
				)
			},
			requestUrl: "http://foo.api/api/services/http/foo/webhooks",
			responseBody: `[` +
				`{"method":"post","summary":"created","description":"a pet was created","operationId":"petCreated","deprecated":false,` +
				`"parameters":[{"name":"event","type":"query","required":true,"deprecated":false,"explode":false,"allowReserved":false,"schema":null}],` +
				`"responses":[{"statusCode":"202","description":"received"}],"status":"valid"},` +
				`{"method":"put","deprecated":false,"status":"valid"},` +
				`{"method":"post","deprecated":false,"status":"valid"}]`,
		},
		{
			name: "get webhook operations of one webhook",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithWebhook("petDeleted", openapitest.WithOperation("post")),
						openapitest.WithWebhook("newPet", openapitest.WithOperation("put"), openapitest.WithOperation("post")),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/webhooks?name=newPet&method=put",
			responseBody: `[{"method":"put","deprecated":false,"status":"valid"}]`,
		},
		{
			name: "webhook does not exist",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithWebhook("newPet", openapitest.WithOperation("post")),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/webhooks?name=unknown",
			responseBody: `[]`,
		},
		{
			name: "webhook operation does not exist",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithWebhook("newPet", openapitest.WithOperation("post")),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/webhooks?name=newPet&method=get",
			responseBody: `[]`,
		},
		{
			name: "api without webhooks has no webhook operations",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(openapitest.NewConfig("3.1.0", openapitest.WithInfo("foo", "", "")))
			},
			requestUrl:   "http://foo.api/api/services/http/foo/webhooks",
			responseBody: `[]`,
		},
		{
			name: "path does not exist",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithPathErrors(openapi.Error{Message: "error"}),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/bar",
			responseBody: `[]`,
		},
		{
			name: "operation does not exist",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithPathErrors(openapi.Error{Message: "error"}),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[]`,
		},
		{
			name: "get http service with parameters",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithPathParam("bar", openapitest.WithParamSchema(schematest.New("string"))),
							openapitest.WithOperation("get"),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo/{bar}",
			responseBody: `[{"method":"get","path":"/foo/{bar}","deprecated":false,"parameters":[{"name":"bar","type":"path","required":true,"deprecated":false,"explode":false,"allowReserved":false,"schema":{"type":"string"}}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http service with parameter of path overridden by operation",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							func(p *openapi.Path) {
								p.Parameters = openapi.Parameters{{Value: &openapi.Parameter{
									Name: "X-Limit", Type: openapi.ParameterHeader, Required: new(true),
									Schema: schematest.New("integer"),
								}}}
							},
							openapitest.WithOperation("get",
								openapitest.WithHeaderParam("X-Limit", false, openapitest.WithParamSchema(schematest.New("string"))),
							),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[{"method":"get","path":"/foo","deprecated":false,"parameters":[{"name":"X-Limit","type":"header","required":false,"deprecated":false,"explode":false,"allowReserved":false,"schema":{"type":"string"}}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http service with requestBody",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get",
								openapitest.WithRequestBody("foo", true,
									openapitest.UseRequestContent("application/json", openapitest.NewContent(openapitest.WithSchema(schematest.New("string")))),
								),
							),
						)),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo/{bar}",
			responseBody: `[{"method":"get","path":"/foo/{bar}","deprecated":false,"requestBody":{"description":"foo","contents":[{"type":"application/json","schema":{"type":"string"}}],"required":true},"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http service with security",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithOperation("get",
								openapitest.WithSecurity(map[string][]string{"foo": {}}),
							),
						),
						openapitest.WithComponentSecurity("foo", &openapi.ApiKeySecurityScheme{
							Type: "apiKey",
							In:   "header",
							Name: "X-API-Key",
						}),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[{"method":"get","path":"/foo","deprecated":false,"security":[{"foo":{"scopes":[],"configs":{"type":"apiKey","in":"header","name":"X-API-Key"}}}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http service with global security",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithGlobalSecurity(map[string][]string{"foo": {}}),
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithOperation("get"),
						),
						openapitest.WithComponentSecurity("foo", &openapi.ApiKeySecurityScheme{
							Type: "apiKey",
							In:   "header",
							Name: "X-API-Key",
						}),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[{"method":"get","path":"/foo","deprecated":false,"security":[{"foo":{"scopes":[],"configs":{"type":"apiKey","in":"header","name":"X-API-Key"}}}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "operation security replaces global security",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithGlobalSecurity(map[string][]string{"bar": {}}),
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithOperation("get",
								openapitest.WithSecurity(map[string][]string{"foo": {}}),
							),
						),
						openapitest.WithComponentSecurity("foo", &openapi.ApiKeySecurityScheme{
							Type: "apiKey",
							In:   "header",
							Name: "X-API-Key",
						}),
						openapitest.WithComponentSecurity("bar", &openapi.HttpSecurityScheme{
							Type:   "http",
							Scheme: "bearer",
						}),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[{"method":"get","path":"/foo","deprecated":false,"security":[{"foo":{"scopes":[],"configs":{"type":"apiKey","in":"header","name":"X-API-Key"}}}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "operation with empty security",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithGlobalSecurity(map[string][]string{"foo": {}}),
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo",
							openapitest.WithOperation("get", openapitest.WithEmptySecurity()),
						),
						openapitest.WithComponentSecurity("foo", &openapi.ApiKeySecurityScheme{
							Type: "apiKey",
							In:   "header",
							Name: "X-API-Key",
						}),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo",
			responseBody: `[{"method":"get","path":"/foo","deprecated":false,"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get http service with response",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get",
								openapitest.WithResponse(http.StatusOK,
									openapitest.WithResponseDescription("foo description"),
									openapitest.WithContent(
										"application/json", openapitest.WithSchema(schematest.New("string"))),
									openapitest.WithResponseHeader("foo", "bar", schematest.New("string")),
								),
							),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo/{bar}",
			responseBody: `[{"method":"get","path":"/foo/{bar}","deprecated":false,"responses":[{"statusCode":"200","description":"foo description","contents":[{"type":"application/json","schema":{"type":"string"}}],"headers":[{"name":"foo","description":"bar","schema":{"type":"string"}}]}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "reference override summary/description",
			app: func() *runtime.App {
				c := openapitest.NewConfig("3.0.0",
					openapitest.WithInfo("foo", "", ""),
					openapitest.WithPathRef("/foo/{bar}", &openapi.PathRef{
						Reference: dynamic.Reference[*openapi.PathRef]{
							Ref:         "#/components/pathItems/foo",
							Summary:     "Summary",
							Description: "Description",
						},
						Value: openapitest.NewPath(
							openapitest.WithPathInfo("foo", "bar"),
							openapitest.WithOperation("get",
								openapitest.UseResponseRef(http.StatusOK,
									&openapi.ResponseRef{
										Reference: dynamic.Reference[*openapi.ResponseRef]{
											Ref:         "#/components/pathItems/foo",
											Description: "Description",
										},
										Value: openapitest.NewResponse(openapitest.WithResponseDescription("foo description"),
											openapitest.WithContent(
												"application/json", openapitest.WithSchema(schematest.New("string")),
											),
											openapitest.WithResponseHeader("foo", "bar", schematest.New("string")),
										),
									},
								),
							),
						),
					}),
				)

				return runtimetest.NewHttpApp(c)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo/{bar}",
			responseBody: `[{"method":"get","path":"/foo/{bar}","deprecated":false,"responses":[{"statusCode":"200","description":"Description","contents":[{"type":"application/json","schema":{"type":"string"}}],"headers":[{"name":"foo","description":"bar","schema":{"type":"string"}}]}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "schema with string or number",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get",
								openapitest.WithResponse(http.StatusOK,
									openapitest.WithResponseDescription("foo description"),
									openapitest.WithContent(
										"application/json", openapitest.WithSchema(schematest.New("string", schematest.And("number"))),
									),
								),
							),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo/{bar}",
			responseBody: `[{"method":"get","path":"/foo/{bar}","deprecated":false,"responses":[{"statusCode":"200","description":"foo description","contents":[{"type":"application/json","schema":{"type":["string","number"]}}]}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "schema with default",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get",
								openapitest.WithResponse(http.StatusOK,
									openapitest.WithResponseDescription("foo description"),
									openapitest.WithContent(
										"application/json", openapitest.WithSchema(schematest.New("string", schematest.WithDefault("foobar"))),
									),
								),
							)),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/operations?method=get&path=/foo/{bar}",
			responseBody: `[{"method":"get","path":"/foo/{bar}","deprecated":false,"responses":[{"statusCode":"200","description":"foo description","contents":[{"type":"application/json","schema":{"type":"string","default":"foobar"}}]}],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "tags",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get",
								openapitest.WithTagName("foo"),
							),
						),
						openapitest.WithTag("foo", "sum", "desc"),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"/","description":""}],"paths":[{"path":"/foo/{bar}","status":"valid","operations":[{"method":"get","deprecated":false,"tags":["foo"],"status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]}],"tags":[{"name":"foo","summary":"sum","description":"desc","parent":"","kind":""}]`,
		},
		{
			name: "operation with errors",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get",
								openapitest.WithOperationErrors(openapi.Error{
									Message: "error",
								}),
							),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"/","description":""}],"paths":[{"path":"/foo/{bar}","status":"valid","operations":[{"method":"get","deprecated":false,"status":"invalid","errors":[{"message":"error"}],"metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]}]`,
		},
		{
			name: "export to OpenAPI.json",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get"),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/openapi.json",
			responseBody: "{\"openapi\":\"3.0.0\",\"info\":{\"title\":\"foo\",\"version\":\"\"},\"paths\":{\"/foo/{bar}\":{\"get\":{}}}}",
		},
		{
			name:        "export to OpenAPI.yaml",
			contentType: "application/yaml",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get"),
						),
					),
				)
			},
			requestUrl: "http://foo.api/api/services/http/foo/openapi.yaml",
			responseBody: `openapi: 3.0.0
info:
  title: foo
  version: ""
paths:
  /foo/{bar}:
    get: {}
`,
		},
		{
			// unused components are not exported
			name: "export to OpenAPI.json with server and components",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithPath("/foo/{bar}",
							openapitest.WithOperation("get"),
						),
						openapitest.WithServer("/foo", ""),
						openapitest.WithComponentSchema("foo", schematest.New("string")),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services/http/foo/openapi.json",
			responseBody: "{\"openapi\":\"3.0.0\",\"info\":{\"title\":\"foo\",\"version\":\"\"},\"servers\":[{\"url\":\"/foo\"}],\"paths\":{\"/foo/{bar}\":{\"get\":{}}}}",
		},
		{
			name: "export bruno.yaml",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithServer("/foo", ""),
					),
				)
			},
			requestUrl:  "http://foo.api/api/services/http/foo/bruno.yaml",
			contentType: "application/yaml",
			responseBody: `opencollection: 1.0.0
info:
  name: foo
config:
  environments:
    - name: foo.api-foo
      variables:
        - name: baseUrl
          value: http://foo.api/foo
request:
  variables:
    - name: baseUrl
      value: http://foo.api/foo
bundled: true
`,
		},
		{
			name: "export bruno.yaml using custom host",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithServer("/foo", ""),
					),
				)
			},
			requestUrl:  "http://foo.api/api/services/http/foo/bruno.yaml?baseUrl=foo.bar",
			contentType: "application/yaml",
			responseBody: `opencollection: 1.0.0
info:
  name: foo
config:
  environments:
    - name: foo.bar-foo
      variables:
        - name: baseUrl
          value: http://foo.bar/foo
request:
  variables:
    - name: baseUrl
      value: http://foo.bar/foo
bundled: true
`,
		},
		{
			name: "export bruno.yaml using custom host including path",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithServer("/foo", ""),
					),
				)
			},
			requestUrl:  "http://foo.api/api/services/http/foo/bruno.yaml?baseUrl=foo.bar%2Fpath",
			contentType: "application/yaml",
			responseBody: `opencollection: 1.0.0
info:
  name: foo
config:
  environments:
    - name: foo.bar-path-foo
      variables:
        - name: baseUrl
          value: http://foo.bar/path/foo
request:
  variables:
    - name: baseUrl
      value: http://foo.bar/path/foo
bundled: true
`,
		},
		{
			name: "export bruno.yaml using paths folder arrangement",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithServer("/foo", ""),
						openapitest.WithPath("/foo/bar",
							openapitest.WithOperation("get"),
						),
					),
				)
			},
			requestUrl:  "http://foo.api/api/services/http/foo/bruno.yaml?folderArrangement=paths",
			contentType: "application/yaml",
			responseBody: `opencollection: 1.0.0
info:
  name: foo
config:
  environments:
    - name: foo.api-foo
      variables:
        - name: baseUrl
          value: http://foo.api/foo
items:
  - info:
      name: foo
      type: folder
      seq: 1
    items:
      - info:
          name: GET bar
          type: http
          seq: 1
        http:
          method: GET
          url: '{{baseUrl}}/foo/bar'
request:
  variables:
    - name: baseUrl
      value: http://foo.api/foo
bundled: true
`,
		},
		{
			name: "export bruno.yaml using path item name",
			app: func() *runtime.App {
				return runtimetest.NewHttpApp(
					openapitest.NewConfig("3.0.0",
						openapitest.WithInfo("foo", "", ""),
						openapitest.WithServer("/foo", ""),
						openapitest.WithPath("/foo/bar",
							openapitest.WithOperation("get", openapitest.WithOperationSummary("should not be used")),
						),
					),
				)
			},
			requestUrl:  "http://foo.api/api/services/http/foo/bruno.yaml?itemName=path",
			contentType: "application/yaml",
			responseBody: `opencollection: 1.0.0
info:
  name: foo
config:
  environments:
    - name: foo.api-foo
      variables:
        - name: baseUrl
          value: http://foo.api/foo
items:
  - info:
      name: GET /foo/bar
      type: http
      seq: 1
    http:
      method: GET
      url: '{{baseUrl}}/foo/bar'
request:
  variables:
    - name: baseUrl
      value: http://foo.api/foo
bundled: true
`,
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(tc.app(), static.Api{})

			hasContentType := try.HasHeader("Content-Type", "application/json")
			if tc.contentType != "" {
				hasContentType = try.HasHeader("Content-Type", tc.contentType)
			}

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				hasContentType,
				try.BodyContains(tc.responseBody))
		})
	}
}

// The schemas of an operation that refer to each other in a circle are written as far as they go: the
// schema that is reached a second time is named, not written again.
func TestHandler_Http_SchemasThatReferToEachOther(t *testing.T) {
	h := New(runtimetest.NewHttpApp(
		openapitest.NewConfig("3.0.0",
			openapitest.WithInfo("foo", "", ""),
			openapitest.WithPath("/nodes",
				openapitest.WithOperation("get",
					openapitest.WithResponse(200,
						openapitest.WithContent("application/json", openapitest.WithSchema(schematest.NewRing(dynamictest.LinkProperty, 2))),
					),
				),
			)),
	), static.Api{})

	dynamictest.RequireEnds(t, func() {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/http/foo/operations?method=get&path=/nodes",
			nil,
			"",
			h,
			try.HasStatusCode(200),
			try.BodyContains("circular reference"))
	})
}

func TestHandler_Http_WithoutWebhooks(t *testing.T) {
	h := New(runtimetest.NewHttpApp(openapitest.NewConfig("3.1.0", openapitest.WithInfo("foo", "", ""))), static.Api{})

	try.Handler(t,
		http.MethodGet,
		"http://foo.api/api/services/http/foo",
		nil,
		"",
		h,
		try.HasStatusCode(200),
		try.AssertBody(func(t *testing.T, body string) {
			require.NotContains(t, body, "webhooks")
		}))
}

func TestHandler_Http_NotFound(t *testing.T) {
	cfg := &static.Config{}
	h := New(runtime.New(cfg, &dynamictest.Reader{}), static.Api{})

	for _, path := range []string{"", "/operations", "/webhooks"} {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/http/foo"+path,
			nil,
			"",
			h,
			try.HasStatusCode(404))
	}
}

func TestHandler_Http_Metrics(t *testing.T) {
	testcases := []struct {
		name         string
		app          *runtime.App
		requestUrl   string
		responseBody string
		addMetrics   func(monitor *monitor.Monitor)
	}{
		{
			name:         "service list with metric",
			app:          runtimetest.NewHttpApp(openapitest.NewConfig("3.0.0", openapitest.WithInfo("foo", "", ""))),
			requestUrl:   "http://foo.api/api/services",
			responseBody: `{"name":"foo","type":"http","status":"valid","metrics":{"requests_total":1,"requests_errors_total":3,"request_timestamp":123456}}`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Http.RequestCounter.WithLabel("foo", "bar", http.MethodGet).Add(1)
				monitor.Http.RequestErrorCounter.WithLabel("foo", "bar", http.MethodGet).Add(3)
				monitor.Http.LastRequest.WithLabel("foo", "bar", http.MethodGet).Set(float64(123456))
			},
		},
		{
			name: "specific with metric",
			app: runtimetest.NewHttpApp(
				openapitest.NewConfig("3.0.0",
					openapitest.WithInfo("foo", "", ""),
					openapitest.WithPath("/foo/{bar}", openapitest.WithOperation("get")),
				),
			),
			requestUrl:   "http://foo.api/api/services/http/foo",
			responseBody: `{"name":"foo","servers":[{"url":"/","description":""}],"paths":[{"path":"/foo/{bar}","status":"valid","operations":[{"method":"get","deprecated":false,"status":"valid","metrics":{"requests_total":1,"requests_errors_total":3,"request_timestamp":123456}}]}],`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Http.RequestCounter.WithLabel("foo", "/foo/{bar}", http.MethodGet).Add(1)
				monitor.Http.RequestErrorCounter.WithLabel("foo", "/foo/{bar}", http.MethodGet).Add(3)
				monitor.Http.LastRequest.WithLabel("foo", "/foo/{bar}", http.MethodGet).Set(float64(123456))
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(tc.app, static.Api{})
			tc.addMetrics(tc.app.Monitor)

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.BodyContains(tc.responseBody))
		})
	}
}

func TestHandler_Http_ServiceItems(t *testing.T) {
	testcases := []struct {
		name   string
		config *openapi.Config
		items  string
	}{
		{
			name: "operation with tags",
			config: openapitest.NewConfig("3.0.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithPath("/pet/{petId}",
					openapitest.WithOperation("GET", openapitest.WithOperationTags("pet", "store")),
				),
			),
			items: `[{"name":"/pet/{petId}","method":"get","tags":["pet","store"]}]`,
		},
		{
			name: "operation without tags",
			config: openapitest.NewConfig("3.0.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithPath("/pet", openapitest.WithOperation("POST")),
			),
			items: `[{"name":"/pet","method":"post"}]`,
		},
		{
			name: "path without operations has no item",
			config: openapitest.NewConfig("3.0.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithPath("/empty"),
				openapitest.WithPath("/pet", openapitest.WithOperation("GET")),
			),
			items: `[{"name":"/pet","method":"get"}]`,
		},
		{
			name: "one item per operation sorted by path and method order",
			config: openapitest.NewConfig("3.0.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithPath("/pet",
					openapitest.WithOperation("LINK"),
					openapitest.WithOperation("DELETE"),
					openapitest.WithOperation("POST"),
					openapitest.WithOperation("GET"),
				),
				openapitest.WithPath("/owner", openapitest.WithOperation("PUT")),
			),
			items: `[{"name":"/owner","method":"put"},{"name":"/pet","method":"get"},{"name":"/pet","method":"post"},{"name":"/pet","method":"delete"},{"name":"/pet","method":"link"}]`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := New(runtimetest.NewHttpApp(tc.config), static.Api{})

			try.Handler(t,
				http.MethodGet,
				"http://foo.api/api/services",
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasBody(`[{"name":"foo","description":"bar","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0},"items":`+tc.items+`}]`))
		})
	}
}

func TestHandler_Http_ServiceWebhooks(t *testing.T) {
	testcases := []struct {
		name   string
		config *openapi.Config
		fields string
	}{
		{
			name: "no webhooks omits the field",
			config: openapitest.NewConfig("3.1.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
			),
			fields: ``,
		},
		{
			name: "one webhook with one method",
			config: openapitest.NewConfig("3.1.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithWebhook("newPet", openapitest.WithOperation("POST")),
			),
			fields: `,"webhooks":[{"name":"newPet","method":"post"}]`,
		},
		{
			name: "webhooks and methods sorted by name and method order",
			config: openapitest.NewConfig("3.1.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithWebhook("petUpdated",
					openapitest.WithOperation("PUT"),
					openapitest.WithOperation("DELETE"),
					openapitest.WithOperation("POST"),
				),
				openapitest.WithWebhook("newPet", openapitest.WithOperation("POST")),
			),
			fields: `,"webhooks":[{"name":"newPet","method":"post"},{"name":"petUpdated","method":"post"},{"name":"petUpdated","method":"put"},{"name":"petUpdated","method":"delete"}]`,
		},
		{
			name: "webhook without operations has no entry",
			config: openapitest.NewConfig("3.1.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithWebhook("empty"),
				openapitest.WithWebhook("newPet", openapitest.WithOperation("POST")),
			),
			fields: `,"webhooks":[{"name":"newPet","method":"post"}]`,
		},
		{
			name: "only webhooks without operations omits the field",
			config: openapitest.NewConfig("3.1.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithWebhook("empty"),
			),
			fields: ``,
		},
		{
			name: "webhook with unresolved reference is skipped",
			config: func() *openapi.Config {
				c := openapitest.NewConfig("3.1.0",
					openapitest.WithInfo("foo", "1.0", "bar"),
					openapitest.WithWebhook("newPet", openapitest.WithOperation("POST")),
				)
				c.Webhooks["broken"] = &openapi.PathRef{}
				return c
			}(),
			fields: `,"webhooks":[{"name":"newPet","method":"post"}]`,
		},
		{
			name: "items and webhooks together",
			config: openapitest.NewConfig("3.1.0",
				openapitest.WithInfo("foo", "1.0", "bar"),
				openapitest.WithPath("/pet", openapitest.WithOperation("GET")),
				openapitest.WithWebhook("newPet", openapitest.WithOperation("POST")),
			),
			fields: `,"items":[{"name":"/pet","method":"get"}],"webhooks":[{"name":"newPet","method":"post"}]`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := New(runtimetest.NewHttpApp(tc.config), static.Api{})

			try.Handler(t,
				http.MethodGet,
				"http://foo.api/api/services",
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasBody(`[{"name":"foo","description":"bar","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}`+tc.fields+`}]`))
		})
	}
}

func TestHandler_Http_List_ExcludesOtherServiceTypes(t *testing.T) {
	kafkaConfig := asyncapi3test.NewConfig(asyncapi3test.WithInfo("kafka-api", "bar", "1.0"))

	testcases := []struct {
		name         string
		app          *runtime.App
		responseBody string
	}{
		{
			name: "http and kafka returns only http",
			app: runtimetest.NewApp(
				runtimetest.WithHttp(openapitest.NewConfig("3.0.0", openapitest.WithInfo("foo", "1.0", "bar"))),
				runtimetest.WithKafka(kafkaConfig),
			),
			responseBody: `[{"name":"foo","description":"bar","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`,
		},
		{
			name:         "only kafka returns empty list",
			app:          runtimetest.NewApp(runtimetest.WithKafka(kafkaConfig)),
			responseBody: `[]`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			try.Handler(t,
				http.MethodGet,
				"http://foo.api/api/services/http",
				nil,
				"",
				New(tc.app, static.Api{}),
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(tc.responseBody))
		})
	}
}

func TestHandler_Http_ConfigRemoved(t *testing.T) {
	// an info whose last file was removed has no config snapshot (nil)
	newApp := func() *runtime.App {
		return runtimetest.NewApp(
			runtimetest.WithHttp(openapitest.NewConfig("3.0.0", openapitest.WithInfo("bar", "1.0", ""))),
			func(app *runtime.App) { app.Http.Set("foo", runtime.NewHttpInfo(nil)) },
		)
	}

	t.Run("service list skips it", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services",
			nil,
			"",
			New(newApp(), static.Api{}),
			try.HasStatusCode(200),
			try.HasBody(`[{"name":"bar","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`))
	})

	t.Run("http service list skips it", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/http",
			nil,
			"",
			New(newApp(), static.Api{}),
			try.HasStatusCode(200),
			try.HasBody(`[{"name":"bar","version":"1.0","type":"http","status":"valid","metrics":{"requests_total":0,"requests_errors_total":0,"request_timestamp":0}}]`))
	})

	for _, url := range []string{
		"http://foo.api/api/services/http/foo",
		"http://foo.api/api/services/http/foo/operations",
		"http://foo.api/api/services/http/foo/openapi.json",
		"http://foo.api/api/services/http/foo/openapi.yaml",
		"http://foo.api/api/services/http/foo/bruno.yaml",
	} {
		t.Run(url+" returns 404", func(t *testing.T) {
			try.Handler(t,
				http.MethodGet,
				url,
				nil,
				"",
				New(newApp(), static.Api{}),
				try.HasStatusCode(404))
		})
	}
}

func TestHandler_Http_ExportBruno_Attachment(t *testing.T) {
	app := runtimetest.NewHttpApp(openapitest.NewConfig("3.0.0", openapitest.WithInfo("foo", "", "")))

	try.Handler(t, http.MethodGet, "http://foo.api/api/services/http/foo/bruno.yaml", nil, "", New(app, static.Api{}),
		try.HasStatusCode(200),
		try.HasHeader("Content-Type", "application/yaml"),
		try.HasHeader("Content-Disposition", `attachment; filename="foo.yaml"`))
}

func TestHandler_Http_ExportBruno_InvalidBaseUrl(t *testing.T) {
	app := runtimetest.NewHttpApp(openapitest.NewConfig("3.0.0", openapitest.WithInfo("foo", "", "")))

	try.Handler(t, http.MethodGet, "http://foo.api/api/services/http/foo/bruno.yaml?baseUrl=%25zz", nil, "", New(app, static.Api{}),
		try.HasStatusCode(400))
}

// petstoreWithOverrides returns an app with GET /pets/{petId} (200, 404, 5XX) and POST /pets (201,
// default) and the handler of its API server.
func petstoreWithOverrides() (*runtime.App, http.Handler) {
	content := openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string")))
	cfg := openapitest.NewConfig("3.0.0",
		openapitest.WithInfo("Petstore", "", ""),
		openapitest.WithPath("/pets/{petId}", openapitest.WithOperation("get",
			openapitest.WithOperationId("getPetById"),
			openapitest.WithResponse(http.StatusOK, content),
			openapitest.WithResponse(http.StatusNotFound, content),
		)),
		openapitest.WithPath("/pets", openapitest.WithOperation("post",
			openapitest.WithResponse(http.StatusCreated, content),
		)),
	)
	get, _ := cfg.Paths.Get("/pets/{petId}")
	get.Value.Get.Responses.Set("5XX", &openapi.ResponseRef{Value: openapitest.NewResponse(content)})
	post, _ := cfg.Paths.Get("/pets")
	post.Value.Post.Responses.Set("default", &openapi.ResponseRef{Value: openapitest.NewResponse(content)})

	app := runtimetest.NewHttpApp(cfg)
	return app, New(app, static.Api{})
}

func TestHandler_Http_Override(t *testing.T) {
	const overrideUrl = "http://foo.api/api/services/http/Petstore/override?method=get&path=/pets/{petId}"

	put := func(t *testing.T, h http.Handler, url, body string, conditions ...try.ResponseCondition) {
		t.Helper()
		try.Handler(t, http.MethodPut, url, map[string]string{"Content-Type": "application/json"}, body, h, conditions...)
	}

	t.Run("PUT sets the override and answers with it", func(t *testing.T) {
		app, h := petstoreWithOverrides()

		put(t, h, overrideUrl, `{"statusCode":503,"delay":2000}`,
			try.HasStatusCode(http.StatusOK),
			try.HasHeader("Content-Type", "application/json"),
			try.AssertBody(func(t *testing.T, body string) {
				var res map[string]any
				require.NoError(t, json.Unmarshal([]byte(body), &res))
				since, err := time.Parse(time.RFC3339, res["since"].(string))
				require.NoError(t, err)
				require.WithinDuration(t, time.Now(), since, time.Minute)
				delete(res, "since")
				require.Equal(t, map[string]any{"method": "get", "path": "/pets/{petId}", "statusCode": float64(503), "delay": float64(2000)}, res)
			}))

		o, ok := app.Http.Get("Petstore").Overrides().Get("GET", "/pets/{petId}")
		require.True(t, ok)
		require.Equal(t, 503, o.StatusCode)
		require.Equal(t, 2*time.Second, o.Delay)
	})

	t.Run("PUT with status only or delay only", func(t *testing.T) {
		_, h := petstoreWithOverrides()

		put(t, h, overrideUrl, `{"statusCode":404}`, try.HasStatusCode(http.StatusOK),
			try.BodyContains(`"statusCode":404,"since"`))
		put(t, h, overrideUrl, `{"delay":300}`, try.HasStatusCode(http.StatusOK),
			try.BodyContains(`"delay":300,"since"`))
	})

	t.Run("PUT replaces the override", func(t *testing.T) {
		app, h := petstoreWithOverrides()

		put(t, h, overrideUrl, `{"statusCode":503}`, try.HasStatusCode(http.StatusOK))
		put(t, h, overrideUrl, `{"delay":300}`, try.HasStatusCode(http.StatusOK))

		o, _ := app.Http.Get("Petstore").Overrides().Get("GET", "/pets/{petId}")
		require.Equal(t, 0, o.StatusCode)
		require.Equal(t, 300*time.Millisecond, o.Delay)
	})

	t.Run("method is case-insensitive and falls back to default", func(t *testing.T) {
		_, h := petstoreWithOverrides()

		put(t, h, "http://foo.api/api/services/http/Petstore/override?method=POST&path=/pets", `{"statusCode":400}`,
			try.HasStatusCode(http.StatusOK), try.BodyContains(`"method":"post"`))
	})

	t.Run("GET returns the override", func(t *testing.T) {
		_, h := petstoreWithOverrides()
		put(t, h, overrideUrl, `{"statusCode":503}`, try.HasStatusCode(http.StatusOK))

		try.Handler(t, http.MethodGet, overrideUrl, nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains(`{"method":"get","path":"/pets/{petId}","statusCode":503,"since":"`))
	})

	t.Run("GET without override", func(t *testing.T) {
		_, h := petstoreWithOverrides()

		try.Handler(t, http.MethodGet, overrideUrl, nil, "", h,
			try.HasStatusCode(http.StatusNotFound),
			try.HasBody(`{"message":"no override for GET /pets/{petId}"}`))
	})

	t.Run("DELETE removes the override, also without one", func(t *testing.T) {
		app, h := petstoreWithOverrides()
		put(t, h, overrideUrl, `{"statusCode":503}`, try.HasStatusCode(http.StatusOK))

		try.Handler(t, http.MethodDelete, overrideUrl, nil, "", h, try.HasStatusCode(http.StatusNoContent), try.HasBody(""))
		_, ok := app.Http.Get("Petstore").Overrides().Get("GET", "/pets/{petId}")
		require.False(t, ok)

		try.Handler(t, http.MethodDelete, overrideUrl, nil, "", h, try.HasStatusCode(http.StatusNoContent))
	})

	invalid := []struct {
		name    string
		url     string
		body    string
		message string
	}{
		{name: "status without definition", url: overrideUrl, body: `{"statusCode":400}`, message: "status code 400 is not defined for GET /pets/{petId}"},
		{name: "status below 100", url: overrideUrl, body: `{"statusCode":99}`, message: "status code 99 must be between 100 and 599"},
		{name: "status above 599", url: overrideUrl, body: `{"statusCode":600}`, message: "status code 600 must be between 100 and 599"},
		{name: "negative delay", url: overrideUrl, body: `{"statusCode":503,"delay":-1}`, message: "delay must not be negative"},
		{name: "empty override", url: overrideUrl, body: `{}`, message: "override needs a status code or a delay"},
		{name: "status is not a number", url: overrideUrl, body: `{"statusCode":"503"}`, message: "invalid body: json: cannot unmarshal string into Go struct field overrideRequest.statusCode of type int"},
		{name: "bad JSON", url: overrideUrl, body: `{`, message: "invalid body: unexpected EOF"},
		{name: "no body", url: overrideUrl, body: ``, message: "invalid body: EOF"},
		{name: "missing method", url: "http://foo.api/api/services/http/Petstore/override?path=/pets/{petId}", body: `{"statusCode":503}`, message: "query parameter method is required"},
		{name: "missing path", url: "http://foo.api/api/services/http/Petstore/override?method=get", body: `{"statusCode":503}`, message: "query parameter path is required"},
	}
	for _, tc := range invalid {
		t.Run("PUT with "+tc.name+" is rejected", func(t *testing.T) {
			app, h := petstoreWithOverrides()

			put(t, h, tc.url, tc.body,
				try.HasStatusCode(http.StatusBadRequest),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(fmt.Sprintf(`{"message":%q}`, tc.message)))

			_, ok := app.Http.Get("Petstore").Overrides().Get("GET", "/pets/{petId}")
			require.False(t, ok)
		})
	}

	t.Run("GET and DELETE need method and path", func(t *testing.T) {
		_, h := petstoreWithOverrides()
		for _, m := range []string{http.MethodGet, http.MethodDelete} {
			try.Handler(t, m, "http://foo.api/api/services/http/Petstore/override?path=/pets/{petId}", nil, "", h,
				try.HasStatusCode(http.StatusBadRequest))
			try.Handler(t, m, "http://foo.api/api/services/http/Petstore/override?method=get", nil, "", h,
				try.HasStatusCode(http.StatusBadRequest))
		}
	})

	t.Run("unknown operation is not found for every method", func(t *testing.T) {
		_, h := petstoreWithOverrides()
		for _, query := range []string{"method=get&path=/dogs", "method=delete&path=/pets/{petId}"} {
			url := "http://foo.api/api/services/http/Petstore/override?" + query
			put(t, h, url, `{"statusCode":200}`, try.HasStatusCode(http.StatusNotFound),
				try.BodyContains(`"message":"operation `))
			try.Handler(t, http.MethodGet, url, nil, "", h, try.HasStatusCode(http.StatusNotFound))
			try.Handler(t, http.MethodDelete, url, nil, "", h, try.HasStatusCode(http.StatusNotFound))
		}
	})

	t.Run("unknown API is not found for every method", func(t *testing.T) {
		_, h := petstoreWithOverrides()
		url := "http://foo.api/api/services/http/Unknown/override?method=get&path=/pets/{petId}"
		put(t, h, url, `{"statusCode":200}`, try.HasStatusCode(http.StatusNotFound))
		try.Handler(t, http.MethodGet, url, nil, "", h, try.HasStatusCode(http.StatusNotFound))
		try.Handler(t, http.MethodDelete, url, nil, "", h, try.HasStatusCode(http.StatusNotFound))
	})

	t.Run("API without config is not found", func(t *testing.T) {
		app := runtimetest.NewApp(func(app *runtime.App) { app.Http.Set("Petstore", runtime.NewHttpInfo(nil)) })
		h := New(app, static.Api{})

		put(t, h, overrideUrl, `{"statusCode":200}`, try.HasStatusCode(http.StatusNotFound))
		try.Handler(t, http.MethodGet, overrideUrl, nil, "", h, try.HasStatusCode(http.StatusNotFound))
		try.Handler(t, http.MethodDelete, overrideUrl, nil, "", h, try.HasStatusCode(http.StatusNotFound))
	})
}

func TestHandler_Http_OverrideInLists(t *testing.T) {
	const operationsUrl = "http://foo.api/api/services/http/Petstore/operations?method=get&path=/pets/{petId}"

	t.Run("operation without override has no override field", func(t *testing.T) {
		_, h := petstoreWithOverrides()

		try.Handler(t, http.MethodGet, operationsUrl, nil, "", h,
			try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) { require.NotContains(t, body, "override") }))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/http/Petstore", nil, "", h,
			try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) { require.NotContains(t, body, "override") }))
	})

	t.Run("operations show the override", func(t *testing.T) {
		app, h := petstoreWithOverrides()
		app.Http.Get("Petstore").Overrides().Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503, Delay: 2 * time.Second})

		try.Handler(t, http.MethodGet, operationsUrl, nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				var ops []struct {
					Override map[string]any `json:"override"`
				}
				require.NoError(t, json.Unmarshal([]byte(body), &ops))
				require.Len(t, ops, 1)
				require.Equal(t, float64(503), ops[0].Override["statusCode"])
				require.Equal(t, float64(2000), ops[0].Override["delay"])
				require.Contains(t, ops[0].Override, "since")
			}))
	})

	t.Run("service shows the override at its operation only", func(t *testing.T) {
		app, h := petstoreWithOverrides()
		app.Http.Get("Petstore").Overrides().Set("GET", "/pets/{petId}", openapi.Override{Delay: 300 * time.Millisecond})

		try.Handler(t, http.MethodGet, "http://foo.api/api/services/http/Petstore", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				var svc struct {
					Paths []struct {
						Path       string `json:"path"`
						Operations []struct {
							Method   string         `json:"method"`
							Override map[string]any `json:"override"`
						} `json:"operations"`
					} `json:"paths"`
				}
				require.NoError(t, json.Unmarshal([]byte(body), &svc))
				require.Len(t, svc.Paths, 2)
				for _, p := range svc.Paths {
					for _, o := range p.Operations {
						if p.Path == "/pets/{petId}" {
							require.Equal(t, float64(300), o.Override["delay"])
							require.NotContains(t, o.Override, "statusCode")
						} else {
							require.Nil(t, o.Override)
						}
					}
				}
			}))
	})
}
