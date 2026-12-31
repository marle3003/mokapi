package mokapi_test

import (
	"encoding/json"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	"mokapi/js/mokapi"
	"mokapi/js/require"
	"mokapi/js/util"
	"mokapi/smtp"
	"runtime"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestModule_On(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host)
	}{
		{
			name: "register event handler",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let result = 0;
					m.on('http', () => result++)
				`)
				r.NoError(t, err)
				b, err := handler(&common.EventContext{})
				r.NoError(t, err)
				r.Equal(t, false, b)
				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, int64(1), v)
			},
		},
		{
			name: "http request without a body has the body null",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let isNull
					m.on('http', (request) => { isNull = request.body === null })
				`)
				r.NoError(t, err)
				_, err = handler(&common.EventContext{Args: []any{&common.HttpEventRequest{}, &common.HttpEventResponse{}}})
				r.NoError(t, err)
				v, _ := evalOnLoop(loop, "isNull")
				r.Equal(t, true, v)
			},
		},
		{
			name: "handler runs with the id of the event as cause",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}
				causes := make(chan string, 2)
				_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					_ = vm.Set("report", func() { causes <- util.CurrentCause(vm) })
					return vm.RunString(`
						const m = require('mokapi')
						m.on('http', () => {
							report()
							setTimeout(report, 10)
						})
					`)
				})
				r.NoError(t, err)

				_, err = handler(&common.EventContext{EventId: "event-1"})

				r.NoError(t, err)
				r.Equal(t, "event-1", <-causes)
				r.Equal(t, "event-1", <-causes, "a timer started by the handler keeps the cause")
			},
		},
		{
			name: "smtp handler gets time as Date and changes the mail in place",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnMailFunc = func(filter common.MailFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('smtp', (mail) => {
						result = [mail.api, mail.encoding, mail.time instanceof Date, mail.time.getTime()].join()
						mail.subject = 'changed'
						mail.to = [{ address: 'other@foo.bar' }]
						mail.time = new Date(5000)
					})
				`)
				r.NoError(t, err)

				mail := common.NewMailEventMessage("Mail A", &smtp.Message{
					Subject:                 "original",
					ContentTransferEncoding: "7bit",
					Date:                    time.UnixMilli(1000),
				})
				b, err := handler(&common.EventContext{Args: []any{mail}})
				r.NoError(t, err)
				r.True(t, b, "changes are reported to the dispatcher")

				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, "Mail A,7bit,true,1000", v)
				r.Equal(t, "changed", mail.Subject)
				r.Equal(t, []smtp.Address{{Address: "other@foo.bar"}}, mail.To)
				r.Equal(t, int64(5000), mail.Time.UnixMilli())
			},
		},
		{
			name: "event handler with parameter",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let result = false
					m.on('http', (param) => result = param === 'foo')
				`)
				r.NoError(t, err)
				b, err := handler(&common.EventContext{Args: []any{"foo"}})
				r.NoError(t, err)
				r.Equal(t, true, b)
				v, _ := evalOnLoop(loop, "result")
				r.Equal(t, true, v)
			},
		},
		{
			name: "event handler changes params",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', (param) => { param['foo'] = false })
				`)
				r.NoError(t, err)
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.Equal(t, true, b)
			},
		},
		{
			name: "event handler does not change params",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', (param) => { })
				`)
				r.NoError(t, err)
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.Equal(t, false, b)
			},
		},
		{
			name: "event handler does not change params but uses track argument",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', (param) => { }, { track: true })
				`)
				r.NoError(t, err)
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.Equal(t, true, b)
			},
		},
		{
			name: "event handler changes params but disables track",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', (param) => { param['foo'] = false }, { track: false })
				`)
				r.NoError(t, err)
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.Equal(t, false, b)
			},
		},
		{
			name: "dynamic track",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let nextTrack = true
					m.on('http', (param) => { param['foo'] = false },
						{ 
							track: () => {
								const track = nextTrack
								nextTrack = false
								return track
							}
						}
					)
				`)
				r.NoError(t, err)

				// first call
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.True(t, b)

				// second call
				b, err = handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.False(t, b)
			},
		},
		{
			name: "dynamic track using parameters",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let nextTrack = true
					m.on('http', (param) => { param['foo'] = !param['foo'] },
						{ 
							track: (param) => {
								return param['foo']
							}
						}
					)
				`)
				r.NoError(t, err)

				// first call
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": false}}})
				r.NoError(t, err)
				r.True(t, b)

				// second call
				b, err = handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
				r.NoError(t, err)
				r.False(t, b)
			},
		},
		{
			// the track function is a goja function and must run on the loop,
			// even while other jobs run there; meant to run with `go test -race`
			name: "dynamic track while loop is busy",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let ticks = 0
					const id = setInterval(() => { ticks++ }, 1)
					m.on('http', () => { ticks++ },
						{ track: () => { ticks++; return ticks > 0 } }
					)
				`)
				r.NoError(t, err)

				for i := 0; i < 100; i++ {
					b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": true}}})
					r.NoError(t, err)
					r.True(t, b)
				}
				_, err = evalOnLoop(loop, `clearInterval(id)`)
				r.NoError(t, err)
			},
		},
		{
			name: "dynamic track returning wrong type",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let nextTrack = true
					m.on('http', (param) => { param['foo'] = !param['foo'] },
						{ 
							track: (param) => {
								return 123
							}
						}
					)
				`)
				r.NoError(t, err)

				// first call
				b, err := handler(&common.EventContext{Args: []any{map[string]bool{"foo": false}}})
				r.EqualError(t, err, "unexpected return type for track: Integer")
				r.True(t, b)
			},
		},
		{
			name: "event handler throws error",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', () => { throw new Error('TEST') })
				`)
				r.NoError(t, err)
				_, err = handler(&common.EventContext{})
				r.EqualError(t, err, "Error: TEST at <eval>:3:33(3)")
			},
		},
		{
			name: "event handler with tags",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var tags map[string]string
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					tags = args.Tags
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', () => true, { tags: { foo: 'bar', bar: null } })
				`)
				r.NoError(t, err)
				r.Equal(t, map[string]string{"foo": "bar", "bar": "null"}, tags)
			},
		},
		{
			name: "event handler with tags but invalid type",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', () => true, { tags: 'foo' })
				`)
				r.EqualError(t, err, "unexpected type for tags: String at mokapi/js/mokapi.(*Module).On-fm (native)")
			},
		},
		{
			name: "event handler invalid type for args",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', () => true, 'foo')
				`)
				r.EqualError(t, err, "unexpected type for args: String at mokapi/js/mokapi.(*Module).On-fm (native)")
			},
		},
		{
			name: "event handler with priority",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				priority := 0
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					priority = args.Priority
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', () => true, { priority: 100 })
				`)
				r.NoError(t, err)
				r.Equal(t, 100, priority)
			},
		},
		{
			name: "event handler invalid type for priority",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', () => true, { priority: 'foo' })
				`)
				r.EqualError(t, err, "unexpected type for priority: String at mokapi/js/mokapi.(*Module).On-fm (native)")
			},
		},
		{
			name: "async event handler",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler common.EventHandlerFunc
				host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.on('http', async (p) => {
						p.msg = await getMessage();
					})

					let getMessage = async () => {
						return new Promise(async (resolve, reject) => {
						  setTimeout(() => {
							resolve('foo');
						  }, 200);
						});
					}
				`)
				r.NoError(t, err)
				p := &struct {
					Msg string `json:"msg"`
				}{}
				_, err = handler(&common.EventContext{Args: []any{p}})
				r.NoError(t, err)
				r.Equal(t, "foo", p.Msg)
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

			tc.test(t, loop, host)
		})
	}
}

// stoppingHost ends the loop goroutine when the event logger of the handler is reset, which the loop
// does as soon as the handler has ended. loop.Stop() isn't enough here: the loop could still pick the
// queued track function before the stop signal. The caller of the handler then either still gets the
// result and finds the loop stopped when it calls the track function, or sees the stopped loop at
// once. Both end in ErrStopped.
type stoppingHost struct {
	*enginetest.Host
	// handling is only used on the loop goroutine. Jobs without a logger, like the one that registers
	// the handler, must not end the loop.
	handling bool
}

func (h *stoppingHost) SetEventLogger(fn func(level, message string)) {
	h.Host.SetEventLogger(fn)
	if fn != nil {
		h.handling = true
	} else if h.handling {
		runtime.Goexit()
	}
}

func TestModule_On_Ldap_UsesSearchOperation(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)

	_, err := evalOnLoop(loop, `require('mokapi').on('ldap', (req, res) => {}, { priority: 3 })`)

	r.NoError(t, err)
	handlers := rec.registered()
	r.Len(t, handlers, 1)
	r.Equal(t, common.LdapFilter{Operation: common.LdapSearch}, handlers[0].Filter)
	r.Equal(t, 3, handlers[0].Args.Priority)
}

func TestModule_On_TrackAfterLoopStopped(t *testing.T) {
	reg, err := require.NewRegistry(nil)
	r.NoError(t, err)
	reg.RegisterNativeModule("mokapi", mokapi.Require)

	vm := goja.New()
	host := &stoppingHost{Host: &enginetest.Host{}}
	loop := eventloop.New(vm, host)
	loop.StartLoop()
	defer loop.Stop()
	js.EnableInternal(vm, host, loop, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
	reg.Enable(vm)

	var handler common.EventHandlerFunc
	host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
		handler = do
	}
	_, err = evalOnLoop(loop, `
		const m = require('mokapi')
		m.on('http', () => {}, { track: () => true })
	`)
	r.NoError(t, err)

	changed, err := handler(&common.EventContext{EventLogger: func(level, message string) {}})

	r.ErrorIs(t, err, eventloop.ErrStopped)
	r.False(t, changed)
}

func TestModule_On_Run(t *testing.T) {
	testcases := []struct {
		name   string
		script string
		logger *enginetest.Logger
		run    func(evt common.HttpEventEmitter) []*common.Action
		test   func(t *testing.T, actions []*common.Action, err error)
	}{
		{
			name: "response header using CanonicalHeaderKey",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.headers['content-type'] = 'text/plain'
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{
					Headers: map[string]any{"Content-Type": "application/json"},
				}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				ct := res.Headers["Content-Type"].(*string)
				r.Equal(t, "text/plain", *ct)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Len(t, res.Headers, 1)
				r.Equal(t, "text/plain", res.Headers["Content-Type"])
			},
		},
		{
			name: "set response data",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.data = { "foo": "bar" }
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				r.Equal(t, map[string]interface{}{"foo": "bar"}, mokapi.Export(res.Data))
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, map[string]interface{}{"foo": "bar"}, res.Data)
			},
		},
		{
			name: "set status code",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.statusCode = 201
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				r.Equal(t, 201, res.StatusCode)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, 201, res.StatusCode)
			},
		},
		{
			name: "set status code but wrong type",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.statusCode = 'foo'
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				return evt.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.NotNil(t, actions[0].Error)
				r.Equal(t, "failed to set statusCode: expected Integer but got String at <eval>:4:6(3)", actions[0].Error.Message)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, 0, res.StatusCode)
			},
		},
		{
			name: "set body",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.body = 'hello world'
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				r.Equal(t, "hello world", res.Body)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, "hello world", res.Body)
			},
		},
		{
			name: "set object to body",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.body = { foo: 'bar' }
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				return evt.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.NotNil(t, actions[0].Error)
				r.Equal(t, "failed to set body: expected String but got Object at <eval>:4:6(5)", actions[0].Error.Message)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, "", res.Body)
			},
		},
		{
			name: "set array to data and push item",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.data = [ 1, 2 ]
	res.data.push(3)
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				r.Equal(t, &[]any{int64(1), int64(2), int64(3)}, res.Data)
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)
				r.Nil(t, actions[0].Error)
				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, []any{float64(1), float64(2), float64(3)}, res.Data)
			},
		},
		{
			name: "set object and change field",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.data = { foo: "bar" }
	res.data.foo = 'yuh'
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				r.Nil(t, actions[0].Error)
				r.Equal(t, map[string]any{"foo": "yuh"}, mokapi.Export(res.Data))
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, map[string]any{"foo": "yuh"}, mokapi.Export(res.Data))
			},
		},
		{
			name: "change field on given data",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.data.foo = 'yuh'
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{Data: map[string]any{"foo": "bar"}}
				actions := evt.EmitHttp("", &common.HttpEventRequest{}, res)
				r.Nil(t, actions[0].Error)
				r.Equal(t, map[string]any{"foo": "yuh"}, mokapi.Export(res.Data))
				return actions
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, map[string]any{"foo": "yuh"}, res.Data)
			},
		},
		{
			name: "rebuild function not defined",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.rebuild();
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{Data: map[string]any{"foo": "bar"}}
				return evt.EmitHttp("", &common.HttpEventRequest{}, res)
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, map[string]any{"foo": "bar"}, res.Data)
			},
		},
		{
			name: "rebuild function updates data",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.rebuild();
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{Data: map[string]any{"foo": "bar"}}
				res.Rebuild = func(statusCode int, contentType string) {
					res.Data = map[string]any{"foo": "yuh"}
				}
				return evt.EmitHttp("", &common.HttpEventRequest{}, res)
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, map[string]any{"foo": "yuh"}, res.Data)
			},
		},
		{
			name: "rebuild function with parameters",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.rebuild(200, 'application/json');
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{Data: map[string]any{"foo": "bar"}}
				res.Rebuild = func(statusCode int, contentType string) {
					res.Data = map[string]any{"statusCode": statusCode, "contentType": contentType}
				}
				return evt.EmitHttp("", &common.HttpEventRequest{}, res)
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				r.Nil(t, actions[0].Error)

				var res *common.HttpEventResponse
				err = json.Unmarshal([]byte(actions[0].Parameters[1]), &res)
				r.Equal(t, map[string]any{"statusCode": float64(200), "contentType": "application/json"}, res.Data)
			},
		},
		{
			name: "rebuild function wrong type statusCode",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.rebuild({ }, 'application/json');
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{Data: map[string]any{"foo": "bar"}}
				res.Rebuild = func(statusCode int, contentType string) {}
				return evt.EmitHttp("", &common.HttpEventRequest{}, res)
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				r.NotNil(t, actions[0].Error)
				r.Equal(t, "response.rebuild failed: statusCode must be a number: got Object", actions[0].Error.Message)
			},
		},
		{
			name: "rebuild function wrong type contentType",
			script: `
const m = require('mokapi')
m.on('http', (req, res) => {
	res.rebuild(100, 200);
})
`,
			run: func(evt common.HttpEventEmitter) []*common.Action {
				res := &common.HttpEventResponse{Data: map[string]any{"foo": "bar"}}
				res.Rebuild = func(statusCode int, contentType string) {}
				return evt.EmitHttp("", &common.HttpEventRequest{}, res)
			},
			test: func(t *testing.T, actions []*common.Action, err error) {
				r.NoError(t, err)

				r.NotNil(t, actions[0].Error)
				r.Equal(t, "response.rebuild failed: contentType must be a string: got Integer", actions[0].Error.Message)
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

			var runEvent common.EventHandlerFunc
			host.OnHttpFunc = func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				runEvent = do
			}
			_, err = evalOnLoop(loop, tc.script)
			r.NoError(t, err)

			var actions []*common.Action
			e := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				ctx := &common.EventContext{
					Args: []any{request, response},
				}
				_, err := runEvent(ctx)
				a := &common.Action{}
				for _, arg := range ctx.Args {
					b, _ := json.Marshal(arg)
					a.Parameters = append(a.Parameters, string(b))
				}
				if err != nil {
					a.Error = &common.Error{Message: err.Error()}
				}
				actions = append(actions, a)
				return actions
			})
			tc.run(e)

			tc.test(t, actions, err)
		})
	}
}
