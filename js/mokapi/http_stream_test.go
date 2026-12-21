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
	"sync"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

// fakeStream records the items a handler sends.
type fakeStream struct {
	mu      sync.Mutex
	items   []any
	sendErr error
}

func (f *fakeStream) Send(item any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.items = append(f.items, item)
	return nil
}

func (f *fakeStream) sent() []any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]any(nil), f.items...)
}

// streamingResponse is a response whose stream() works like the one of the OpenAPI handler.
func streamingResponse(stream *fakeStream) *common.HttpEventResponse {
	res := &common.HttpEventResponse{Headers: map[string]any{}, StatusCode: 200}
	res.Stream = func(common.HttpStreamOptions) (common.HttpStream, error) {
		res.Streaming = true
		return stream, nil
	}
	return res
}

func TestHttpStream(t *testing.T) {
	testcases := []struct {
		name   string
		script string
		res    func(stream *fakeStream) *common.HttpEventResponse
		test   func(t *testing.T, stream *fakeStream, res *common.HttpEventResponse, changed bool, err error, loop *eventloop.EventLoop)
	}{
		{
			name: "send in an async handler",
			script: `
				m.on('http', async (req, res) => {
					const stream = res.stream()
					stream.send({ event: 'chunk', data: 'a' })
					await m.delay(10)
					stream.send({ event: 'chunk', data: 'b' })
				})`,
			test: func(t *testing.T, stream *fakeStream, res *common.HttpEventResponse, changed bool, err error, _ *eventloop.EventLoop) {
				r.NoError(t, err)
				r.Equal(t, []any{
					map[string]any{"event": "chunk", "data": "a"},
					map[string]any{"event": "chunk", "data": "b"},
				}, stream.sent())
			},
		},
		{
			name: "send exports the item, later changes do not reach the stream",
			script: `
				m.on('http', (req, res) => {
					const item = { data: 'a', tags: ['x'] }
					res.stream().send(item)
					item.data = 'changed'
					item.tags.push('y')
				})`,
			test: func(t *testing.T, stream *fakeStream, _ *common.HttpEventResponse, _ bool, err error, _ *eventloop.EventLoop) {
				r.NoError(t, err)
				r.Equal(t, []any{map[string]any{"data": "a", "tags": []any{"x"}}}, stream.sent())
			},
		},
		{
			name: "stream is counted as a change",
			script: `
				m.on('http', (req, res) => {
					res.stream()
				})`,
			test: func(t *testing.T, _ *fakeStream, res *common.HttpEventResponse, changed bool, err error, _ *eventloop.EventLoop) {
				r.NoError(t, err)
				r.True(t, changed)
			},
		},
		{
			name: "a handler after the stream was started is not a change",
			script: `
				m.on('http', (req, res) => {
					res.stream()
				})`,
			res: func(stream *fakeStream) *common.HttpEventResponse {
				res := streamingResponse(stream)
				res.Streaming = true
				return res
			},
			test: func(t *testing.T, _ *fakeStream, _ *common.HttpEventResponse, changed bool, err error, _ *eventloop.EventLoop) {
				r.NoError(t, err)
				r.False(t, changed)
			},
		},
		{
			name: "invalid item throws",
			script: `
				m.on('http', (req, res) => {
					const stream = res.stream()
					try {
						stream.send({ data: 12 })
					} catch (e) {
						result = e.message
					}
					stream.send({ data: 'ok' })
				})`,
			res: func(stream *fakeStream) *common.HttpEventResponse {
				stream.sendErr = errors.New("HTTP body marshalling failed.")
				res := streamingResponse(stream)
				return res
			},
			test: func(t *testing.T, stream *fakeStream, _ *common.HttpEventResponse, _ bool, err error, loop *eventloop.EventLoop) {
				// the second send throws as well and ends the handler
				r.Error(t, err)
				r.Contains(t, err.Error(), "HTTP body marshalling failed.")
				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, "HTTP body marshalling failed.", v)
			},
		},
		{
			name: "stream throws for a content type without streaming",
			script: `
				m.on('http', (req, res) => {
					try {
						res.stream()
					} catch (e) {
						result = e.message
					}
				})`,
			res: func(*fakeStream) *common.HttpEventResponse {
				return &common.HttpEventResponse{Stream: func(common.HttpStreamOptions) (common.HttpStream, error) {
					return nil, errors.New("response content type application/json does not support streaming")
				}}
			},
			test: func(t *testing.T, _ *fakeStream, _ *common.HttpEventResponse, changed bool, err error, loop *eventloop.EventLoop) {
				r.NoError(t, err)
				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, "response content type application/json does not support streaming", v)
				r.False(t, changed)
			},
		},
		{
			name: "send throws after the client closed the stream",
			script: `
				m.on('http', (req, res) => {
					const stream = res.stream()
					try {
						stream.send({ data: 'a' })
					} catch (e) {
						result = e.message
					}
				})`,
			res: func(stream *fakeStream) *common.HttpEventResponse {
				stream.sendErr = errors.New("client closed the stream")
				return streamingResponse(stream)
			},
			test: func(t *testing.T, _ *fakeStream, _ *common.HttpEventResponse, _ bool, err error, loop *eventloop.EventLoop) {
				r.NoError(t, err)
				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, "client closed the stream", v)
			},
		},
		{
			name: "stream throws if the response cannot be streamed",
			script: `
				m.on('http', (req, res) => {
					try {
						res.stream()
					} catch (e) {
						result = e.message
					}
				})`,
			res: func(*fakeStream) *common.HttpEventResponse {
				return &common.HttpEventResponse{}
			},
			test: func(t *testing.T, _ *fakeStream, _ *common.HttpEventResponse, _ bool, err error, loop *eventloop.EventLoop) {
				r.NoError(t, err)
				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, "response does not support streaming", v)
			},
		},
		{
			name: "calling stream again returns the same stream",
			script: `
				m.on('http', (req, res) => {
					res.stream().send({ data: 'a' })
					res.stream().send({ data: 'b' })
				})`,
			test: func(t *testing.T, stream *fakeStream, _ *common.HttpEventResponse, _ bool, err error, _ *eventloop.EventLoop) {
				r.NoError(t, err)
				r.Len(t, stream.sent(), 2)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			loop, host := newStreamLoop(t)

			var runEvent common.EventHandlerFunc
			host.OnHttpFunc = func(_ common.HttpFilter, do common.EventHandlerFunc, _ common.EventArgs) {
				runEvent = do
			}
			_, err := evalOnLoop(loop, "const m = require('mokapi')\n"+tc.script)
			r.NoError(t, err)

			stream := &fakeStream{}
			res := streamingResponse(stream)
			if tc.res != nil {
				res = tc.res(stream)
			}
			changed, err := runEvent(&common.EventContext{Args: []any{&common.HttpEventRequest{}, res}})
			tc.test(t, stream, res, changed, err, loop)
		})
	}
}

