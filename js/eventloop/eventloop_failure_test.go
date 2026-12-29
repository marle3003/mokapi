package eventloop_test

import (
	"errors"
	"fmt"
	"mokapi/engine/callchain"
	"mokapi/engine/enginetest"
	"mokapi/js/eventloop"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

// failureFixture is a running loop whose host records what is logged as an error.
type failureFixture struct {
	loop   *eventloop.EventLoop
	vm     *goja.Runtime
	host   *enginetest.Host
	errors *notes
}

func newFailureFixture(t *testing.T) *failureFixture {
	t.Helper()
	f := &failureFixture{vm: goja.New(), errors: &notes{}}
	f.host = &enginetest.Host{ErrorFunc: func(args ...any) { f.errors.add(fmt.Sprint(args...)) }}
	f.loop = eventloop.New(f.vm, f.host)
	f.loop.StartLoop()
	t.Cleanup(f.loop.Stop)
	return f
}

// runScript runs the script as the file timer.js on the loop.
func (f *failureFixture) runScript(t *testing.T, source string) {
	t.Helper()
	_, err := f.loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
		return vm.RunScript("timer.js", source)
	})
	require.NoError(t, err)
}

// idle returns when the jobs queued before have finished.
func (f *failureFixture) idle(t *testing.T) {
	t.Helper()
	_, err := f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) { return nil, nil })
	require.NoError(t, err)
}

func (f *failureFixture) waitForErrors(t *testing.T, n int) []string {
	t.Helper()
	require.Eventually(t, func() bool { return len(f.errors.get()) >= n }, 5*time.Second, time.Millisecond,
		"logged: %v", f.errors.get())
	return f.errors.get()
}

// TestEventLoop_FailingTimerCallback_LoopKeepsRunning: a callback that fails must not end the
// process. The second timer only runs if the loop is still there.
func TestEventLoop_FailingTimerCallback_LoopKeepsRunning(t *testing.T) {
	testcases := map[string]string{
		"setTimeout throws": `
			setTimeout(() => { throw new Error('boom') }, 1);
			setTimeout(survived, 50);`,
		"setInterval throws": `
			const id = setInterval(() => { throw new Error('boom') }, 1);
			setTimeout(() => { clearInterval(id); survived() }, 50);`,
		"setTimeout calls a Go function that panics": `
			setTimeout(() => goPanic(), 1);
			setTimeout(survived, 50);`,
	}
	for name, source := range testcases {
		t.Run(name, func(t *testing.T) {
			f := newFailureFixture(t)
			survived := make(chan struct{})
			_ = f.vm.Set("survived", func() { close(survived) })
			_ = f.vm.Set("goPanic", func() { panic("go panic") })
			f.runScript(t, source)

			select {
			case <-survived:
			case <-time.After(5 * time.Second):
				t.Fatal("second timer did not run")
			}
			require.NotEmpty(t, f.errors.get())
		})
	}
}

// The error reads like the one of a handler or a job that throws: the exception with the
// position of the throw, as the file shows it.
func TestEventLoop_FailingTimerCallback_LogsErrorWithPosition(t *testing.T) {
	testcases := []struct {
		name   string
		thrown string
		expect string
	}{
		{"Error", "new Error('boom')", `^Error: boom at timer\.js:\d+:\d+\(\d+\)$`},
		{"string", "'just text'", `^just text at timer\.js:\d+:\d+\(\d+\)$`},
		{"object", "{ code: 42 }", `^\[object Object\] at timer\.js:\d+:\d+\(\d+\)$`},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFailureFixture(t)

			f.runScript(t, "\nsetTimeout(() => {\n  throw "+tc.thrown+"\n}, 1)")

			lines := f.waitForErrors(t, 1)
			require.Len(t, lines, 1)
			require.Regexp(t, tc.expect, lines[0])
			require.Contains(t, lines[0], "timer.js:3:")
		})
	}
}

func TestEventLoop_FailingTimerCallback_Interval(t *testing.T) {
	f := newFailureFixture(t)
	f.runScript(t, `var id = setInterval(() => { throw new Error('boom') }, 1)`)

	// every failed tick is reported and the interval keeps running
	lines := f.waitForErrors(t, 3)
	require.Contains(t, lines[2], "Error: boom")
	require.True(t, f.loop.HasJobs())

	f.runScript(t, `clearInterval(id)`)
	require.False(t, f.loop.HasJobs())
}

func TestEventLoop_FailingTimerCallback_JobCount(t *testing.T) {
	f := newFailureFixture(t)

	f.runScript(t, `setTimeout(() => { throw new Error('boom') }, 1)`)
	f.waitForErrors(t, 1)
	f.idle(t)

	require.False(t, f.loop.HasJobs())
}

