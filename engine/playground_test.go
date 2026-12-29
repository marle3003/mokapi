package engine_test

import (
	"context"
	"fmt"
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
	"mokapi/smtp"
	"strings"
	"sync"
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
	// errors are the lines the engine writes to Mokapi's log as errors
	errors *lines
}

// lines is a list of text that more than one goroutine writes and reads.
type lines struct {
	m     sync.Mutex
	items []string
}

func (l *lines) add(args ...any) {
	l.m.Lock()
	defer l.m.Unlock()
	l.items = append(l.items, fmt.Sprint(args...))
}

func (l *lines) get() []string {
	l.m.Lock()
	defer l.m.Unlock()
	return append([]string(nil), l.items...)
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
	errors := &lines{}
	logger := &enginetest.Logger{ErrorFunc: errors.add, IsLevelEnabledFunc: func(level string) bool { return level != "debug" }}
	e := enginetest.NewEngine(engine.WithScheduler(engine.NewDefaultScheduler()), engine.WithApp(app), engine.WithLogger(logger))
	e.Start()
	t.Cleanup(e.Close)
	return &playgroundEnv{engine: e, store: app.Playground, events: events, errors: errors}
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
		r.Equal(t, `unexpected "}"`, script.Error.Message)
		r.Equal(t, []string{`error: unexpected "}"`}, env.messages("orders.ts"))
	})

	t.Run("error in top-level code", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", "export default function() {\n  throw new Error('init failed')\n}\n")

		r.Eventually(t, func() bool { return env.store.List()[0].Status == runtime.PlaygroundError }, 10*time.Second, 10*time.Millisecond)
		script := env.store.List()[0]
		r.Equal(t, "Error: init failed", script.Error.Message)
		r.Equal(t, 2, script.Error.Line)
		r.Equal(t, []string{"error: Error: init failed"}, env.messages("orders.js"))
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

// linesOfKind returns the lines of the output with the given kind, "" are the lines the script logged.
func (env *playgroundEnv) linesOfKind(name, kind string) []runtime.PlaygroundLine {
	lines, _, _ := env.store.Output(name, 0)
	var result []runtime.PlaygroundLine
	for _, l := range lines {
		if l.Kind == kind {
			result = append(result, l)
		}
	}
	return result
}

func (env *playgroundEnv) handledIds(name string) []string {
	var ids []string
	for _, l := range env.linesOfKind(name, runtime.PlaygroundLineHandled) {
		ids = append(ids, l.EventId)
	}
	return ids
}

// runLoaded runs the script and waits until its top-level code has run.
func (env *playgroundEnv) runLoaded(t *testing.T, name, source string) {
	t.Helper()
	env.run(t, name, source)
	env.waitForMessage(t, name, name+" loaded")
}

func TestPlaygroundScript_LoadedAndFailedLines(t *testing.T) {
	t.Run("loaded line has the kind, the run and the script the time", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", `export default function() {}`)

		loaded := env.linesOfKind("orders.js", runtime.PlaygroundLineLoaded)
		r.Len(t, loaded, 1)
		script := env.store.List()[0]
		r.Equal(t, script.Run, loaded[0].Run)
		r.NotNil(t, script.Loaded)
	})

	t.Run("failed line has the kind and the run", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", "export default function() {\n  throw new Error('init failed')\n}\n")

		r.Eventually(t, func() bool { return len(env.linesOfKind("orders.js", runtime.PlaygroundLineFailed)) == 1 }, 10*time.Second, 10*time.Millisecond)
		script := env.store.List()[0]
		r.Equal(t, script.Run, env.linesOfKind("orders.js", runtime.PlaygroundLineFailed)[0].Run)
		r.NotNil(t, script.Loaded)
	})

	t.Run("a second run has a higher number and resets loaded", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", `export default function() {}`)
		first := env.store.List()[0].Run

		env.run(t, "orders.js", `export default function() { throw new Error('x') }`)

		r.Greater(t, env.store.List()[0].Run, first)
	})
}

