package modules

import (
	"mokapi/engine/common"
	"testing"

	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

func TestMokapi_Every(t *testing.T) {
	t.Run("mokapi.every", func(t *testing.T) {
		var every string
		host := &testHost{
			fnEvery: func(s string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
				every = s
				return 0, nil
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
mokapi.every("1m", function() end)
`)

		require.NoError(t, err)
		require.Equal(t, "1m", every)
	})

	t.Run("mokapi.every times", func(t *testing.T) {
		var times int
		host := &testHost{
			fnEvery: func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
				times = opt.Times
				return 0, nil
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
mokapi.every("1m", function() end, {times = 3})
`)
		require.NoError(t, err)

		require.Equal(t, 3, times)
	})

	t.Run("mokapi.every tags", func(t *testing.T) {
		var m map[string]string
		host := &testHost{
			fnEvery: func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
				m = opt.Tags
				return 0, nil
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
mokapi.every("1m", function() end, {tags = {tag1 = "foo", tag2 = "bar"}})
`)
		require.NoError(t, err)

		require.Equal(t, map[string]string{"tag1": "foo", "tag2": "bar"}, m)
	})

	t.Run("mokapi.every access variable", func(t *testing.T) {
		var fn func(cause string, eventLogger func(level, message string))
		host := &testHost{
			fnEvery: func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
				fn = do
				return 0, nil
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
local foo = "bar"
mokapi.every("1m", function()
print(foo)
end)
`)
		require.NoError(t, err)

		fn("", nil)
	})
}

func TestMokapi_Every_EventLogger(t *testing.T) {
	var run func(cause string, eventLogger func(level, message string))
	host := &testHost{
		fnEvery: func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
			run = do
			return 0, nil
		},
	}
	host.fnInfo = func(s string) { host.eventLogger("log", s) }
	l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
	defer l.Close()
	l.PreloadModule("mokapi", NewMokapi(host).Loader)
	l.PreloadModule("log", NewLog(host).Loader)
	require.NoError(t, l.DoString(`
local mokapi = require("mokapi")
local log = require("log")
mokapi.every("1m", function() log.info("in the run") end)
`))

	var lines []string
	run("", func(level, message string) {
		lines = append(lines, level+": "+message)
	})

	require.Equal(t, []string{"log: in the run"}, lines)
	require.Nil(t, host.eventLogger, "the logger of the run is removed when the run ends")
}

func TestMokapi_On(t *testing.T) {
	t.Run("mokapi.on event", func(t *testing.T) {
		called := false
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				called = true
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require "mokapi"
mokapi.on("http", function() end)
`)

		require.NoError(t, err)
		require.True(t, called)
	})

	t.Run("mokapi.on do returns true", func(t *testing.T) {
		var fn common.EventHandlerFunc
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				fn = do
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
mokapi.on("http", function() return true end)
`)
		require.NoError(t, err)

		b, err := fn(&common.EventContext{})
		require.NoError(t, err)
		require.True(t, b)
	})

	t.Run("mokapi.on do got error", func(t *testing.T) {
		var fn common.EventHandlerFunc
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				fn = do
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")

mokapi.on("http", function()
foo()
return true
end)
`)
		require.NoError(t, err)

		_, err = fn(&common.EventContext{})
		require.Error(t, err)
	})

	t.Run("mokapi.on with parameters", func(t *testing.T) {
		var fn common.EventHandlerFunc
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				fn = do
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
mokapi.on("http", function(request)
request.data = {xy = {1, 2}}
return true
end)
`)
		require.NoError(t, err)

		r := &request{}
		b, err := fn(&common.EventContext{Args: []any{r}})
		require.NoError(t, err)
		require.True(t, b)
	})

	t.Run("mokapi.on tags", func(t *testing.T) {
		var m map[string]string
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				m = args.Tags
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
mokapi.on("http", function() return true end, {tags = {tag1 = "foo", tag2 = "bar"}})
`)
		require.NoError(t, err)

		require.Equal(t, map[string]string{"tag1": "foo", "tag2": "bar"}, m)
	})

	t.Run("mokapi.on access variable", func(t *testing.T) {
		var fn common.EventHandlerFunc
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				fn = do
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
local foo = "bar"
mokapi.on("http", function(request)
request.data = foo
return true end)
`)
		require.NoError(t, err)

		r := &request{}
		b, err := fn(&common.EventContext{Args: []any{r}})
		require.NoError(t, err)
		require.True(t, b)
		require.Equal(t, "bar", r.Data)
	})

	t.Run("mokapi.on two handlers", func(t *testing.T) {
		var fns []common.EventHandlerFunc
		host := &testHost{
			fnOnHttp: func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
				fns = append(fns, do)
			},
		}
		l := lua.NewState(lua.Options{IncludeGoStackTrace: true})
		defer l.Close()

		l.PreloadModule("mokapi", NewMokapi(host).Loader)
		err := l.DoString(`
local mokapi = require("mokapi")
 
mokapi.on("http", function(request, response)
response.data = "bar"
return true end)
mokapi.on("http", function(request, response)
response.headers["foo"] = "bar"
return true end)
`)
		require.NoError(t, err)

		r := &request{}
		res := &response{Headers: map[string]interface{}{}}

		for _, fn := range fns {
			b, err := fn(&common.EventContext{Args: []any{r, res}})
			require.NoError(t, err)
			require.True(t, b)
		}

		require.Equal(t, "bar", res.Data)
		require.Equal(t, "bar", res.Headers["foo"])
	})
}

type testHost struct {
	common.Host
	eventLogger func(level, message string)
	fnInfo      func(s string)
	fnOnHttp    func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs)
	fnEvery     func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error)
}

func (th *testHost) SetEventLogger(logger func(level, message string)) {
	th.eventLogger = logger
}

func (th *testHost) Info(args ...interface{}) {
	if th.fnInfo != nil {
		th.fnInfo(args[0].(string))
	}
}

func (th *testHost) OnHttp(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if th.fnOnHttp != nil {
		th.fnOnHttp(filter, do, args)
	}
}

func (th *testHost) Every(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
	if th.fnEvery != nil {
		return th.fnEvery(every, do, opt)
	}
	panic("not implemented")
}

type request struct {
	Data interface{}
}

type response struct {
	Data    interface{}
	Headers map[string]interface{}
}
