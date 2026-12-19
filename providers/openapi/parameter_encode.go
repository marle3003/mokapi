package openapi

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// encodeQuery serializes the value of a query parameter the way the server side parses it
// (parseQuery). The returned values are keyed by query name: an exploded object or deepObject
// uses the property names instead of the parameter name.
func encodeQuery(param *Parameter, value any) (url.Values, error) {
	param = withDefaultStyle(param)
	values := url.Values{}

	switch v := value.(type) {
	case []any:
		if param.IsExplode() {
			return values, addScalars(values, param.Name, v)
		}
		s, err := joinScalars(v, queryDelimiter(param.Style))
		if err != nil {
			return nil, err
		}
		values.Set(param.Name, s)
	case map[string]any:
		return encodeQueryObject(param, v)
	default:
		s, err := encodeScalar(v)
		if err != nil {
			return nil, err
		}
		values.Set(param.Name, s)
	}
	return values, nil
}

func encodeQueryObject(param *Parameter, obj map[string]any) (url.Values, error) {
	values := url.Values{}
	switch {
	case param.Style == "deepObject" && param.IsExplode():
		for _, key := range sortedKeys(obj) {
			name := fmt.Sprintf("%s[%s]", param.Name, key)
			if items, ok := obj[key].([]any); ok {
				if err := addScalars(values, name, items); err != nil {
					return nil, err
				}
				continue
			}
			s, err := encodeScalar(obj[key])
			if err != nil {
				return nil, err
			}
			values.Set(name, s)
		}
	case param.Style == "form" && param.IsExplode():
		for _, key := range sortedKeys(obj) {
			s, err := encodeScalar(obj[key])
			if err != nil {
				return nil, err
			}
			values.Set(key, s)
		}
	case param.Style == "form":
		s, err := joinKeyValues(obj)
		if err != nil {
			return nil, err
		}
		values.Set(param.Name, s)
	default:
		return nil, fmt.Errorf("unsupported style '%v', explode '%v' for an object", param.Style, param.IsExplode())
	}
	return values, nil
}

// encodeCookie serializes the value of a cookie parameter the way the server side parses it
// (parseCookie). The result is the cookie value without the name.
func encodeCookie(param *Parameter, value any) (string, error) {
	switch v := value.(type) {
	case []any:
		return joinScalars(v, ",")
	case map[string]any:
		if withDefaultStyle(param).IsExplode() {
			return joinProperties(v)
		}
		return joinKeyValues(v)
	default:
		return encodeScalar(v)
	}
}

func withDefaultStyle(param *Parameter) *Parameter {
	p := *param
	p.SetDefaultStyle()
	return &p
}

func queryDelimiter(style string) string {
	switch style {
	case "spaceDelimited":
		return " "
	case "pipeDelimited":
		return "|"
	default:
		return ","
	}
}

// addScalars adds every item as its own value of name.
func addScalars(values url.Values, name string, items []any) error {
	for _, item := range items {
		s, err := encodeScalar(item)
		if err != nil {
			return err
		}
		values.Add(name, s)
	}
	return nil
}

func joinScalars(items []any, delimiter string) (string, error) {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		s, err := encodeScalar(item)
		if err != nil {
			return "", err
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, delimiter), nil
}

// joinKeyValues returns "key,value,key,value", the non-exploded form of an object.
func joinKeyValues(obj map[string]any) (string, error) {
	var parts []string
	for _, key := range sortedKeys(obj) {
		s, err := encodeScalar(obj[key])
		if err != nil {
			return "", err
		}
		parts = append(parts, key, s)
	}
	return strings.Join(parts, ","), nil
}

// joinProperties returns "key=value,key=value", the exploded form of an object.
func joinProperties(obj map[string]any) (string, error) {
	var parts []string
	for _, key := range sortedKeys(obj) {
		s, err := encodeScalar(obj[key])
		if err != nil {
			return "", err
		}
		parts = append(parts, key+"="+s)
	}
	return strings.Join(parts, ","), nil
}

func encodeScalar(v any) (string, error) {
	switch v.(type) {
	case []any, map[string]any:
		return "", fmt.Errorf("nested arrays and objects are not supported")
	}
	return fmt.Sprintf("%v", v), nil
}

func sortedKeys(obj map[string]any) []string {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
