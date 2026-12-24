package common

import "mokapi/runtime/events"

// HandlerFailure returns the failure of an event whose handler failed, also if the client got a
// normal response. The reason is the error of the first failed action. It is nil if none failed.
func HandlerFailure(actions []*Action) *events.Failure {
	for _, a := range actions {
		if a.Error != nil {
			return &events.Failure{Status: "Script error", Reason: a.Error.Message}
		}
	}
	return nil
}

// Failure returns why the run failed, nil if its status is not an error.
func (e *JobExecution) Failure() *events.Failure {
	if e.Status() != JobStatusError {
		return nil
	}
	return &events.Failure{Status: "Error", Reason: e.errorMessage()}
}

// errorMessage is the error of the run, otherwise the message of its first error log.
func (e *JobExecution) errorMessage() string {
	if e.Error != nil {
		return e.Error.Message
	}
	for _, l := range e.Logs {
		if l.Level == "error" {
			return l.Message
		}
	}
	return ""
}
