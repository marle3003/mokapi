package eventloop_test

import (
	"errors"
	"mokapi/engine/callchain"
	"mokapi/engine/enginetest"
	"mokapi/js/eventloop"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

// The tests emulate what the HTTP server does for the request of a call: a goroutine that works
// for the call hands a job to the loop that waits for it.

type waitFixture struct {
	loop *eventloop.EventLoop
	host *enginetest.Host
	vm   *goja.Runtime
	log  *notes
}

// notes records what the loop did, in order.
type notes struct {
	m     sync.Mutex
	items []string
}

func (n *notes) add(s string) {
	n.m.Lock()
	defer n.m.Unlock()
	n.items = append(n.items, s)
}

func (n *notes) get() []string {
	n.m.Lock()
	defer n.m.Unlock()
	return append([]string(nil), n.items...)
}

func newWaitFixture(t *testing.T) *waitFixture {
	t.Helper()
	f := &waitFixture{vm: goja.New(), host: &enginetest.Host{}, log: &notes{}}
	f.loop = eventloop.New(f.vm, f.host)
	_ = f.vm.Set("note", f.log.add)
	f.loop.StartLoop()
	t.Cleanup(f.loop.Stop)
	return f
}

func receive[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
		panic("unreachable")
	}
}

// serveFor runs fn like the goroutine of a request that belongs to call.
func serveFor[T any](call *callchain.Call, fn func() T) <-chan T {
	result := make(chan T, 1)
	go func() {
		defer callchain.Enter(call)()
		result <- fn()
	}()
	return result
}

type jobResult struct {
	value goja.Value
	err   error
}

func (f *waitFixture) runAsyncFor(call *callchain.Call, job eventloop.JobFunc, ctx *eventloop.JobContext) <-chan jobResult {
	return serveFor(call, func() jobResult {
		v, err := f.loop.RunAsync(job, ctx)
		return jobResult{v, err}
	})
}

func (f *waitFixture) runSyncFor(call *callchain.Call, job eventloop.JobFunc) <-chan error {
	return serveFor(call, func() error {
		_, err := f.loop.RunSync(job)
		return err
	})
}

// wait calls loop.Wait inside a job of the loop and returns its error.
func (f *waitFixture) wait(work func(call *callchain.Call) error) <-chan error {
	result := make(chan error, 1)
	go func() {
		_, err := f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
			return nil, f.loop.Wait(work)
		})
		result <- err
	}()
	return result
}

// startWait lets the loop wait until release is closed. It returns the call, once the loop waits.
func (f *waitFixture) startWait(t *testing.T, release <-chan struct{}) (*callchain.Call, <-chan error) {
	t.Helper()
	entered := make(chan *callchain.Call, 1)
	result := f.wait(func(call *callchain.Call) error {
		entered <- call
		<-release
		return nil
	})
	return receive(t, entered), result
}

func TestEventLoop_Wait(t *testing.T) {
	t.Run("returns the error of the work", func(t *testing.T) {
		f := newWaitFixture(t)
		boom := errors.New("boom")

		err := receive(t, f.wait(func(*callchain.Call) error { return boom }))

		require.Same(t, boom, err)
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("works without a running loop", func(t *testing.T) {
		loop := eventloop.New(goja.New(), &enginetest.Host{})

		err := loop.Wait(func(call *callchain.Call) error {
			require.NotNil(t, call)
			return errors.New("boom")
		})

		require.EqualError(t, err, "boom")
	})

	t.Run("a failure of the call wins over the result of the work", func(t *testing.T) {
		f := newWaitFixture(t)
		boom := errors.New("boom")

		err := receive(t, f.wait(func(call *callchain.Call) error {
			call.Fail(boom)
			return nil
		}))

		require.Same(t, boom, err)
	})

	t.Run("a call that is too deep is refused", func(t *testing.T) {
		f := newWaitFixture(t)
		var worked atomic.Bool

		result := make(chan error, 1)
		go func() {
			_, err := f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
				for i := 0; i < callchain.MaxDepth; i++ {
					call, err := callchain.Begin("other")
					require.NoError(t, err)
					defer callchain.Enter(call)()
				}
				return nil, f.loop.Wait(func(*callchain.Call) error {
					worked.Store(true)
					return nil
				})
			})
			result <- err
		}()

		require.ErrorIs(t, receive(t, result), callchain.ErrTooDeep)
		require.False(t, worked.Load())
	})

	t.Run("a panic of the work surfaces on the loop", func(t *testing.T) {
		f := newWaitFixture(t)

		_, err := f.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
			return nil, f.loop.Wait(func(*callchain.Call) error { panic("boom") })
		}, &eventloop.JobContext{})

		require.EqualError(t, err, "boom")
		require.Equal(t, 0, callchain.Size())
		// the loop is still alive
		_, err = f.loop.RunSync(script(`1`))
		require.NoError(t, err)
	})
}

