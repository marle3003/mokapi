package parser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

// MaxViolations is the number of violations per level that texts and events contain. The nested reasons
// of one composition can have thousands.
const MaxViolations = 20

type Error struct {
	err error
}

type ErrorList []error

// ErrorDetail is a violated keyword of a schema. Field is the segment of the keyword in the schema pointer,
// empty if the pointer ends at the schema itself.
type ErrorDetail struct {
	Message string
	Field   string
	// Errors are the reasons why a composition like allOf failed.
	Errors ErrorList
	// keyword is set if Field isn't the name of the violated keyword.
	keyword string
}

// locatedError places the errors that were found in a part of the data, or for a part of the schema. It leaves them
// unchanged, Error.Violations puts their positions together.
type locatedError struct {
	// data are the segments of the data path, e.g. the name of a property.
	data []string
	// schema are the segments of the schema pointer, empty if there is none.
	schema string
	// message is put in front of the messages.
	message string
	// propertyName is the name that is validated by propertyNames, the messages have to contain it.
	propertyName string
	err          error
}

// errOfEntry is the error of the entry with this index of allOf, anyOf or oneOf.
func errOfEntry(index int, err error) error {
	return &locatedError{schema: strconv.Itoa(index), err: err}
}

// ErrorAt places a validation error of a part of the data, e.g. a property that was parsed on its own,
// below the segments of its path. Any other error is returned unchanged.
func ErrorAt(err error, segments ...string) error {
	e, ok := err.(*Error)
	if !ok {
		return err
	}
	return &Error{err: &locatedError{data: segments, err: e.err}}
}

// Violation is a rule of the schema that a value doesn't satisfy.
type Violation struct {
	// Path is a JSON Pointer into the validated data, empty for the whole document and nil if the error has no position.
	Path    *string `json:"path,omitempty"`
	Keyword string  `json:"keyword,omitempty"`
	Message string  `json:"message"`
	// Errors are the nested reasons of oneOf, anyOf, allOf and const.
	Errors []Violation `json:"errors,omitempty"`
	// Schema points to the keyword in the schema. Only the validate endpoints of the dashboard API return it.
	Schema string `json:"-"`
}

// position is where an error was found, while the tree of errors is walked.
type position struct {
	path         string
	pointer      string
	message      string
	propertyName string
	// direct is true for an error that a locatedError with a schema pointer holds itself, not through a list.
	// Only then an error that isn't an ErrorDetail gets the pointer and the message of it.
	direct bool
}

var pointerEscaper = strings.NewReplacer("~", "~0", "/", "~1")

func (e *Error) Error() string {
	if e == nil {
		return ""
	}

	violations := e.Violations()
	noun := "errors"
	if len(violations) == 1 {
		noun = "error"
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%d validation %s:", len(violations), noun))
	for _, line := range lines(violations) {
		sb.WriteString("\n\t" + line)
	}
	return sb.String()
}

// Violations returns the violated rules of the schema.
func (e *Error) Violations() []Violation {
	if e == nil {
		return nil
	}
	return violationsFromRoot(e.err)
}

// ViolationsOf returns the violations of a validation error. Any other error is a single entry with only
// its message.
func ViolationsOf(err error) []Violation {
	var e *Error
	if errors.As(err, &e) {
		return e.Violations()
	}
	return []Violation{{Message: err.Error()}}
}

// Unwrap lets callers find the ErrorDetail of a violated keyword with errors.As.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func (e *ErrorList) Error() string {
	return strings.Join(lines(violationsFromRoot(e)), "; ")
}

func (e *ErrorDetail) Error() string {
	return strings.Join(lines(violationsFromRoot(e)), "; ")
}

func (e *locatedError) Error() string {
	return strings.Join(lines(violationsFromRoot(e)), "; ")
}

func (e *locatedError) Unwrap() error {
	return e.err
}

func (e *ErrorDetail) violatedKeyword() string {
	switch {
	case e.keyword != "":
		return e.keyword
	case e.Field == "valid":
		// the schema false has no keyword
		return ""
	default:
		return e.Field
	}
}

func violationsFromRoot(err error) []Violation {
	return violationsAt(err, position{pointer: "#"})
}

func violationsAt(err error, at position) []Violation {
	switch e := err.(type) {
	case *locatedError:
		return violationsAt(e.err, at.enter(e))
	case *ErrorList:
		at.direct = false
		var result []Violation
		for _, item := range *e {
			result = append(result, violationsAt(item, at)...)
		}
		return result
	case *ErrorDetail:
		v := at.violation(e.violatedKeyword(), at.message+e.Message)
		v.Schema = at.pointer
		if e.Field != "" {
			v.Schema += "/" + e.Field
		}
		for _, reason := range e.Errors {
			v.Errors = append(v.Errors, violationsAt(reason, position{path: at.path, pointer: v.Schema})...)
		}
		return []Violation{v}
	default:
		if !at.direct {
			return []Violation{at.violation("", err.Error())}
		}
		v := at.violation("", at.message+err.Error())
		v.Schema = at.pointer
		return []Violation{v}
	}
}

// enter returns the position of the errors that e holds.
func (p position) enter(e *locatedError) position {
	for _, segment := range e.data {
		p.path += "/" + pointerEscaper.Replace(segment)
	}
	if e.schema != "" {
		p.pointer += "/" + e.schema
		p.direct = true
	}
	if e.message != "" {
		p.message += e.message + ": "
	}
	if e.propertyName != "" {
		p.propertyName = e.propertyName
	}
	return p
}

func (p position) violation(keyword, message string) Violation {
	if p.propertyName != "" && !strings.Contains(message, "'"+p.propertyName+"'") {
		message = fmt.Sprintf("property name '%s': %s", p.propertyName, message)
	}
	return Violation{Path: &p.path, Keyword: keyword, Message: message}
}

// lines returns one line per violation, the nested reasons indented below it. A list of more than
// MaxViolations is cut.
func lines(violations []Violation) []string {
	var result []string
	for i, v := range violations {
		if i == MaxViolations {
			result = append(result, fmt.Sprintf("... and %d more", len(violations)-i))
			break
		}
		result = append(result, "- "+v.line())
		for _, line := range lines(v.Errors) {
			result = append(result, "\t"+line)
		}
	}
	return result
}

// line is the text of the violation without its nested reasons. "/" stands for the whole document.
func (v Violation) line() string {
	text := v.Message
	if v.Path != nil {
		path := *v.Path
		if path == "" {
			path = "/"
		}
		text = path + ": " + text
	}
	if v.Keyword != "" {
		text += " (" + v.Keyword + ")"
	}
	return text
}

// Marshal returns all violations of err as JSON, see ViolationsOf.
func Marshal(err error) string {
	return encodeJson(ViolationsOf(err))
}

// encodeJson leaves HTML characters as they are, like the other responses of the API.
func encodeJson(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// violations can always be encoded
	_ = enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}
