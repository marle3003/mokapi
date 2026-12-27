package engine_test

import (
	"io"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/runtimetest"
	"testing"

	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

func TestLuaJob_LogsToItsRun(t *testing.T) {
	logrus.SetOutput(io.Discard)

	app := runtimetest.NewApp()
	app.Monitor.JobCounter = &metrics.Counter{}
	var job func()
	scheduler := &enginetest.Scheduler{
		EveryFunc: func(every string, handler func(), opt common.JobOptions) (engine.Job, error) {
			job = handler
			return nil, nil
		},
	}
	e := enginetest.NewEngine(engine.WithScheduler(scheduler), engine.WithApp(app))
	t.Cleanup(e.Close)
	r.NoError(t, e.AddScript(newScript("test.lua", `
		local mokapi = require "mokapi"
		local log = require "log"
		mokapi.every("1m", function()
			log.info("from the job")
			log.warn("careful")
		end)
	`)))

	job()

	runs := app.Events.GetEvents(events.NewTraits().WithNamespace("job"))
	r.Len(t, runs, 1)
	r.Equal(t, []common.Log{
		{Level: "log", Message: "from the job"},
		{Level: "warn", Message: "careful"},
	}, runs[0].Data.(*common.JobExecution).Logs)
}
