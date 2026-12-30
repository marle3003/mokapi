package dynamic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SourceError is an error at a position of the source of a file. Error returns the text of Err.
type SourceError struct {
	// Path is the path of the file as ConfigInfo.Path returns it. Empty means the file whose
	// loading returned the error.
	Path string
	// Line and Column are 1-based, 0 if unknown.
	Line   int
	Column int
	// Message describes the error without the position and without the name of the file.
	Message string
	Err     error
}

func (e *SourceError) Error() string {
	return e.Err.Error()
}

func (e *SourceError) Unwrap() error {
	return e.Err
}

// DescribeError turns the error of loading the file described by info into the message and the
// line to show for this file. The message has no position and doesn't name the file itself, it has
// one line per error. The line is 0 if it is unknown or if the error is in another file.
func DescribeError(err error, info ConfigInfo) (message string, line int) {
	message = err.Error()

	var se *SourceError
	isSource := errors.As(err, &se)
	if isSource {
		message = strings.Replace(message, se.Error(), se.Message, 1)
	}

	isOwnFile := isSource && se.Path == ""
	for i := &info; i != nil; i = i.Inner() {
		path := i.Path()
		// added by Parse for errors of the parser hook
		message = strings.TrimPrefix(message, fmt.Sprintf("parsing file %v: ", path))
		isOwnFile = isOwnFile || (isSource && se.Path == path)
	}
	if isOwnFile {
		line = se.Line
	}

	return message, line
}

var (
	yamlErrorPattern    = regexp.MustCompile(`^yaml: (?:line (\d+): )?(.*)$`)
	yamlTypeLinePattern = regexp.MustCompile(`^line (\d+): `)
	// yamlParserProblems are the errors of the parser of yaml.v3, unlike those of its scanner.
	// For them yaml.v3 reports the line counted from 0, and no line for the first one.
	yamlParserProblems = []string{
		"did not find expected <stream-start>",
		"did not find expected <document start>",
		"did not find expected node content",
		"did not find expected '-' indicator",
		"did not find expected key",
		"did not find expected ',' or ']'",
		"did not find expected ',' or '}'",
		"found undefined tag handle",
		"found duplicate %YAML directive",
		"found duplicate %TAG directive",
		"found incompatible YAML document",
	}
)

// yamlError adds the position to an error of yaml.v3, which only has it in its text.
// Other errors, e.g. of a custom UnmarshalYAML, are returned unchanged.
func yamlError(err error) error {
	var te *yaml.TypeError
	if errors.As(err, &te) {
		result := &SourceError{Err: err}
		messages := make([]string, 0, len(te.Errors))
		for _, e := range te.Errors {
			if m := yamlTypeLinePattern.FindStringSubmatch(e); m != nil {
				if result.Line == 0 {
					result.Line, _ = strconv.Atoi(m[1])
				}
				e = e[len(m[0]):]
			}
			messages = append(messages, e)
		}
		result.Message = strings.Replace(err.Error(), te.Error(), strings.Join(messages, "\n"), 1)
		return result
	}

	m := yamlErrorPattern.FindStringSubmatch(err.Error())
	if m == nil {
		return err
	}
	line, _ := strconv.Atoi(m[1])
	if slices.Contains(yamlParserProblems, m[2]) {
		line++
	}
	return &SourceError{Line: line, Message: m[2], Err: err}
}

type SchemaError struct {
	Message error
	Field   string
}

// FormatError turns an error of decoding JSON into a readable one.
func FormatError(err error) error {
	msg, ok := describeJsonError(err, "")
	if !ok {
		return err
	}
	return errors.New(msg)
}

// describeJsonError returns the text of an error of decoding JSON without position.
// path is the one of the invalid value in the document, empty if unknown.
func describeJsonError(err error, path string) (msg string, ok bool) {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		// te.Field is relative to a nested value below a custom UnmarshalJSON, has no array
		// index and can be the name of the Go field
		if path == "" {
			path = te.Field
		}
		if path == "" {
			return fmt.Sprintf("expected %s but received %s", ToTypeName(te.Type), te.Value), true
		}
		return fmt.Sprintf("field '%s' expected type %s, but got %s", path, ToTypeName(te.Type), te.Value), true
	}
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return se.Error(), true
	}
	var e *SchemaError
	if errors.As(err, &e) {
		return e.Error(), true
	}
	return "", false
}

func (e *SchemaError) Error() string {
	path, msg := e.flatten()
	if path == "" {
		return msg
	}
	return fmt.Sprintf("schema error at field '%s': %s", path, msg)
}

func (e *SchemaError) flatten() (path string, msg string) {
	var se *SchemaError
	if errors.As(e.Message, &se) {
		subPath, subMsg := se.flatten()
		return joinPath(e.Field, subPath), subMsg
	}
	return e.Field, e.Message.Error()
}

func joinPath(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	case strings.HasPrefix(b, "["):
		return a + b // "type" + "[0]" -> "type[0]"
	default:
		return a + "." + b // "properties" + "age" -> "properties.age"
	}
}

func (e *SchemaError) Unwrap() error {
	return e.Message
}

// position returns the 1-based line of the byte at offset and the number of bytes before it in that line.
func position(input []byte, offset int) (line, column int) {
	before := input[:offset]
	line = 1 + bytes.Count(before, []byte("\n"))
	column = len(before) - 1 - bytes.LastIndexByte(before, '\n')
	return line, column
}

// ToTypeName returns the JSON name of a Go type. The type of a nil value is nil, its name is null.
func ToTypeName(v reflect.Type) string {
	if v == nil {
		return "null"
	}
	switch v.Kind() {
	case reflect.Slice:
		return "array"
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Float64:
		return "number"
	case reflect.Int64, reflect.Int:
		return "integer"
	case reflect.Bool:
		return "boolean"
	default:
		return v.Kind().String()
	}
}
