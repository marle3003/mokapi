package eventloop_test

import (
	"mokapi/engine/callchain"
	"mokapi/js/eventloop"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

// A loop that hands a job to the loop of another script (a sync produce() of Kafka) waits for it
// like for any call. Handlers of its own script, that the other script needs for its answer, run
// meanwhile. Each script has its own runtime, so a goja value must never cross to the other loop.

func twoScripts(t *testing.T) (a, b *waitFixture, log *notes) {
	t.Helper()
	return newWaitFixture(t), newWaitFixture(t), &notes{}
}

// runAsync fails the test instead of hanging.
func runAsync(t *testing.T, loop *eventloop.EventLoop, job eventloop.JobFunc, ctx *eventloop.JobContext) error {
	t.Helper()
	result := make(chan error, 1)
	go func() {
		_, err := loop.RunAsync(job, ctx)
		result <- err
	}()
	return receive(t, result)
}

func TestEventLoop_CrossLoop_AnswersTheCallBack(t *testing.T) {
	t.Run("A calls B, B calls A", func(t *testing.T) {
		a, b, log := twoScripts(t)

		err := runAsync(t, a.loop, func(*goja.Runtime) (goja.Value, error) {
			log.add("A outer")
			_, err := b.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
				log.add("B")
				_, err := a.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
					log.add("A inner")
					return nil, nil
				}, &eventloop.JobContext{})
				return nil, err
			}, &eventloop.JobContext{})
			log.add("A outer done")
			return nil, err
		}, &eventloop.JobContext{})

		require.NoError(t, err)
		require.Equal(t, []string{"A outer", "B", "A inner", "A outer done"}, log.get())
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("RunSync of the other script too", func(t *testing.T) {
		a, b, log := twoScripts(t)

		err := runAsync(t, a.loop, func(*goja.Runtime) (goja.Value, error) {
			_, err := b.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
				_, err := a.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
					log.add("A inner")
					return nil, nil
				})
				return nil, err
			})
			return nil, err
		}, &eventloop.JobContext{})

		require.NoError(t, err)
		require.Equal(t, []string{"A inner"}, log.get())
	})

	t.Run("A waits for a request that B answers, B calls A", func(t *testing.T) {
		// HTTP -> A -> get() -> handler of B -> sync produce -> handler of A
		a, b, log := twoScripts(t)

		err := receive(t, a.wait(func(call *callchain.Call) error {
			res := receive(t, b.runAsyncFor(call, func(*goja.Runtime) (goja.Value, error) {
				_, err := a.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
					log.add("A inner")
					return nil, nil
				}, &eventloop.JobContext{})
				return nil, err
			}, &eventloop.JobContext{}))
			return res.err
		}))

		require.NoError(t, err)
		require.Equal(t, []string{"A inner"}, log.get())
		require.Equal(t, 0, callchain.Size())
	})
}

func TestEventLoop_CrossLoop_HandlerWithAwaitEndsTheCall(t *testing.T) {
	a, b, log := twoScripts(t)
	bDone := make(chan error, 1)

	err := runAsync(t, a.loop, func(*goja.Runtime) (goja.Value, error) {
		_, err := b.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
			_, err := a.loop.RunAsync(script(`var settle; new Promise(resolve => { settle = resolve })`), &eventloop.JobContext{})
			bDone <- err
			return nil, err
		}, &eventloop.JobContext{})
		return nil, err
	}, &eventloop.JobContext{})

	// the call ends at once, A is not stuck
	require.ErrorIs(t, err, callchain.ErrNeverFinishes)
	// B waits for its handler call of A, which goes on when A's job is over
	select {
	case <-bDone:
		t.Fatal("B returned before the handler of A finished")
	default:
	}
	_, err = a.loop.RunSync(script(`settle()`))
	require.NoError(t, err)
	require.NoError(t, receive(t, bDone))
	require.Empty(t, log.get())
	require.Equal(t, 0, callchain.Size())
}

func TestEventLoop_CrossLoop_UnrelatedJobsWait(t *testing.T) {
	a, b, log := twoScripts(t)
	started := make(chan struct{})
	release := make(chan struct{})
	outer := make(chan error, 1)

	go func() {
		_, err := a.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
			_, err := b.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
				close(started)
				<-release
				return nil, nil
			}, &eventloop.JobContext{})
			return nil, err
		}, &eventloop.JobContext{})
		outer <- err
	}()
	<-started

	unrelated := make(chan error, 1)
	go func() {
		_, err := a.loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
			log.add("unrelated")
			return nil, nil
		})
		unrelated <- err
	}()
	time.Sleep(30 * time.Millisecond)
	require.Empty(t, log.get(), "an unrelated job waits for the handler that A is in")

	close(release)
	require.NoError(t, receive(t, outer))
	require.NoError(t, receive(t, unrelated))
	require.Equal(t, []string{"unrelated"}, log.get())
}

func TestEventLoop_CrossLoop_ScriptsTriggeringEachOtherEndlessly(t *testing.T) {
	a, b, _ := twoScripts(t)
	var jobs atomic.Int32
	var ping func(other *waitFixture, self *waitFixture) eventloop.JobFunc
	ping = func(self, other *waitFixture) eventloop.JobFunc {
		return func(*goja.Runtime) (goja.Value, error) {
			jobs.Add(1)
			_, err := other.loop.RunAsync(ping(other, self), &eventloop.JobContext{})
			return nil, err
		}
	}

	err := runAsync(t, a.loop, ping(a, b), &eventloop.JobContext{})

	require.ErrorIs(t, err, callchain.ErrTooDeep)
	require.Equal(t, int32(callchain.MaxDepth+1), jobs.Load())
	require.Equal(t, 0, callchain.Size())
}

func TestEventLoop_CrossLoop_RestoresCauseAndEventLogger(t *testing.T) {
	a, b, log := twoScripts(t)
	logTo := func(name string) func(level, message string) {
		return func(level, message string) { log.add(name + ":" + message) }
	}

	err := runAsync(t, a.loop, func(*goja.Runtime) (goja.Value, error) {
		a.host.EventLogger("log", "before")
		log.add("cause:" + a.loop.Cause())
		_, err := b.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
			b.host.EventLogger("log", "handler")
			_, err := a.loop.RunAsync(func(*goja.Runtime) (goja.Value, error) {
				a.host.EventLogger("log", "handler")
				log.add("cause:" + a.loop.Cause())
				return nil, nil
			}, &eventloop.JobContext{Cause: "a2", EventLogger: logTo("a2")})
			return nil, err
		}, &eventloop.JobContext{Cause: "b", EventLogger: logTo("b")})
		log.add("cause:" + a.loop.Cause())
		a.host.EventLogger("log", "after")
		return nil, err
	}, &eventloop.JobContext{Cause: "a", EventLogger: logTo("a")})

	require.NoError(t, err)
	require.Equal(t, []string{
		"a:before", "cause:a",
		"b:handler",
		"a2:handler", "cause:a2",
		"cause:a", "a:after",
	}, log.get())
	require.Nil(t, b.host.EventLogger, "the logger of B is reset on its host")
}
