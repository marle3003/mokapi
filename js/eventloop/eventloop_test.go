package eventloop_test

import (
	"errors"
	"mokapi/engine/enginetest"
	"mokapi/js/eventloop"
	"mokapi/js/jstest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

func TestEventLoop(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, loop *eventloop.EventLoop)
	}{
		{
			name: "setTimeout",
			test: func(t *testing.T, loop *eventloop.EventLoop) {
				_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					_ = vm.Set("now", time.Now)
					return nil, nil
				})
				require.NoError(t, err)
				startTime := time.Now()

				loop.Run(func(vm *goja.Runtime) {
					_, err := vm.RunString(`
						var calledAt;
						setTimeout(() => {
							calledAt = now()	
						}, 1000)`)
					require.NoError(t, err)
				})

				time.Sleep(1500 * time.Millisecond)
				var calledAt time.Time
				_, err = loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					v := vm.Get("calledAt")
					err := vm.ExportTo(v, &calledAt)
					return v, err
				})
				require.NoError(t, err)

				require.False(t, calledAt.IsZero(), "calledAt should not be zero")
				require.Greater(t, calledAt.Sub(startTime), time.Second, "code should wait for a second")
			},
		},
		{
			name: "clearTimeout",
			test: func(t *testing.T, loop *eventloop.EventLoop) {
				loop.Run(func(vm *goja.Runtime) {
					_, err := vm.RunString(`
						const id = setTimeout(() => {
							throw new Error("timer should not run")
						}, 1000)`)
					require.NoError(t, err)
				})

				time.Sleep(500 * time.Millisecond)
				_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					return vm.RunString(`
						clearTimeout(id)`)

				})
				require.NoError(t, err)
				require.False(t, loop.HasJobs())
			},
		},
		{
			name: "setInterval",
			test: func(t *testing.T, loop *eventloop.EventLoop) {
				loop.Run(func(vm *goja.Runtime) {
					_, err := vm.RunString(`
						var counter = 0;
						setInterval(() => {
							counter++
						}, 100)`)
					require.NoError(t, err)
				})

				time.Sleep(500 * time.Millisecond)
				var counter int64
				_, _ = loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					v := vm.Get("counter")
					counter = v.ToInteger()
					return nil, nil
				})

				require.Greater(t, counter, int64(3))
			},
		},
		{
			name: "clearInterval",
			test: func(t *testing.T, loop *eventloop.EventLoop) {
				loop.Run(func(vm *goja.Runtime) {
					_, err := vm.RunString(`
						var counter = 0;
						const i = setInterval(() => {
							counter++
						}, 100)`)
					require.NoError(t, err)
				})

				time.Sleep(300 * time.Millisecond)
				_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					return vm.RunString("clearInterval(i)")
				})
				require.NoError(t, err)

				var counter int64
				_, _ = loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
					v := vm.Get("counter")
					counter = v.ToInteger()
					return nil, nil
				})

				require.LessOrEqual(t, counter, int64(3))
				require.False(t, loop.HasJobs())
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := &enginetest.Host{}
			vm := goja.New()
			loop := eventloop.New(vm, h)
			loop.StartLoop()
			defer loop.Stop()

			tc.test(t, loop)
		})
	}
}

func TestEventLoop_NestedRunSync_NoDeadlock(t *testing.T) {
	vm := goja.New()
	loop := eventloop.New(vm, &enginetest.Host{})
	loop.StartLoop()
	defer loop.Stop()

	done := make(chan struct{})

	go func() {
		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			return loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.ToValue("inner result"), nil
			})
		})
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		close(done)
	}()

	select {
	case <-done:
		// ok, kein Deadlock
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock: nested RunSync did not return in time")
	}
}