func TestEventLoop_FailingTimerCallback_KeepsTheStateOfTheJob(t *testing.T) {
	f := newFailureFixture(t)
	_ = f.vm.Set("goPanic", func() { panic("go panic") })
	var eventLog notes
	started := make(chan struct{})

	_, err := f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
		close(started)
		return vm.RunScript("timer.js", `setTimeout(() => { throw new Error('boom') }, 1)`)
	}, &eventloop.JobContext{Cause: "event-1", EventLogger: func(level, message string) { eventLog.add(level + ": " + message) }})
	require.NoError(t, err)
	<-started

	// the line goes to the log of the run that started the timer
	require.Eventually(t, func() bool { return len(eventLog.get()) == 1 }, 5*time.Second, time.Millisecond)
	require.Contains(t, eventLog.get()[0], "error: Error: boom")

	// and the next job starts without the cause and the log of the failed one
	var cause string
	var logger func(level, message string)
	_, err = f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
		cause, logger = f.loop.Cause(), f.host.EventLogger
		return nil, nil
	})
	require.NoError(t, err)
	require.Empty(t, cause)
	require.Nil(t, logger)
}

func TestEventLoop_SetTimeout_WithoutFunction(t *testing.T) {
	for _, call := range []string{"setTimeout", "setInterval"} {
		t.Run(call, func(t *testing.T) {
			f := newFailureFixture(t)

			f.runScript(t, `
				var error
				try { `+call+`('text', 1) } catch (e) { error = e }
				if (!(error instanceof TypeError)) { throw new Error('no TypeError: ' + error) }`)
			f.runScript(t, `
				try { `+call+`(undefined, 1) } catch (e) { error = e }
				if (!(error instanceof TypeError)) { throw new Error('no TypeError: ' + error) }`)

			// the timer was never started, so the script has nothing open
			require.False(t, f.loop.HasJobs())
			require.Empty(t, f.errors.get())
		})
	}
}

func TestEventLoop_FailingTimerCallback_GojaThrowStaysJavaScriptException(t *testing.T) {
	f := newFailureFixture(t)
	_ = f.vm.Set("fromGo", func() { panic(f.vm.NewGoError(errors.New("from go"))) })
	caught := make(chan string, 1)
	_ = f.vm.Set("caught", func(s string) { caught <- s })

	f.runScript(t, `setTimeout(() => { try { fromGo() } catch (e) { caught(String(e)) } }, 1)`)
	require.Equal(t, "GoError: from go", <-caught)
	f.idle(t)
	require.Empty(t, f.errors.get())

	// without a catch it is the exception of the callback, not a Go panic
	f.runScript(t, `setTimeout(() => fromGo(), 1)`)
	lines := f.waitForErrors(t, 1)
	require.Contains(t, lines[0], "GoError: from go")
	require.NotContains(t, lines[0], "panic")
}

func TestEventLoop_FailingTimerCallback_ClosedScriptIsSilent(t *testing.T) {
	f := newFailureFixture(t)
	running := make(chan struct{})
	_ = f.vm.Set("running", func() { close(running) })
	f.runScript(t, `setTimeout(() => { running(); while (true) {} }, 1)`)
	<-running

	// what Script.Close does
	f.vm.Interrupt("closing")
	f.idle(t)

	require.Empty(t, f.errors.get())
}

func TestEventLoop_FailingTimerCallback_OtherErrorsOfAClosingScriptAreLogged(t *testing.T) {
	f := newFailureFixture(t)
	_ = f.vm.Set("stop", f.loop.Stop)

	f.runScript(t, `setTimeout(() => { stop(); throw new Error('boom') }, 1)`)

	lines := f.waitForErrors(t, 1)
	require.Contains(t, lines[0], "Error: boom")
}

func TestEventLoop_Run_PanicDoesNotEndTheLoop(t *testing.T) {
	f := newFailureFixture(t)
	_ = f.vm.Set("goPanic", func() { panic("go panic") })

	// deep in nested calls of the script, through a native function of goja
	f.loop.Run(func(vm *goja.Runtime) {
		_, _ = vm.RunString(`function a() { [1].forEach(() => { try { goPanic() } finally { } }) }; a()`)
	})

	lines := f.waitForErrors(t, 1)
	require.Equal(t, "recovered from panic: go panic", lines[0])
	// the runtime of goja is usable
	v, err := f.loop.RunSync(script(`
		function f() { try { return [1, 2].map(x => x * 2).length } finally { } }
		f()`))
	require.NoError(t, err)
	require.Equal(t, int64(2), v.ToInteger())
}

func TestEventLoop_RunSync_PanicIsReturnedAsError(t *testing.T) {
	testcases := map[string]any{
		"error":      errors.New("go panic"),
		"string":     "go panic",
		"goja value": goja.New().ToValue("go panic"),
	}
	for name, value := range testcases {
		t.Run(name, func(t *testing.T) {
			f := newFailureFixture(t)

			_, err := f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) { panic(value) })

			require.EqualError(t, err, "go panic")
			f.idle(t)
		})
	}
}

