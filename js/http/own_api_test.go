package http_test

import (
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	mod "mokapi/js/http"
	"mokapi/js/require"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

// A script that waits for get() answers the request itself, if one of its handlers serves it. The
// tests emulate the HTTP server: the goroutine of the client plays the goroutine of the request
// that belongs to the call.

// scriptRuntime is a script with mokapi/http on its own event loop.
func scriptRuntime(t *testing.T, client func(opts common.HttpClientOptions) common.HttpClient) *eventloop.EventLoop {
	t.Helper()
	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	host := &enginetest.Host{HttpClientFunc: client}
	loop := eventloop.New(vm, host)
	loop.StartLoop()
	t.Cleanup(loop.Stop)
	js.EnableInternal(vm, host, loop, &dynamic.Config{})
	reg, err := require.NewRegistry(nil)
	r.NoError(t, err)
	reg.Enable(vm)
	reg.RegisterNativeModule("mokapi/http", mod.Require)
	return loop
}

func answer(body string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// handlerOf is a client whose request is answered by a handler of the script on loop. The
// handler is the JavaScript expression handler.
func handlerOf(loop func() *eventloop.EventLoop, handler string) func(opts common.HttpClientOptions) common.HttpClient {
	return func(opts common.HttpClientOptions) common.HttpClient {
		return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
			defer callchain.Enter(opts.Call)()
			v, err := loop().RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(handler)
			}, &eventloop.JobContext{})
			if err != nil {
				return nil, err
			}
			return answer(fmt.Sprint(v.Export()))
		}}
	}
}

func TestHttp_SynchronousCallToTheOwnScript(t *testing.T) {
	testcases := []struct {
		name string
		code string
	}{
		{name: "get", code: `m.get('http://own/inner')`},
		{name: "post", code: `m.post('http://own/inner', {})`},
		{name: "put", code: `m.put('http://own/inner', {})`},
		{name: "patch", code: `m.patch('http://own/inner', {})`},
		{name: "delete", code: `m.delete('http://own/inner')`},
		{name: "del", code: `m.del('http://own/inner')`},
		{name: "head", code: `m.head('http://own/inner')`},
		{name: "options", code: `m.options('http://own/inner')`},
		{name: "get with options", code: `m.get('http://own/inner', { timeout: '3s' })`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var loop *eventloop.EventLoop
			loop = scriptRuntime(t, handlerOf(func() *eventloop.EventLoop { return loop }, `'inner'`))

			got, err := evalOnLoop(loop, fmt.Sprintf(`
				const m = require('mokapi/http')
				%s.body
			`, tc.code))

			r.NoError(t, err)
			r.Equal(t, "inner", got)
			r.Equal(t, 0, callchain.Size())
		})
	}
}

func TestHttp_CalledHandlerCanReadTheSameScriptAgain(t *testing.T) {
	var loop *eventloop.EventLoop
	var calls atomic.Int32
	loop = scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
		return &enginetest.HttpClient{DoFunc: func(req *http.Request) (*http.Response, error) {
			defer callchain.Enter(opts.Call)()
			calls.Add(1)
			// /outer reads /middle, which reads /inner
			code := map[string]string{
				"/middle": `require('mokapi/http').get('http://own/inner').body + '+middle'`,
				"/inner":  `'inner'`,
			}[req.URL.Path]
			v, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(code)
			}, &eventloop.JobContext{})
			if err != nil {
				return nil, err
			}
			return answer(fmt.Sprint(v.Export()))
		}}
	})

	got, err := evalOnLoop(loop, `require('mokapi/http').get('http://own/middle').body + '+outer'`)

	r.NoError(t, err)
	r.Equal(t, "inner+middle+outer", got)
	r.Equal(t, int32(2), calls.Load())
}

