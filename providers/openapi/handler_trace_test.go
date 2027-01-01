package openapi_test

import (
	"encoding/json"
	"io"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// serveTraced serves the request and returns the response and the trace of the logged request.
// emitter is the event emitter of the handler, nil without scripts.
func serveTraced(t *testing.T, cfg *openapi.Config, r *http.Request, emitter common.HttpEventEmitter, opts ...openapi.HandlerOption) (*httptest.ResponseRecorder, []openapi.TraceStep) {
	t.Helper()
	logrus.SetOutput(io.Discard)
	m := &events.StoreManager{}
	m.SetStore(10, events.NewTraits().WithNamespace("http"))
	if emitter == nil {
		emitter = enginetest.HttpEventHandlerFunc(nil)
	}

	rr := httptest.NewRecorder()
	h := openapi.NewHandler(cfg, emitter, m, opts...)
	if err := h.ServeHTTP(rr, r); err != nil {
		return rr, err.Trace
	}

	var logs []*openapi.HttpLog
	for _, e := range m.GetEvents(events.NewTraits()) {
		// a stream also stores its messages
		if l, ok := e.Data.(*openapi.HttpLog); ok {
			logs = append(logs, l)
		}
	}
	require.Len(t, logs, 1)
	return rr, logs[0].Snapshot().Trace
}

func kinds(trace []openapi.TraceStep) []openapi.TraceStepKind {
	var result []openapi.TraceStepKind
	for _, s := range trace {
		result = append(result, s.Kind)
	}
	return result
}

func step(t *testing.T, trace []openapi.TraceStep, kind openapi.TraceStepKind) openapi.TraceStep {
	t.Helper()
	for _, s := range trace {
		if s.Kind == kind {
			return s
		}
	}
	require.Failf(t, "step not found", "no %s step in %v", kind, kinds(trace))
	return openapi.TraceStep{}
}

func petConfig(opts ...openapitest.OperationOptions) *openapi.Config {
	return openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
		openapitest.WithPath("/pets/{petId}", openapitest.WithOperation(http.MethodGet,
			append([]openapitest.OperationOptions{
				openapitest.WithOperationId("getPetById"),
				openapitest.WithOperationParam("petId", true, openapitest.WithParamSchema(schematest.New("integer"))),
			}, opts...)...,
		)),
	)
}

