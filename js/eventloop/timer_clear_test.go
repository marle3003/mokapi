package eventloop_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

// openTimer keeps the loop busy for the whole test, so HasJobs only tells if clearing is counted right.
const openTimer = `setTimeout(() => {}, 3600000);`

// TestEventLoop_HasJobs_AfterClearingATimer: clearing never changes the number of other open timers.
// Every case ends with one open timer (openTimer), so HasJobs has to be true.
func TestEventLoop_HasJobs_AfterClearingATimer(t *testing.T) {
	testcases := []struct {
		name string
		// fired: the script defines a timer "id" that has fired before source runs
		fired  bool
		source string
	}{
		{
			name:   "clearTimeout after the callback ran",
			fired:  true,
			source: openTimer + `clearTimeout(id)`,
		},
		{
			name:   "clearTimeout twice on a pending timer",
			source: openTimer + `const id = setTimeout(() => {}, 3600000); clearTimeout(id); clearTimeout(id)`,
		},
		{
			name:   "clearInterval twice",
			source: openTimer + `const id = setInterval(() => {}, 3600000); clearInterval(id); clearInterval(id)`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFailureFixture(t)
			if tc.fired {
				fired := make(chan struct{})
				_ = f.vm.Set("fired", func() { close(fired) })
				f.runScript(t, `var id = setTimeout(fired, 1)`)
				<-fired
				f.idle(t)
			}
			_, err := f.loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunScript("clear.js", tc.source) })

			require.NoError(t, err)
			require.True(t, f.loop.HasJobs(), "another timer is still open")
		})
	}
}

// TestEventLoop_ClearTimer_Arguments: like in Node, nothing happens for a value that is no timer,
// and clearTimeout and clearInterval accept both kinds of timers.
func TestEventLoop_ClearTimer_Arguments(t *testing.T) {
	testcases := []struct {
		name   string
		source string
		// the timer is cleared, nothing else is open afterwards
		wantJobs bool
	}{
		{name: "clearTimeout(undefined)", source: openTimer + `clearTimeout(undefined)`, wantJobs: true},
		{name: "clearTimeout(null)", source: openTimer + `clearTimeout(null)`, wantJobs: true},
		{name: "clearTimeout()", source: openTimer + `clearTimeout()`, wantJobs: true},
		{name: "clearInterval(undefined)", source: openTimer + `clearInterval(undefined)`, wantJobs: true},
		{name: "clearInterval(null)", source: openTimer + `clearInterval(null)`, wantJobs: true},
		{name: "clearInterval()", source: openTimer + `clearInterval()`, wantJobs: true},
		{name: "clearTimeout(number)", source: openTimer + `clearTimeout(5)`, wantJobs: true},
		{name: "clearInterval(number)", source: openTimer + `clearInterval(5)`, wantJobs: true},
		{name: "clearTimeout(string)", source: openTimer + `clearTimeout('timer')`, wantJobs: true},
		{name: "clearInterval(string)", source: openTimer + `clearInterval('timer')`, wantJobs: true},
		{name: "clearTimeout(plain object)", source: openTimer + `clearTimeout({})`, wantJobs: true},
		{name: "clearInterval(plain object)", source: openTimer + `clearInterval({ stop: 1 })`, wantJobs: true},
		{name: "clearTimeout with the id of an interval", source: `const id = setInterval(() => {}, 3600000); clearTimeout(id)`},
		{name: "clearInterval with the id of a timeout", source: `const id = setTimeout(() => {}, 3600000); clearInterval(id)`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFailureFixture(t)

			_, err := f.loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunScript("clear.js", tc.source) })

			require.NoError(t, err)
			require.Equal(t, tc.wantJobs, f.loop.HasJobs())
		})
	}
}

// A timer that has fired, but whose callback waits in the queue, is cleared in Node: the callback doesn't run.
func TestEventLoop_ClearTimeout_CallbackIsQueued(t *testing.T) {
	f := newFailureFixture(t)
	called := make(chan struct{}, 1)
	_ = f.vm.Set("callback", func() { called <- struct{}{} })
	// a script that is busy for longer than the delay of the timer
	_ = f.vm.Set("busy", func() { time.Sleep(100 * time.Millisecond) })

	f.runScript(t, `const id = setTimeout(callback, 1); busy(); clearTimeout(id)`)
	// jobs run in order, so the queued callback has run or was dropped when this returns
	f.idle(t)

	require.Empty(t, called, "callback of a cleared timer ran")
}

