package engine_test

import (
	"mokapi/engine/common"
	"testing"
	"time"

	r "github.com/stretchr/testify/require"
)

// An error in the callback of a timer doesn't end Mokapi. It is logged with its position, like the
// error of a handler, in Mokapi's log, the log of the run that started the timer and the output of
// the playground.
func TestScript_ErrorInTimerCallbackIsLogged(t *testing.T) {
	const position = `Error: boom at \S*orders\.js:\d+:\d+\(\d+\)`

	t.Run("while the run is open", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', () => {
					setTimeout(() => { throw new Error('boom') }, 1)
					return new Promise(resolve => setTimeout(resolve, 200))
				})
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")

		actions := env.engine.EmitHttp("event-1", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, actions, 1)
		r.Len(t, actions[0].Logs, 1)
		r.Equal(t, "error", actions[0].Logs[0].Level)
		r.Regexp(t, "^"+position+"$", actions[0].Logs[0].Message)
		r.Len(t, env.errors.get(), 1)
		r.Regexp(t, "^"+position+"$", env.errors.get()[0])
		lines, _, _ := env.store.Output("orders.js", 0)
		last := lines[len(lines)-1]
		r.Equal(t, "error", last.Level)
		r.Regexp(t, "^"+position+"$", last.Message)
		r.Equal(t, "event-1", last.EventId)
	})

	t.Run("after the run has ended", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', (req, res) => {
					res.data = 'x'
					setTimeout(() => { throw new Error('boom') }, 50)
				})
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")

		actions := env.engine.EmitHttp("event-2", &common.HttpEventRequest{}, &common.HttpEventResponse{})
		r.Eventually(t, func() bool { return len(env.errors.get()) == 1 }, 3*time.Second, 5*time.Millisecond)

		r.Len(t, actions, 1)
		r.Regexp(t, "^"+position+"$", env.errors.get()[0])
		r.Empty(t, actions[0].Logs, "the log of the ended run stays as it was")
		lines, _, _ := env.store.Output("orders.js", 0)
		last := lines[len(lines)-1]
		r.Regexp(t, "^"+position+"$", last.Message)
		r.Equal(t, "event-2", last.EventId)
	})

	t.Run("the script keeps answering", func(t *testing.T) {
		env := newPlaygroundEnv(t)
		env.run(t, "orders.js", `
			import { on } from 'mokapi'
			export default function() {
				setTimeout(() => { throw new Error('boom') }, 1)
				on('http', (req, res) => { res.data = 'still here' })
			}`)
		env.waitForMessage(t, "orders.js", "orders.js loaded")
		r.Eventually(t, func() bool { return len(env.errors.get()) == 1 }, 3*time.Second, 5*time.Millisecond)

		res := &common.HttpEventResponse{}
		actions := env.engine.EmitHttp("event-3", &common.HttpEventRequest{}, res)

		r.Len(t, actions, 1)
		r.Equal(t, "still here", *res.Data.(*string))
	})
}
