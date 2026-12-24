package common_test

import (
	"mokapi/engine/common"
	"mokapi/runtime/events"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandlerFailure(t *testing.T) {
	failed := func(message string) *common.Action {
		return &common.Action{Error: &common.Error{Message: message}}
	}

	testcases := []struct {
		name     string
		actions  []*common.Action
		expected *events.Failure
	}{
		{name: "no handler"},
		{
			name:    "a handler that only logs an error",
			actions: []*common.Action{{Logs: []common.Log{{Level: "error", Message: "foo"}}}},
		},
		{
			name:     "the first of several failed handlers",
			actions:  []*common.Action{{}, failed("first"), failed("second")},
			expected: &events.Failure{Status: "Script error", Reason: "first"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, common.HandlerFailure(tc.actions))
		})
	}
}

func TestJobExecution_Failure(t *testing.T) {
	testcases := []struct {
		name     string
		job      *common.JobExecution
		expected *events.Failure
	}{
		{name: "success", job: &common.JobExecution{}},
		{
			name: "a warning is no failure",
			job:  &common.JobExecution{Logs: []common.Log{{Level: "warn", Message: "slow"}}},
		},
		{
			name: "the error of the run wins over an error log",
			job: &common.JobExecution{
				Error: &common.Error{Message: "TypeError: x is undefined"},
				Logs:  []common.Log{{Level: "error", Message: "logged"}},
			},
			expected: &events.Failure{Status: "Error", Reason: "TypeError: x is undefined"},
		},
		{
			name: "the first error log",
			job: &common.JobExecution{Logs: []common.Log{
				{Level: "warn", Message: "slow"},
				{Level: "error", Message: "first"},
				{Level: "error", Message: "second"},
			}},
			expected: &events.Failure{Status: "Error", Reason: "first"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, tc.job.Failure())
		})
	}
}