// HasJobs feeds Script.CanClose. While the callback of a timer waits in the queue, the script still has something to do.
func TestEventLoop_HasJobs_WhileCallbackIsQueued(t *testing.T) {
	f := newFailureFixture(t)
	called := make(chan struct{}, 1)
	started := make(chan struct{})
	release := make(chan struct{})
	_ = f.vm.Set("callback", func() { called <- struct{}{} })
	_ = f.vm.Set("hold", func() { close(started); <-release })
	done := make(chan error, 1)
	go func() {
		_, err := f.loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			return vm.RunScript("hold.js", `setTimeout(callback, 1); hold()`)
		})
		done <- err
	}()
	<-started
	// the loop is blocked in hold(): the timer fires and its callback is queued behind it.
	// There is nothing to wait for, a late timer only makes the test pass.
	time.Sleep(50 * time.Millisecond)

	hasJobs := f.loop.HasJobs()
	close(release)

	require.NoError(t, <-done)
	require.True(t, hasJobs, "the callback is queued but has not run yet")
	f.idle(t)
	require.Len(t, called, 1)
}

// Like a timeout, an interval whose tick waits in the queue doesn't run it after clearInterval.
func TestEventLoop_ClearInterval_TickIsQueued(t *testing.T) {
	f := newFailureFixture(t)
	called := make(chan struct{}, 10)
	_ = f.vm.Set("callback", func() { called <- struct{}{} })
	_ = f.vm.Set("busy", func() { time.Sleep(100 * time.Millisecond) })

	f.runScript(t, `const id = setInterval(callback, 1); busy(); clearInterval(id)`)
	f.idle(t)

	require.Empty(t, called, "callback of a cleared interval ran")
	require.False(t, f.loop.HasJobs())
}

// A callback clears its own timer. It runs once, and nothing stays open.
func TestEventLoop_ClearTimer_InsideItsOwnCallback(t *testing.T) {
	testcases := []struct {
		name   string
		source string
	}{
		{name: "timeout", source: `const id = setTimeout(() => { clearTimeout(id); callback() }, 1)`},
		{name: "interval", source: `const id = setInterval(() => { clearInterval(id); callback() }, 1)`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFailureFixture(t)
			called := make(chan struct{}, 10)
			_ = f.vm.Set("callback", func() { called <- struct{}{} })

			f.runScript(t, tc.source)
			<-called
			// ticks queued before the clear run before this returns, and have to be skipped
			f.idle(t)

			require.Empty(t, called, "the callback ran a second time")
			require.False(t, f.loop.HasJobs())
		})
	}
}

// A timer that has run its callback has no open job, whatever the callback did.
func TestEventLoop_FailingTimerCallback_LeavesNoOpenJob(t *testing.T) {
	testcases := map[string]string{
		"throws":                      `throw new Error('boom')`,
		"calls a Go func that panics": `goPanic()`,
	}

	for name, body := range testcases {
		t.Run(name, func(t *testing.T) {
			f := newFailureFixture(t)
			ran := make(chan struct{})
			_ = f.vm.Set("ran", func() { close(ran) })
			_ = f.vm.Set("goPanic", func() { panic("go panic") })

			f.runScript(t, `setTimeout(() => { ran(); `+body+` }, 1)`)
			<-ran
			f.idle(t)

			require.False(t, f.loop.HasJobs())
		})
	}
}

// A timer started in the callback of another one is counted before the first one gives its share back.
func TestEventLoop_TimerStartedInCallback_KeepsLoopBusy(t *testing.T) {
	f := newFailureFixture(t)
	var busyInCallback atomic.Bool
	ran := make(chan struct{})
	_ = f.vm.Set("observe", func() { busyInCallback.Store(f.loop.HasJobs()) })
	_ = f.vm.Set("ran", func() { close(ran) })

	f.runScript(t, `setTimeout(() => { observe(); setTimeout(() => {}, 3600000); ran() }, 1)`)
	<-ran
	f.idle(t)

	require.True(t, busyInCallback.Load(), "the running timer is still counted")
	require.True(t, f.loop.HasJobs(), "the new timer is open")
}
