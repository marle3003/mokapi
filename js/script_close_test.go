package js_test

import (
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	r "github.com/stretchr/testify/require"
)

// TestScript_CloseWhileLoading closes a script from another goroutine while its
// top-level code is still running, as Engine.Close does on shutdown.
func TestScript_CloseWhileLoading(t *testing.T) {
	s, err := jstest.New(
		jstest.WithSource(`
			const end = Date.now() + 200;
			while (Date.now() < end) {}
			export default function() {}
		`),
		js.WithHost(&enginetest.Host{}),
	)
	r.NoError(t, err)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.Run()
	}()

	// close while ensureRuntime is still setting up the runtime and loop
	time.Sleep(5 * time.Millisecond)
	s.Close()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after Close")
	}
}

// TestScript_CloseWhileLoading_StopsTimers closes a script whose top-level code started timers and
// is still running. The loop never starts, but the goroutines of the timers have to end with the script.
func TestScript_CloseWhileLoading_StopsTimers(t *testing.T) {
	for name, timers := range map[string]string{
		"setInterval": `setInterval(() => {}, 1)`,
		"setTimeout":  `for (let i = 0; i < 3; i++) setTimeout(() => {}, 1)`,
	} {
		t.Run(name, func(t *testing.T) {
			goroutines := runtime.NumGoroutine()
			loading := make(chan struct{})
			s, err := jstest.New(
				jstest.WithSource(timers+`
					// more callbacks are due than the queue of the loop holds
					const end = Date.now() + 20;
					while (Date.now() < end) {}
					console.log('loading');
					while (true) {}
				`),
				js.WithHost(&enginetest.Host{InfoFunc: func(...interface{}) { close(loading) }}),
			)
			r.NoError(t, err)

			done := make(chan struct{})
			go func() {
				defer close(done)
				_ = s.Run()
			}()

			<-loading
			s.Close()
			<-done

			jstest.RequireGoroutinesAtMost(t, goroutines)
		})
	}
}

func TestScript_CloseBeforeRun(t *testing.T) {
	testClosedScriptDoesNotRun(t, "closed before Run", func(s *jstest.Script) {
		s.Close()
		r.NoError(t, s.Run())
		r.True(t, s.CanClose())
	})
}

func TestScript_CloseWhileLoading_NoLateStart(t *testing.T) {
	testClosedScriptDoesNotRun(t, "closed while loading", func(s *jstest.Script) {
		done := make(chan error)
		go func() { done <- s.Run() }()
		time.Sleep(5 * time.Millisecond)
		s.Close()
		r.NoError(t, <-done)
	})
}

func TestScript_RunDefaultAfterClose(t *testing.T) {
	var runs atomic.Int32
	s, err := jstest.New(
		jstest.WithSource(`export default function() { console.log('run') }`),
		js.WithHost(&enginetest.Host{InfoFunc: func(args ...interface{}) { runs.Add(1) }}),
	)
	r.NoError(t, err)
	r.NoError(t, s.Run())
	s.Close()

	_, err = s.RunDefault()

	r.EqualError(t, err, "closing")
	r.Equal(t, int32(1), runs.Load(), "only the run before Close")
}

// testClosedScriptDoesNotRun runs a script that starts an interval after 50 ms of
// top-level code and expects that the interval never ticks once the script is closed.
func testClosedScriptDoesNotRun(t *testing.T, name string, run func(s *jstest.Script)) {
	t.Helper()
	var ticks atomic.Int32
	s, err := jstest.New(
		jstest.WithSource(`
			const end = Date.now() + 50;
			while (Date.now() < end) {}
			setInterval(() => console.log('tick'), 5);
			export default function() {}
		`),
		js.WithHost(&enginetest.Host{InfoFunc: func(args ...interface{}) { ticks.Add(1) }}),
	)
	r.NoError(t, err)

	run(s)

	time.Sleep(100 * time.Millisecond)
	r.Equal(t, int32(0), ticks.Load(), name)
}
