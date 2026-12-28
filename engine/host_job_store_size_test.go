package engine

import (
	"mokapi/config/static"
	"mokapi/engine/common"
	mokapiruntime "mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"testing"

	r "github.com/stretchr/testify/require"
)

// TestScriptHost_JobStoreSize checks that the runs of a job are limited by the default entry of
// event.store, with the same rule as the event stores of the APIs.
func TestScriptHost_JobStoreSize(t *testing.T) {
	testcases := []struct {
		name     string
		store    map[string]static.Store
		expected int
	}{
		{"default with size", map[string]static.Store{"default": {Size: 3}}, 3},
		{"default with only streamSize", map[string]static.Store{"default": {StreamSize: 50}}, 100},
		{"default with negative size", map[string]static.Store{"default": {Size: -1}}, 100},
		{"default with size 0", map[string]static.Store{"default": {Size: 0}}, 100},
		{"no entries", nil, 100},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			scheduler := &stubScheduler{}
			sm := events.NewStoreManager(nil)
			sh := newTestHost(map[int]*jobEntry{})
			sh.sm = sm
			sh.engine = &Engine{
				scheduler: scheduler,
				app:       &mokapiruntime.App{Monitor: monitor.New()},
				cfgEvent:  static.Event{Store: tc.store},
			}
			_, err := sh.Every("1m", func(string, func(level, message string)) {}, common.JobOptions{})
			r.NoError(t, err)

			for range tc.expected + 3 {
				scheduler.registered[0]()
			}

			runs := sm.GetEvents(events.NewTraits().WithNamespace("job").With("jobId", sh.listJobs()[0].Id))
			r.Len(t, runs, tc.expected)
		})
	}
}
