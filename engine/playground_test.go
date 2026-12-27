package engine_test

import (
	"context"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js/mokapi"
	"mokapi/runtime"
	"mokapi/runtime/runtimetest"
	"mokapi/safe"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

// playgroundEnv is an engine with a playground store, like Mokapi starts it with api.playground.
type playgroundEnv struct {
	engine *engine.Engine
	store  *runtime.PlaygroundStore
	events <-chan dynamic.ConfigEvent
}

func newPlaygroundEnv(t *testing.T) *playgroundEnv {
	t.Helper()
	logrus.SetOutput(io.Discard)

	app := runtimetest.NewApp()
	events := make(chan dynamic.ConfigEvent, 100)
	pool := safe.NewPool(context.Background())
	t.Cleanup(pool.Stop)
	r.NoError(t, app.Playground.Start(events, pool))

	// the default level is info: console.debug is not part of the regular log
	logger := &enginetest.Logger{IsLevelEnabledFunc: func(level string) bool { return level != "debug" }}
	e := enginetest.NewEngine(engine.WithScheduler(engine.NewDefaultScheduler()), engine.WithApp(app), engine.WithLogger(logger))
	e.Start()
	t.Cleanup(e.Close)
	return &playgroundEnv{engine: e, store: app.Playground, events: events}
}

// run does what the dashboard does: the store gets the script and the engine the config event.
func (env *playgroundEnv) run(t *testing.T, name, source string) {
	t.Helper()
	_, err := env.store.Run(name, source)
	r.NoError(t, err)
	evt := <-env.events
	// the config watcher parses the raw source: a script config holds it as string
	evt.Config = dynamictest.NewConfig(source, dynamictest.WithInfo(evt.Config.Info), dynamictest.WithRaw(evt.Config.Raw))
	evt.Checksum = evt.Config.Info.Checksum
	// a script that fails to load is reported to the store, not as a test failure
	_ = env.engine.AddScript(evt)
}

func deleteEvent(name string) dynamic.ConfigEvent {
	info := dynamic.ConfigInfo{Provider: dynamic.PlaygroundProvider, Url: mustParse("playground:/" + name)}
	return dynamic.ConfigEvent{Event: dynamic.Delete, Config: dynamictest.NewConfig("", dynamictest.WithInfo(info))}
}

func (env *playgroundEnv) messages(name string) []string {
	lines, _, _ := env.store.Output(name, 0)
	var msgs []string
	for _, l := range lines {
		msgs = append(msgs, l.Level+": "+l.Message)
	}
	return msgs
}

func (env *playgroundEnv) waitForMessage(t *testing.T, name, message string) {
	t.Helper()
	r.Eventually(t, func() bool {
		for _, m := range env.messages(name) {
			if strings.HasSuffix(m, message) {
				return true
			}
		}
		return false
	}, 3*time.Second, 10*time.Millisecond, "messages: %v", env.messages(name))
}

func TestPlaygroundScript_Output(t *testing.T) {
	t.Run("top-level console.log and load result", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				console.log('starting')
				on('http', () => {})
			}`)

		env.waitForMessage(t, "orders.js", "orders.js loaded")
		msgs := env.messages("orders.js")
		r.Equal(t, []string{"log: starting", "log: orders.js loaded"}, msgs)
		lines, _, _ := env.store.Output("orders.js", 0)
		r.Empty(t, lines[0].EventId)
		r.Equal(t, runtime.PlaygroundRunning, env.store.List()[0].Status)
	})

	t.Run("console.log in an http handler carries the event id", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', (request, response) => {
					console.log('requested', request.path)
					response.data = 'x'
				})
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")

		actions := env.engine.EmitHttp("event-42", &common.HttpEventRequest{Path: map[string]any{"id": 1}}, &common.HttpEventResponse{})
		r.Len(t, actions, 1)

		lines, _, _ := env.store.Output("orders.js", 0)
		last := lines[len(lines)-1]
		r.Equal(t, "log", last.Level)
		r.Contains(t, last.Message, "requested")
		r.Equal(t, "event-42", last.EventId)
		r.Len(t, actions[0].Logs, 1, "the log of the event stays")
	})

	t.Run("console.debug is captured at the default log level, the regular log keeps its filter", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				console.debug('top-level debug')
				on('http', () => { console.debug('handler debug'); console.warn('handler warn') })
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")

		actions := env.engine.EmitHttp("event-1", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		msgs := env.messages("orders.js")
		r.Contains(t, msgs, "debug: top-level debug")
		r.Contains(t, msgs, "debug: handler debug")
		r.Contains(t, msgs, "warn: handler warn")
		r.Len(t, actions, 1)
		r.Equal(t, []common.Log{{Level: "warn", Message: "handler warn"}}, actions[0].Logs)
	})

	t.Run("a line after the end of a handler carries its event id and stays out of its log", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', () => { console.log('in'); setTimeout(() => console.log('late'), 10) })
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")

		actions := env.engine.EmitHttp("event-9", &common.HttpEventRequest{}, &common.HttpEventResponse{})
		env.waitForMessage(t, "orders.js", "late")

		lines, _, _ := env.store.Output("orders.js", 0)
		r.Equal(t, "late", lines[len(lines)-1].Message)
		r.Equal(t, "event-9", lines[len(lines)-1].EventId)
		r.Len(t, actions, 1)
		r.Equal(t, []common.Log{{Level: "log", Message: "in"}}, actions[0].Logs)
	})

	t.Run("a line after the end of a job carries the id of the run and stays out of its log", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { every } from 'mokapi'
			export default function() {
				every('1h', () => { setTimeout(() => console.log('late'), 10) })
			}`)

		env.waitForMessage(t, "orders.js", "late")
		lines, _, _ := env.store.Output("orders.js", 0)
		last := lines[len(lines)-1]
		r.Equal(t, "late", last.Message)
		r.NotEmpty(t, last.EventId)
	})

	t.Run("error of an http handler", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', () => { throw new Error('boom') })
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")

		env.engine.EmitHttp("event-7", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		lines, _, _ := env.store.Output("orders.js", 0)
		last := lines[len(lines)-1]
		r.Equal(t, "error", last.Level)
		r.Contains(t, last.Message, "boom")
		r.Equal(t, "event-7", last.EventId)
	})

	t.Run("console.log in a job carries the id of the run", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { every } from 'mokapi'
			export default function() {
				every('1h', () => { console.log('tick') })
			}`)

		env.waitForMessage(t, "orders.js", "tick")
		lines, _, _ := env.store.Output("orders.js", 0)
		for _, l := range lines {
			if l.Message == "tick" {
				r.NotEmpty(t, l.EventId)
			}
		}
	})

	t.Run("error of a job", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { every } from 'mokapi'
			export default function() {
				every('1h', () => { throw new Error('job failed') })
			}`)

		r.Eventually(t, func() bool {
			for _, m := range env.messages("orders.js") {
				if strings.HasPrefix(m, "error: ") && strings.Contains(m, "job failed") {
					return true
				}
			}
			return false
		}, 3*time.Second, 10*time.Millisecond, "messages: %v", env.messages("orders.js"))
	})

	t.Run("load error with line", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.ts", "const a: number = 1\nconst b = \n}\n")

		r.Eventually(t, func() bool { return env.store.List()[0].Status == runtime.PlaygroundError }, 10*time.Second, 10*time.Millisecond)
		script := env.store.List()[0]
		r.Equal(t, 3, script.Error.Line)
		r.Contains(t, env.messages("orders.ts")[0], "error: script error")
	})

	t.Run("error in top-level code", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", "export default function() {\n  throw new Error('init failed')\n}\n")

		r.Eventually(t, func() bool { return env.store.List()[0].Status == runtime.PlaygroundError }, 10*time.Second, 10*time.Millisecond)
		script := env.store.List()[0]
		r.Contains(t, script.Error.Message, "init failed")
		r.Equal(t, 2, script.Error.Line)
	})

	t.Run("file script writes no output", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		_, err := env.store.Run("test.js", "x") // same name as the file script
		r.NoError(t, err)

		r.NoError(t, env.engine.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {
				console.log('from file')
				on('http', () => { console.log('handled') })
			}`)))
		env.engine.EmitHttp("e", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		lines, _, _ := env.store.Output("test.js", 0)
		r.Empty(t, lines)
	})
}

func TestPlaygroundScript_Lifecycle(t *testing.T) {
	handlerScript := func(response string) string {
		return `
			import { on } from 'mokapi'
			export default function() {
				on('http', (request, response) => { response.data = '` + response + `' })
			}`
	}
	respond := func(env *playgroundEnv) string {
		res := &common.HttpEventResponse{}
		env.engine.EmitHttp("e", &common.HttpEventRequest{}, res)
		if res.Data == nil {
			return ""
		}
		return mokapi.Export(res.Data).(string)
	}

	t.Run("run again replaces the handlers", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", handlerScript("first"))
		env.waitForMessage(t, "orders.js", "orders.js loaded")
		r.Equal(t, "first", respond(env))

		env.run(t, "orders.js", handlerScript("second"))

		r.Equal(t, "second", respond(env))
	})

	t.Run("stop removes handlers and jobs", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on, every } from 'mokapi'
			export default function() {
				on('http', (request, response) => { response.data = 'handled' })
				every('1h', () => {})
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")
		r.Equal(t, "handled", respond(env))
		r.Len(t, env.engine.Jobs(), 1)

		r.NoError(t, env.store.Stop("orders.js"))
		r.NoError(t, env.engine.AddScript(deleteEvent("orders.js")))

		r.Equal(t, "", respond(env))
		r.Empty(t, env.engine.Jobs())
		r.Empty(t, env.store.List())
	})
}

// A load result of an older run must not change the status of a newer run of the same script.
func TestPlaygroundScript_LateLoadResultOfOlderRun(t *testing.T) {
	logrus.SetOutput(io.Discard)

	app := runtimetest.NewApp()
	events := make(chan dynamic.ConfigEvent, 100)
	pool := safe.NewPool(context.Background())
	t.Cleanup(pool.Stop)
	r.NoError(t, app.Playground.Start(events, pool))
	// parallel like Mokapi: the engine loads a script in a goroutine, so the result of an
	// older run can arrive after the newer run started
	e := engine.New(&dynamictest.Reader{}, app, &static.Config{}, true)
	t.Cleanup(e.Close)

	slowAndFailing := `
		import { sleep } from 'mokapi'
		export default function() {
			sleep('300ms')
			throw new Error('boom')
		}`
	fast := `export default function() {}`

	run := func(source string) {
		_, err := app.Playground.Run("orders.js", source)
		r.NoError(t, err)
		evt := <-events
		// the config watcher parses the raw source: a script config holds it as string
		evt.Config = dynamictest.NewConfig(source, dynamictest.WithInfo(evt.Config.Info), dynamictest.WithRaw(evt.Config.Raw))
		evt.Checksum = evt.Config.Info.Checksum
		r.NoError(t, e.AddScript(evt))
	}
	status := func() runtime.PlaygroundStatus { return app.Playground.List()[0].Status }

	run(slowAndFailing)
	run(fast)
	waitForLine(t, app.Playground, "orders.js", "orders.js loaded")

	r.Never(t, func() bool { return status() == runtime.PlaygroundError }, time.Second, 10*time.Millisecond,
		"error of the first run overwrote the status of the second run")
}

// The engine can handle the event of a run after the store started a newer run. By then the
// config watcher has set the newer checksum in place in the config both events share, so the
// host must report with the checksum of its own event.
func TestPlaygroundScript_LoadResultCarriesChecksumOfItsEvent(t *testing.T) {
	env := newPlaygroundEnv(t)
	failing := `export default function() { throw new Error('boom') }`

	_, err := env.store.Run("orders.js", failing)
	r.NoError(t, err)
	first := <-env.events
	_, err = env.store.Run("orders.js", `export default function() {}`)
	r.NoError(t, err)
	second := <-env.events

	first.Config = dynamictest.NewConfig(failing, dynamictest.WithInfo(first.Config.Info), dynamictest.WithRaw(first.Config.Raw))
	first.Checksum = first.Config.Info.Checksum
	first.Config.Info.Update(second.Config.Info.Checksum)
	_ = env.engine.AddScript(first)

	r.Equal(t, runtime.PlaygroundRunning, env.store.List()[0].Status, "messages: %v", env.messages("orders.js"))
}

func waitForLine(t *testing.T, store *runtime.PlaygroundStore, name, message string) {
	t.Helper()
	r.Eventually(t, func() bool {
		lines, _, _ := store.Output(name, 0)
		for _, l := range lines {
			if l.Message == message {
				return true
			}
		}
		return false
	}, 10*time.Second, 10*time.Millisecond)
}
