package eventloop_test

import (
	"mokapi/engine/enginetest"
	"mokapi/js/eventloop"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

// The logger of a run travels with its job on the loop, like the cause. The script calls say(),
// which writes to the logger the host has at that moment, or notes "none" if there is none.

type loggerFixture struct {
	loop *eventloop.EventLoop
	vm   *goja.Runtime
	log  *notes
}

func newLoggerFixture(t *testing.T) *loggerFixture {
	t.Helper()
	f := &loggerFixture{vm: goja.New(), log: &notes{}}
	host := &enginetest.Host{}
	f.loop = eventloop.New(f.vm, host)
	_ = f.vm.Set("say", func(message string) {
		if host.EventLogger == nil {
			f.log.add("none:" + message)
			return
		}
		host.EventLogger("log", message)
	})
	f.loop.StartLoop()
	t.Cleanup(f.loop.Stop)
	return f
}

// logTo returns a logger that notes the lines as "<name>:<message>".
func (f *loggerFixture) logTo(name string) func(level, message string) {
	return func(level, message string) { f.log.add(name + ":" + message) }
}

func (f *loggerFixture) runAs(t *testing.T, name, script string) {
	t.Helper()
	_, err := f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
		return vm.RunString(script)
	}, &eventloop.JobContext{EventLogger: f.logTo(name)})
	require.NoError(t, err)
}

func (f *loggerFixture) waitForNotes(t *testing.T, n int) []string {
	t.Helper()
	require.Eventually(t, func() bool { return len(f.log.get()) >= n }, 2*time.Second, time.Millisecond)
	return f.log.get()
}

func TestEventLoop_EventLogger(t *testing.T) {
	t.Run("job writes to its own logger", func(t *testing.T) {
		f := newLoggerFixture(t)

		f.runAs(t, "A", `say('one')`)
		f.runAs(t, "B", `say('two')`)

		require.Equal(t, []string{"A:one", "B:two"}, f.log.get())
	})

	t.Run("job without a logger runs without one", func(t *testing.T) {
		f := newLoggerFixture(t)

		f.runAs(t, "A", `say('one')`)
		_, err := f.loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(`say('two')`) })
		require.NoError(t, err)
		_, err = f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(`say('three')`) }, &eventloop.JobContext{})
		require.NoError(t, err)

		require.Equal(t, []string{"A:one", "none:two", "none:three"}, f.log.get())
	})

	t.Run("continuation writes to the logger of the job that created it, whatever ran since", func(t *testing.T) {
		f := newLoggerFixture(t)
		var later func(fn func())
		_ = f.vm.Set("startAsyncWork", func() { later = f.loop.Continuation() })
		f.runAs(t, "A", `startAsyncWork()`)
		f.runAs(t, "B", `say('during B')`)

		later(func() { _, _ = f.vm.RunString(`say('later')`) })

		require.Equal(t, []string{"B:during B", "A:later"}, f.waitForNotes(t, 2))
	})

	t.Run("setTimeout writes to the logger of the job that started it", func(t *testing.T) {
		f := newLoggerFixture(t)

		f.runAs(t, "A", `setTimeout(() => say('timer'), 1)`)

		require.Equal(t, []string{"A:timer"}, f.waitForNotes(t, 1))
	})

	t.Run("setInterval writes to the logger of the job that started it", func(t *testing.T) {
		f := newLoggerFixture(t)

		f.runAs(t, "A", `var n = 0; var id = setInterval(() => { say('tick'); if (++n == 2) clearInterval(id) }, 1)`)

		require.Equal(t, []string{"A:tick", "A:tick"}, f.waitForNotes(t, 2))
	})

	t.Run("job inside the running one without a logger keeps the logger of the running job", func(t *testing.T) {
		f := newLoggerFixture(t)
		_ = f.vm.Set("nested", func() {
			_, err := f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(`say('faker')`)
			}, &eventloop.JobContext{})
			require.NoError(t, err)
		})

		f.runAs(t, "A", `say('before'); nested(); say('after')`)

		require.Equal(t, []string{"A:before", "A:faker", "A:after"}, f.log.get())
	})

	t.Run("job inside the running one with a logger uses it and gives the outer one back", func(t *testing.T) {
		f := newLoggerFixture(t)
		_ = f.vm.Set("nested", func() {
			_, err := f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				return vm.RunString(`say('handler')`)
			}, &eventloop.JobContext{EventLogger: f.logTo("B")})
			require.NoError(t, err)
		})

		f.runAs(t, "A", `say('before'); nested(); say('after')`)

		require.Equal(t, []string{"A:before", "B:handler", "A:after"}, f.log.get())
	})

	t.Run("outer logger comes back when the job inside the running one panics", func(t *testing.T) {
		f := newLoggerFixture(t)
		_ = f.vm.Set("nested", func() {
			defer func() { _ = recover() }()
			_, _ = f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
				panic("boom")
			}, &eventloop.JobContext{EventLogger: f.logTo("B")})
		})

		f.runAs(t, "A", `nested(); say('after')`)

		require.Equal(t, []string{"A:after"}, f.log.get())
	})

	t.Run("the next job doesn't see the logger of a job that panicked", func(t *testing.T) {
		f := newLoggerFixture(t)
		_, err := f.loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
			panic("boom")
		}, &eventloop.JobContext{EventLogger: f.logTo("A")})
		require.Error(t, err)

		_, err = f.loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) { return vm.RunString(`say('next')`) })
		require.NoError(t, err)

		require.Equal(t, []string{"none:next"}, f.log.get())
	})
}
