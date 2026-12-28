package runtime_test

import (
	"context"
	"errors"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/runtime"
	"mokapi/safe"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// startPlayground starts the store like the config watcher does and returns the events it sends.
func startPlayground(t *testing.T) (*runtime.PlaygroundStore, chan dynamic.ConfigEvent) {
	t.Helper()
	store := &runtime.PlaygroundStore{}
	ch := make(chan dynamic.ConfigEvent, 100)
	pool := safe.NewPool(context.Background())
	t.Cleanup(pool.Stop)
	require.NoError(t, store.Start(ch, pool))
	return store, ch
}

// run starts a script and returns the checksum of its run, which the engine passes back with the load result.
func run(t *testing.T, store *runtime.PlaygroundStore, ch chan dynamic.ConfigEvent, name, source string) []byte {
	t.Helper()
	_, err := store.Run(name, source)
	require.NoError(t, err)
	return (<-ch).Config.Info.Checksum
}

func TestPlaygroundStore_Run(t *testing.T) {
	t.Run("sends create event with url, source and provider", func(t *testing.T) {
		store, ch := startPlayground(t)

		script, err := store.Run("orders.ts", "export default function() {}")
		require.NoError(t, err)
		require.Equal(t, "orders.ts", script.Name)
		require.Equal(t, runtime.PlaygroundRunning, script.Status)

		evt := <-ch
		require.Equal(t, dynamic.Create, evt.Event)
		require.Equal(t, "playground:/orders.ts", evt.Name)
		require.Equal(t, "playground:/orders.ts", evt.Config.Info.Url.String())
		require.Equal(t, dynamic.PlaygroundProvider, evt.Config.Info.Provider)
		require.Equal(t, "export default function() {}", string(evt.Config.Raw))
		require.NotEmpty(t, evt.Config.Info.Checksum)
	})

	t.Run("run again with unchanged source sends update with new checksum", func(t *testing.T) {
		store, ch := startPlayground(t)

		_, err := store.Run("orders.js", "same")
		require.NoError(t, err)
		_, err = store.Run("orders.js", "same")
		require.NoError(t, err)

		first, second := <-ch, <-ch
		require.Equal(t, dynamic.Create, first.Event)
		require.Equal(t, dynamic.Update, second.Event)
		require.NotEqual(t, first.Config.Info.Checksum, second.Config.Info.Checksum)
	})

	t.Run("script is listed with its source", func(t *testing.T) {
		store, _ := startPlayground(t)
		_, err := store.Run("b.js", "b")
		require.NoError(t, err)
		_, err = store.Run("a.ts", "a")
		require.NoError(t, err)

		list := store.List()
		require.Len(t, list, 2)
		require.Equal(t, "a.ts", list[0].Name)
		require.Equal(t, "a", list[0].Source)
		require.Equal(t, "b.js", list[1].Name)
	})

	t.Run("invalid input", func(t *testing.T) {
		store, ch := startPlayground(t)
		tooLarge := strings.Repeat("a", runtime.PlaygroundMaxSourceSize+1)

		for _, tc := range []struct{ name, source string }{
			{"", "x"},
			{"orders", "x"},
			{"orders.txt", "x"},
			{".js", "x"},
			{"a/b.js", "x"},
			{"..\\b.js", "x"},
			{"my script.js", "x"},
			{"orders.js", tooLarge},
		} {
			_, err := store.Run(tc.name, tc.source)
			require.ErrorIs(t, err, runtime.ErrPlaygroundInvalidInput, tc.name)
		}
		require.Empty(t, ch, "nothing is sent")
		require.Empty(t, store.List())
	})

	t.Run("source of exactly the maximum size is accepted", func(t *testing.T) {
		store, _ := startPlayground(t)
		_, err := store.Run("orders.js", strings.Repeat("a", runtime.PlaygroundMaxSourceSize))
		require.NoError(t, err)
	})

	t.Run("before start is rejected", func(t *testing.T) {
		store := &runtime.PlaygroundStore{}
		_, err := store.Run("orders.js", "x")
		require.ErrorIs(t, err, runtime.ErrPlaygroundNotStarted)
	})

	t.Run("after shutdown is rejected instead of blocking", func(t *testing.T) {
		store := &runtime.PlaygroundStore{}
		pool := safe.NewPool(context.Background())
		require.NoError(t, store.Start(make(chan dynamic.ConfigEvent), pool))
		pool.Stop()

		_, err := store.Run("orders.js", "x")
		require.ErrorIs(t, err, runtime.ErrPlaygroundNotStarted)
	})
}

func TestPlaygroundStore_Stop(t *testing.T) {
	t.Run("sends delete by name and removes script with output", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "orders.js", "x")
		store.Log("orders.js", current, "log", "hello", "")

		require.NoError(t, store.Stop("orders.js"))

		evt := <-ch
		require.Equal(t, dynamic.Delete, evt.Event)
		require.Equal(t, "playground:/orders.js", evt.Name)
		require.Empty(t, store.List())
		_, _, ok := store.Output("orders.js", 0)
		require.False(t, ok)
	})

	t.Run("unknown script is not an error and sends nothing", func(t *testing.T) {
		store, ch := startPlayground(t)
		require.NoError(t, store.Stop("orders.js"))
		require.Empty(t, ch)
	})

	t.Run("invalid name", func(t *testing.T) {
		store, _ := startPlayground(t)
		require.ErrorIs(t, store.Stop("a/b.js"), runtime.ErrPlaygroundInvalidInput)
	})

	t.Run("run after stop is a create event again", func(t *testing.T) {
		store, ch := startPlayground(t)
		_, _ = store.Run("orders.js", "x")
		_ = store.Stop("orders.js")
		_, _ = store.Run("orders.js", "x")

		<-ch
		<-ch
		require.Equal(t, dynamic.Create, (<-ch).Event)
	})
}

