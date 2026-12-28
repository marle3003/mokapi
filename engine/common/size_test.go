package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAction_Size(t *testing.T) {
	a := &Action{
		Tags:       map[string]string{"name": "foo"},
		Parameters: []string{"{}", "abc"},
		Logs:       []Log{{Level: "info", Message: "hello"}, {Level: "warn", Message: "x"}},
		Error:      &Error{Message: "failed"},
	}
	// tag 7, parameters 5, logs 4+5+4+1, error 6
	require.Equal(t, 7+5+14+6, a.Size())
}

func TestAction_SizeOfEmptyAction(t *testing.T) {
	require.Equal(t, 0, (&Action{}).Size())
}

func TestActionsSize(t *testing.T) {
	require.Equal(t, 0, ActionsSize(nil))
	require.Equal(t, 6+3, ActionsSize([]*Action{
		{Error: &Error{Message: "failed"}},
		{Parameters: []string{"abc"}},
	}))
}

func TestJobExecution_Size(t *testing.T) {
	e := &JobExecution{
		Schedule: "@every 1m",
		Tags:     map[string]string{"name": "foo"},
		Logs:     []Log{{Level: "info", Message: "hello"}},
		Error:    &Error{Message: "failed"},
	}
	// schedule 9, tag 7, log 9, error 6
	require.Equal(t, 9+7+9+6, e.Size())
}