func TestPlaygroundScript_Handled(t *testing.T) {
	emit := func(env *playgroundEnv, id string) []*common.Action {
		return env.engine.EmitHttp(id, &common.HttpEventRequest{}, &common.HttpEventResponse{})
	}
	script := func(handler string) string {
		return `
			import { on } from 'mokapi'
			export default function() {
				on('http', ` + handler + `)
			}`
	}

	t.Run("a handler that is called but does nothing", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => {}`))

		r.Empty(t, emit(env, "event-1"), "the event has no action, only the output says it was called")

		handled := env.linesOfKind("orders.js", runtime.PlaygroundLineHandled)
		r.Len(t, handled, 1)
		r.Equal(t, "event-1", handled[0].EventId)
		r.Empty(t, handled[0].Message)
		r.Equal(t, env.store.List()[0].Run, handled[0].Run)
	})

	t.Run("a handler that only changes the response", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`(request, response) => { response.data = 'x' }`))

		r.Len(t, emit(env, "event-1"), 1)

		r.Equal(t, []string{"event-1"}, env.handledIds("orders.js"))
	})

	t.Run("a handler that returns false", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => false`))

		emit(env, "event-1")

		r.Equal(t, []string{"event-1"}, env.handledIds("orders.js"))
	})

	t.Run("a handler that logs writes no handled line", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => { console.log('hello') }`))

		emit(env, "event-1")

		r.Empty(t, env.handledIds("orders.js"))
	})

	t.Run("a line the level filter keeps out of the event still counts as logged", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => { console.debug('quiet') }`))

		actions := emit(env, "event-1")

		r.Empty(t, actions)
		r.Contains(t, env.messages("orders.js"), "debug: quiet")
		r.Empty(t, env.handledIds("orders.js"))
	})

	t.Run("a handler that fails writes the error and no handled line", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => { throw new Error('boom') }`))

		emit(env, "event-1")

		r.Empty(t, env.handledIds("orders.js"))
		r.Contains(t, env.messages("orders.js")[len(env.messages("orders.js"))-1], "boom")
	})

	t.Run("own file and fileKey tags don't matter", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => {}, { tags: { file: 'mine', fileKey: 'other' } }`))

		emit(env, "event-1")

		r.Equal(t, []string{"event-1"}, env.handledIds("orders.js"))
	})

	t.Run("two handlers write two lines", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', () => {})
				on('http', () => {})
			}`)

		emit(env, "event-1")

		r.Equal(t, []string{"event-1", "event-1"}, env.handledIds("orders.js"))
	})

	t.Run("a handler whose filter doesn't match isn't called", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('ldap', () => {})
			}`)

		env.engine.EmitLdap("event-1", &common.LdapEvent{Operation: common.LdapBind, Request: &common.LdapBindRequest{}, Response: &common.LdapResponse{}})

		r.Empty(t, env.handledIds("orders.js"))
	})

	t.Run("an async handler writes its line when it ends", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`async () => { await new Promise(resolve => setTimeout(resolve, 50)) }`))

		emit(env, "event-1")

		r.Equal(t, []string{"event-1"}, env.handledIds("orders.js"))
	})

	t.Run("an async handler that logs after its wait writes no handled line", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`async () => { await new Promise(resolve => setTimeout(resolve, 50)); console.log('done') }`))

		emit(env, "event-1")

		r.Empty(t, env.handledIds("orders.js"))
	})

	t.Run("a line outside of a handler while an async handler waits has no event id", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				let ticks = 0
				setInterval(() => { console.log('timer'); ticks++ }, 5)
				on('http', async () => {
					console.log('before')
					const start = ticks
					while (ticks === start) {
						await new Promise(resolve => setTimeout(resolve, 1))
					}
					console.log('after')
				})
			}`)

		emit(env, "event-1")

		// the handler goes on after a tick, so at least one line of the timer is between its own
		var during []runtime.PlaygroundLine
		lines, _, _ := env.store.Output("orders.js", 0)
		for _, l := range lines {
			if l.Message == "before" || len(during) > 0 {
				during = append(during, l)
			}
			if l.Message == "after" {
				break
			}
		}
		r.GreaterOrEqual(t, len(during), 3)
		r.Equal(t, "event-1", during[0].EventId)
		last := len(during) - 1
		r.Equal(t, "after", during[last].Message)
		r.Equal(t, "event-1", during[last].EventId)
		for _, l := range during[1:last] {
			r.Equal(t, "timer", l.Message)
			r.Empty(t, l.EventId)
		}
	})

	t.Run("a timer that logs while the handler ends is safe", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.runLoaded(t, "orders.js", script(`() => { for (let i = 0; i < 20; i++) setTimeout(() => console.log('t' + i), i) }`))

		for i := 0; i < 5; i++ {
			emit(env, "event-1")
		}
		env.waitForMessage(t, "orders.js", "t19")
	})

	t.Run("a script file has no handled lines", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		_, err := env.store.Run("test.js", "x") // same name as the file script
		r.NoError(t, err)
		r.NoError(t, env.engine.AddScript(newScript("test.js", `
			import { on, every } from 'mokapi'
			export default function() {
				on('http', () => {})
				every('1h', () => {})
			}`)))

		emit(env, "event-1")

		lines, _, _ := env.store.Output("test.js", 0)
		r.Empty(t, lines)
	})
}

func TestPlaygroundScript_HandledInJob(t *testing.T) {
	t.Run("job run without a log", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { every } from 'mokapi'
			export default function() { every('1h', () => {}) }`)

		r.Eventually(t, func() bool { return len(env.handledIds("orders.js")) == 1 }, 3*time.Second, 10*time.Millisecond)
		handled := env.linesOfKind("orders.js", runtime.PlaygroundLineHandled)
		r.NotEmpty(t, handled[0].EventId)
		r.Empty(t, handled[0].Message)
		r.Equal(t, env.store.List()[0].Run, handled[0].Run)
	})

	t.Run("job run with a log", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { every } from 'mokapi'
			export default function() { every('1h', () => { console.log('tick') }) }`)

		env.waitForMessage(t, "orders.js", "tick")

		r.Never(t, func() bool { return len(env.handledIds("orders.js")) > 0 }, 200*time.Millisecond, 10*time.Millisecond)
	})

	t.Run("job run with an error", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { every } from 'mokapi'
			export default function() { every('1h', () => { throw new Error('job failed') }) }`)

		r.Eventually(t, func() bool {
			for _, m := range env.messages("orders.js") {
				if strings.HasPrefix(m, "error: ") && strings.Contains(m, "job failed") {
					return true
				}
			}
			return false
		}, 3*time.Second, 10*time.Millisecond, "messages: %v", env.messages("orders.js"))
		r.Never(t, func() bool { return len(env.handledIds("orders.js")) > 0 }, 200*time.Millisecond, 10*time.Millisecond)
	})
}

