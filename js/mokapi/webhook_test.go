package mokapi_test

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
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
