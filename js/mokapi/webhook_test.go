package mokapi_test

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	"mokapi/js/mokapi"
	"mokapi/js/require"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestModule_Webhook(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, vm *goja.Runtime, host *enginetest.Host)
	}{
		{
			name: "webhook missing name",
			test: func(t *testing.T, vm *goja.Runtime, _ *enginetest.Host) {
				_, err := vm.RunString(`
					const m = require('mokapi')
					m.webhook()
				`)
				r.ErrorContains(t, err, "webhook name must not be empty")
			},
		},
		{
			name: "webhook missing url",
			test: func(t *testing.T, vm *goja.Runtime, _ *enginetest.Host) {
				_, err := vm.RunString(`
					const m = require('mokapi')
					m.webhook('foo')
				`)
				r.ErrorContains(t, err, "webhook url must not be empty")
			},
		},
		{
			name: "webhook in a handler is caused by the event of the handler",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var causedBy string
				host.WebhookFunc = func(_ string, _ string, _ common.WebhookArgs, _ common.HttpClientOptions, c string) (*common.WebhookResponse, error) {
					causedBy = c
					return nil, nil
				}
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(_ common.HttpFilter, do common.EventHandlerFunc, _ common.EventArgs) { handler = do }
				_, err := vm.RunString(`const m = require('mokapi'); m.on('http', () => { m.webhook('foo', 'http://localhost') })`)
				r.NoError(t, err)

				_, err = handler(&common.EventContext{EventId: "event-1"})

				r.NoError(t, err)
				r.Equal(t, "event-1", causedBy)
			},
		},
		{
			name: "default client options",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var opts common.HttpClientOptions
				host.WebhookFunc = func(_ string, _ string, _ common.WebhookArgs, o common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
					opts = o
					return nil, nil
				}
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost')`)
				r.NoError(t, err)
				opts.Call = nil
				r.Equal(t, common.HttpClientOptions{MaxRedirects: 5, Timeout: 60 * time.Second}, opts)
			},
		},
		{
			name: "timeout number is milliseconds and insecure is passed",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var args common.WebhookArgs
				var opts common.HttpClientOptions
				host.WebhookFunc = func(_ string, _ string, a common.WebhookArgs, o common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
					args, opts = a, o
					return nil, nil
				}
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', { method: 'post', timeout: 5000, insecure: true })`)
				r.NoError(t, err)
				r.Equal(t, "post", args.Method)
				r.Equal(t, 5*time.Second, opts.Timeout)
				r.True(t, opts.Insecure)
			},
		},
		{
			name: "timeout duration string",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var opts common.HttpClientOptions
				host.WebhookFunc = func(_ string, _ string, _ common.WebhookArgs, o common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
					opts = o
					return nil, nil
				}
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', { timeout: '50ms' })`)
				r.NoError(t, err)
				r.Equal(t, 50*time.Millisecond, opts.Timeout)
			},
		},
		{
			name: "undefined and null options mean not set",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var opts common.HttpClientOptions
				host.WebhookFunc = func(_ string, _ string, _ common.WebhookArgs, o common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
					opts = o
					return nil, nil
				}
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', { timeout: null, insecure: null })`)
				r.NoError(t, err)
				opts.Call = nil
				r.Equal(t, common.HttpClientOptions{MaxRedirects: 5, Timeout: 60 * time.Second}, opts)

				_, err = vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', { timeout: undefined, insecure: undefined })`)
				r.NoError(t, err)
				opts.Call = nil
				r.Equal(t, common.HttpClientOptions{MaxRedirects: 5, Timeout: 60 * time.Second}, opts)
			},
		},
		{
			name: "data null and undefined reach the host as no data",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var received []any
				host.WebhookFunc = func(_ string, _ string, a common.WebhookArgs, _ common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
					received = append(received, a.Data)
					return nil, nil
				}
				_, err := vm.RunString(`
					const m = require('mokapi')
					m.webhook('foo', 'http://localhost', { data: null })
					m.webhook('foo', 'http://localhost', { data: undefined })
				`)
				r.NoError(t, err)
				r.Equal(t, []any{nil, nil}, received)
			},
		},
		{
			name: "query and cookies reach the host unchanged",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var args common.WebhookArgs
				host.WebhookFunc = func(_ string, _ string, a common.WebhookArgs, _ common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
					args = a
					return nil, nil
				}
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', {
					query: { s: 'a', n: 1, b: true, arr: [1, 2], obj: { x: 'y' } },
					cookies: { s: 'a', n: 1, b: true, arr: ['a', 'b'], obj: { x: 'y' } }
				})`)
				r.NoError(t, err)
				r.Equal(t, map[string]any{
					"s": "a", "n": int64(1), "b": true,
					"arr": []any{int64(1), int64(2)},
					"obj": map[string]any{"x": "y"},
				}, args.Query)
				r.Equal(t, map[string]any{
					"s": "a", "n": int64(1), "b": true,
					"arr": []any{"a", "b"},
					"obj": map[string]any{"x": "y"},
				}, args.Cookies)
			},
		},
		{
			name: "invalid timeout",
			test: func(t *testing.T, vm *goja.Runtime, _ *enginetest.Host) {
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', { timeout: 'soon' })`)
				r.ErrorContains(t, err, "expected duration for timeout")
			},
		},
		{
			name: "invalid insecure",
			test: func(t *testing.T, vm *goja.Runtime, _ *enginetest.Host) {
				_, err := vm.RunString(`require('mokapi').webhook('foo', 'http://localhost', { insecure: 'yes' })`)
				r.ErrorContains(t, err, "unexpected type for 'insecure': got String, expected Boolean")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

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

			tc.test(t, vm, host)
		})
	}
}

