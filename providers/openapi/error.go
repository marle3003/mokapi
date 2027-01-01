package openapi

import (
	"fmt"
	"mokapi/runtime/events"
	"net/http"
)

type HttpError struct {
	StatusCode int
	Header     http.Header
	Message    string

	Traits events.Traits
	// Validation are the violations for the event of the request, Message only has their text
	events.Validation
	// Trace is the trace of the request up to the failing step, for errors that happen before
	// the request has a log.
	Trace []TraceStep

	record func(err *HttpError)
	// invalidRequest marks a request that does not match the specification. It is the client's
	// fault, so it is logged at INFO although it answers 500.
	invalidRequest bool
}

func (h *HttpError) Error() string {
	return h.Message
}

func newHttpErrorf(status int, format string, args ...interface{}) *HttpError {
	return &HttpError{
		StatusCode: status,
		Message:    fmt.Sprintf(format, args...),
	}
}

func newMethodNotAllowedErrorf(methods []string, format string, args ...interface{}) *HttpError {
	return &HttpError{
		StatusCode: http.StatusMethodNotAllowed,
		Header: http.Header{
			"Allow": methods,
		},
		Message: fmt.Sprintf(format, args...),
	}
}

// newInvalidRequestError answers 500, not 400 or 415, so that Mokapi's own error never
// collides with a 4xx response defined in the specification.
func newInvalidRequestError(err error) *HttpError {
	return newInvalidRequestErrorf("%s", err.Error())
}

func newInvalidRequestErrorf(format string, args ...interface{}) *HttpError {
	e := newHttpErrorf(http.StatusInternalServerError, format, args...)
	e.invalidRequest = true
	return e
}

// WithValidation sets the violations of the checks that failed.
func (h *HttpError) WithValidation(errs ...events.LocatedError) *HttpError {
	h.Validation = events.NewValidation(errs...)
	return h
}

func (h *HttpError) WithTraits(t events.Traits) *HttpError {
	h.Traits = t
	return h
}

func (h *HttpError) WithTrace(steps ...TraceStep) *HttpError {
	h.Trace = steps
	return h
}

func (h *HttpError) WithRecorder(r func(err *HttpError)) *HttpError {
	h.record = r
	return h
}

func (h *HttpError) Record() {
	if h.record != nil {
		h.record(h)
	}
}
