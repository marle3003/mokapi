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
	"mokapi/js/util"
	"testing"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestModule_Cron(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host)
	}{
		{
			name: "register cron handler",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var cron string
				var handler func(cause string, eventLogger func(level, message string))
				host.CronFunc = func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) {
					cron = every
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let test = ''
					m.cron('* * * * *', () => { test = 'foo' })
				`)
				r.NoError(t, err)
				r.Equal(t, "* * * * *", cron)
				handler("", nil)
				v, err := evalOnLoop(loop, "test")
				r.NoError(t, err)
				r.Equal(t, "foo", v)
			},
		},
		{
			name: "cron handler runs with the id of the run as cause",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler func(cause string, eventLogger func(level, message string))
				host.CronFunc = func(e string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) {
					handler = do
				}
				causes := make(chan string, 2)
				_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					_ = vm.Set("report", func() { causes <- util.CurrentCause(vm) })
					return vm.RunString(`
						const m = require('mokapi')
						m.cron('5s', () => {
							report()
							setTimeout(report, 10)
						})
					`)
				})
				r.NoError(t, err)

				handler("run-1", nil)

				r.Equal(t, "run-1", <-causes)
				r.Equal(t, "run-1", <-causes, "a timer started by the run keeps the cause")
			},
		},
		{
			name: "cron handler throws error",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var handler func(cause string, eventLogger func(level, message string))
				host.CronFunc = func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) {
					handler = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => { throw new Error('TEST') })
				`)
				r.NoError(t, err)
				r.Panics(t, func() { handler("", nil) })
			},
		},
		{
			name: "cron handler with tags",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var tags map[string]string
				host.CronFunc = func(evt string, do func(cause string, eventLogger func(level, message string)), opts common.JobOptions) {
					tags = opts.Tags
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, { tags: { foo: 'bar', bar: null } })
				`)
				r.NoError(t, err)
				r.Equal(t, map[string]string{"foo": "bar", "bar": "null"}, tags)
			},
		},
		{
			name: "cron handler with tags but invalid type",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, { tags: 'foo' })
				`)
				r.EqualError(t, err, "unexpected type for tags: String at mokapi/js/mokapi.(*Module).Cron-fm (native)")
			},
		},
		{
			name: "cron handler invalid type for args",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, 'foo')
				`)
				r.EqualError(t, err, "unexpected type for args: String at mokapi/js/mokapi.(*Module).Cron-fm (native)")
			},
		},
		{
			name: "cron handler with times options",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var times int
				host.CronFunc = func(evt string, do func(cause string, eventLogger func(level, message string)), opts common.JobOptions) {
					times = opts.Times
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, { times: 10 })
				`)
				r.NoError(t, err)
				r.Equal(t, 10, times)
			},
		},
		{
			name: "cron handler with invalid type for times",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, { times: [] })
				`)
				r.EqualError(t, err, "unexpected type for times: Array at mokapi/js/mokapi.(*Module).Cron-fm (native)")
			},
		},
		{
			name: "cron handler with skipImmediateFirstRun",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var skip bool
				host.CronFunc = func(evt string, do func(cause string, eventLogger func(level, message string)), opts common.JobOptions) {
					skip = opts.SkipImmediateFirstRun
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, { skipImmediateFirstRun: true })
				`)
				r.NoError(t, err)
				r.Equal(t, true, skip)
			},
		},
		{
			name: "cron handler with invalid type for skipImmediateFirstRun",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					m.cron('', () => {}, { skipImmediateFirstRun: 'true' })
				`)
				r.EqualError(t, err, "unexpected type for skipImmediateFirstRun: String at mokapi/js/mokapi.(*Module).Cron-fm (native)")
			},
		},
		{
			name: "async handler",
			test: func(t *testing.T, loop *eventloop.EventLoop, host *enginetest.Host) {
				var f func(cause string, eventLogger func(level, message string))
				host.CronFunc = func(cron string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) {
					f = do
				}

				_, err := evalOnLoop(loop, `
					const m = require('mokapi')
					let result;
					m.cron('', async () => {
						result = await getMessage();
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
				f("", nil)
				r.NoError(t, err)
				v, err := evalOnLoop(loop, "result")
				r.NoError(t, err)
				r.Equal(t, "foo", v)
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
