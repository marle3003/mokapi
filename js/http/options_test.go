package http_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	mod "mokapi/js/http"
	"mokapi/js/require"
	"net/http"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestHttp_Options(t *testing.T) {
	defaults := common.HttpClientOptions{MaxRedirects: 5, Timeout: 60 * time.Second}
	with := func(f func(o *common.HttpClientOptions)) common.HttpClientOptions {
		o := defaults
		f(&o)
		return o
	}

	testcases := []struct {
		name     string
		options  string
		expected common.HttpClientOptions
	}{
		{name: "no options", options: ``, expected: defaults},
		{name: "options without timeout", options: `{ headers: { foo: 'bar' } }`, expected: defaults},
		{name: "timeout string", options: `{ timeout: '2s' }`, expected: with(func(o *common.HttpClientOptions) { o.Timeout = 2 * time.Second })},
		{name: "timeout milliseconds", options: `{ timeout: 500 }`, expected: with(func(o *common.HttpClientOptions) { o.Timeout = 500 * time.Millisecond })},
		{name: "timeout 0 is no timeout", options: `{ timeout: 0 }`, expected: with(func(o *common.HttpClientOptions) { o.Timeout = 0 })},
		{name: "timeout undefined", options: `{ timeout: undefined }`, expected: defaults},
		{name: "timeout null", options: `{ timeout: null }`, expected: defaults},
		{name: "maxRedirects 0", options: `{ maxRedirects: 0 }`, expected: with(func(o *common.HttpClientOptions) { o.MaxRedirects = 0 })},
		{name: "maxRedirects 2", options: `{ maxRedirects: 2 }`, expected: with(func(o *common.HttpClientOptions) { o.MaxRedirects = 2 })},
		{name: "maxRedirects undefined", options: `{ maxRedirects: undefined }`, expected: defaults},
		{name: "maxRedirects null", options: `{ maxRedirects: null }`, expected: defaults},
		{name: "insecure true", options: `{ insecure: true }`, expected: with(func(o *common.HttpClientOptions) { o.Insecure = true })},
		{name: "insecure undefined", options: `{ insecure: undefined }`, expected: defaults},
		{name: "insecure null", options: `{ insecure: null }`, expected: defaults},
	}

	// each way to call: the options reach the client the same way
	calls := []struct {
		name string
		code string
	}{
		{name: "get", code: `m.get('https://foo.bar', %s)`},
		{name: "get after await", code: `await Promise.resolve(); m.get('https://foo.bar', %s)`},
		{name: "fetch", code: `await m.fetch('https://foo.bar', %s)`},
		{name: "fetch after await", code: `await Promise.resolve(); await m.fetch('https://foo.bar', %s)`},
	}

	for _, tc := range testcases {
		for _, call := range calls {
			tc, call := tc, call
			t.Run(call.name+" "+tc.name, func(t *testing.T) {
				got := make(chan common.HttpClientOptions, 1)
				host := &enginetest.Host{HttpClientFunc: func(o common.HttpClientOptions) common.HttpClient {
					got <- o
					return &enginetest.HttpClient{DoFunc: func(*http.Request) (*http.Response, error) {
						return &http.Response{StatusCode: http.StatusOK}, nil
					}}
				}}
				vm := goja.New()
				vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
				loop := eventloop.New(vm, host)
				loop.StartLoop()
				defer loop.Stop()
				js.EnableInternal(vm, host, loop, &dynamic.Config{})
				reg, err := require.NewRegistry(nil)
				r.NoError(t, err)
				reg.Enable(vm)
				reg.RegisterNativeModule("mokapi/http", mod.Require)

				_, err = evalOnLoop(loop, fmt.Sprintf(`
					const m = require('mokapi/http')
					var result;
					(async () => { %s; result = 'done' })().catch(e => result = 'error: ' + e)
				`, fmt.Sprintf(call.code, orUndefined(tc.options))))
				r.NoError(t, err)

				r.Equal(t, "done", awaitResult(t, loop))
				opts := <-got
				r.NotNil(t, opts.Call, "every request belongs to a call")
				opts.Call = nil
				r.Equal(t, tc.expected, opts)
			})
		}
	}
}

func orUndefined(options string) string {
	if options == "" {
		return "undefined"
	}
	return options
}