// Timers fire on their own goroutines while the loop keeps running scripts. The job counter
// and the running flag are shared between these goroutines, so this test is meant to run
// with `go test -race`.
func TestEventLoop_TimersFiredConcurrently(t *testing.T) {
	vm := goja.New()
	loop := eventloop.New(vm, &enginetest.Host{})
	loop.StartLoop()
	defer loop.Stop()

	_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
		return vm.RunString(`
			var fired = 0
			for (let i = 0; i < 50; i++) {
				setTimeout(() => { fired++ }, 1)
			}
			var ticks = 0
			var id = setInterval(() => {
				if (++ticks === 5) { clearInterval(id) }
			}, 1)
		`)
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		var done bool
		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			done = vm.Get("fired").ToInteger() == 50 && vm.Get("ticks").ToInteger() >= 5
			return nil, nil
		})
		return err == nil && done && !loop.HasJobs()
	}, 5*time.Second, 5*time.Millisecond)
}

// The caller of RunAsync must not read the promise while the loop settles it. A single
// timer is not enough to show this, because the caller only wakes up after the settling
// job. Many timers make other jobs run while the promise is still pending.
func TestEventLoop_RunAsync_PromiseSettledLater(t *testing.T) {
	testcases := []struct {
		name    string
		settle  string
		value   string
		wantErr string
	}{
		{name: "resolved", settle: "resolve('foo')", value: "foo"},
		{name: "rejected", settle: "reject('bar')", wantErr: "bar"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			vm := goja.New()
			loop := eventloop.New(vm, &enginetest.Host{})
			loop.StartLoop()
			defer loop.Stop()

			v, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(`
					new Promise((resolve, reject) => {
						for (let i = 0; i < 100; i++) {
							setTimeout(() => {}, 10)
						}
						setTimeout(() => { ` + tc.settle + ` }, 10)
					})`)
			}, &eventloop.JobContext{})

			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.value, v.Export())
		})
	}
}

func TestEventLoop_RunAsync(t *testing.T) {
	testcases := []struct {
		name    string
		job     eventloop.JobFunc
		want    interface{}
		wantErr string
	}{
		{
			name: "promise already resolved",
			job:  script(`Promise.resolve('foo')`),
			want: "foo",
		},
		{
			name:    "promise already rejected",
			job:     script(`Promise.reject('bar')`),
			wantErr: "bar",
		},
		{
			name:    "rejected with Error object",
			job:     script(`Promise.reject(new Error('x'))`),
			wantErr: "Error: x",
		},
		{
			name: "async function awaiting setTimeout",
			job: script(`
				(async () => {
					await new Promise(resolve => setTimeout(resolve, 10))
					return 'done'
				})()`),
			want: "done",
		},
		{
			name:    "fn returns error",
			job:     func(vm *goja.Runtime) (goja.Value, error) { return nil, errors.New("failed") },
			wantErr: "failed",
		},
		{
			name:    "fn panics",
			job:     func(vm *goja.Runtime) (goja.Value, error) { panic("boom") },
			wantErr: "boom",
		},
		{
			name: "non-promise result",
			job:  script(`'foo'`),
			want: "foo",
		},
		{
			name: "nil result",
			job:  func(vm *goja.Runtime) (goja.Value, error) { return nil, nil },
			want: nil,
		},
		{
			name: "undefined result",
			job:  script(`undefined`),
			want: nil,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			loop := startLoop(t)

			v, err := runAsyncWithTimeout(t, loop, tc.job)

			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, v)
			require.Equal(t, tc.want, v.Export())
		})
	}
}

func script(code string) eventloop.JobFunc {
	return func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(code) }
}

func startLoop(t *testing.T) *eventloop.EventLoop {
	loop := eventloop.New(goja.New(), &enginetest.Host{})
	loop.StartLoop()
	t.Cleanup(loop.Stop)
	return loop
}

// runAsyncWithTimeout makes a hanging RunAsync fail the test instead of blocking it.
func runAsyncWithTimeout(t *testing.T, loop *eventloop.EventLoop, job eventloop.JobFunc) (goja.Value, error) {
	type outcome struct {
		value goja.Value
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		v, err := loop.RunAsync(job, &eventloop.JobContext{})
		done <- outcome{v, err}
	}()

	select {
	case o := <-done:
		return o.value, o.err
	case <-time.After(2 * time.Second):
		t.Fatal("RunAsync did not return in time")
		return nil, nil
	}
}

func TestEventLoop_RunAsync_StopWhilePending(t *testing.T) {
	loop := startLoop(t)

	time.AfterFunc(100*time.Millisecond, loop.Stop)
	_, err := runAsyncWithTimeout(t, loop, script(`new Promise(() => {})`))

	require.ErrorIs(t, err, eventloop.ErrStopped)
}

