package dynamic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
)

// jsonError adds the position in input to an error of decoding it into target.
func jsonError(input []byte, target any, err error) error {
	msg, ok := describeJsonError(err)
	if !ok {
		msg = err.Error()
	}
	result := &SourceError{Message: msg}

	// offset is the one of the error in input, -1 if unknown
	offset := -1
	var syntaxErr *json.SyntaxError
	switch {
	case errors.Is(err, errUnexpectedEnd):
		if text := bytes.TrimSpace(input); len(text) > 0 {
			result.Line, _ = position(input, bytes.LastIndex(input, text)+len(text)-1)
		}
	case errors.As(err, &syntaxErr):
		// a nested decoder reports the end of its own input, which isn't a position in this one
		if o := int(syntaxErr.Offset); syntaxErr.Error() != errUnexpectedEnd.Error() && o > 0 && o <= len(input) {
			offset = o
			// the offset is behind the invalid character, which can be a line break
			result.Line, result.Column = position(input, offset-1)
			result.Column++
		}
	default:
		if start, found := findJsonValue(input, target, err); found {
			offset = start
			result.Line, result.Column = position(input, offset)
			result.Column++
		}
	}

	if ok && offset >= 0 {
		line, column := position(input, offset)
		msg += fmt.Sprintf(" at line %d, column %d", line, column)
	}
	result.Err = errors.New(msg)
	return result
}

// jsonValue is a place where a valid JSON document can be cut off behind a value has started.
type jsonValue struct {
	start, cut int
	// open are the objects and arrays that have to be closed behind the cut
	open *jsonContainer
}

type jsonContainer struct {
	closing byte
	parent  *jsonContainer
}

// findJsonValue returns the offset of the value in input that causes err when decoding input into
// target. The offsets of decoding errors can't be used for this: below a custom UnmarshalJSON they
// are relative to a nested value. Instead input is cut off behind each value, and the first cut
// that fails with the same error names the value.
func findJsonValue(input []byte, target any, err error) (int, bool) {
	t := reflect.TypeOf(target)
	if t == nil || t.Kind() != reflect.Pointer {
		return 0, false
	}
	message := err.Error()
	values := jsonValues(input)

	failsAt := func(i int) bool {
		v := values[i]
		doc := bytes.Clone(input[:v.cut])
		for c := v.open; c != nil; c = c.parent {
			doc = append(doc, c.closing)
		}
		err := UnmarshalJSON(doc, reflect.New(t.Elem()).Interface())
		return err != nil && err.Error() == message
	}

	i := sort.Search(len(values), failsAt)
	if i == len(values) || !failsAt(i) {
		return 0, false
	}
	return values[i].start, true
}

func jsonValues(input []byte) []jsonValue {
	d := json.NewDecoder(bytes.NewReader(input))
	var values []jsonValue
	var open *jsonContainer
	isKey := false
	for {
		start := int(d.InputOffset())
		token, err := d.Token()
		if err != nil {
			return values
		}
		start += int(nextTokenIndex(input[start:]))

		switch {
		case token == json.Delim('{') || token == json.Delim('['):
			closing := byte('}')
			if token == json.Delim('[') {
				closing = ']'
			}
			open = &jsonContainer{closing: closing, parent: open}
			values = append(values, jsonValue{start: start, cut: int(d.InputOffset()), open: open})
		case token == json.Delim('}') || token == json.Delim(']'):
			open = open.parent
		case isKey:
			isKey = false
			continue
		default:
			values = append(values, jsonValue{start: start, cut: int(d.InputOffset()), open: open})
		}

		if open == nil {
			return values
		}
		// in an object, a key follows the start of the object and each value
		isKey = open.closing == '}'
	}
}