func TestPlaygroundStore_Status(t *testing.T) {
	store, ch := startPlayground(t)
	current := run(t, store, ch, "orders.ts", "x")

	t.Run("load error with line and column", func(t *testing.T) {
		store.LoadFailed("orders.ts", current, &dynamic.SourceError{Line: 3, Column: 8, Message: `unexpected "}"`, Err: errors.New("script error: unexpected \"}\": /orders.ts:3:7")})

		script := store.List()[0]
		require.Equal(t, runtime.PlaygroundError, script.Status)
		require.NotNil(t, script.Error)
		require.Equal(t, `unexpected "}"`, script.Error.Message)
		require.Equal(t, 3, script.Error.Line)
		require.Equal(t, 7, script.Error.Column)

		lines, _, _ := store.Output("orders.ts", 0)
		require.Len(t, lines, 1)
		require.Equal(t, "error", lines[0].Level)
		require.Equal(t, runtime.PlaygroundLineFailed, lines[0].Kind)
		require.Equal(t, script.Error.Message, lines[0].Message)
		require.Equal(t, script.Run, lines[0].Run)
		require.NotNil(t, script.Loaded, "a failed load ends the loading")
	})

	t.Run("runtime error of goja", func(t *testing.T) {
		err := &dynamic.SourceError{Line: 8, Column: 8, Message: "Error: boom", Err: errors.New("Error: boom at /orders.ts:8:7(3)")}
		store.LoadFailed("orders.ts", current, fmt.Errorf("run failed: %w", err))
		script := store.List()[0]
		require.Equal(t, "run failed: Error: boom", script.Error.Message)
		require.Equal(t, 8, script.Error.Line)
		require.Equal(t, 7, script.Error.Column)
	})

	t.Run("error without position", func(t *testing.T) {
		store.LoadFailed("orders.ts", current, errors.New("no default export"))
		script := store.List()[0]
		require.Equal(t, runtime.PlaygroundError, script.Status)
		require.Equal(t, "no default export", script.Error.Message)
		require.Zero(t, script.Error.Line)
		require.Zero(t, script.Error.Column)
	})

	t.Run("error in another file has no position and names the file", func(t *testing.T) {
		store.LoadFailed("orders.ts", current, &dynamic.SourceError{Path: "file://data.yaml", Line: 3, Column: 8, Message: "bad value", Err: errors.New("TEST ERROR")})
		script := store.List()[0]
		require.Equal(t, "file://data.yaml: bad value", script.Error.Message)
		lines, _, _ := store.Output("orders.ts", 0)
		require.Equal(t, "file://data.yaml: bad value", lines[len(lines)-1].Message)
		require.Zero(t, script.Error.Line)
		require.Zero(t, script.Error.Column)
	})

	t.Run("line without column", func(t *testing.T) {
		store.LoadFailed("orders.ts", current, &dynamic.SourceError{Line: 3, Message: "bad", Err: errors.New("TEST ERROR")})
		script := store.List()[0]
		require.Equal(t, "bad", script.Error.Message)
		require.Equal(t, 3, script.Error.Line)
		require.Zero(t, script.Error.Column)
	})

	t.Run("run again clears the error", func(t *testing.T) {
		current = run(t, store, ch, "orders.ts", "y")
		script := store.List()[0]
		require.Equal(t, runtime.PlaygroundRunning, script.Status)
		require.Nil(t, script.Error)
		require.Equal(t, "y", script.Source)
	})

	t.Run("loaded", func(t *testing.T) {
		store.Loaded("orders.ts", current)
		require.Equal(t, runtime.PlaygroundRunning, store.List()[0].Status)
		lines, _, _ := store.Output("orders.ts", 0)
		last := lines[len(lines)-1]
		require.Equal(t, "orders.ts loaded", last.Message)
		require.Equal(t, runtime.PlaygroundLineLoaded, last.Kind)
		require.Equal(t, store.List()[0].Run, last.Run)
		require.NotNil(t, store.List()[0].Loaded)
	})

	t.Run("reports of unknown scripts are ignored", func(t *testing.T) {
		store.Loaded("unknown.js", nil)
		store.LoadFailed("unknown.js", nil, errors.New("x"))
		store.Log("unknown.js", nil, "log", "x", "")
		require.Len(t, store.List(), 1)
	})
}