func TestEventLoop_RunAsync_AfterStop(t *testing.T) {
	loop := startLoop(t)
	loop.Stop()
	time.Sleep(50 * time.Millisecond)

	_, err := runAsyncWithTimeout(t, loop, script(`'foo'`))

	require.ErrorIs(t, err, eventloop.ErrStopped)
}

func TestEventLoop_HasJobs_WhilePending(t *testing.T) {
	loop := startLoop(t)

	_, err := loop.RunSync(script(`
		var settle
		var promise = new Promise(resolve => { settle = resolve })
		undefined`))
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		_, err := loop.RunAsync(script(`promise`), &eventloop.JobContext{})
		done <- err
	}()

	require.Eventually(t, loop.HasJobs, 2*time.Second, time.Millisecond, "pending promise should keep the loop busy")

	_, err = loop.RunSync(script(`settle('foo')`))
	require.NoError(t, err)

	require.NoError(t, <-done)
	require.Eventually(t, func() bool { return !loop.HasJobs() }, 2*time.Second, time.Millisecond)
}

func TestEventLoop_Stop_Twice(t *testing.T) {
	loop := startLoop(t)

	done := make(chan struct{})
	go func() {
		loop.Stop()
		loop.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("second Stop did not return in time")
	}
}

// A script can be closed before its loop is started. The loop must not run afterwards.
func TestEventLoop_Stop_BeforeStart(t *testing.T) {
	before := runtime.NumGoroutine()
	loop := eventloop.New(goja.New(), &enginetest.Host{})

	loop.Stop()
	loop.StartLoop()

	require.ErrorIs(t, runSyncWithTimeout(t, loop), eventloop.ErrStopped)
	jstest.RequireGoroutinesAtMost(t, before)
}

func TestEventLoop_StartLoop_Twice(t *testing.T) {
	before := runtime.NumGoroutine()
	loop := startLoop(t)
	loop.StartLoop()
	require.NoError(t, runSyncWithTimeout(t, loop))

	loop.Stop()

	jstest.RequireGoroutinesAtMost(t, before)
}

// TestEventLoop_Stop_TimerGoroutinesExit verifies that goroutines started for timers and for
// Run don't wait forever on a stopped loop. The goroutine count is taken before the loop
// starts, so the loop's own goroutine is part of what has to be gone afterwards.
// The tests must not run in parallel, other tests change the number of goroutines.
func TestEventLoop_Stop_TimerGoroutinesExit(t *testing.T) {
	t.Run("setTimeout", func(t *testing.T) {
		before := runtime.NumGoroutine()
		loop := startLoop(t)
		for i := 0; i < 10; i++ {
			_, err := loop.RunSync(script(`setTimeout(() => {}, 20)`))
			require.NoError(t, err)
		}

		loop.Stop()
		// the timers fire after the loop is gone
		time.Sleep(100 * time.Millisecond)

		jstest.RequireGoroutinesAtMost(t, before)
	})

	t.Run("setTimeout on a loop that was never started", func(t *testing.T) {
		before := runtime.NumGoroutine()
		loop := eventloop.New(goja.New(), &enginetest.Host{})
		for i := 0; i < 10; i++ {
			_, err := loop.RunSync(script(`setTimeout(() => {}, 20)`))
			require.NoError(t, err)
		}

		loop.Stop()
		// the timers fire after the stop
		time.Sleep(100 * time.Millisecond)

		jstest.RequireGoroutinesAtMost(t, before)
	})

	t.Run("setInterval", func(t *testing.T) {
		before := runtime.NumGoroutine()
		loop := startLoop(t)
		_, err := loop.RunSync(script(`setInterval(() => {}, 1)`))
		require.NoError(t, err)

		loop.Stop()

		jstest.RequireGoroutinesAtMost(t, before)
	})

	t.Run("Run after Stop", func(t *testing.T) {
		loop := startLoop(t)
		loop.Stop()
		time.Sleep(50 * time.Millisecond)

		// queueChan has room for one job, so one call alone would not block
		var ran atomic.Bool
		var wg sync.WaitGroup
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				loop.Run(func(*goja.Runtime) { ran.Store(true) })
			}()
		}
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("Run blocks on a stopped loop")
		}
		require.False(t, ran.Load(), "a job must not run once the loop is stopped")
	})
}