// A script that waits for webhook() answers the request itself, if one of its handlers serves it.
// The host emulates the HTTP server: its goroutine works for the call of the request.
func TestModule_Webhook_CallToTheOwnScript(t *testing.T) {
	newScript := func(t *testing.T, serve func(loop *eventloop.EventLoop, opts common.HttpClientOptions) (*common.WebhookResponse, error)) *eventloop.EventLoop {
		reg, err := require.NewRegistry(nil)
		r.NoError(t, err)
		reg.RegisterNativeModule("mokapi", mokapi.Require)
		vm := goja.New()
		vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
		host := &enginetest.Host{}
		loop := eventloop.New(vm, host)
		host.WebhookFunc = func(_ string, _ string, _ common.WebhookArgs, opts common.HttpClientOptions, _ string) (*common.WebhookResponse, error) {
			defer callchain.Enter(opts.Call)()
			return serve(loop, opts)
		}
		loop.StartLoop()
		t.Cleanup(loop.Stop)
		js.EnableInternal(vm, host, loop, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
		reg.Enable(vm)
		return loop
	}
	// RunAsync turns the panic of a failed webhook into an error, as it does for a handler
	run := func(loop *eventloop.EventLoop, code string) (goja.Value, error) {
		return loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(code) }, &eventloop.JobContext{})
	}

	t.Run("a handler of the script answers", func(t *testing.T) {
		loop := newScript(t, func(loop *eventloop.EventLoop, opts common.HttpClientOptions) (*common.WebhookResponse, error) {
			v, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(`202`)
			}, &eventloop.JobContext{})
			if err != nil {
				return nil, err
			}
			return &common.WebhookResponse{StatusCode: int(v.ToInteger())}, nil
		})

		v, err := run(loop, `require('mokapi').webhook('foo', 'http://own/hook').statusCode`)

		r.NoError(t, err)
		r.Equal(t, int64(202), v.Export())
		r.Equal(t, 0, callchain.Size())
	})

	t.Run("a called handler with await ends the call", func(t *testing.T) {
		calledJob := make(chan error, 1)
		loop := newScript(t, func(loop *eventloop.EventLoop, opts common.HttpClientOptions) (*common.WebhookResponse, error) {
			go func() {
				defer callchain.Enter(opts.Call)()
				_, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
					return vm.RunString(`var settle; new Promise(resolve => { settle = resolve })`)
				}, &eventloop.JobContext{})
				calledJob <- err
			}()
			<-opts.Call.Context().Done()
			return nil, opts.Call.Context().Err()
		})

		_, err := run(loop, `require('mokapi').webhook('foo', 'http://own/hook')`)

		r.ErrorContains(t, err, "webhook foo failed: a handler of this script uses await and can't finish while the script waits for the answer. Use await fetch(...) in an async handler")
		_, err = run(loop, `settle()`)
		r.NoError(t, err)
		r.NoError(t, <-calledJob)
		r.Equal(t, 0, callchain.Size())
	})
}
