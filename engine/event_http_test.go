package engine_test

import (
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js/mokapi"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEvent_Http(t *testing.T) {
	testcases := []struct {
		name   string
		script string
		run    func(evt common.EventEmitter) []*common.Action
		test   func(t *testing.T, actions []*common.Action, err error)
	}{
		{
			name: "method does not match",
			script: `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => {
		res.data = 'bar'
	})
}`,
			run: func(evt common.EventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{
					Method: "POST",
				}, res)
				require.Nil(t, res.Data)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				require.NoError(t, err)
				require.Len(t, actions, 0)
			},
		},
		{
			name: "route does not match",
			script: `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => {
		res.data = 'bar'
	})
}`,
			run: func(evt common.EventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{
					Method: "GET",
					Key:    "/bar",
				}, res)
				require.Nil(t, res.Data)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				require.NoError(t, err)
				require.Len(t, actions, 0)
			},
		},
		{
			name: "API does not match",
			script: `import { app } from 'mokapi'
export default () => {
	app.api('api1').http().get('/foo', (req, res) => {
		res.data = 'bar'
	})
}`,
			run: func(evt common.EventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{
					Method: "GET",
					Key:    "/foo",
					Api:    "api2",
				}, res)
				require.Nil(t, res.Data)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				require.NoError(t, err)
				require.Len(t, actions, 0)
			},
		},
		{
			name: "all match",
			script: `import { app } from 'mokapi'
export default () => {
	app.api('api1').http().get('/foo', (req, res) => {
		res.data = 'bar'
	})
}`,
			run: func(evt common.EventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{
					Method: "GET",
					Key:    "/foo",
					Api:    "api1",
				}, res)
				require.Equal(t, "bar", mokapi.Export(res.Data))
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				require.NoError(t, err)
				require.Len(t, actions, 1)
			},
		},
		{
			name: "operationId does not match",
			script: `import { app } from 'mokapi'
export default () => {
	app.http().operation('foo', (req, res) => {
		res.data = 'bar'
	})
}`,
			run: func(evt common.EventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{
					OperationId: "bar",
				}, res)
				require.Nil(t, mokapi.Export(res.Data))
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				require.NoError(t, err)
				require.Len(t, actions, 0)
			},
		},
		{
			name: "operationId match",
			script: `import { app } from 'mokapi'
export default () => {
	app.http().operation('foo', (req, res) => {
		res.data = 'bar'
	})
}`,
			run: func(evt common.EventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{
					OperationId: "foo",
				}, res)
				require.Equal(t, "bar", mokapi.Export(res.Data))
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				require.NoError(t, err)
				require.Len(t, actions, 1)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			e := enginetest.NewEngine()
			err := e.AddScript(newScript("test.js", tc.script))

			var actions []*common.Action
			if err == nil {
				actions = tc.run(e)
			}
			tc.test(t, actions, err)
		})
	}
}

// handlerRecorder is a HandlerObserver that remembers every call.
type handlerRecorder struct {
	before int
	calls  []common.HandlerCall
}

func (r *handlerRecorder) BeforeHandler() { r.before++ }

func (r *handlerRecorder) AfterHandler(call common.HandlerCall) { r.calls = append(r.calls, call) }

func TestEvent_HttpObserver(t *testing.T) {
	emit := func(t *testing.T, script string, file string, observers ...common.HandlerObserver) ([]*common.Action, *common.HttpEventResponse) {
		e := enginetest.NewEngine()
		require.NoError(t, e.AddScript(newScript(file, script)))
		res := &common.HttpEventResponse{}
		actions := e.EmitHttp("", &common.HttpEventRequest{Method: "GET", Key: "/foo"}, res, observers...)
		return actions, res
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "unchanged handler reaches the observer with tags and duration but no action",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				actions, _ := emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => {}, { tags: { name: 'noop' } })
}`, "test.js", r)

				require.Empty(t, actions)
				require.Equal(t, 1, r.before)
				require.Len(t, r.calls, 1)
				require.Equal(t, "noop", r.calls[0].Tags["name"])
				require.GreaterOrEqual(t, r.calls[0].Duration, int64(0))
				require.Nil(t, r.calls[0].Action)
				require.False(t, r.calls[0].StoppedPropagation)
			},
		},
		{
			name: "handlers are reported in call order",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => {}, { tags: { name: 'first' } })
	app.http().get('/foo', (req, res) => { res.data = 'x' }, { tags: { name: 'second' } })
	app.http().get('/foo', (req, res) => {}, { tags: { name: 'third' } })
}`, "test.js", r)

				require.Equal(t, 3, r.before)
				require.Len(t, r.calls, 3)
				require.Equal(t, "first", r.calls[0].Tags["name"])
				require.Equal(t, "second", r.calls[1].Tags["name"])
				require.Equal(t, "third", r.calls[2].Tags["name"])
			},
		},
		{
			name: "recorded handler carries its action",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				actions, _ := emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => { res.data = 'bar' })
}`, "test.js", r)

				require.Len(t, actions, 1)
				require.Len(t, r.calls, 1)
				require.Same(t, actions[0], r.calls[0].Action)
			},
		},
		{
			name: "stopPropagation marks the handler and ends the calls",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				_, res := emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => { res.stopPropagation() }, { tags: { name: 'stop' } })
	app.http().get('/foo', (req, res) => { res.data = 'never' }, { tags: { name: 'later' } })
}`, "test.js", r)

				require.Len(t, r.calls, 1)
				require.Equal(t, "stop", r.calls[0].Tags["name"])
				require.True(t, r.calls[0].StoppedPropagation)
				require.Nil(t, res.Data)
			},
		},
		{
			name: "handler with an error is reported with its action",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				actions, _ := emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => { throw new Error('boom') })
}`, "test.js", r)

				require.Len(t, actions, 1)
				require.Len(t, r.calls, 1)
				require.Same(t, actions[0], r.calls[0].Action)
				require.NotNil(t, r.calls[0].Action.Error)
			},
		},
		{
			name: "no handler for the event does not call the observer",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/bar', (req, res) => {})
}`, "test.js", r)

				require.Zero(t, r.before)
				require.Empty(t, r.calls)
			},
		},
		{
			name: "without observer the actions are the same",
			test: func(t *testing.T) {
				actions, res := emit(t, `import { app } from 'mokapi'
export default () => {
	app.http().get('/foo', (req, res) => {})
	app.http().get('/foo', (req, res) => { res.data = 'bar' })
}`, "test.js")

				require.Len(t, actions, 1)
				require.Equal(t, "bar", mokapi.Export(res.Data))
			},
		},
		{
			name: "lua handler that returns false reaches the observer",
			test: func(t *testing.T) {
				r := &handlerRecorder{}
				actions, _ := emit(t, `local mokapi = require "mokapi"
mokapi.on('http', function() return false end)`, "test.lua", r)

				require.Empty(t, actions)
				require.Len(t, r.calls, 1)
				require.Nil(t, r.calls[0].Action)
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, tc.test)
	}
}