func TestHandler_Trace_Steps(t *testing.T) {
	jsonResponse := func(status int, opts ...openapitest.ContentOptions) openapitest.OperationOptions {
		if len(opts) == 0 {
			opts = append(opts, openapitest.WithSchema(schematest.New("string")))
		}
		return openapitest.WithResponse(status, openapitest.WithContent("application/json", opts...))
	}
	get := func(accept string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "http://localhost/pets/12", nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		return r
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "steps in the order of the specification",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, petConfig(jsonResponse(200)), get(""), nil)

				require.Equal(t, []openapi.TraceStepKind{
					openapi.TraceOperation, openapi.TraceRequest, openapi.TraceStatus,
					openapi.TraceContentType, openapi.TraceData, openapi.TraceResponse,
				}, kinds(trace))
				require.Equal(t, openapi.TraceStep{Kind: openapi.TraceOperation, Method: "GET", Path: "/pets/{petId}", OperationId: "getPetById"}, trace[0])
			},
		},
		{
			name: "status is the first success response",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, petConfig(
					openapitest.WithResponse(400), jsonResponse(201), jsonResponse(200)), get(""), nil)

				s := step(t, trace, openapi.TraceStatus)
				require.Equal(t, 201, s.StatusCode)
				require.Equal(t, "firstSuccess", s.Reason)
			},
		},
		{
			name: "status is default if no success response is defined",
			test: func(t *testing.T) {
				defaultResponse := func(o *openapi.Operation) {
					o.Responses.Set("default", &openapi.ResponseRef{Value: openapitest.NewResponse(
						openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))))})
				}

				_, trace := serveTraced(t, petConfig(openapitest.WithResponse(404), defaultResponse), get(""), nil)

				s := step(t, trace, openapi.TraceStatus)
				require.Equal(t, 200, s.StatusCode)
				require.Equal(t, "default", s.Reason)
			},
		},
		{
			name: "content type matches the Accept header",
			test: func(t *testing.T) {
				cfg := petConfig(openapitest.WithResponse(200,
					openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))),
					openapitest.WithContent("application/xml", openapitest.WithSchema(schematest.New("string"))),
				))

				_, trace := serveTraced(t, cfg, get("application/xml"), nil)

				require.Equal(t, openapi.TraceStep{
					Kind: openapi.TraceContentType, ContentType: "application/xml", Reason: "accept",
					Accept: "application/xml", Matched: "application/xml",
				}, step(t, trace, openapi.TraceContentType))
			},
		},
		{
			name: "content type without Accept header",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, petConfig(jsonResponse(200)), get(""), nil)

				s := step(t, trace, openapi.TraceContentType)
				require.Equal(t, "noAccept", s.Reason)
				require.Equal(t, "application/json", s.ContentType)
				require.Empty(t, s.Accept)
			},
		},
		{
			name: "random type for a wildcard entry",
			test: func(t *testing.T) {
				cfg := petConfig(openapitest.WithResponse(200,
					openapitest.WithContent("application/*", openapitest.WithSchema(schematest.New("string")))))

				_, trace := serveTraced(t, cfg, get("application/*"), nil)

				s := step(t, trace, openapi.TraceContentType)
				require.Equal(t, "wildcard", s.Reason)
				require.Equal(t, "application/*", s.Matched)
				require.True(t, strings.HasPrefix(s.ContentType, "application/"))
				require.NotEqual(t, "application/*", s.ContentType)
			},
		},
		{
			name: "application/json for a wildcard entry is not a random type",
			test: func(t *testing.T) {
				cfg := petConfig(openapitest.WithResponse(200,
					openapitest.WithContent("application/*", openapitest.WithSchema(schematest.New("object")))))

				for accept, reason := range map[string]string{"": "noAccept", "application/*": "accept"} {
					_, trace := serveTraced(t, cfg, get(accept), nil)

					s := step(t, trace, openapi.TraceContentType)
					require.Equal(t, reason, s.Reason, "accept %q", accept)
					require.Equal(t, "application/*", s.Matched)
					require.Equal(t, "application/json", s.ContentType)
				}
			},
		},
		{
			name: "no content defined has no content type step and data none",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, petConfig(openapitest.WithResponse(200)), get(""), nil)

				require.Equal(t, []openapi.TraceStepKind{
					openapi.TraceOperation, openapi.TraceRequest, openapi.TraceStatus, openapi.TraceData, openapi.TraceResponse,
				}, kinds(trace))
				require.Equal(t, "none", step(t, trace, openapi.TraceData).Source)
			},
		},
		{
			name: "data from the schema",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, petConfig(jsonResponse(200)), get(""), nil)

				require.Equal(t, openapi.TraceStep{Kind: openapi.TraceData, Source: "schema"}, step(t, trace, openapi.TraceData))
			},
		},
		{
			name: "data from the example",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, petConfig(jsonResponse(200,
					openapitest.WithSchema(schematest.New("string")), openapitest.WithExampleValue("rex"))), get(""), nil)

				require.Equal(t, openapi.TraceStep{Kind: openapi.TraceData, Source: "example"}, step(t, trace, openapi.TraceData))
			},
		},
		{
			name: "data from one of the examples",
			test: func(t *testing.T) {
				mt := openapitest.NewContent(openapitest.WithSchema(schematest.New("string")))
				mt.Examples = openapi.Examples{
					"dog": {Value: &openapi.Example{Value: "rex"}},
					"cat": {Value: &openapi.Example{Value: "tom"}},
					"cow": {Value: &openapi.Example{Value: "bess"}},
				}
				cfg := petConfig(openapitest.WithResponse(200, openapitest.UseContent("application/json", mt)))

				_, trace := serveTraced(t, cfg, get(""), nil)

				s := step(t, trace, openapi.TraceData)
				require.Equal(t, "examples", s.Source)
				require.Equal(t, 3, s.Examples)
				require.Contains(t, []string{"dog", "cat", "cow"}, s.Example)
			},
		},
		{
			name: "example without value counts as schema",
			test: func(t *testing.T) {
				mt := openapitest.NewContent(openapitest.WithSchema(schematest.New("string")))
				mt.Examples = openapi.Examples{"dog": {}}
				cfg := petConfig(openapitest.WithResponse(200, openapitest.UseContent("application/json", mt)))

				_, trace := serveTraced(t, cfg, get(""), nil)

				require.Equal(t, "schema", step(t, trace, openapi.TraceData).Source)
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, tc.test)
	}
}