// Every kind of event writes its handled line with the id of the event.
func TestPlaygroundScript_HandledPerEventKind(t *testing.T) {
	env := newPlaygroundEnv(t)
	env.runLoaded(t, "orders.js", `
		import { on } from 'mokapi'
		export default function() {
			for (const event of ['http', 'kafka', 'mqtt', 'websocket', 'smtp', 'ldap']) {
				on(event, () => {})
			}
		}`)

	testcases := []struct {
		kind string
		emit func(id string)
	}{
		{"http", func(id string) {
			env.engine.EmitHttp(id, &common.HttpEventRequest{}, &common.HttpEventResponse{})
		}},
		{"kafka", func(id string) { env.engine.EmitKafka(id, &common.KafkaEventRecord{}) }},
		{"mqtt", func(id string) { env.engine.EmitMqtt(id, &common.MqttMessageEvent{}) }},
		{"websocket", func(id string) { env.engine.EmitWebsocketMessage(id, &common.WebsocketMessageEvent{}) }},
		{"smtp", func(id string) { env.engine.EmitSmtp(id, &common.MailEvent{Message: &smtp.Message{}}) }},
		{"ldap", func(id string) {
			env.engine.EmitLdap(id, &common.LdapEvent{Operation: common.LdapSearch, Request: &common.LdapBindRequest{}, Response: &common.LdapResponse{}})
		}},
	}
	for _, tc := range testcases {
		t.Run(tc.kind, func(t *testing.T) {
			id := "event-" + tc.kind

			tc.emit(id)

			r.Contains(t, env.handledIds("orders.js"), id)
		})
	}
}