func TestPlaygroundStore_ResultOfOlderRun(t *testing.T) {
	t.Run("load error of an older run is ignored", func(t *testing.T) {
		store, ch := startPlayground(t)
		older := run(t, store, ch, "orders.js", "x")
		run(t, store, ch, "orders.js", "x")

		store.LoadFailed("orders.js", older, errors.New("boom"))

		script := store.List()[0]
		require.Equal(t, runtime.PlaygroundRunning, script.Status)
		require.Nil(t, script.Error)
		lines, _, _ := store.Output("orders.js", 0)
		require.Empty(t, lines)
	})

	t.Run("loaded of an older run is ignored", func(t *testing.T) {
		store, ch := startPlayground(t)
		older := run(t, store, ch, "orders.js", "x")
		run(t, store, ch, "orders.js", "x")

		store.Loaded("orders.js", older)

		lines, _, _ := store.Output("orders.js", 0)
		require.Empty(t, lines)
	})

	t.Run("result of a stopped run is dropped after run again", func(t *testing.T) {
		store, ch := startPlayground(t)
		stopped := run(t, store, ch, "orders.js", "x")
		require.NoError(t, store.Stop("orders.js"))
		<-ch
		run(t, store, ch, "orders.js", "x")

		store.LoadFailed("orders.js", stopped, errors.New("boom"))
		store.Loaded("orders.js", stopped)

		script := store.List()[0]
		require.Equal(t, runtime.PlaygroundRunning, script.Status)
		require.Nil(t, script.Error)
		lines, _, _ := store.Output("orders.js", 0)
		require.Empty(t, lines)
	})
}