func TestHandler_Trace_Errors(t *testing.T) {
	jsonResponse := openapitest.WithResponse(200,
		openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))))
	post := func(contentType, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/pets", strings.NewReader(body))
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		return r
	}
	postConfig := func(opts ...openapitest.OperationOptions) *openapi.Config {
		return openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodPost,
				append([]openapitest.OperationOptions{
					openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
						openapitest.WithSchema(schematest.New("object", schematest.WithProperty("name", schematest.New("string")), schematest.WithRequired("name"))))),
				}, opts...)...)))
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "invalid operation ends the trace with the operation",
			test: func(t *testing.T) {
				cfg := petConfig(jsonResponse, openapitest.WithOperationErrors(openapi.Error{Message: "broken $ref"}))

				rr, trace := serveTraced(t, cfg, httptest.NewRequest(http.MethodGet, "http://localhost/pets/1", nil), nil)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Len(t, trace, 1)
				require.Equal(t, openapi.TraceOperation, trace[0].Kind)
				require.Contains(t, trace[0].Error, "broken $ref")
			},
		},
		{
			name: "invalid parameter puts the trace on the error",
			test: func(t *testing.T) {
				h := openapi.NewHandler(petConfig(jsonResponse), enginetest.HttpEventHandlerFunc(nil), &events.StoreManager{})

				err := h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/pets/abc", nil))

				require.NotNil(t, err)
				require.Equal(t, http.StatusInternalServerError, err.StatusCode)
				require.Len(t, err.Trace, 2)
				require.Equal(t, "getPetById", err.Trace[0].OperationId)
				require.Equal(t, openapi.TraceRequest, err.Trace[1].Kind)
				require.Equal(t, err.Message, err.Trace[1].Error)
			},
		},
		{
			name: "invalid body ends the trace with the request step",
			test: func(t *testing.T) {
				rr, trace := serveTraced(t, postConfig(jsonResponse), post("application/json", `{"age": 3}`), nil)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, []openapi.TraceStepKind{openapi.TraceOperation, openapi.TraceRequest}, kinds(trace))
				require.NotEmpty(t, trace[1].Error)
			},
		},
		{
			name: "invalid body wins over an unsupported Accept header",
			test: func(t *testing.T) {
				r := post("application/json", `{"age": 3}`)
				r.Header.Set("Accept", "text/csv")

				rr, trace := serveTraced(t, postConfig(jsonResponse), r, nil)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, openapi.TraceRequest, trace[len(trace)-1].Kind)
				require.NotEmpty(t, trace[len(trace)-1].Error)
			},
		},
		{
			name: "invalid body wins over a missing success response",
			test: func(t *testing.T) {
				rr, trace := serveTraced(t, postConfig(openapitest.WithResponse(404)), post("application/json", `{"age": 3}`), nil)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, openapi.TraceRequest, trace[len(trace)-1].Kind)
			},
		},
		{
			name: "no success response ends the trace with the status step",
			test: func(t *testing.T) {
				rr, trace := serveTraced(t, petConfig(openapitest.WithResponse(404)),
					httptest.NewRequest(http.MethodGet, "http://localhost/pets/1", nil), nil)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, []openapi.TraceStepKind{openapi.TraceOperation, openapi.TraceRequest, openapi.TraceStatus}, kinds(trace))
				require.Contains(t, trace[2].Error, "neither success response")
			},
		},
		{
			name: "unsupported Accept ends the trace with the content type step",
			test: func(t *testing.T) {
				r := httptest.NewRequest(http.MethodGet, "http://localhost/pets/1", nil)
				r.Header.Set("Accept", "text/csv")

				rr, trace := serveTraced(t, petConfig(jsonResponse), r, nil)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				last := trace[len(trace)-1]
				require.Equal(t, openapi.TraceContentType, last.Kind)
				require.Equal(t, "text/csv", last.Accept)
				require.Contains(t, last.Error, "none of requests content type(s) are supported")
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, tc.test)
	}
}

// scriptEngine returns an engine with the script that registers handlers.
func scriptEngine(t *testing.T, handlers string) *engine.Engine {
	t.Helper()
	e := enginetest.NewEngine()
	require.NoError(t, e.AddScript(newScript(t.Name()+".js", `import { app } from 'mokapi'
export default () => {
`+handlers+`
}`)))
	return e
}