func TestEventLoop_Wait_RunsTheJobsOfItsCall(t *testing.T) {
	t.Run("RunAsync", func(t *testing.T) {
		f := newWaitFixture(t)
		release := make(chan struct{})
		call, waited := f.startWait(t, release)

		res := receive(t, f.runAsyncFor(call, script(`'inner'`), &eventloop.JobContext{}))

		require.NoError(t, res.err)
		require.Equal(t, "inner", res.value.Export())
		select {
		case <-waited:
			t.Fatal("the wait ended before the work was released")
		default:
		}
		close(release)
		require.NoError(t, receive(t, waited))
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("RunSync", func(t *testing.T) {
		f := newWaitFixture(t)
		release := make(chan struct{})
		defer close(release)
		call, _ := f.startWait(t, release)

		err := receive(t, f.runSyncFor(call, script(`note('call')`)))

		require.NoError(t, err)
		require.Equal(t, []string{"call"}, f.log.get())
	})

	t.Run("jobs of other goroutines and timers wait their turn", func(t *testing.T) {
		f := newWaitFixture(t)
		_, err := f.loop.RunSync(script(`setTimeout(() => note('timer'), 1)`))
		require.NoError(t, err)
		release := make(chan struct{})
		call, waited := f.startWait(t, release)

		unrelated := make(chan error, 1)
		go func() {
			_, err := f.loop.RunSync(script(`note('unrelated')`))
			unrelated <- err
		}()
		// give the timer time to fire
		time.Sleep(30 * time.Millisecond)
		require.NoError(t, receive(t, f.runSyncFor(call, script(`note('call')`))))

		require.Equal(t, []string{"call"}, f.log.get())

		close(release)
		require.NoError(t, receive(t, waited))
		require.NoError(t, receive(t, unrelated))
		require.Eventually(t, func() bool { return len(f.log.get()) == 3 }, 2*time.Second, time.Millisecond)
		require.Equal(t, "call", f.log.get()[0])
		require.ElementsMatch(t, []string{"timer", "unrelated"}, f.log.get()[1:])
	})

	t.Run("a job of a call that the loop does not wait for is queued", func(t *testing.T) {
		f := newWaitFixture(t)
		other, err := callchain.Begin("another loop")
		require.NoError(t, err)
		defer other.End()
		release := make(chan struct{})
		_, waited := f.startWait(t, release)

		queued := f.runSyncFor(other, script(`note('other')`))
		time.Sleep(30 * time.Millisecond)
		require.Empty(t, f.log.get())

		close(release)
		require.NoError(t, receive(t, waited))
		require.NoError(t, receive(t, queued))
		require.Equal(t, []string{"other"}, f.log.get())
	})

	t.Run("a job that starts a wait itself, two levels", func(t *testing.T) {
		f := newWaitFixture(t)
		var outer, inner *callchain.Call

		err := receive(t, f.wait(func(call *callchain.Call) error {
			outer = call
			res := receive(t, f.runAsyncFor(call, func(*goja.Runtime) (goja.Value, error) {
				f.log.add("first")
				err := f.loop.Wait(func(call *callchain.Call) error {
					inner = call
					return receive(t, f.runSyncFor(call, script(`note('second')`)))
				})
				f.log.add("first done")
				return nil, err
			}, &eventloop.JobContext{}))
			return res.err
		}))

		require.NoError(t, err)
		require.Equal(t, []string{"first", "second", "first done"}, f.log.get())
		require.NotSame(t, outer, inner)
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("while an inner call waits, a job of the outer call runs too", func(t *testing.T) {
		f := newWaitFixture(t)

		err := receive(t, f.wait(func(outer *callchain.Call) error {
			res := receive(t, f.runAsyncFor(outer, func(*goja.Runtime) (goja.Value, error) {
				return nil, f.loop.Wait(func(*callchain.Call) error {
					// does not belong to the inner call, but to the outer one that is waiting too
					return receive(t, f.runSyncFor(outer, script(`note('outer chain')`)))
				})
			}, &eventloop.JobContext{}))
			return res.err
		}))

		require.NoError(t, err)
		require.Equal(t, []string{"outer chain"}, f.log.get())
	})
}

func TestEventLoop_Wait_PendingPromise(t *testing.T) {
	f := newWaitFixture(t)
	var calledJob <-chan jobResult

	// the called handler awaits something, so goja can't finish it while the loop waits
	err := receive(t, f.wait(func(call *callchain.Call) error {
		calledJob = f.runAsyncFor(call, script(`var settle; new Promise(resolve => { settle = resolve })`), &eventloop.JobContext{})
		<-call.Context().Done()
		return call.Context().Err()
	}))

	require.ErrorIs(t, err, callchain.ErrNeverFinishes)
	// the called request waits for its handler, otherwise both use the response
	select {
	case <-calledJob:
		t.Fatal("the called job returned before its handler finished")
	default:
	}

	_, err = f.loop.RunSync(script(`settle('done')`))
	require.NoError(t, err)

	res := receive(t, calledJob)
	require.NoError(t, res.err)
	require.Equal(t, "done", res.value.Export())
	require.Equal(t, 0, callchain.Size())
}

func TestEventLoop_Wait_StoppedLoop(t *testing.T) {
	f := newWaitFixture(t)
	release := make(chan struct{})
	call, waited := f.startWait(t, release)

	f.loop.Stop()

	// the loop keeps its promise to the jobs it accepted
	require.NoError(t, receive(t, f.runSyncFor(call, script(`note('call')`))))
	close(release)
	require.NoError(t, receive(t, waited))

	require.Eventually(t, func() bool {
		_, err := f.loop.RunSync(script(`1`))
		return errors.Is(err, eventloop.ErrStopped)
	}, 2*time.Second, time.Millisecond)
	require.Equal(t, []string{"call"}, f.log.get())
}

func TestEventLoop_Wait_JobArrivesAfterTheCallEnded(t *testing.T) {
	t.Run("is queued like any other job", func(t *testing.T) {
		f := newWaitFixture(t)
		var call *callchain.Call
		require.NoError(t, receive(t, f.wait(func(c *callchain.Call) error { call = c; return nil })))

		res := receive(t, f.runAsyncFor(call, script(`'late'`), &eventloop.JobContext{}))

		require.NoError(t, res.err)
		require.Equal(t, "late", res.value.Export())
	})

	t.Run("no job is lost or run twice while the call ends", func(t *testing.T) {
		f := newWaitFixture(t)
		const rounds, jobs = 50, 20
		var runs atomic.Int32

		for i := 0; i < rounds; i++ {
			var pending []<-chan error
			err := receive(t, f.wait(func(call *callchain.Call) error {
				for j := 0; j < jobs; j++ {
					pending = append(pending, f.runSyncFor(call, func(*goja.Runtime) (goja.Value, error) {
						runs.Add(1)
						return nil, nil
					}))
				}
				return nil
			}))
			require.NoError(t, err)
			for _, p := range pending {
				require.NoError(t, receive(t, p))
			}
		}

		require.Equal(t, int32(rounds*jobs), runs.Load())
		require.Equal(t, 0, callchain.Size())
	})
}

func TestEventLoop_Wait_RestoresCauseAndEventLogger(t *testing.T) {
	f := newWaitFixture(t)
	logTo := func(name string) func(level, message string) {
		return func(level, message string) { f.log.add(name + ":" + message) }
	}
	// the job of the handler logs through the host, like console.log of a script
	say := func(message string) { f.host.EventLogger("log", message) }

	_, err := f.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
		say("before")
		f.log.add("cause:" + f.loop.Cause())
		err := f.loop.Wait(func(call *callchain.Call) error {
			res := receive(t, f.runAsyncFor(call, func(*goja.Runtime) (goja.Value, error) {
				say("called")
				f.log.add("cause:" + f.loop.Cause())
				return nil, nil
			}, &eventloop.JobContext{Cause: "inner", EventLogger: logTo("inner")}))
			return res.err
		})
		f.log.add("cause:" + f.loop.Cause())
		say("after")
		return nil, err
	}, &eventloop.JobContext{Cause: "outer", EventLogger: logTo("outer")})
	require.NoError(t, err)

	require.Equal(t, []string{
		"outer:before", "cause:outer",
		"inner:called", "cause:inner",
		"cause:outer", "outer:after",
	}, f.log.get())
}

func TestEventLoop_Wait_CarriesTheCall(t *testing.T) {
	t.Run("job of a call sees the call", func(t *testing.T) {
		f := newWaitFixture(t)
		call, err := callchain.Begin("a")
		require.NoError(t, err)
		defer call.End()

		var seen, seenWithout *callchain.Call
		require.NoError(t, receive(t, f.runSyncFor(call, func(*goja.Runtime) (goja.Value, error) {
			seen = callchain.Current()
			return nil, nil
		})))
		_, err = f.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
			seenWithout = callchain.Current()
			return nil, nil
		})
		require.NoError(t, err)

		require.Same(t, call, seen)
		require.Nil(t, seenWithout)
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("continuation continues with the call", func(t *testing.T) {
		f := newWaitFixture(t)
		call, err := callchain.Begin("a")
		require.NoError(t, err)
		defer call.End()

		var queue func(fn func())
		require.NoError(t, receive(t, f.runSyncFor(call, func(*goja.Runtime) (goja.Value, error) {
			queue = f.loop.Continuation()
			return nil, nil
		})))
		seen := make(chan *callchain.Call, 1)
		queue(func() { seen <- callchain.Current() })

		require.Same(t, call, receive(t, seen))
	})
}