func TestPlaygroundStore_Output(t *testing.T) {
	t.Run("lines have increasing seq, level, message and event id", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "orders.js", "x")

		store.Log("orders.js", current, "log", "first", "")
		store.Log("orders.js", current, "warn", "second", "event-1")

		lines, next, ok := store.Output("orders.js", 0)
		require.True(t, ok)
		require.Len(t, lines, 2)
		require.Equal(t, 1, lines[0].Seq)
		require.Equal(t, "first", lines[0].Message)
		require.Empty(t, lines[0].EventId)
		require.Empty(t, lines[0].Kind)
		require.Equal(t, 1, lines[0].Run)
		require.Equal(t, 2, lines[1].Seq)
		require.Equal(t, "warn", lines[1].Level)
		require.Equal(t, "event-1", lines[1].EventId)
		require.False(t, lines[1].Time.IsZero())
		require.Equal(t, 2, next)
	})

	t.Run("since returns only newer lines", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "orders.js", "x")
		store.Log("orders.js", current, "log", "1", "")
		store.Log("orders.js", current, "log", "2", "")
		store.Log("orders.js", current, "log", "3", "")

		lines, next, _ := store.Output("orders.js", 1)
		require.Len(t, lines, 2)
		require.Equal(t, "2", lines[0].Message)
		require.Equal(t, 3, next)

		lines, next, _ = store.Output("orders.js", next)
		require.Empty(t, lines)
		require.Equal(t, 3, next, "next stays when nothing is new")
	})

	t.Run("buffer keeps the newest 500 lines", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "orders.js", "x")
		for i := 1; i <= runtime.PlaygroundMaxOutputLines+10; i++ {
			store.Log("orders.js", current, "log", fmt.Sprint(i), "")
		}

		lines, next, _ := store.Output("orders.js", 0)
		require.Len(t, lines, runtime.PlaygroundMaxOutputLines)
		require.Equal(t, "11", lines[0].Message)
		require.Equal(t, 11, lines[0].Seq)
		require.Equal(t, runtime.PlaygroundMaxOutputLines+10, next)
	})

	t.Run("run again keeps the output", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "orders.js", "x")
		store.Log("orders.js", current, "log", "before", "")
		_, _ = store.Run("orders.js", "y")

		lines, _, _ := store.Output("orders.js", 0)
		require.Len(t, lines, 1)
	})
}

func TestPlaygroundStore_Read(t *testing.T) {
	store := &runtime.PlaygroundStore{}
	u, _ := url.Parse("playground:/orders.js")
	_, err := store.Read(u)
	require.Error(t, err, "playground scripts can't import each other")
}

func TestPlaygroundStore_Concurrent(t *testing.T) {
	store, ch := startPlayground(t)
	var checksums sync.Map // script name -> checksum of its newest run
	go func() {
		for evt := range ch {
			if evt.Config == nil { // delete
				continue
			}
			checksums.Store(strings.TrimPrefix(evt.Name, "playground:/"), evt.Config.Info.Checksum)
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				name := fmt.Sprintf("s%d.js", i%3)
				_, _ = store.Run(name, "x")
				run, _ := checksums.Load(name)
				checksum, _ := run.([]byte)
				store.Log(name, checksum, "log", "m", "")
				store.Handled(name, checksum, "e")
				store.Loaded(name, checksum)
				store.Output(name, 0)
				store.List()
				if j%10 == 0 {
					_ = store.Stop(name)
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestPlaygroundStore_RunAndKind(t *testing.T) {
	t.Run("run numbers count across scripts and are part of the script", func(t *testing.T) {
		store, ch := startPlayground(t)
		run(t, store, ch, "a.js", "x")
		run(t, store, ch, "b.js", "x")
		run(t, store, ch, "a.js", "x")

		list := store.List()
		require.Equal(t, 3, list[0].Run)
		require.Equal(t, 2, list[1].Run)
	})

	t.Run("run returns the number of the run", func(t *testing.T) {
		store, ch := startPlayground(t)
		script, err := store.Run("a.js", "x")
		require.NoError(t, err)
		<-ch
		require.Equal(t, 1, script.Run)
		require.Nil(t, script.Loaded)
	})

	t.Run("line before loaded belongs to the run and the script is not loaded yet", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "a.js", "x")

		store.Log("a.js", current, "log", "top-level", "")

		lines, _, _ := store.Output("a.js", 0)
		require.Len(t, lines, 1)
		require.Equal(t, 1, lines[0].Run)
		require.Nil(t, store.List()[0].Loaded)

		store.Loaded("a.js", current)
		require.NotNil(t, store.List()[0].Loaded)
		lines, _, _ = store.Output("a.js", 0)
		require.Len(t, lines, 2)
		require.Equal(t, runtime.PlaygroundLineLoaded, lines[1].Kind)
	})

	t.Run("a late line of an older run has the number of that run", func(t *testing.T) {
		store, ch := startPlayground(t)
		older := run(t, store, ch, "a.js", "x")
		current := run(t, store, ch, "a.js", "x")

		store.Log("a.js", older, "log", "late", "event-1")
		store.Log("a.js", current, "log", "now", "")
		store.Handled("a.js", older, "event-2")

		lines, _, _ := store.Output("a.js", 0)
		require.Len(t, lines, 3)
		require.Equal(t, 1, lines[0].Run)
		require.Equal(t, 2, lines[1].Run)
		require.Equal(t, 1, lines[2].Run)
	})

	t.Run("a new run resets loaded and keeps the output", func(t *testing.T) {
		store, ch := startPlayground(t)
		first := run(t, store, ch, "a.js", "x")
		store.Loaded("a.js", first)
		require.NotNil(t, store.List()[0].Loaded)

		run(t, store, ch, "a.js", "x")

		require.Nil(t, store.List()[0].Loaded)
		lines, _, _ := store.Output("a.js", 0)
		require.Len(t, lines, 1)
	})

	t.Run("handled line has the event id, no message and the kind", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "a.js", "x")

		store.Handled("a.js", current, "event-5")

		lines, _, _ := store.Output("a.js", 0)
		require.Len(t, lines, 1)
		require.Equal(t, runtime.PlaygroundLineHandled, lines[0].Kind)
		require.Equal(t, "event-5", lines[0].EventId)
		require.Empty(t, lines[0].Message)
	})

	t.Run("line of a stopped script is dropped, also if a script of the same name runs again", func(t *testing.T) {
		store, ch := startPlayground(t)
		stopped := run(t, store, ch, "a.js", "x")
		require.NoError(t, store.Stop("a.js"))
		<-ch
		store.Log("a.js", stopped, "log", "after stop", "")
		run(t, store, ch, "a.js", "x")

		store.Log("a.js", stopped, "log", "of the stopped run", "e")
		store.Handled("a.js", stopped, "e")

		lines, _, _ := store.Output("a.js", 0)
		require.Empty(t, lines)
	})

	t.Run("line with an unknown run is dropped", func(t *testing.T) {
		store, ch := startPlayground(t)
		run(t, store, ch, "a.js", "x")

		store.Log("a.js", []byte("unknown"), "log", "x", "")

		lines, _, _ := store.Output("a.js", 0)
		require.Empty(t, lines)
	})
}