func handlerSteps(trace []openapi.TraceStep) []openapi.TraceStep {
	var result []openapi.TraceStep
	for _, s := range trace {
		if s.Kind == openapi.TraceHandler {
			result = append(result, s)
		}
	}
	return result
}

func TestHandler_Trace_Handlers(t *testing.T) {
	petSchema := schematest.New("object", schematest.WithProperty("name", schematest.New("string")))
	config := func() *openapi.Config {
		return petConfig(
			openapitest.WithResponse(200, openapitest.WithContent("application/json", openapitest.WithSchema(petSchema))),
			openapitest.WithResponse(404, openapitest.WithContent("application/json", openapitest.WithSchema(petSchema))),
		)
	}
	get := func() *http.Request {
		return httptest.NewRequest(http.MethodGet, "http://localhost/pets/12", nil)
	}
	// serve returns the steps of the handlers and the actions of the log
	serve := func(t *testing.T, handlers string) ([]openapi.TraceStep, []openapi.TraceStep) {
		_, trace := serveTraced(t, config(), get(), scriptEngine(t, handlers))
		return handlerSteps(trace), trace
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "handler that changes nothing is a step without changes and without action",
			test: func(t *testing.T) {
				steps, trace := serve(t, `app.http().get('/pets/{petId}', (req, res) => {}, { tags: { name: 'noop' } })`)

				require.Len(t, steps, 1)
				require.Equal(t, "noop", steps[0].Tags["name"])
				require.Empty(t, steps[0].Changes)
				require.Nil(t, steps[0].Action)
				require.Equal(t, openapi.TraceHandler, trace[len(trace)-2].Kind, "the handlers are followed by the response")
				require.Equal(t, openapi.TraceResponse, trace[len(trace)-1].Kind)
			},
		},
		{
			name: "handlers are steps in call order, changes and action index",
			test: func(t *testing.T) {
				steps, _ := serve(t, `
app.http().get('/pets/{petId}', (req, res) => {}, { tags: { name: 'first' } })
app.http().get('/pets/{petId}', (req, res) => { res.headers['X-Id'] = 'abc'; res.data = { name: 'Rex' } }, { tags: { name: 'second' } })
app.http().get('/pets/{petId}', (req, res) => {}, { tags: { name: 'third' } })
app.http().get('/pets/{petId}', (req, res) => { res.data.name = 'Bob' }, { tags: { name: 'fourth' } })`)

				require.Len(t, steps, 4)
				require.Equal(t, "first", steps[0].Tags["name"])
				require.Nil(t, steps[0].Action)

				require.Equal(t, "second", steps[1].Tags["name"])
				require.Equal(t, 0, *steps[1].Action)
				require.Contains(t, steps[1].Changes, openapi.TraceChange{Path: "headers.X-Id", Kind: openapi.TraceAdded, New: `"abc"`})
				var name *openapi.TraceChange
				for i, c := range steps[1].Changes {
					if c.Path == "data.name" {
						name = &steps[1].Changes[i]
					}
				}
				require.NotNil(t, name)
				// the generated pet may or may not have a name
				require.Contains(t, []openapi.TraceChangeKind{openapi.TraceAdded, openapi.TraceChanged}, name.Kind)
				require.Equal(t, `"Rex"`, name.New)

				require.Nil(t, steps[2].Action)
				require.Equal(t, 1, *steps[3].Action)
				require.Equal(t, []openapi.TraceChange{{Path: "data.name", Kind: openapi.TraceChanged, Old: `"Rex"`, New: `"Bob"`}}, steps[3].Changes)
			},
		},
		{
			name: "handler with logs only has an action",
			test: func(t *testing.T) {
				steps, _ := serve(t, `app.http().get('/pets/{petId}', (req, res) => { console.log('hello') })`)

				require.Len(t, steps, 1)
				require.Empty(t, steps[0].Changes)
				require.NotNil(t, steps[0].Action)
			},
		},
		{
			name: "track false and return false are still shown",
			test: func(t *testing.T) {
				steps, _ := serve(t, `
app.http().get('/pets/{petId}', (req, res) => { res.headers['X-A'] = '1' }, { track: false })
app.http().get('/pets/{petId}', (req, res) => { res.headers['X-B'] = '2'; return false })`)

				require.Len(t, steps, 2)
				require.Len(t, steps[0].Changes, 1)
				require.Nil(t, steps[0].Action)
				require.Len(t, steps[1].Changes, 1)
				require.Nil(t, steps[1].Action)
			},
		},
		{
			name: "rebuild shows status code, headers and data",
			test: func(t *testing.T) {
				steps, _ := serve(t, `app.http().get('/pets/{petId}', (req, res) => { res.rebuild(404) })`)

				require.Len(t, steps, 1)
				paths := map[string]openapi.TraceChangeKind{}
				for _, c := range steps[0].Changes {
					paths[c.Path] = c.Kind
				}
				require.Equal(t, openapi.TraceChanged, paths["statusCode"])
				require.Contains(t, paths, "data.name")
			},
		},
		{
			name: "handler error has an action",
			test: func(t *testing.T) {
				steps, _ := serve(t, `app.http().get('/pets/{petId}', (req, res) => { throw new Error('boom') })`)

				require.Len(t, steps, 1)
				require.NotNil(t, steps[0].Action)
			},
		},
		{
			name: "stopPropagation marks the handler and later handlers are missing",
			test: func(t *testing.T) {
				steps, _ := serve(t, `
app.http().get('/pets/{petId}', (req, res) => { res.stopPropagation() }, { tags: { name: 'stop' } })
app.http().get('/pets/{petId}', (req, res) => {}, { tags: { name: 'later' } })`)

				require.Len(t, steps, 1)
				require.True(t, steps[0].StoppedPropagation)
			},
		},
		{
			name: "more than 50 changes are counted",
			test: func(t *testing.T) {
				steps, _ := serve(t, `app.http().get('/pets/{petId}', (req, res) => {
  for (let i = 0; i < 60; i++) { res.headers['X-' + String(i).padStart(2, '0')] = 'v' }
})`)

				require.Len(t, steps, 1)
				require.Len(t, steps[0].Changes, 50)
				require.Equal(t, 10, steps[0].MoreChanges)
			},
		},
		{
			name: "first handler step has the response before any handler ran, in the shape of an action parameter",
			test: func(t *testing.T) {
				steps, trace := serve(t, `
app.http().get('/pets/{petId}', (req, res) => { res.statusCode = 404; res.data = { name: 'Rex' } })
app.http().get('/pets/{petId}', (req, res) => { res.data.name = 'Bob' })`)

				require.Len(t, steps, 2)
				var before map[string]any
				require.NoError(t, json.Unmarshal([]byte(steps[0].Before), &before))
				require.Equal(t, float64(200), before["statusCode"])
				require.Contains(t, before, "headers")
				require.Contains(t, before, "body")
				require.IsType(t, map[string]any{}, before["data"])
				require.NotEqual(t, map[string]any{"name": "Rex"}, before["data"])
				require.Empty(t, steps[1].Before, "only the first handler step carries it")
				for _, s := range trace {
					if s.Kind != openapi.TraceHandler {
						require.Empty(t, s.Before)
					}
				}
			},
		},
		{
			name: "no handler no handler step",
			test: func(t *testing.T) {
				steps, _ := serve(t, `app.http().get('/other', (req, res) => {})`)

				require.Empty(t, steps)
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, tc.test)
	}
}