func TestHttp_CalledHandlerWithAwaitEndsTheCall(t *testing.T) {
	testcases := []struct {
		name string
		code string
		want string
	}{
		{name: "get", code: `m.get('http://own/inner')`, want: "GET http://own/inner: "},
		{name: "post", code: `m.post('http://own/inner', {})`, want: "POST http://own/inner: "},
		{name: "put", code: `m.put('http://own/inner', {})`, want: "PUT http://own/inner: "},
		{name: "patch", code: `m.patch('http://own/inner', {})`, want: "PATCH http://own/inner: "},
		{name: "delete", code: `m.delete('http://own/inner')`, want: "DELETE http://own/inner: "},
		{name: "head", code: `m.head('http://own/inner')`, want: "HEAD http://own/inner: "},
		{name: "options", code: `m.options('http://own/inner')`, want: "OPTIONS http://own/inner: "},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var loop *eventloop.EventLoop
			calledJob := make(chan error, 1)
			loop = scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
				return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
					// the real client returns when the context of the call is canceled
					go func() {
						defer callchain.Enter(opts.Call)()
						_, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
							return vm.RunString(`var settle; new Promise(resolve => { settle = resolve })`)
						}, &eventloop.JobContext{})
						calledJob <- err
					}()
					<-opts.Call.Context().Done()
					return nil, opts.Call.Context().Err()
				}}
			})

			_, err := evalOnLoop(loop, fmt.Sprintf(`const m = require('mokapi/http'); %s`, tc.code))

			r.ErrorContains(t, err, tc.want+"a handler of this script uses await and can't finish while the script waits for the answer. Use await fetch(...) in an async handler")
			// the handler is finished afterwards and the called request gets its answer
			_, err = evalOnLoop(loop, `settle('done')`)
			r.NoError(t, err)
			r.NoError(t, <-calledJob)
			r.Equal(t, 0, callchain.Size())
		})
	}
}

func TestHttp_ScriptsCallingEachOtherTooOften(t *testing.T) {
	var loop *eventloop.EventLoop
	var calls atomic.Int32
	loop = scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
		return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
			defer callchain.Enter(opts.Call)()
			calls.Add(1)
			// /outer reads /outer
			_, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(`require('mokapi/http').get('http://own/outer')`)
			}, &eventloop.JobContext{})
			return nil, err
		}}
	})

	_, err := evalOnLoop(loop, `require('mokapi/http').get('http://own/outer')`)

	r.ErrorContains(t, err, "GET http://own/outer: scripts call each other more than 20 times in a row")
	r.Equal(t, int32(callchain.MaxDepth), calls.Load())
	r.Equal(t, 0, callchain.Size())
}

func TestHttp_FetchCarriesTheCall(t *testing.T) {
	t.Run("fetch ends its call and carries the chain of the job", func(t *testing.T) {
		call := make(chan *callchain.Call, 1)
		loop := scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
			return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
				call <- opts.Call
				return answer("ok")
			}}
		})
		outer, err := callchain.Begin("another loop")
		r.NoError(t, err)
		defer outer.End()

		_, err = loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			defer callchain.Enter(outer)()
			return vm.RunString(`var result; require('mokapi/http').fetch('http://own/inner').then(v => { result = v.body })`)
		})
		r.NoError(t, err)

		r.Equal(t, "ok", awaitResult(t, loop))
		got := <-call
		r.Same(t, outer, got.Awaiting("another loop"), "the call of the fetch belongs to the call of the job")
		r.Nil(t, got.Awaiting(loop), "nobody waits for a fetch")
		r.Eventually(t, func() bool { return callchain.Size() == 0 }, 2*time.Second, time.Millisecond)
	})

	t.Run("a script that waits for a call is served by the request of a fetch of another script", func(t *testing.T) {
		// script A waits for get(), which another script B answers with a fetch to A
		var loopA, loopB *eventloop.EventLoop
		loopB = scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
			return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
				defer callchain.Enter(opts.Call)()
				v, err := loopA.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
					return vm.RunString(`'from A'`)
				}, &eventloop.JobContext{})
				if err != nil {
					return nil, err
				}
				return answer(fmt.Sprint(v.Export()))
			}}
		})
		loopA = scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
			return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
				defer callchain.Enter(opts.Call)()
				v, err := loopB.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
					return vm.RunString(`require('mokapi/http').fetch('http://a/x').then(res => 'B says ' + res.body)`)
				}, &eventloop.JobContext{})
				if err != nil {
					return nil, err
				}
				return answer(fmt.Sprint(v.Export()))
			}}
		})

		got, err := evalOnLoop(loopA, `require('mokapi/http').get('http://b/y').body`)

		r.NoError(t, err)
		r.Equal(t, "B says from A", got)
	})

	t.Run("fetch refuses a call that is too deep", func(t *testing.T) {
		loop := scriptRuntime(t, func(opts common.HttpClientOptions) common.HttpClient {
			return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) { return answer("ok") }}
		})

		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			for i := 0; i < callchain.MaxDepth; i++ {
				call, err := callchain.Begin("other")
				r.NoError(t, err)
				defer callchain.Enter(call)()
			}
			return vm.RunString(`
				var result; require('mokapi/http').fetch('http://own/inner').catch(e => { result = e })`)
		})
		r.NoError(t, err)

		r.Equal(t, "GET http://own/inner: scripts call each other more than 20 times in a row", awaitResult(t, loop))
	})
}
