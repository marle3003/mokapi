package events

import "mokapi/schema/json/parser"

// ValidationError is a violation as an event keeps it, see parser.Violation.
type ValidationError struct {
	// Location names the checked part, e.g. "request.body". Nested reasons have none.
	Location string            `json:"location,omitempty"`
	Path     *string           `json:"path,omitempty"`
	Keyword  string            `json:"keyword,omitempty"`
	Message  string            `json:"message"`
	Errors   []ValidationError `json:"errors,omitempty"`
	// ErrorCount is the number of nested reasons, only set if Errors was cut
	ErrorCount int `json:"errorCount,omitempty"`
}

// Validation are the violations of an event. An event keeps the first parser.MaxViolations of them,
// and of the nested reasons of each one.
type Validation struct {
	ValidationErrors []ValidationError `json:"validationErrors,omitempty"`
	// ValidationErrorCount is the number of violations, only set if ValidationErrors was cut
	ValidationErrorCount int `json:"validationErrorCount,omitempty"`
}

// LocatedError is the error of the check of one part, e.g. of a parameter or of the body.
type LocatedError struct {
	Location string
	Err      error
}

// NewValidation returns the violations of the errors, the limit applies to all of them together.
func NewValidation(errs ...LocatedError) Validation {
	var result Validation
	total := 0
	for _, e := range errs {
		violations := parser.ViolationsOf(e.Err)
		total += len(violations)
		for _, v := range firstViolations(violations, parser.MaxViolations-len(result.ValidationErrors)) {
			entry := newValidationError(v)
			entry.Location = e.Location
			result.ValidationErrors = append(result.ValidationErrors, entry)
		}
	}
	if total > parser.MaxViolations {
		result.ValidationErrorCount = total
	}
	return result
}

func newValidationError(v parser.Violation) ValidationError {
	result := ValidationError{Path: v.Path, Keyword: v.Keyword, Message: v.Message}
	for _, reason := range firstViolations(v.Errors, parser.MaxViolations) {
		result.Errors = append(result.Errors, newValidationError(reason))
	}
	if len(v.Errors) > parser.MaxViolations {
		result.ErrorCount = len(v.Errors)
	}
	return result
}

func firstViolations(violations []parser.Violation, n int) []parser.Violation {
	return violations[:min(n, len(violations))]
}

// ValidationSize is the estimate of the bytes of the violations, see EventData.Size.
func (v Validation) ValidationSize() int {
	n := 0
	for _, e := range v.ValidationErrors {
		n += e.Size()
	}
	return n
}

// Size is the estimate of the bytes of the violation and its nested reasons.
func (e ValidationError) Size() int {
	n := len(e.Location) + len(e.Keyword) + len(e.Message)
	if e.Path != nil {
		n += len(*e.Path)
	}
	for _, reason := range e.Errors {
		n += reason.Size()
	}
	return n
}