func TestHandler_Trace_Response(t *testing.T) {
	petSchema := schematest.New("object", schematest.WithProperty("name", schematest.New("string")))
	content := func(types ...string) openapitest.ResponseOptions {
		return func(r *openapi.Response) {
			for _, ct := range types {
				openapitest.WithContent(ct, openapitest.WithSchema(petSchema))(r)
			}
		}
	}
	config := func(opts ...openapitest.OperationOptions) *openapi.Config {
		return petConfig(append([]openapitest.OperationOptions{
			openapitest.WithResponse(200, content("application/json")),
		}, opts...)...)
	}
	get := func() *http.Request {
		return httptest.NewRequest(http.MethodGet, "http://localhost/pets/12", nil)
	}
	serve := func(t *testing.T, cfg *openapi.Config, handler string) (*httptest.ResponseRecorder, []openapi.TraceStep) {
		return serveTraced(t, cfg, get(), scriptEngine(t, `app.http().get('/pets/{petId}', (req, res) => {`+handler+`})`))
	}
	last := func(trace []openapi.TraceStep) openapi.TraceStep { return trace[len(trace)-1] }

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "response is the status code of the specification and the body comes from data",
			test: func(t *testing.T) {
				_, trace := serveTraced(t, config(), get(), nil)

				require.Equal(t, openapi.TraceStep{
					Kind: openapi.TraceResponse, Response: "200", ContentTypeSource: "negotiated", BodySource: "data",
				}, last(trace))
			},
		},
		{
			name: "changed status code with its own response",
			test: func(t *testing.T) {
				_, trace := serve(t, config(openapitest.WithResponse(404, content("application/json"))), `res.statusCode = 404`)

				require.Equal(t, "404", last(trace).Response)
			},
		},
		{
			name: "changed status code matches a range",
			test: func(t *testing.T) {
				cfg := config(func(o *openapi.Operation) {
					o.Responses.Set("4XX", &openapi.ResponseRef{Value: openapitest.NewResponse(content("application/json"))})
				})

				_, trace := serve(t, cfg, `res.statusCode = 404`)

				require.Equal(t, "4XX", last(trace).Response)
			},
		},
		{
			name: "changed status code falls back to default",
			test: func(t *testing.T) {
				cfg := config(func(o *openapi.Operation) {
					o.Responses.Set("default", &openapi.ResponseRef{Value: openapitest.NewResponse(content("application/json"))})
				})

				_, trace := serve(t, cfg, `res.statusCode = 500`)

				require.Equal(t, "default", last(trace).Response)
			},
		},
		{
			name: "content type set by the script",
			test: func(t *testing.T) {
				cfg := petConfig(openapitest.WithResponse(200, content("application/json", "application/xml")))
				r := get()
				r.Header.Set("Accept", "application/json")

				rr, trace := serveTraced(t, cfg, r, scriptEngine(t,
					`app.http().get('/pets/{petId}', (req, res) => { res.headers['Content-Type'] = 'application/xml' })`))

				require.Equal(t, "application/xml", rr.Header().Get("Content-Type"))
				require.Equal(t, "header", last(trace).ContentTypeSource)
			},
		},
		{
			name: "content type header with the negotiated value is negotiated",
			test: func(t *testing.T) {
				_, trace := serve(t, config(), `res.headers['Content-Type'] = 'application/json'`)

				require.Equal(t, "negotiated", last(trace).ContentTypeSource)
			},
		},
		{
			name: "body set by the script",
			test: func(t *testing.T) {
				_, trace := serve(t, config(), `res.body = 'plain'`)

				require.Equal(t, "body", last(trace).BodySource)
			},
		},
		{
			name: "no data and no body",
			test: func(t *testing.T) {
				_, trace := serve(t, config(), `res.data = null`)

				require.Equal(t, "none", last(trace).BodySource)
			},
		},
		{
			name: "response without content",
			test: func(t *testing.T) {
				_, trace := serve(t, petConfig(openapitest.WithResponse(200)), ``)

				require.Equal(t, openapi.TraceStep{Kind: openapi.TraceResponse, Response: "200", BodySource: "none"}, last(trace))
			},
		},
		{
			name: "body without content in the specification",
			test: func(t *testing.T) {
				_, trace := serve(t, petConfig(openapitest.WithResponse(200)), `res.body = 'hello'`)

				require.Equal(t, "body", last(trace).BodySource)
			},
		},
		{
			name: "data that does not match the schema ends the trace with the response",
			test: func(t *testing.T) {
				cfg := petConfig(openapitest.WithResponse(200, openapitest.WithContent("application/json",
					openapitest.WithSchema(schematest.New("string", schematest.WithFormat("date"))))))

				rr, trace := serve(t, cfg, `res.data = 'foo'`)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, openapi.TraceResponse, last(trace).Kind)
				require.Contains(t, last(trace).Error, "marshalling failed")
				require.Empty(t, last(trace).BodySource)
			},
		},
		{
			name: "no response defined for the status ends the trace with the response",
			test: func(t *testing.T) {
				rr, trace := serve(t, config(), `res.statusCode = 418`)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, openapi.TraceResponse, last(trace).Kind)
				require.Contains(t, last(trace).Error, "no configuration was found for HTTP status code 418")
			},
		},
		{
			name: "content type without definition ends the trace with the response",
			test: func(t *testing.T) {
				rr, trace := serve(t, config(), `res.headers['Content-Type'] = 'text/csv'`)

				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, openapi.TraceResponse, last(trace).Kind)
				require.Contains(t, last(trace).Error, "no definition for content type")
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, tc.test)
	}
}
