package js_test

import (
	"fmt"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

// closeErrors records what a script logs as an error: a closed script logs none.
type closeErrors struct {
	m     sync.Mutex
	lines []string
}

func (e *closeErrors) add(args ...any) {
	e.m.Lock()
	defer e.m.Unlock()
	e.lines = append(e.lines, fmt.Sprint(args...))
}

func (e *closeErrors) get() []string {
	e.m.Lock()
	defer e.m.Unlock()
	return append([]string(nil), e.lines...)
}

// TestScript_CloseDuringTimerCallback closes a script while a timer callback runs
// JavaScript, as Engine.Close does on shutdown. The interrupt must not end the process.
func TestScript_CloseDuringTimerCallback(t *testing.T) {
	for name, timer := range map[string]string{
		"setTimeout":  `setTimeout(callback, 1)`,
		"setInterval": `setInterval(callback, 1)`,
	} {
		t.Run(name, func(t *testing.T) {
			goroutines := runtime.NumGoroutine()
			running := make(chan struct{})
			logged := &closeErrors{}
			s, err := jstest.New(
				jstest.WithSource(`
					export default function() {
						const callback = () => { console.log('running'); while (true) {} }
						`+timer+`
					}
				`),
				js.WithHost(&enginetest.Host{
					ErrorFunc: logged.add,
					InfoFunc: func(...any) {
						select {
						case running <- struct{}{}:
						default:
						}
					},
				}),
			)
			r.NoError(t, err)
			r.NoError(t, s.Run())

			<-running
			s.Close()

			// the loop goroutine and the timers end only after the callback was interrupted
			jstest.RequireGoroutinesAtMost(t, goroutines)
			r.Empty(t, logged.get())
		})
	}
}

// TestScript_CloseWithQueuedTimerCallback closes a script while its loop is busy in Go code and
// a timer callback is already queued. Close interrupts the runtime for good, and goja clears the
// interrupt only when a running script ends because of it. Nothing runs here, so the flag is
// still set when the loop takes the callback instead of the stop. Both are ready, the loop
// picks one at random, so every round has a chance of one in two.
func TestScript_CloseWithQueuedTimerCallback(t *testing.T) {
	for round := 0; round < 30; round++ {
		goroutines := runtime.NumGoroutine()
		logged := &closeErrors{}
		s, err := jstest.New(
			jstest.WithSource(`
				export default function() {
					setTimeout(() => {}, 50)
				}
			`),
			js.WithHost(&enginetest.Host{ErrorFunc: logged.add}),
		)
		r.NoError(t, err)
		r.NoError(t, s.Run())

		blocked := make(chan struct{})
		release := make(chan struct{})
		r.NoError(t, s.RunFunc(func(*goja.Runtime) {
			close(blocked)
			<-release
		}))

		<-blocked
		// The timer fires and its callback waits in the queue behind the running job. The script is
		// not closable meanwhile, the callback is still open work. There is nothing to wait for,
		// a late timer only makes the test weaker.
		time.Sleep(100 * time.Millisecond)
		r.False(t, s.CanClose())
		s.Close()
		close(release)

		// the loop has ended, so it has run or dropped the callback
		jstest.RequireGoroutinesAtMost(t, goroutines)
		r.Empty(t, logged.get())
	}
}
