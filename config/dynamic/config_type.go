package dynamic

import (
	"bytes"
	"reflect"
	"slices"
)

// IsRegisteredType reports whether data is the object of a type added with Register.
func IsRegisteredType(data any) bool {
	t := reflect.TypeOf(data)
	if t == nil || t.Kind() != reflect.Pointer {
		return false
	}

	configTypesMu.RLock()
	defer configTypesMu.RUnlock()

	return slices.ContainsFunc(configTypes, func(ct *configType) bool { return ct.configType == t.Elem() })
}

// LooksLikeSpec reports whether text has a header of a registered type as top-level key in YAML or
// JSON. It also works for text that can't be parsed.
func LooksLikeSpec(text []byte) bool {
	headers := registeredHeaders()
	text = bytes.TrimPrefix(text, byteOrderMark)
	if startsLikeJson(text) {
		return hasJsonKey(text, headers)
	}
	return hasYamlKey(text, headers)
}

var byteOrderMark = []byte("\ufeff")

func registeredHeaders() map[string]bool {
	configTypesMu.RLock()
	defer configTypesMu.RUnlock()

	headers := map[string]bool{}
	for _, ct := range configTypes {
		headers[ct.header] = true
	}
	return headers
}

// startsLikeJson reports whether the first content of text opens a JSON object. A YAML file that
// starts with a template expression ("{{") is not meant.
func startsLikeJson(text []byte) bool {
	text = bytes.TrimPrefix(text, byteOrderMark)
	for {
		text = bytes.TrimSpace(text)
		if n := commentLength(text); n > 0 {
			text = text[n:]
			continue
		}
		return len(text) > 0 && text[0] == '{' && !bytes.HasPrefix(text, []byte("{{"))
	}
}

// commentLength is the length of the comment that text starts with, as allowed e.g. in tsconfig.json.
func commentLength(text []byte) int {
	var end string
	switch {
	case bytes.HasPrefix(text, []byte("//")):
		end = "\n"
	case bytes.HasPrefix(text, []byte("/*")):
		end = "*/"
	default:
		return 0
	}
	if i := bytes.Index(text[2:], []byte(end)); i >= 0 {
		return 2 + i + len(end)
	}
	return len(text)
}

func hasJsonKey(text []byte, headers map[string]bool) bool {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case '/':
			if n := commentLength(text[i:]); n > 0 {
				i += n - 1
			}
		case '"':
			start := i + 1
			// a string can't span lines, so an unterminated one ends with its line
			for i++; i < len(text) && text[i] != '"' && text[i] != '\n'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			if depth == 1 && i < len(text) && headers[string(text[start:i])] &&
				bytes.HasPrefix(bytes.TrimSpace(text[i+1:]), []byte(":")) {
				return true
			}
		}
	}
	return false
}

// hasYamlKey looks for a key at the start of a line: block scalars and nested values are indented.
func hasYamlKey(text []byte, headers map[string]bool) bool {
	isCodeBlock := false
	for line := range bytes.Lines(text) {
		// "```" can't start a YAML line, it is a code block of e.g. a README
		if bytes.HasPrefix(line, []byte("```")) {
			isCodeBlock = !isCodeBlock
			continue
		}
		if isCodeBlock {
			continue
		}

		key, value, found := bytes.Cut(line, []byte(":"))
		if !found || len(value) > 0 && len(bytes.TrimLeft(value[:1], " \t\r\n")) > 0 {
			continue
		}
		key = bytes.TrimRight(key, " \t")
		if len(key) > 1 && (key[0] == '"' || key[0] == '\'') && key[len(key)-1] == key[0] {
			key = key[1 : len(key)-1]
		}
		if headers[string(key)] {
			return true
		}
	}
	return false
}
