package dynamic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// jsonError adds the position in input to an error of decoding it into target.
func jsonError(input []byte, target any, err error) error {
	result := &SourceError{}
	path := ""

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
		if v, found := findJsonValue(input, target, err); found {
			offset = v.start
			path = v.path()
			result.Line, result.Column = position(input, offset)
			result.Column++
		}
	}

	msg, ok := describeJsonError(err, path)
	if !ok {
		msg = err.Error()
	}
	result.Message = msg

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
	// name is the key or the index in parent
	name   string
	parent *jsonContainer
}

type jsonContainer struct {
	closing byte
	name    string
	parent  *jsonContainer
	// size is the number of elements of an array read so far
	size int
}

// path returns the keys and indexes that lead to the value, e.g. files.1, empty for the root.
func (v jsonValue) path() string {
	var names []string
	name := v.name
	for c := v.parent; c != nil; c = c.parent {
		names = append(names, name)
		name = c.name
	}
	slices.Reverse(names)
	return strings.Join(names, ".")
}

// nextName returns the name of the next value in c: key in an object, the index in an array.
func (c *jsonContainer) nextName(key string) string {
	if c == nil {
		return ""
	}
	if c.closing == '}' {
		return key
	}
	c.size++
	return strconv.Itoa(c.size - 1)
}

// findJsonValue returns the value in input that causes err when decoding input into
// target. The offsets of decoding errors can't be used for this: below a custom UnmarshalJSON they
// are relative to a nested value. Instead input is cut off behind each value, and the first cut
// that fails with the same error names the value.
func findJsonValue(input []byte, target any, err error) (jsonValue, bool) {
	t := reflect.TypeOf(target)
	if t == nil || t.Kind() != reflect.Pointer {
		return jsonValue{}, false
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
		return jsonValue{}, false
	}
	return values[i], true
}

func jsonValues(input []byte) []jsonValue {
	d := json.NewDecoder(bytes.NewReader(input))
	var values []jsonValue
	var open *jsonContainer
	isKey := false
	key := ""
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
			parent, name := open, open.nextName(key)
			open = &jsonContainer{closing: closing, name: name, parent: parent}
			values = append(values, jsonValue{start: start, cut: int(d.InputOffset()), open: open, name: name, parent: parent})
		case token == json.Delim('}') || token == json.Delim(']'):
			open = open.parent
		case isKey:
			key = token.(string)
			isKey = false
			continue
		default:
			values = append(values, jsonValue{start: start, cut: int(d.InputOffset()), open: open, name: open.nextName(key), parent: open})
		}

		if open == nil {
			return values
		}
		// in an object, a key follows the start of the object and each value
		isKey = open.closing == '}'
	}
}
