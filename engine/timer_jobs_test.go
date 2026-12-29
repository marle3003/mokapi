package engine_test

import (
	"io"
	"mokapi/engine"
	"mokapi/engine/enginetest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

// A script without handlers and jobs stays loaded as long as one of its timers is open.
// The engine asks the event loop (HasJobs) after the load has ended.
func TestEngine_ScriptWithOpenTimerStaysLoaded(t *testing.T) {
	logrus.SetOutput(io.Discard)

	// the load waits until the first timer has fired, then starts the second one
	script := func(afterFirstTimer string) string {
		return `
			export default async function() {
				const id = await new Promise(resolve => { const id = setTimeout(() => resolve(id), 1) })
				` + afterFirstTimer + `
				setTimeout(() => console.log('second timer'), 100)
			}`
	}

	testcases := []struct {
		name   string
		source string
	}{
		{name: "second timer without clearTimeout", source: script(``)},
		{name: "second timer after clearTimeout of the fired timer", source: script(`clearTimeout(id)`)},
		{name: "clearTimeout(undefined) does not end the load", source: `
			export default function() {
				clearTimeout(undefined)
				setTimeout(() => console.log('second timer'), 100)
			}`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			log := &lines{}
			e := enginetest.NewEngine(engine.WithLogger(&enginetest.Logger{InfoFunc: log.add}))
			e.Start()
			t.Cleanup(e.Close)

			err := e.AddScript(newScript("test.js", tc.source))

			r.NoError(t, err)
			r.Equal(t, 1, e.Scripts(), "the second timer is open, the script must not be removed")
			r.Eventually(t, func() bool { return len(log.get()) == 1 }, 3*time.Second, 5*time.Millisecond)
			r.Equal(t, []string{"second timer"}, log.get())
		})
	}
}