func TestHttpStream_LoopStopsDuringDelay(t *testing.T) {
	loop, host := newStreamLoop(t)

	var runEvent common.EventHandlerFunc
	host.OnHttpFunc = func(_ common.HttpFilter, do common.EventHandlerFunc, _ common.EventArgs) {
		runEvent = do
	}
	_, err := evalOnLoop(loop, `
		const m = require('mokapi')
		m.on('http', async (req, res) => {
			const stream = res.stream()
			stream.send({ data: 'a' })
			await m.delay('1m')
			stream.send({ data: 'b' })
		})`)
	r.NoError(t, err)

	stream := &fakeStream{}
	res := streamingResponse(stream)
	done := make(chan error, 1)
	go func() {
		_, err := runEvent(&common.EventContext{Args: []any{&common.HttpEventRequest{}, res}})
		done <- err
	}()

	r.Eventually(t, func() bool { return len(stream.sent()) == 1 }, 5*time.Second, 5*time.Millisecond)
	loop.Stop()

	select {
	case err := <-done:
		r.ErrorIs(t, err, eventloop.ErrStopped)
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not return after the loop stopped")
	}
	r.Equal(t, []any{map[string]any{"data": "a"}}, stream.sent())
}

func newStreamLoop(t *testing.T) (*eventloop.EventLoop, *enginetest.Host) {
	t.Helper()
	reg, err := require.NewRegistry(nil)
	r.NoError(t, err)
	reg.RegisterNativeModule("mokapi", mokapi.Require)

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	host := &enginetest.Host{}
	loop := eventloop.New(vm, host)
	t.Cleanup(loop.Stop)
	loop.StartLoop()
	js.EnableInternal(vm, host, loop, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
	reg.Enable(vm)
	return loop, host
}

func TestHttpStream_Options(t *testing.T) {
	testcases := []struct {
		name   string
		call   string
		opts   common.HttpStreamOptions
		errMsg string
	}{
		{name: "no options", call: `res.stream()`},
		{name: "empty options", call: `res.stream({})`},
		{name: "keepOpen", call: `res.stream({ keepOpen: true })`, opts: common.HttpStreamOptions{KeepOpen: true}},
		{name: "keepOpen false", call: `res.stream({ keepOpen: false })`},
		{name: "null options", call: `res.stream(null)`},
		{name: "options of wrong type", call: `res.stream('keepOpen')`, errMsg: "stream options must be an object"},
		{name: "keepOpen of wrong type", call: `res.stream({ keepOpen: 'yes' })`, errMsg: "keepOpen must be a boolean"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			loop, host := newStreamLoop(t)
			var runEvent common.EventHandlerFunc
			host.OnHttpFunc = func(_ common.HttpFilter, do common.EventHandlerFunc, _ common.EventArgs) {
				runEvent = do
			}
			_, err := evalOnLoop(loop, "const m = require('mokapi')\nm.on('http', (req, res) => {"+tc.call+"})")
			r.NoError(t, err)

			var got common.HttpStreamOptions
			res := &common.HttpEventResponse{Stream: func(opts common.HttpStreamOptions) (common.HttpStream, error) {
				got = opts
				return &fakeStream{}, nil
			}}
			_, err = runEvent(&common.EventContext{Args: []any{&common.HttpEventRequest{}, res}})

			if tc.errMsg != "" {
				r.Error(t, err)
				r.Contains(t, err.Error(), tc.errMsg)
				return
			}
			r.NoError(t, err)
			r.Equal(t, tc.opts, got)
		})
	}
}
