package engine_test

import (
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

// A run starts a timer whose callback logs a line after the test has let it (the callback waits
// for a request to the gated server). So the test decides whether the line comes while the run
// is open or after it has ended, and which other runs are open at that moment.
//
// A run called "<Name>" in endsAtOnce ends without waiting, every other run waits for its request.
// A run in withTimer starts the timer; the callback logs "<name>-timer" and then asks for
// "<name>-timer-logged", so the test knows that the line has been written.
func newTimerScript(withTimer, endsAtOnce []string) func(base string) string {
	return func(base string) string {
		return fmt.Sprintf(`
		import { every, on } from 'mokapi'
		import { fetch } from 'mokapi/http'

		const base = '%s'
		const withTimer = %s
		const endsAtOnce = %s

		async function run(name) {
			console.log(name + '-1')
			if (withTimer.includes(name)) {
				setTimeout(async () => {
					await fetch(base + '/' + name + '-timer')
					console.log(name + '-timer')
					await fetch(base + '/' + name + '-timer-logged')
				}, 0)
			}
			if (!endsAtOnce.includes(name)) {
				await fetch(base + '/' + name)
			}
			console.log(name + '-2')
		}

		export default () => {
			every('1m', () => run('JobA'), { tags: { name: 'JobA' } })
			every('1m', () => run('JobB'), { tags: { name: 'JobB' } })
			on('http', (req) => run(req.key))
		}
	`, base, jsArray(withTimer), jsArray(endsAtOnce))
	}
}

func jsArray(names []string) string {
	s := "["
	for i, n := range names {
		if i > 0 {
			s += ","
		}
		s += fmt.Sprintf("%q", n)
	}
	return s + "]"
}

// startRunning begins the run and returns when it has sent all the given requests. The timer of
// a run can ask before or after the run itself, so the order of the requests is not defined.
func (h *overlap) startRunning(name string, requests ...string) {
	h.begin(name)
	h.waitUntilRequestedAll(requests...)
}

// startEnding begins a run that ends without waiting and returns when it has ended.
func (h *overlap) startEnding(name string, requests ...string) {
	h.begin(name)
	h.waitUntilRequestedAll(requests...)
	h.waitFor(h.done[name], name+" to end")
}

func (h *overlap) waitUntilRequestedAll(names ...string) {
	pending := map[string]bool{}
	for _, name := range names {
		pending[name] = true
	}
	for len(pending) > 0 {
		select {
		case got := <-h.srv.requested:
			r.True(h.t, pending[got], "unexpected request %s", got)
			delete(pending, got)
		case <-time.After(10 * time.Second):
			h.t.Fatalf("missing requests %v", pending)
		}
	}
}

// letTimerLog lets the callback of the timer write its line and returns when it has.
func (h *overlap) letTimerLog(name string) {
	h.srv.answer(name + "-timer")
	h.waitUntilRequestedAll(name + "-timer-logged")
}

func TestScript_LinesOfATimerGoToTheRunThatStartedIt(t *testing.T) {
	logrus.SetOutput(io.Discard)

	t.Run("while it is open, even if another run started since", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			first, other string
		}{
			{"job", "JobA", "JobB"},
			{"event handler", "HttpA", "HttpB"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h := newOverlapOf(t, newTimerScript([]string{tc.first}, nil))

				h.startRunning(tc.first, tc.first, tc.first+"-timer")
				h.start(tc.other)
				h.letTimerLog(tc.first)
				h.finish(tc.first)
				h.finish(tc.other)

				r.Equal(t, []string{tc.first + "-1", tc.first + "-timer", tc.first + "-2"}, h.logsOf(tc.first))
				r.Equal(t, []string{tc.other + "-1", tc.other + "-2"}, h.logsOf(tc.other))
			})
		}
	})

	t.Run("after it has ended, to no run, also while another run is open", func(t *testing.T) {
		for _, tc := range []struct {
			name         string
			first, other string
		}{
			{"job", "JobA", "JobB"},
			{"event handler", "HttpA", "HttpB"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h := newOverlapOf(t, newTimerScript([]string{tc.first}, []string{tc.first}))

				h.startEnding(tc.first, tc.first+"-timer")
				h.start(tc.other)
				h.letTimerLog(tc.first)
				h.finish(tc.other)

				r.Equal(t, []string{tc.first + "-1", tc.first + "-2"}, h.logsOf(tc.first))
				r.Equal(t, []string{tc.other + "-1", tc.other + "-2"}, h.logsOf(tc.other))
			})
		}
	})

	t.Run("after it has ended, to no run, while no other run is open", func(t *testing.T) {
		for _, name := range []string{"JobA", "HttpA"} {
			t.Run(name, func(t *testing.T) {
				h := newOverlapOf(t, newTimerScript([]string{name}, []string{name}))

				h.startEnding(name, name+"-timer")
				h.letTimerLog(name)

				r.Equal(t, []string{name + "-1", name + "-2"}, h.logsOf(name))
			})
		}
	})
}
