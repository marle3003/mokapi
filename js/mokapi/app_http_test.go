package mokapi_test

import (
	"errors"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	"mokapi/js/mokapi"
	"mokapi/js/require"
	"net/http"
	"testing"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestModule_AppHttp(t *testing.T) {
	type handler struct {
		Filter  common.HttpFilter
		Execute common.EventHandlerFunc
	}

	testcases := []struct {
		name   string
		script string
		logger *enginetest.Logger
		test   func(t *testing.T, handlers []handler, err error)
	}{
		{
			name: "GET handler",
			script: `
const m = require('mokapi')
m.app.http().get('/pets', (req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, http.MethodGet, handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "custom method handler",
			script: `
const m = require('mokapi')
m.app.http().foo('/pets', (req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "FOO", handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "fluent register",
			script: `
const m = require('mokapi')
m.app.http().get('/pets', (req, res) => {}).put('/pets', (req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 2)
				r.Equal(t, http.MethodGet, handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
				r.Equal(t, http.MethodPut, handlers[1].Filter.Method)
				r.Equal(t, "/pets", handlers[1].Filter.Path)
			},
		},
		{
			name: "api and post handler",
			script: `
const m = require('mokapi')
m.app.api('foo').http().post('/pets', (req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "foo", handlers[0].Filter.Api)
				r.Equal(t, http.MethodPost, handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "api and delete handler",
			script: `
const m = require('mokapi')
m.app.http().api('foo').delete('/pets', (req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "foo", handlers[0].Filter.Api)
				r.Equal(t, http.MethodDelete, handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "use handler",
			script: `
const m = require('mokapi')
m.app.http().use((req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "", handlers[0].Filter.Method)
				r.Equal(t, "", handlers[0].Filter.Path)
			},
		},
		{
			name: "route handler",
			script: `
const m = require('mokapi')
m.app.http().route('/pets').get((req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, http.MethodGet, handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "fluent register on route",
			script: `
const m = require('mokapi')
m.app.http().route('/pets').get((req, res) => {}).post((req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 2)
				r.Equal(t, http.MethodGet, handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
				r.Equal(t, http.MethodPost, handlers[1].Filter.Method)
				r.Equal(t, "/pets", handlers[1].Filter.Path)
			},
		},
		{
			name: "route handler custom method",
			script: `
const m = require('mokapi')
m.app.http().route('/pets').foo((req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "FOO", handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "route handler use",
			script: `
const m = require('mokapi')
m.app.http().route('/pets').use((req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "", handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
			},
		},
		{
			name: "route handler use and get",
			script: `
const m = require('mokapi')
m.app.http().route('/pets').use((req, res) => {}).get((req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 2)
				r.Equal(t, "", handlers[0].Filter.Method)
				r.Equal(t, "/pets", handlers[0].Filter.Path)
				r.Equal(t, http.MethodGet, handlers[1].Filter.Method)
				r.Equal(t, "/pets", handlers[1].Filter.Path)
			},
		},
		{
			name: "operationId",
			script: `
const m = require('mokapi')
m.app.http().operation('foo', (req, res) => {})
`,
			test: func(t *testing.T, handlers []handler, err error) {
				r.Len(t, handlers, 1)
				r.Equal(t, "foo", handlers[0].Filter.OperationId)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			reg, err := require.NewRegistry(nil)
			reg.RegisterNativeModule("mokapi", mokapi.Require)
			r.NoError(t, err)

			vm := goja.New()
			vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
			host := &enginetest.Host{}
			loop := eventloop.New(vm, host)
			defer loop.Stop()
			loop.StartLoop()
			js.EnableInternal(vm, host, loop, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
			reg.Enable(vm)

			var handlers []handler
			host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				handlers = append(handlers, handler{
					Filter:  filter,
					Execute: do,
				})
			}

			_, err = vm.RunString(tc.script)
			r.NoError(t, err)

			tc.test(t, handlers, err)
		})
	}
}

func TestModule_AppHttp_Send(t *testing.T) {
	type call struct {
		api, path string
		item      any
	}

	testcases := []struct {
		name   string
		script string
		result int
		err    error
		test   func(t *testing.T, calls []call, handlers int, v any, err error)
	}{
		{
			name:   "http send",
			script: `m.app.http().send('/chat', { text: 'hi' })`,
			result: 3,
			test: func(t *testing.T, calls []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, int64(3), v)
				r.Equal(t, []call{{path: "/chat", item: map[string]any{"text": "hi"}}}, calls)
			},
		},
		{
			name:   "http send is scoped to the API",
			script: `m.app.api('foo').http().send('/chat', 'hi')`,
			test: func(t *testing.T, calls []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, []call{{api: "foo", path: "/chat", item: "hi"}}, calls)
			},
		},
		{
			name:   "http api send",
			script: `m.app.http().api('foo').send('/chat', 'hi')`,
			test: func(t *testing.T, calls []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, []call{{api: "foo", path: "/chat", item: "hi"}}, calls)
			},
		},
		{
			name:   "route send",
			script: `m.app.http().route('/chat').send({ text: 'hi' })`,
			result: 2,
			test: func(t *testing.T, calls []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, int64(2), v)
				r.Equal(t, []call{{path: "/chat", item: map[string]any{"text": "hi"}}}, calls)
			},
		},
		{
			name:   "route send is scoped to the API",
			script: `m.app.http().api('foo').route('/chat').send('hi')`,
			test: func(t *testing.T, calls []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, []call{{api: "foo", path: "/chat", item: "hi"}}, calls)
			},
		},
		{
			name:   "send does not register a handler",
			script: `m.app.http().send('/chat', 'hi'); m.app.http().route('/chat').send('hi')`,
			test: func(t *testing.T, _ []call, handlers int, _ any, err error) {
				r.NoError(t, err)
				r.Equal(t, 0, handlers)
			},
		},
		{
			name:   "error is thrown as JS error",
			script: `try { m.app.http().send('/chat', 'hi') } catch (e) { e.message }`,
			err:    errors.New("no HTTP route matches /chat"),
			test: func(t *testing.T, _ []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, "no HTTP route matches /chat", v)
			},
		},
		{
			name:   "route send throws the error",
			script: `try { m.app.http().route('/chat').send('hi') } catch (e) { e.message }`,
			err:    errors.New("ambiguous HTTP route '/chat': specify the API"),
			test: func(t *testing.T, _ []call, _ int, v any, err error) {
				r.NoError(t, err)
				r.Equal(t, "ambiguous HTTP route '/chat': specify the API", v)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			loop, host := newStreamLoop(t)
			var calls []call
			var handlers int
			host.OnHttpFunc = func(common.HttpFilter, common.EventHandlerFunc, common.EventArgs) { handlers++ }
			host.HttpFeedClientTest = &enginetest.HttpFeedClient{
				SendFunc: func(api, path string, item any) (int, error) {
					calls = append(calls, call{api, path, item})
					return tc.result, tc.err
				},
			}

			v, err := evalOnLoop(loop, "const m = require('mokapi')\n"+tc.script)

			tc.test(t, calls, handlers, v, err)
		})
	}
}
