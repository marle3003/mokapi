package callchain_test

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"weak"

	"mokapi/engine/callchain"

	"github.com/stretchr/testify/require"
)

func begin(t *testing.T, owner any) *callchain.Call {
	t.Helper()
	call, err := callchain.Begin(owner)
	require.NoError(t, err)
	return call
}

func TestCurrent(t *testing.T) {
	t.Run("none by default", func(t *testing.T) {
		require.Nil(t, callchain.Current())
	})

	t.Run("set while entered, restored on leave", func(t *testing.T) {
		outer := begin(t, "a")
		inner := begin(t, "b")

		leaveOuter := callchain.Enter(outer)
		require.Same(t, outer, callchain.Current())

		leaveInner := callchain.Enter(inner)
		require.Same(t, inner, callchain.Current())

		leaveInner()
		require.Same(t, outer, callchain.Current())

		leaveOuter()
		require.Nil(t, callchain.Current())
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("entering no call hides the call of the goroutine", func(t *testing.T) {
		call := begin(t, "a")
		defer callchain.Enter(call)()

		leave := callchain.Enter(nil)
		require.Nil(t, callchain.Current())
		leave()

		require.Same(t, call, callchain.Current())
	})

	t.Run("is per goroutine", func(t *testing.T) {
		call := begin(t, "a")
		defer callchain.Enter(call)()

		other := make(chan *callchain.Call)
		go func() { other <- callchain.Current() }()

		require.Nil(t, <-other)
	})
}

func TestBegin_ChainsToTheCallOfTheGoroutine(t *testing.T) {
	first := begin(t, "a")
	defer callchain.Enter(first)()

	second := begin(t, "b")
	defer callchain.Enter(second)()

	third := begin(t, "a")

	require.Same(t, third, third.Awaiting("a"))
	require.Same(t, second, third.Awaiting("b"))
	require.Same(t, third, third.Awaiting("a"), "the nearest call of an owner wins")
	require.Nil(t, third.Awaiting("c"))

	require.Same(t, first, second.Awaiting("a"), "second is owned by b, so its parent is found")
}

func TestAwaiting(t *testing.T) {
	t.Run("nil call", func(t *testing.T) {
		var call *callchain.Call
		require.Nil(t, call.Awaiting("a"))
	})

	t.Run("ended calls are skipped", func(t *testing.T) {
		outer := begin(t, "a")
		leave := callchain.Enter(outer)
		defer leave()
		inner := begin(t, "a")
		require.Same(t, inner, inner.Awaiting("a"))

		inner.End()

		require.Same(t, outer, inner.Awaiting("a"))
		outer.End()
		require.Nil(t, inner.Awaiting("a"))
	})

	t.Run("a call without owner is never awaited", func(t *testing.T) {
		link := begin(t, nil)
		require.Nil(t, link.Awaiting("a"))
	})
}

func TestBegin_Limit(t *testing.T) {
	var calls []*callchain.Call
	var leaves []func()
	defer func() {
		for i := len(leaves) - 1; i >= 0; i-- {
			leaves[i]()
		}
	}()

	for i := 0; i < callchain.MaxDepth; i++ {
		call := begin(t, "a")
		calls = append(calls, call)
		leaves = append(leaves, callchain.Enter(call))
	}

	_, err := callchain.Begin("a")
	require.ErrorIs(t, err, callchain.ErrTooDeep)
	require.True(t, callchain.IsRefused(err))
	require.EqualError(t, err, "scripts call each other more than 20 times in a row")
	require.Len(t, calls, 20)
}

func TestAddress(t *testing.T) {
	t.Run("unknown address", func(t *testing.T) {
		require.Nil(t, callchain.FromAddress("127.0.0.1:1"))
	})

	t.Run("noted address finds the call until it ends", func(t *testing.T) {
		call := begin(t, "a")
		call.NoteAddress("127.0.0.1:50001")
		call.NoteAddress("127.0.0.1:50002")

		require.Same(t, call, callchain.FromAddress("127.0.0.1:50001"))
		require.Same(t, call, callchain.FromAddress("127.0.0.1:50002"))

		call.End()

		require.Nil(t, callchain.FromAddress("127.0.0.1:50001"))
		require.Nil(t, callchain.FromAddress("127.0.0.1:50002"))
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("address noted after the end is ignored", func(t *testing.T) {
		call := begin(t, "a")
		call.End()

		// the transport may finish a dial after the request was given up
		call.NoteAddress("127.0.0.1:50003")

		require.Nil(t, callchain.FromAddress("127.0.0.1:50003"))
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("ending a call keeps the address that another call has taken over", func(t *testing.T) {
		first := begin(t, "a")
		second := begin(t, "b")
		first.NoteAddress("127.0.0.1:50004")
		second.NoteAddress("127.0.0.1:50004")

		first.End()

		require.Same(t, second, callchain.FromAddress("127.0.0.1:50004"))
		second.End()
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("end twice", func(t *testing.T) {
		call := begin(t, "a")
		call.End()
		call.End()
	})
}

func TestFail(t *testing.T) {
	boom := errors.New("boom")

	t.Run("ends the context with the cause", func(t *testing.T) {
		call := begin(t, "a")
		defer call.End()
		require.NoError(t, call.Failure())

		call.Fail(boom)

		<-call.Context().Done()
		require.Same(t, boom, call.Failure())
	})

	t.Run("first failure wins", func(t *testing.T) {
		call := begin(t, "a")
		defer call.End()

		call.Fail(boom)
		call.Fail(errors.New("second"))

		require.Same(t, boom, call.Failure())
	})

	t.Run("a call that ends normally has no failure", func(t *testing.T) {
		call := begin(t, "a")
		call.End()

		require.ErrorIs(t, context.Cause(call.Context()), context.Canceled)
		require.NoError(t, call.Failure())
	})

	t.Run("failure after the end is ignored", func(t *testing.T) {
		call := begin(t, "a")
		call.End()

		call.Fail(boom)

		require.NoError(t, call.Failure())
	})
}

func TestIsRefused(t *testing.T) {
	require.True(t, callchain.IsRefused(callchain.ErrTooDeep))
	require.True(t, callchain.IsRefused(callchain.ErrNeverFinishes))
	require.False(t, callchain.IsRefused(errors.New("other")))
	require.False(t, callchain.IsRefused(nil))
}

// Calls begin and end on many goroutines while servers look up addresses, so this test is
// meant to run with `go test -race`.
func TestConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				call, err := callchain.Begin("a")
				require.NoError(t, err)
				leave := callchain.Enter(call)
				call.NoteAddress("127.0.0.1:60000")
				_ = callchain.FromAddress("127.0.0.1:60000")
				_ = callchain.Current().Awaiting("a")
				call.Fail(errors.New("x"))
				call.End()
				leave()
			}
		}()
	}
	wg.Wait()

	require.Equal(t, 0, callchain.Size())
}

// A handler that starts a timer or a fetch that calls again continues with the call of the
// handler, which has ended long ago. Only calls that wait still count for the limit.
func TestBegin_EndedCallsDoNotCount(t *testing.T) {
	t.Run("more rounds than the limit are not refused", func(t *testing.T) {
		for i := 0; i < 3*callchain.MaxDepth; i++ {
			call := begin(t, "a")
			leave := callchain.Enter(call)
			defer leave()
			call.End()
		}
	})

	t.Run("open calls still count", func(t *testing.T) {
		var leaves []func()
		defer func() {
			for i := len(leaves) - 1; i >= 0; i-- {
				leaves[i]()
			}
		}()
		for i := 0; i < callchain.MaxDepth; i++ {
			call := begin(t, "a")
			leaves = append(leaves, callchain.Enter(call))
			if i%2 == 1 && i < callchain.MaxDepth-1 {
				// ended calls in between don't help
				ended := begin(t, "a")
				leaves = append(leaves, callchain.Enter(ended))
				ended.End()
			}
		}

		_, err := callchain.Begin("a")

		require.ErrorIs(t, err, callchain.ErrTooDeep)
	})

	t.Run("an ended call is not kept by the calls that follow it", func(t *testing.T) {
		first := begin(t, "a")
		defer first.End()
		leaveFirst := callchain.Enter(first)
		middle := begin(t, "b")
		leaveMiddle := callchain.Enter(middle)
		weakMiddle := weak.Make(middle)
		middle.End()

		last := begin(t, "c")
		leaveMiddle()
		leaveFirst()
		middle = nil

		for i := 0; i < 5 && weakMiddle.Value() != nil; i++ {
			runtime.GC()
		}
		require.Nil(t, weakMiddle.Value())
		require.Same(t, first, last.Awaiting("a"), "the chain still reaches the open call")
	})
}
