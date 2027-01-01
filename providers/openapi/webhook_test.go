package openapi_test

import (
	"fmt"
	"io"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/runtimetest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestHandler_Webhook(t *testing.T) {
	addScript := func(e *engine.Engine, src string, args ...any) error {
		src = fmt.Sprintf(src, args...)
		return e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), src))
	}

	setup := func(opts ...runtimetest.Options) (*runtime.App, *engine.Engine) {
		app := runtimetest.NewApp(opts...)
		e := enginetest.NewEngine(engine.WithApp(app))
		app.Engine = e
		return app, e
	}

	var received *http.Request
	record := func(w http.ResponseWriter, r *http.Request) {
		received = r
		w.WriteHeader(http.StatusOK)
	}

	// withPathParam defines a parameter on the PathItem and binds
	// the operations to it as the parser does.
	withPathParam := func(in openapi.Location, name string, required bool) openapitest.PathOptions {
		return func(p *openapi.Path) {
			p.Parameters = append(p.Parameters, &openapi.ParameterRef{Value: &openapi.Parameter{
				Name:     name,
				Type:     in,
				Required: &required,
			}})
			for _, op := range p.Operations() {
				op.Path = p
			}
		}
	}

	// postWebhook is a webhook "foo" with one POST operation answering 200.
	postWebhook := func(opts ...openapitest.OperationOptions) runtimetest.Options {
		return runtimetest.WithHttp(
			openapitest.NewConfig("3.1.0",
				openapitest.WithWebhook("foo",
					openapitest.WithOperation(http.MethodPost,
						append(opts, openapitest.WithResponse(http.StatusOK))...),
				),
			),
		)
	}

	// send calls webhook('foo') with the JavaScript object literal args.
	send := func(e *engine.Engine, url, args string) error {
		return addScript(e, `
			import { webhook } from 'mokapi'
			export default function() {
				webhook('foo', '%s', `+"%s"+`)
			}
		`, url, args)
	}

	warnings := func(hook *test.Hook) []string {
		var messages []string
		for _, entry := range hook.AllEntries() {
			if entry.Level == logrus.WarnLevel {
				messages = append(messages, entry.Message)
			}
		}
		return messages
	}

	postJson := func(opts ...openapitest.PathOptions) runtimetest.Options {
		return runtimetest.WithHttp(
			openapitest.NewConfig("3.1.0",
				openapitest.WithWebhook("foo", append([]openapitest.PathOptions{
					openapitest.WithOperation(http.MethodPost,
						openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
							openapitest.WithSchema(schematest.New("object",
								schematest.WithProperty("foo", schematest.New("string")),
							)),
						)),
						openapitest.WithResponse(http.StatusOK),
					),
				}, opts...)...),
			),
		)
	}

	testcases := []struct {
		name    string
		tls     bool
		handler http.Handler
		test    func(t *testing.T, url string)
	}{
		{
			name: "webhook not found",
			test: func(t *testing.T, url string) {
				_, e := setup()
				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s')
					}
				`, url)
				require.EqualError(t, err, "webhook not found: foo")
			},
		},
		{
			name: "no operation specified",
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo"),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s')
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: no operations specified")
			},
		},
		{
			name: "ambiguous method",
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodGet),
								openapitest.WithOperation(http.MethodPost),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s')
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: multiple operations specified: use args.method to refine")
			},
		},
		{
			name: "set method but request body is required",
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodGet),
								openapitest.WithOperation(http.MethodPost, openapitest.WithRequestBody("", true)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { method: 'post' })
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: request body is required")
			},
		},
		{
			name: "invoke webhook with request body",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost,
									openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
										openapitest.WithSchema(schematest.New("object",
											schematest.WithProperty("foo", schematest.New("string")),
										)),
									)),
									openapitest.WithResponse(http.StatusOK),
								),
							),
						),
					),
				)

				err := addScript(e, `
					import { on, webhook } from 'mokapi'
					export default function() {
						const response = webhook('foo', '%s', { data: { foo: 'bar' } })
						on('http', (req, res) => res.data = response)
					}
				`, url)
				res := &common.HttpEventResponse{}
				e.EmitHttp("", &common.HttpEventRequest{}, res)
				require.NoError(t, err)
				require.Equal(t, &common.WebhookResponse{
					StatusCode: http.StatusOK,
					Headers:    map[string]any{},
				}, res.Data)
			},
		},
		{
			name: "request body validation error",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost,
									openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
										openapitest.WithSchema(schematest.New("object",
											schematest.WithProperty("foo", schematest.New("string")),
										)),
									)),
									openapitest.WithResponse(http.StatusOK),
								),
							),
						),
					),
				)

				err := addScript(e, `
					import { on, webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { data: { foo: 123 } })
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: Validation error count 1:\n\t- #/foo/type: invalid type, expected string but got integer")
			},
		},
		{
			name: "response with body",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{ "foo": "bar" }`))
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost,
									openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
										openapitest.WithSchema(schematest.New("object",
											schematest.WithProperty("foo", schematest.New("string")),
										)),
									)),
									openapitest.WithResponse(http.StatusOK,
										openapitest.WithContent("application/json",
											openapitest.WithSchema(
												schematest.New("object",
													schematest.WithProperty("foo", schematest.New("string")),
												),
											),
										),
									),
								),
							),
						),
					),
				)

				err := addScript(e, `
					import { on, webhook } from 'mokapi'
					export default function() {
						const response = webhook('foo', '%s', { data: { foo: 'bar' } })
						on('http', (req, res) => res.data = response)
					}
				`, url)
				res := &common.HttpEventResponse{}
				e.EmitHttp("", &common.HttpEventRequest{}, res)
				require.NoError(t, err)
				require.Equal(t, &common.WebhookResponse{
					StatusCode: http.StatusOK,
					Data:       map[string]interface{}{"foo": "bar"},
					Headers:    map[string]any{"Content-Type": "application/json"},
				}, res.Data)
			},
		},
		{
			name: "request header missing",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost,
									openapitest.WithHeaderParam("foo", true),
									openapitest.WithResponse(http.StatusOK),
								),
							),
						),
					),
				)

				err := addScript(e, `
					import { on, webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', {  })
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: required header parameter foo not found")
			},
		},
		{
			name: "request header validation error",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost,
									openapitest.WithHeaderParam("foo", true, openapitest.WithParamSchema(schematest.New("integer"))),
									openapitest.WithResponse(http.StatusOK),
								),
							),
						),
					),
				)

				err := addScript(e, `
					import { on, webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { headers: { foo: 'bar' } })
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: failed to parse header parameter foo: Validation error count 1:\n\t- #/type: invalid type, expected integer but got string")
			},
		},
		{
			name:    "request has Content-Type of the single request body content",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postJson())

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { data: { foo: 'bar' } })
					}
				`, url)
				require.NoError(t, err)
				require.Equal(t, "application/json", received.Header.Get("Content-Type"))
			},
		},
		{
			name:    "path level header parameter is required",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
								withPathParam(openapi.ParameterHeader, "X-Foo", true),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', {})
					}
				`, url)
				require.EqualError(t, err, "webhook foo failed: required header parameter X-Foo not found")
			},
		},
		{
			name:    "path level header parameter is sent",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
								withPathParam(openapi.ParameterHeader, "X-Foo", true),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { headers: { 'X-Foo': 'bar' } })
					}
				`, url)
				require.NoError(t, err)
				require.Equal(t, "bar", received.Header.Get("X-Foo"))
			},
		},
		{
			name: "timeout number is milliseconds",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(50 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { timeout: 1000 })
					}
				`, url)
				require.NoError(t, err)
			},
		},
		{
			name: "timeout number elapses",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(500 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { timeout: 50 })
					}
				`, url)
				require.ErrorContains(t, err, "Client.Timeout")
			},
		},
		{
			name: "timeout duration string",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(50 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { timeout: '1s' })
					}
				`, url)
				require.NoError(t, err)
			},
		},
		{
			name: "timeout duration string elapses",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(500 * time.Millisecond)
				w.WriteHeader(http.StatusOK)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { timeout: '50ms' })
					}
				`, url)
				require.ErrorContains(t, err, "Client.Timeout")
			},
		},
		{
			name:    "insecure accepts self-signed certificate",
			tls:     true,
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { insecure: true })
					}
				`, url)
				require.NoError(t, err)
			},
		},
		{
			name:    "content type with parameters matches request body content",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postJson())

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', {
							data: { foo: 'bar' },
							headers: { 'Content-Type': 'application/json; charset=utf-8' }
						})
					}
				`, url)
				require.NoError(t, err)
			},
		},
		{
			name:    "header declared on path and operation is sent once",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost,
									openapitest.WithHeaderParam("X-Foo", false),
									openapitest.WithResponse(http.StatusOK),
								),
								withPathParam(openapi.ParameterHeader, "X-Foo", true),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { headers: { 'X-Foo': 'bar' } })
					}
				`, url)
				require.NoError(t, err)
				require.Equal(t, []string{"bar"}, received.Header.Values("X-Foo"))
			},
		},
		{
			name:    "body with Content-Type header sends that Content-Type",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postJson())

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', {
							body: '{"foo":"bar"}',
							headers: { 'Content-Type': 'application/json; charset=utf-8' }
						})
					}
				`, url)
				require.NoError(t, err)
				require.Equal(t, "application/json; charset=utf-8", received.Header.Get("Content-Type"))
			},
		},
		{
			name:    "invalid timeout type raises an error",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postJson())

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', { data: { foo: 'bar' }, timeout: true })
					}
				`, url)
				require.ErrorContains(t, err, "unexpected type for 'timeout': got Boolean, expected Number or String")
				require.Nil(t, received)
			},
		},
		{
			name: "follows a redirect",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					http.Redirect(w, r, "/target", http.StatusTemporaryRedirect)
					return
				}
				record(w, r)
			}),
			test: func(t *testing.T, url string) {
				_, e := setup(
					runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							),
						),
					),
				)

				err := addScript(e, `
					import { webhook } from 'mokapi'
					export default function() {
						webhook('foo', '%s', {})
					}
				`, url)
				require.NoError(t, err)
				require.Equal(t, "/target", received.URL.Path)
			},
		},
		{
			name:    "query parameter is sent",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithQueryParam("event", true,
					openapitest.WithParamSchema(schematest.New("string", schematest.WithEnumValues("created", "updated"))))))

				err := send(e, url, `{ query: { event: 'created' } }`)
				require.NoError(t, err)
				require.Equal(t, "event=created", received.URL.RawQuery)
			},
		},
		{
			name:    "required query parameter missing",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithQueryParam("event", true)))

				err := send(e, url, `{}`)
				require.EqualError(t, err, "webhook foo failed: required query parameter event not found")
				require.Nil(t, received)
			},
		},
		{
			name:    "query parameter validation error",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithQueryParam("event", true,
					openapitest.WithParamSchema(schematest.New("string", schematest.WithEnumValues("created", "updated"))))))

				err := send(e, url, `{ query: { event: 'deleted' } }`)
				require.ErrorContains(t, err, "webhook foo failed: failed to parse query parameter event: ")
				require.Nil(t, received)
			},
		},
		{
			name:    "query values in the URL are kept in order and the parameter is appended",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithQueryParam("event", true)))

				err := send(e, url+"?source=mokapi", `{ query: { event: 'created' } }`)
				require.NoError(t, err)
				require.Equal(t, "source=mokapi&event=created", received.URL.RawQuery)
			},
		},
		{
			name:    "query parameter replaces the URL value with the same name",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithQueryParam("event", true)))

				err := send(e, url+"?event=old&source=mokapi", `{ query: { event: 'created' } }`)
				require.NoError(t, err)
				require.Equal(t, "source=mokapi&event=created", received.URL.RawQuery)
			},
		},
		{
			name:    "query array without explode is sent as one value",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithQueryParam("ids", false,
					openapitest.WithParamSchema(schematest.New("array", schematest.WithItems("integer"))),
					openapitest.WithStyle("form"), openapitest.WithExplode(false))))

				err := send(e, url, `{ query: { ids: [1, 2] } }`)
				require.NoError(t, err)
				require.Equal(t, "ids=1%2C2", received.URL.RawQuery)
			},
		},
		{
			name:    "cookie parameters are sent in one header in declaration order",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(
					openapitest.WithCookieParam("a", false),
					openapitest.WithCookieParam("b", false),
				))

				err := send(e, url, `{ cookies: { b: 2, a: 'x' } }`)
				require.NoError(t, err)
				require.Equal(t, []string{"a=x; b=2"}, received.Header.Values("Cookie"))
			},
		},
		{
			name:    "required cookie parameter missing",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithCookieParam("session", true)))

				err := send(e, url, `{}`)
				require.EqualError(t, err, "webhook foo failed: required cookie parameter session not found")
			},
		},
		{
			name:    "cookie parameter validation error",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithCookieParam("session", true,
					openapitest.WithParamSchema(schematest.New("integer")))))

				err := send(e, url, `{ cookies: { session: 'abc' } }`)
				require.ErrorContains(t, err, "webhook foo failed: failed to parse cookie parameter session: ")
			},
		},
		{
			name:    "path level query and cookie parameters are sent",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(runtimetest.WithHttp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithWebhook("foo",
							openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
							withPathParam(openapi.ParameterQuery, "event", true),
							withPathParam(openapi.ParameterCookie, "session", true),
						),
					),
				))

				err := send(e, url, `{ query: { event: 'created' }, cookies: { session: 'abc' } }`)
				require.NoError(t, err)
				require.Equal(t, "event=created", received.URL.RawQuery)
				require.Equal(t, "session=abc", received.Header.Get("Cookie"))
			},
		},
		{
			name:    "path level query and cookie parameters are required",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				pathLevel := func() runtimetest.Options {
					return runtimetest.WithHttp(
						openapitest.NewConfig("3.1.0",
							openapitest.WithWebhook("foo",
								openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
								withPathParam(openapi.ParameterQuery, "event", true),
								withPathParam(openapi.ParameterCookie, "session", true),
							),
						),
					)
				}

				_, e := setup(pathLevel())
				err := send(e, url, `{ cookies: { session: 'abc' } }`)
				require.EqualError(t, err, "webhook foo failed: required query parameter event not found")

				_, e = setup(pathLevel())
				err = send(e, url, `{ query: { event: 'created' } }`)
				require.EqualError(t, err, "webhook foo failed: required cookie parameter session not found")
			},
		},
		{
			name:    "query and cookie declared on path and operation are sent once",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(runtimetest.WithHttp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithWebhook("foo",
							openapitest.WithOperation(http.MethodPost,
								openapitest.WithQueryParam("event", false),
								openapitest.WithCookieParam("session", false),
								openapitest.WithResponse(http.StatusOK),
							),
							withPathParam(openapi.ParameterQuery, "event", true),
							withPathParam(openapi.ParameterCookie, "session", true),
						),
					),
				))

				err := send(e, url, `{ query: { event: 'created' }, cookies: { session: 'abc' } }`)
				require.NoError(t, err)
				require.Equal(t, "event=created", received.URL.RawQuery)
				require.Equal(t, []string{"session=abc"}, received.Header.Values("Cookie"))
			},
		},
		{
			name:    "query names that differ in case are two parameters",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(runtimetest.WithHttp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithWebhook("foo",
							openapitest.WithOperation(http.MethodPost,
								openapitest.WithQueryParam("event", true),
								openapitest.WithResponse(http.StatusOK),
							),
							withPathParam(openapi.ParameterQuery, "Event", true),
						),
					),
				))

				err := send(e, url, `{ query: { Event: 'a', event: 'b' } }`)
				require.NoError(t, err)
				require.Equal(t, "Event=a&event=b", received.URL.RawQuery)
			},
		},
		{
			name:    "cookie names that differ in case are two parameters",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(runtimetest.WithHttp(
					openapitest.NewConfig("3.1.0",
						openapitest.WithWebhook("foo",
							openapitest.WithOperation(http.MethodPost,
								openapitest.WithCookieParam("session", true),
								openapitest.WithResponse(http.StatusOK),
							),
							withPathParam(openapi.ParameterCookie, "Session", true),
						),
					),
				))

				err := send(e, url, `{ cookies: { Session: 'a', session: 'b' } }`)
				require.NoError(t, err)
				require.Equal(t, "Session=a; session=b", received.Header.Get("Cookie"))
			},
		},
		{
			name:    "path parameter is skipped with a warning and the webhook is sent",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				hook := test.NewGlobal()
				_, e := setup(postWebhook(openapitest.WithOperationParam("id", true)))

				err := send(e, url, `{}`)
				require.NoError(t, err)
				require.NotNil(t, received)
				require.Equal(t, []string{"webhook parameter 'id' in path is not supported and is ignored"}, warnings(hook))
			},
		},
		{
			name:    "querystring parameter is skipped with a warning",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				hook := test.NewGlobal()
				_, e := setup(runtimetest.WithHttp(
					openapitest.NewConfig("3.2.0",
						openapitest.WithWebhook("foo",
							openapitest.WithOperation(http.MethodPost,
								func(o *openapi.Operation) {
									o.Parameters = append(o.Parameters, &openapi.ParameterRef{Value: &openapi.Parameter{
										Name: "all", Type: openapi.ParameterQueryString, Required: new(true),
									}})
								},
								openapitest.WithResponse(http.StatusOK)),
						),
					),
				))

				err := send(e, url, `{}`)
				require.NoError(t, err)
				require.NotNil(t, received)
				require.Equal(t, []string{"webhook parameter 'all' in querystring is not supported and is ignored"}, warnings(hook))
			},
		},
		{
			name:    "undeclared query, cookie and header keys are not sent and warned once each",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				hook := test.NewGlobal()
				_, e := setup(postWebhook(openapitest.WithQueryParam("event", false)))

				err := send(e, url, `{
					query: { event: 'created', evnt: 'typo' },
					cookies: { session: 'abc' },
					headers: { 'X-Foo': 'bar' }
				}`)
				require.NoError(t, err)
				require.Equal(t, "event=created", received.URL.RawQuery)
				require.Empty(t, received.Header.Get("Cookie"))
				require.Empty(t, received.Header.Get("X-Foo"))
				require.Equal(t, []string{
					"webhook query parameter 'evnt' is not defined in the spec and is not sent",
					"webhook cookie parameter 'session' is not defined in the spec and is not sent",
					"webhook header parameter 'X-Foo' is not defined in the spec and is not sent",
				}, warnings(hook))
			},
		},
		{
			name:    "Content-Type in headers gives no warning",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				hook := test.NewGlobal()
				_, e := setup(postJson())

				err := send(e, url, `{ data: { foo: 'bar' }, headers: { 'Content-Type': 'application/json' } }`)
				require.NoError(t, err)
				require.Empty(t, warnings(hook))
			},
		},
		{
			name:    "body without Content-Type sends the content type of the only request body content",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postJson())

				err := send(e, url, `{ body: '{"foo":"bar"}' }`)
				require.NoError(t, err)
				require.Equal(t, "application/json", received.Header.Get("Content-Type"))
			},
		},
		{
			name:    "body without Content-Type and several request body contents",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(postWebhook(openapitest.WithRequestBody("", true,
					openapitest.WithRequestContent("application/json"),
					openapitest.WithRequestContent("text/plain"),
				)))

				err := send(e, url, `{ body: 'foo' }`)
				require.EqualError(t, err, "webhook foo failed: multiple request body contents specified: use args.headers to refine")
				require.Nil(t, received)
			},
		},
		{
			name:    "webhook of an OpenAPI 3.0 spec can be sent",
			handler: http.HandlerFunc(record),
			test: func(t *testing.T, url string) {
				_, e := setup(runtimetest.WithHttp(
					openapitest.NewConfig("3.0.3",
						openapitest.WithWebhook("foo",
							openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
						),
					),
				))

				err := send(e, url, `{}`)
				require.NoError(t, err)
				require.NotNil(t, received)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			received = nil
			var s *httptest.Server
			if tc.tls {
				s = httptest.NewTLSServer(tc.handler)
			} else {
				s = httptest.NewServer(tc.handler)
			}
			defer s.Close()

			tc.test(t, s.URL)
		})
	}
}

func TestPath_RunWebhook_DoesNotModifyOperationParameters(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer s.Close()

	// spare capacity lets append write into the operation's backing array
	params := make(openapi.Parameters, 0, 2)
	op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK))
	op.Parameters = params
	p := openapitest.NewPath(openapitest.UseOperation(http.MethodPost, op))
	p.Parameters = openapi.Parameters{{Value: &openapi.Parameter{Name: "X-Foo", Type: openapi.ParameterHeader}}}
	op.Path = p

	_, _, err := p.RunWebhook(&http.Client{}, s.URL, common.WebhookArgs{})

	require.NoError(t, err)
	require.Nil(t, params[:1][0], "backing array of operation parameters was overwritten")
}

func TestPath_RunWebhook_Log(t *testing.T) {
	jsonBody := openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
		openapitest.WithSchema(schematest.New("object", schematest.WithProperty("id", schematest.New("integer")))),
	))
	respondJson := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Foo", "bar")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}

	testcases := []struct {
		name    string
		handler http.HandlerFunc
		client  *http.Client
		path    *openapi.Path
		url     func(serverUrl string) string
		args    common.WebhookArgs
		test    func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error)
	}{
		{
			name:    "request and response are logged",
			handler: respondJson,
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost,
				openapitest.WithOperationInfo("", "", "", true),
				openapitest.WithQueryParam("event", true),
				openapitest.WithCookieParam("session", false),
				openapitest.WithHeaderParam("X-Signature", true),
				jsonBody,
				openapitest.WithResponse(http.StatusAccepted, openapitest.WithContent("application/json",
					openapitest.WithSchema(schematest.New("object", schematest.WithProperty("ok", schematest.New("boolean")))),
				)),
			)),
			url: func(u string) string { return u + "/hooks?source=mokapi" },
			args: common.WebhookArgs{
				Query:   map[string]any{"event": "created"},
				Cookies: map[string]any{"session": "abc"},
				Headers: map[string]any{"X-Signature": "sig"},
				Data:    map[string]any{"id": 1},
			},
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.NoError(t, err)
				require.Equal(t, http.StatusAccepted, res.StatusCode)
				require.NotNil(t, l)
				require.Equal(t, http.MethodPost, l.Request.Method)
				require.True(t, strings.HasSuffix(l.Request.Url, "/hooks?source=mokapi&event=created"), l.Request.Url)
				require.Equal(t, "application/json", l.Request.ContentType)
				require.JSONEq(t, `{"id":1}`, l.Request.Body)
				require.True(t, l.Deprecated)
				require.Len(t, l.Request.Parameters, 3)
				params := map[string]openapi.HttpParameter{}
				for _, p := range l.Request.Parameters {
					params[p.Type+":"+p.Name] = p
				}
				require.Equal(t, `"created"`, params["query:event"].Value)
				require.Equal(t, "event=created", *params["query:event"].Raw)
				require.Equal(t, `"abc"`, params["cookie:session"].Value)
				require.Equal(t, "abc", *params["cookie:session"].Raw)
				require.Equal(t, `"sig"`, params["header:X-Signature"].Value)
				require.Equal(t, "sig", *params["header:X-Signature"].Raw)

				require.Equal(t, http.StatusAccepted, l.Response.StatusCode)
				require.Equal(t, `{"ok":true}`, l.Response.Body)
				require.Equal(t, len(`{"ok":true}`), l.Response.Size)
				require.Equal(t, "bar", l.Response.Headers["X-Foo"])
				require.Equal(t, "application/json", l.Response.Headers["Content-Type"])
				require.GreaterOrEqual(t, l.Duration, int64(0))
				require.Empty(t, l.Error)
			},
		},
		{
			name: "receiver not reachable",
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK))),
			url:  func(string) string { return "http://127.0.0.1:1/hooks" },
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.Error(t, err)
				require.Nil(t, res)
				require.NotNil(t, l)
				require.Equal(t, http.MethodPost, l.Request.Method)
				require.Equal(t, "http://127.0.0.1:1/hooks", l.Request.Url)
				require.Nil(t, l.Response)
				require.Contains(t, l.Error, "connection refused")
				require.Equal(t, &events.Failure{Status: "Not delivered", Reason: l.Error}, l.Failure())
			},
		},
		{
			name: "receiver does not answer in time",
			handler: func(w http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
			client: &http.Client{Timeout: 50 * time.Millisecond},
			path:   openapitest.NewPath(openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK))),
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.Error(t, err)
				require.NotNil(t, l)
				require.Nil(t, l.Response)
				require.Contains(t, l.Error, "Client.Timeout")
			},
		},
		{
			name: "status without response definition",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusTeapot)
			},
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK))),
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.EqualError(t, err, "no response for '418' specified")
				require.Nil(t, res)
				require.NotNil(t, l)
				require.Equal(t, http.StatusTeapot, l.Response.StatusCode)
				require.Equal(t, "no response for '418' specified", l.Error)
				require.Equal(t, &events.Failure{Status: "418 I'm a teapot", Reason: l.Error}, l.Failure())
			},
		},
		{
			name: "response content does not match the spec",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("hello"))
			},
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK,
				openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("object")))))),
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.Error(t, err)
				require.NotNil(t, l)
				require.Equal(t, http.StatusOK, l.Response.StatusCode)
				require.Equal(t, "hello", l.Response.Body)
				require.Equal(t, err.Error(), l.Error)
				require.Contains(t, l.Error, "text/plain")
				require.Equal(t, &events.Failure{Status: "200 OK", Reason: l.Error}, l.Failure())
			},
		},
		{
			name: "no operations",
			path: openapitest.NewPath(),
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.EqualError(t, err, "no operations specified")
				require.Nil(t, l)
			},
		},
		{
			name: "ambiguous method",
			path: openapitest.NewPath(
				openapitest.WithOperation(http.MethodGet),
				openapitest.WithOperation(http.MethodPost),
			),
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.EqualError(t, err, "multiple operations specified: use args.method to refine")
				require.Nil(t, l)
			},
		},
		{
			name: "method not found",
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost)),
			args: common.WebhookArgs{Method: "put"},
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.EqualError(t, err, "method put not found")
				require.Nil(t, l)
			},
		},
		{
			name: "required parameter missing",
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost,
				openapitest.WithQueryParam("event", true))),
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.EqualError(t, err, "required query parameter event not found")
				require.Nil(t, l)
			},
		},
		{
			name: "request body does not match the spec",
			path: openapitest.NewPath(openapitest.WithOperation(http.MethodPost, jsonBody,
				openapitest.WithResponse(http.StatusOK))),
			args: common.WebhookArgs{Data: map[string]any{"id": "not a number"}},
			test: func(t *testing.T, res *common.WebhookResponse, l *openapi.HttpLog, err error) {
				require.Error(t, err)
				require.Nil(t, l)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			handler := tc.handler
			if handler == nil {
				handler = func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
			}
			s := httptest.NewServer(handler)
			defer s.Close()

			client := tc.client
			if client == nil {
				client = &http.Client{}
			}
			urlOf := tc.url
			if urlOf == nil {
				urlOf = func(u string) string { return u }
			}

			res, l, err := tc.path.RunWebhook(client, urlOf(s.URL), tc.args)
			tc.test(t, res, l, err)
		})
	}
}

// A webhook without data and body sends no request body and no Content-Type if the request
// body is optional.
func TestPath_RunWebhook_OptionalRequestBody(t *testing.T) {
	jsonObject := openapitest.WithRequestContent("application/json",
		openapitest.WithSchema(schematest.New("object", schematest.WithProperty("id", schematest.New("integer")))))

	var received *http.Request
	var receivedBody string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer s.Close()

	run := func(t *testing.T, body openapitest.OperationOptions, args common.WebhookArgs) (*openapi.HttpLog, error) {
		received, receivedBody = nil, ""
		p := openapitest.NewPath(openapitest.WithOperation(http.MethodPost, body, openapitest.WithResponse(http.StatusOK)))
		_, l, err := p.RunWebhook(&http.Client{}, s.URL, args)
		return l, err
	}

	t.Run("without data and body nothing is sent", func(t *testing.T) {
		testcases := []struct {
			name string
			body openapitest.OperationOptions
			args common.WebhookArgs
		}{
			{"JSON with schema", optionalBody(false, jsonObject), common.WebhookArgs{}},
			{"JSON with schema, required false", optionalBody(true, jsonObject), common.WebhookArgs{}},
			{"JSON without schema", optionalBody(false, openapitest.WithRequestContent("application/json")), common.WebhookArgs{}},
			{"string schema", optionalBody(false, openapitest.WithRequestContent("text/plain", openapitest.WithSchema(schematest.New("string")))), common.WebhookArgs{}},
			{"several contents", optionalBody(false, jsonObject, openapitest.WithRequestContent("text/plain")), common.WebhookArgs{}},
			{"Content-Type in args.headers", optionalBody(false, jsonObject), common.WebhookArgs{Headers: map[string]any{"Content-Type": "application/json"}}},
		}
		for _, tc := range testcases {
			t.Run(tc.name, func(t *testing.T) {
				l, err := run(t, tc.body, tc.args)

				require.NoError(t, err)
				require.NotNil(t, received)
				require.Equal(t, "", receivedBody)
				require.Empty(t, received.Header.Get("Content-Type"))
				require.Equal(t, "", l.Request.Body)
				require.Equal(t, "", l.Request.ContentType)
			})
		}
	})

	t.Run("a required body is still required", func(t *testing.T) {
		_, err := run(t, openapitest.WithRequestBody("", true, jsonObject), common.WebhookArgs{})

		require.EqualError(t, err, "request body is required")
		require.Nil(t, received)
	})

	t.Run("data with falsy values is sent", func(t *testing.T) {
		testcases := []struct {
			name     string
			content  openapitest.RequestBodyOptions
			data     any
			expected string
		}{
			{"zero", openapitest.WithRequestContent("application/json", openapitest.WithSchema(schematest.New("integer"))), 0, "0"},
			{"false", openapitest.WithRequestContent("application/json", openapitest.WithSchema(schematest.New("boolean"))), false, "false"},
			{"empty string", openapitest.WithRequestContent("application/json", openapitest.WithSchema(schematest.New("string"))), "", `""`},
		}
		for _, tc := range testcases {
			t.Run(tc.name, func(t *testing.T) {
				l, err := run(t, optionalBody(false, tc.content), common.WebhookArgs{Data: tc.data})

				require.NoError(t, err)
				require.Equal(t, tc.expected, receivedBody)
				require.Equal(t, "application/json", received.Header.Get("Content-Type"))
				require.Equal(t, tc.expected, l.Request.Body)
			})
		}
	})

	t.Run("body with data is sent", func(t *testing.T) {
		l, err := run(t, optionalBody(false, jsonObject), common.WebhookArgs{Data: map[string]any{"id": 1}})

		require.NoError(t, err)
		require.JSONEq(t, `{"id":1}`, receivedBody)
		require.Equal(t, "application/json", l.Request.ContentType)
	})
}
