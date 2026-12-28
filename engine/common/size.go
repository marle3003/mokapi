package common

import "mokapi/runtime/events"

// Size is the estimate of the bytes the action keeps. Handlers finish before an action is
// recorded, so it is not written to afterwards.
func (a *Action) Size() int {
	n := events.SizeOf(a.Tags) + events.SizeOf(a.Parameters) + logsSize(a.Logs)
	if a.Error != nil {
		n += len(a.Error.Message)
	}
	return n
}

// ActionsSize is the estimate of the bytes of the actions of an event.
func ActionsSize(actions []*Action) int {
	n := 0
	for _, a := range actions {
		n += a.Size()
	}
	return n
}

// Size is the estimate of the bytes of a run. The run is recorded when it has finished.
func (e *JobExecution) Size() int {
	n := len(e.Schedule) + events.SizeOf(e.Tags) + logsSize(e.Logs)
	if e.Error != nil {
		n += len(e.Error.Message)
	}
	return n
}

func logsSize(logs []Log) int {
	n := 0
	for _, l := range logs {
		n += len(l.Level) + len(l.Message)
	}
	return n
}