// runSyncWithTimeout makes a hanging RunSync fail the test instead of blocking it.
func runSyncWithTimeout(t *testing.T, loop *eventloop.EventLoop) error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			return goja.Undefined(), nil
		})
		result <- err
	}()

	select {
	case err := <-result:
		return err
	case <-time.After(time.Second):
		t.Fatal("RunSync did not return within 1s")
		return nil
	}
}

func TestEventLoop_RunSync_AfterStop(t *testing.T) {
	loop := startLoop(t)
	loop.Stop()
	time.Sleep(50 * time.Millisecond)

	// queueChan has a buffer of one, so the job is accepted but nobody runs it
	err := runSyncWithTimeout(t, loop)

	require.ErrorIs(t, err, eventloop.ErrStopped)
}

func TestEventLoop_RunSync_ConcurrentCallersAfterStop(t *testing.T) {
	loop := startLoop(t)
	loop.Stop()
	time.Sleep(50 * time.Millisecond)

	// queueChan has room for one job, so a second caller would block on the send
	const callers = 3
	errs := make(chan error, callers)
	for i := 0; i < callers; i++ {
		go func() { errs <- runSyncWithTimeout(t, loop) }()
	}

	for i := 0; i < callers; i++ {
		require.ErrorIs(t, <-errs, eventloop.ErrStopped)
	}
}

