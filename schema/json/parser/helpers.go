package parser

import (
	"fmt"
	"mokapi/sortedmap"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

func ToString(i interface{}) string {
	var sb strings.Builder
	switch o := i.(type) {
	case []interface{}:
		sb.WriteRune('[')
		for i, v := range o {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(ToString(v))
		}
		sb.WriteRune(']')
	case map[string]interface{}:
		// order object by property names to avoid random output
		keys := make([]string, 0, len(o))
		for k := range o {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		sb.WriteRune('{')
		for _, key := range keys {
			val := o[key]
			if sb.Len() > 1 {
				sb.WriteString(", ")
			}
			sb.WriteString(fmt.Sprintf("%v: %v", key, ToString(val)))
		}
		sb.WriteRune('}')
	case string, int, int32, int64, float32, float64, bool:
		sb.WriteString(fmt.Sprintf("%v", o))
	case *sortedmap.LinkedHashMap[string, interface{}]:
		return o.String()
	default:
		if i == nil {
			return "null"
		}
		v := reflect.ValueOf(i)
		if v.Kind() == reflect.Ptr {
			v = v.Elem()
		}
		if !v.IsValid() {
			return "null"
		}
		t := v.Type()
		switch v.Kind() {
		case reflect.Slice:
			sb.WriteRune('[')
			for i := 0; i < v.Len(); i++ {
				if i > 0 {
					sb.WriteString(", ")
				}
				sb.WriteString(ToString(v.Index(i).Interface()))
			}
			sb.WriteRune(']')
		case reflect.Struct:
			fields := strings.Builder{}
			exportedFields := 0
			for i := 0; i < t.NumField(); i++ {
				if i > 0 {
					fields.WriteString(", ")
				}
				name := t.Field(i).Name
				if unicode.IsUpper(rune(name[0])) {
					exportedFields++
					fv := v.Field(i).Interface()
					fields.WriteString(fmt.Sprintf("%v: %v", firstLetterToLower(name), fv))
				}
			}
			if exportedFields == 0 {
				sb.WriteString(fmt.Sprintf("%v", i))
			} else {
				sb.WriteString(fmt.Sprintf("{%s}", fields.String()))
			}
		default:
			log.Errorf("JSON schema to string: unsupported type: %v", v.Kind())
		}
	}
	return sb.String()
}

// compare reports whether two values are the same as JSON values. An object can be a map or a LinkedHashMap, a value
// can have both at different levels. 1 is the same as 1.0: a number is an int in YAML and in a script, and a float in JSON.
func compare(a, b interface{}) bool {
	a, b = toMap(a), toMap(b)
	av := reflect.ValueOf(a)
	bv := reflect.ValueOf(b)

	if av.Kind() != bv.Kind() {
		return isNumber(av) && isNumber(bv) && toFloat(av) == toFloat(bv)
	}

	switch av.Kind() {
	case reflect.Slice:
		return compareSlice(av, bv)
	case reflect.Map:
		return compareMap(av, bv)
	default:
		return a == b
	}
}

func isNumber(v reflect.Value) bool {
	return v.IsValid() && (v.CanInt() || v.CanFloat())
}

func toFloat(v reflect.Value) float64 {
	if v.CanInt() {
		return float64(v.Int())
	}
	return v.Float()
}

func toMap(v interface{}) interface{} {
	if m, ok := v.(*sortedmap.LinkedHashMap[string, interface{}]); ok {
		return m.Map()
	}
	return v
}

func compareSlice(a, b reflect.Value) bool {
	if a.Len() != b.Len() {
		return false
	}
	for i := 0; i < a.Len(); i++ {
		if !compare(a.Index(i).Interface(), b.Index(i).Interface()) {
			return false
		}
	}
	return true
}

func compareMap(a, b reflect.Value) bool {
	if a.Len() != b.Len() || a.Type().Key() != b.Type().Key() {
		return false
	}
	for _, k := range a.MapKeys() {
		av := a.MapIndex(k)
		bv := b.MapIndex(k)
		if !bv.IsValid() || !compare(av.Interface(), bv.Interface()) {
			return false
		}
	}

	return true
}

func toType(i interface{}) string {
	if i == nil {
		return "null"
	}

	v := reflect.ValueOf(i)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			b := v.Bytes()
			if utf8.Valid(b) {
				return "string"
			}
			return "bytes"
		}
		return "array"
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Int, reflect.Int32, reflect.Int64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	default:
		log.Errorf("unable to resolve JSON type from value %v kind %v", ToString(i), v.Kind())
		return fmt.Sprintf("%T", i)
	}
}

func firstLetterToLower(s string) string {

	if len(s) == 0 {
		return s
	}

	r := []rune(s)
	r[0] = unicode.ToLower(r[0])

	return string(r)
}