func TestPlaygroundStore_SeqAcrossScripts(t *testing.T) {
	t.Run("seq counts across all scripts", func(t *testing.T) {
		store, ch := startPlayground(t)
		a := run(t, store, ch, "a.js", "x")
		b := run(t, store, ch, "b.js", "x")

		store.Log("a.js", a, "log", "1", "")
		store.Log("b.js", b, "log", "2", "")
		store.Log("a.js", a, "log", "3", "")

		lines, next, _ := store.Output("a.js", 0)
		require.Equal(t, []int{1, 3}, []int{lines[0].Seq, lines[1].Seq})
		require.Equal(t, 3, next)
		lines, next, _ = store.Output("b.js", 0)
		require.Equal(t, 2, lines[0].Seq)
		require.Equal(t, 3, next, "next can be used for every script")
	})

	t.Run("stop and run does not reset seq, so a poll between loses no line", func(t *testing.T) {
		store, ch := startPlayground(t)
		current := run(t, store, ch, "a.js", "x")
		store.Log("a.js", current, "log", "old 1", "")
		store.Log("a.js", current, "log", "old 2", "")
		_, since, _ := store.Output("a.js", 0)

		require.NoError(t, store.Stop("a.js"))
		<-ch
		current = run(t, store, ch, "a.js", "x")
		store.Log("a.js", current, "log", "new", "")

		lines, next, _ := store.Output("a.js", since)
		require.Len(t, lines, 1)
		require.Equal(t, "new", lines[0].Message)
		require.Equal(t, 3, lines[0].Seq)
		require.Equal(t, 3, next)
	})

	t.Run("next of a script without lines doesn't go back", func(t *testing.T) {
		store, ch := startPlayground(t)
		a := run(t, store, ch, "a.js", "x")
		store.Log("a.js", a, "log", "1", "")
		run(t, store, ch, "b.js", "x")

		lines, next, ok := store.Output("b.js", 0)
		require.True(t, ok)
		require.Empty(t, lines)
		require.Equal(t, 1, next)
	})
}