// The loop picks randomly between a queued job and the stop signal, so the caller gets
// either the result or ErrStopped. What must never happen is a caller waiting forever.
func TestEventLoop_RunSync_LoopStopsWhileJobIsQueued(t *testing.T) {
	for i := 0; i < 50; i++ {
		loop := eventloop.New(goja.New(), &enginetest.Host{})
		loop.StartLoop()

		blocked := make(chan struct{})
		release := make(chan struct{})
		loop.Run(func(*goja.Runtime) {
			close(blocked)
			<-release
		})
		<-blocked

		result := make(chan error, 1)
		go func() {
			_, err := loop.RunSync(func(*goja.Runtime) (goja.Value, error) { return nil, nil })
			result <- err
		}()
		time.Sleep(5 * time.Millisecond)
		loop.Stop()
		close(release)

		select {
		case err := <-result:
			if err != nil {
				require.ErrorIs(t, err, eventloop.ErrStopped)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("RunSync did not return after the loop stopped")
		}
	}
}

func TestEventLoop_RunSync_NotStarted(t *testing.T) {
	loop := eventloop.New(goja.New(), &enginetest.Host{})

	err := runSyncWithTimeout(t, loop)

	require.NoError(t, err)
}

// causeRecorder collects the cause the loop reports at each call of the script function note(name).
type causeRecorder struct {
	m      sync.Mutex
	causes map[string]string
}

func newCauseRecorder(loop *eventloop.EventLoop, vm *goja.Runtime) *causeRecorder {
	r := &causeRecorder{causes: map[string]string{}}
	_ = vm.Set("note", func(name string) {
		r.m.Lock()
		defer r.m.Unlock()
		r.causes[name] = loop.Cause()
	})
	return r
}

func (r *causeRecorder) cause(name string) (string, bool) {
	r.m.Lock()
	defer r.m.Unlock()
	c, ok := r.causes[name]
	return c, ok
}

func (r *causeRecorder) waitFor(t *testing.T, name string) string {
	t.Helper()
	var c string
	require.Eventually(t, func() bool {
		var ok bool
		c, ok = r.cause(name)
		return ok
	}, 2*time.Second, 5*time.Millisecond)
	return c
}

func TestEventLoop_Cause(t *testing.T) {
	newLoop := func(t *testing.T) (*eventloop.EventLoop, *goja.Runtime, *causeRecorder) {
		vm := goja.New()
		loop := eventloop.New(vm, &enginetest.Host{})
		rec := newCauseRecorder(loop, vm)
		loop.StartLoop()
		t.Cleanup(loop.Stop)
		return loop, vm, rec
	}
	runWithCause := func(t *testing.T, loop *eventloop.EventLoop, cause, script string) {
		t.Helper()
		_, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
			return vm.RunString(script)
		}, &eventloop.JobContext{Cause: cause})
		require.NoError(t, err)
	}

	t.Run("job sees its cause", func(t *testing.T) {
		loop, _, rec := newLoop(t)

		runWithCause(t, loop, "X", `note('job')`)

		require.Equal(t, "X", rec.waitFor(t, "job"))
	})

	t.Run("plain Run and RunSync have no cause", func(t *testing.T) {
		loop, _, rec := newLoop(t)

		loop.Run(func(vm *goja.Runtime) { _, _ = vm.RunString(`note('run')`) })
		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(`note('sync')`) })
		require.NoError(t, err)

		require.Empty(t, rec.waitFor(t, "run"))
		require.Empty(t, rec.waitFor(t, "sync"))
	})

	t.Run("cause does not leak into the next job", func(t *testing.T) {
		loop, _, rec := newLoop(t)

		runWithCause(t, loop, "X", `note('first')`)
		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(`note('second')`) })
		require.NoError(t, err)

		require.Equal(t, "X", rec.waitFor(t, "first"))
		require.Empty(t, rec.waitFor(t, "second"))
	})

	t.Run("nested job on the loop restores the outer cause", func(t *testing.T) {
		loop, vm, rec := newLoop(t)
		_ = vm.Set("nested", func() {
			_, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(`note('inner')`)
			}, &eventloop.JobContext{Cause: "Y"})
			require.NoError(t, err)
		})

		runWithCause(t, loop, "X", `note('before'); nested(); note('after')`)

		require.Equal(t, "X", rec.waitFor(t, "before"))
		require.Equal(t, "Y", rec.waitFor(t, "inner"))
		require.Equal(t, "X", rec.waitFor(t, "after"))
	})

	t.Run("setTimeout keeps the cause after the job ended", func(t *testing.T) {
		loop, _, rec := newLoop(t)

		runWithCause(t, loop, "X", `setTimeout(() => note('timer'), 10)`)

		require.Equal(t, "X", rec.waitFor(t, "timer"))
	})

	t.Run("setTimeout started without cause has none", func(t *testing.T) {
		loop, _, rec := newLoop(t)

		_, err := loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
			return vm.RunString(`setTimeout(() => note('timer'), 10)`)
		})
		require.NoError(t, err)

		require.Empty(t, rec.waitFor(t, "timer"))
	})

	t.Run("every tick of setInterval has the cause", func(t *testing.T) {
		loop, vm, _ := newLoop(t)
		var ticks atomic.Int32
		_ = vm.Set("tick", func() {
			if loop.Cause() == "X" {
				ticks.Add(1)
			}
		})

		runWithCause(t, loop, "X", `var id = setInterval(() => tick(), 5)`)

		require.Eventually(t, func() bool { return ticks.Load() >= 3 }, 2*time.Second, 5*time.Millisecond)
		_, _ = loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(`clearInterval(id)`) })
	})

	t.Run("then inside the job has the cause", func(t *testing.T) {
		loop, _, rec := newLoop(t)

		runWithCause(t, loop, "X", `Promise.resolve().then(() => note('then'))`)

		require.Equal(t, "X", rec.waitFor(t, "then"))
	})

	t.Run("continuation queues a function with the captured cause", func(t *testing.T) {
		loop, vm, rec := newLoop(t)
		var queue func(fn func())
		_ = vm.Set("capture", func() { queue = loop.Continuation() })

		runWithCause(t, loop, "X", `capture()`)
		go queue(func() { _, _ = vm.RunString(`note('continued')`) })

		require.Equal(t, "X", rec.waitFor(t, "continued"))
	})

	t.Run("continuation without cause continues without cause", func(t *testing.T) {
		loop, vm, rec := newLoop(t)
		var queue func(fn func())
		_ = vm.Set("capture", func() { queue = loop.Continuation() })

		runWithCause(t, loop, "", `capture()`)
		go queue(func() { _, _ = vm.RunString(`note('continued')`) })

		require.Empty(t, rec.waitFor(t, "continued"))
	})
}
