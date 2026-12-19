package openapi_test

import (
	"fmt"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/runtimetest"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

	// withPathHeaderParam defines a header parameter on the PathItem and binds
	// the operations to it as the parser does.
	withPathHeaderParam := func(name string, required bool) openapitest.PathOptions {
		return func(p *openapi.Path) {
			p.Parameters = append(p.Parameters, &openapi.ParameterRef{Value: &openapi.Parameter{
				Name:     name,
				Type:     openapi.ParameterHeader,
				Required: &required,
			}})
			for _, op := range p.Operations() {
				op.Path = p
			}
		}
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
				e.EmitHttp(&common.HttpEventRequest{}, res)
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
				e.EmitHttp(&common.HttpEventRequest{}, res)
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
								withPathHeaderParam("X-Foo", true),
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
								withPathHeaderParam("X-Foo", true),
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
								withPathHeaderParam("X-Foo", true),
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

	_, err := p.RunWebhook(&http.Client{}, s.URL, common.WebhookArgs{})

	require.NoError(t, err)
	require.Nil(t, params[:1][0], "backing array of operation parameters was overwritten")
}