// Without a running loop RunSync calls the function itself, so does it on the loop goroutine:
// the caller is the script that sees the panic.
func TestEventLoop_RunSync_DirectCallKeepsThePanic(t *testing.T) {
	t.Run("not started", func(t *testing.T) {
		loop := eventloop.New(goja.New(), &enginetest.Host{})

		require.PanicsWithValue(t, "go panic", func() {
			_, _ = loop.RunSync(func(*goja.Runtime) (goja.Value, error) { panic("go panic") })
		})
	})

	t.Run("on the loop", func(t *testing.T) {
		f := newFailureFixture(t)
		var recovered atomic.Value

		f.loop.Run(func(*goja.Runtime) {
			defer func() { recovered.Store(recover()) }()
			_, _ = f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) { panic("go panic") })
		})
		f.idle(t)

		require.Equal(t, "go panic", recovered.Load())
	})
}

// A job that is queued behind the running one when the loop stops doesn't start. The loop picks
// randomly between a queued job and the stop signal, so one round is not enough.
func TestEventLoop_Stop_QueuedJobDoesNotStart(t *testing.T) {
	testcases := []struct {
		name string
		// queue hands the job over and returns after it is in the queue
		queue func(t *testing.T, loop *eventloop.EventLoop, job func()) (result <-chan error)
	}{
		{
			name: "Run",
			queue: func(t *testing.T, loop *eventloop.EventLoop, job func()) <-chan error {
				loop.Run(func(*goja.Runtime) { job() })
				return nil
			},
		},
		{
			name: "RunAsync, the caller gets ErrStopped",
			queue: func(t *testing.T, loop *eventloop.EventLoop, job func()) <-chan error {
				result := make(chan error, 1)
				go func() {
					_, err := loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
						job()
						return nil, nil
					}, &eventloop.JobContext{})
					result <- err
				}()
				// Nothing shows from outside that the job is in the queue. A job that comes later gets
				// ErrStopped too, so a slow goroutine only makes the round weaker, never red.
				time.Sleep(time.Millisecond)
				return result
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for round := 0; round < 50; round++ {
				f := newFailureFixture(t)
				blocked := make(chan struct{})
				release := make(chan struct{})
				var started atomic.Bool
				f.loop.Run(func(*goja.Runtime) {
					close(blocked)
					<-release
				})
				<-blocked
				result := tc.queue(t, f.loop, func() { started.Store(true) })

				f.loop.Stop()
				close(release)

				if result != nil {
					require.ErrorIs(t, receive(t, result), eventloop.ErrStopped, "round %d", round)
				}
				require.False(t, started.Load(), "round %d", round)
			}
		})
	}
}

// The jobs of the call that the loop waits for are part of the running job. They are not dropped
// after Stop, the work would wait for them and the loop for the work.
func TestEventLoop_Stop_WhileWaiting_JobOfTheCallStillRuns(t *testing.T) {
	f := newWaitFixture(t)
	release := make(chan struct{})
	call, waited := f.startWait(t, release)

	f.loop.Stop()
	res := receive(t, f.runAsyncFor(call, script(`'inner'`), &eventloop.JobContext{}))
	close(release)

	require.NoError(t, res.err)
	require.Equal(t, "inner", res.value.String())
	require.NoError(t, receive(t, waited))
}

func TestEventLoop_Wait_PanicInNestedJob(t *testing.T) {
	f := newWaitFixture(t)
	_ = f.vm.Set("goPanic", func() { panic("go panic") })
	release := make(chan struct{})
	call, waited := f.startWait(t, release)

	// deep in nested calls of the script
	err := receive(t, f.runSyncFor(call, script(`
		function a() { b() }
		function b() { [1].forEach(() => goPanic()) }
		a()`)))

	require.EqualError(t, err, "go panic")
	// the waiting call did not see the panic and the runtime is usable
	close(release)
	require.NoError(t, receive(t, waited))
	_, err = f.loop.RunSync(script(`note('after'); 1`))
	require.NoError(t, err)
	require.Equal(t, []string{"after"}, f.log.get())
}

func TestEventLoop_Wait_PanicOfTheWorkInsideScript(t *testing.T) {
	f := newFailureFixture(t)
	_ = f.vm.Set("waitAndPanic", func() {
		_ = f.loop.Wait(func(call *callchain.Call) error { panic("go panic") })
	})

	f.loop.Run(func(vm *goja.Runtime) {
		_, _ = vm.RunString(`try { waitAndPanic() } finally { }`)
	})

	lines := f.waitForErrors(t, 1)
	require.Equal(t, "recovered from panic: go panic", lines[0])
	v, err := f.loop.RunSync(script(`[1].map(x => x + 1)[0]`))
	require.NoError(t, err)
	require.Equal(t, int64(2), v.ToInteger())
}
