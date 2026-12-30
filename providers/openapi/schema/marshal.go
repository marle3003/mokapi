package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/media"
	"mokapi/schema/encoding"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/sortedmap"
	"reflect"
	"slices"
	"strings"
)

func (s *Schema) Marshal(i interface{}, contentType media.ContentType) ([]byte, error) {
	if contentType.IsXml() {
		p := parser.Parser{ConvertStringToNumber: true, ConvertToSortedMap: true, ValidateAdditionalProperties: false}
		i, err := p.ParseWith(i, ConvertToJsonSchema(s))
		if err == nil {
			var b []byte
			b, err = marshalXml(i, s)
			if err == nil {
				return b, nil
			}
		}

		return nil, err
	}

	e := encoding.NewEncoder(ConvertToJsonSchema(s))
	return e.Write(i, contentType)
}

func (s *Schema) MarshalJSON() ([]byte, error) {
	e := Encoder{visited: map[any]bool{}}
	return e.ToJSON(s)
}

func (s *Schema) MarshalYAML() (interface{}, error) {
	e := Encoder{visited: map[any]bool{}}
	return e.ToYAML(s)
}

type Encoder struct {
	KeepRef bool

	visited map[any]bool
}

func (e *Encoder) ToYAML(s *Schema) (any, error) {
	if s == nil {
		return nil, nil
	}
	if s.Boolean != nil {
		return s.Boolean, nil
	}
	// check circular reference
	if e.hasVisited(s) {
		m := map[string]string{
			"description": "circular reference",
		}
		if s.Ref != "" {
			m["$ref"] = s.Ref
		}
		return m, nil
	}
	e.visited[identity(s)] = true
	defer delete(e.visited, identity(s))

	result := &sortedmap.LinkedHashMap[string, any]{}
	v := reflect.ValueOf(s).Elem()
	t := v.Type()
	var err error
	for i := 0; i < v.NumField(); i++ {
		ft := t.Field(i)
		if !ft.IsExported() {
			continue
		}
		f := v.FieldByName(ft.Name)
		if isEmptyValue(f) || isHidden(ft, "yaml") {
			continue
		}
		fv := f.Interface()
		var fieldValue any
		switch val := fv.(type) {
		case schema.Types:
			switch len(val) {
			case 0:
				continue
			case 1:
				fieldValue = val[0]
			default:
				fieldValue = val
			}
		case *Schemas:
			m := map[string]any{}
			for it := val.Iter(); it.Next(); {
				m[it.Key()], err = e.ToYAML(it.Value())
				if err != nil {
					return nil, err
				}
			}
			fieldValue = m
		case *Schema:
			fieldValue, err = e.ToYAML(val)
		case []*Schema:
			list := make([]any, len(val))
			for i, item := range val {
				if list[i], err = e.ToYAML(item); err != nil {
					return nil, err
				}
			}
			fieldValue = list
		case map[string]*Schema:
			m := make(map[string]any, len(val))
			for name, item := range val {
				if m[name], err = e.ToYAML(item); err != nil {
					return nil, err
				}
			}
			fieldValue = m
		case *schema.UnionType[float64, bool]:
			if val.IsA() {
				fieldValue = val.A
			} else {
				fieldValue = val.B
			}
		case dynamic.Reference[*Schema]:
			if val.Ref != "" && s.Sub == nil || e.KeepRef {
				result.Set("$ref", val.Ref)
			}
			continue
		case *schema.Example:
			if val.Value != nil {
				fieldValue = val.Value
			}
		default:
			fieldValue = val
		}

		if err != nil {
			return nil, err
		}

		name := strings.Split(ft.Tag.Get("yaml"), ",")[0]

		result.Set(name, fieldValue)
	}
	return result, nil
}

func (e *Encoder) ToJSON(s *Schema) ([]byte, error) {
	if s == nil {
		return []byte("null"), nil
	}

	var b bytes.Buffer
	if s.Boolean != nil {
		b.Write([]byte(fmt.Sprintf("%v", *s.Boolean)))
		return b.Bytes(), nil
	}

	// check circular reference
	if e.hasVisited(s) {
		var v string
		if s.Ref != "" {
			v = fmt.Sprintf(`{"$ref":"%s","description":"circular reference"}`, s.Ref)

		} else {
			v = `{"description":"circular reference"}`
		}
		return []byte(v), nil
	}
	e.visited[identity(s)] = true
	defer delete(e.visited, identity(s))

	b.WriteRune('{')

	v := reflect.ValueOf(s).Elem()
	t := v.Type()
	var err error
	for i := 0; i < v.NumField(); i++ {
		ft := t.Field(i)
		if !ft.IsExported() {
			continue
		}
		f := v.FieldByName(ft.Name)
		if isEmptyValue(f) || isHidden(ft, "json") {
			continue
		}

		fv := f.Interface()
		var bVal []byte
		switch val := fv.(type) {
		case schema.Types:
			if len(val) == 0 {
				continue
			}
			bVal, err = val.MarshalJSON()
		case *Schemas:
			var fields bytes.Buffer
			fields.WriteRune('{')
			for it := val.Iter(); it.Next(); {
				if fields.Len() > 1 {
					fields.WriteRune(',')
				}
				sField, err := e.ToJSON(it.Value())
				if err != nil {
					return nil, err
				}
				fields.WriteString(fmt.Sprintf(`"%v":`, it.Key()))
				fields.Write(sField)
			}
			fields.WriteRune('}')
			bVal = fields.Bytes()
		case *Schema:
			bVal, err = e.ToJSON(val)
		case []*Schema:
			bVal, err = e.toJSONList(val)
		case map[string]*Schema:
			bVal, err = e.toJSONMap(val)
		case *schema.UnionType[float64, bool]:
			if val.IsA() {
				bVal, err = json.Marshal(val.A)
			} else {
				bVal, err = json.Marshal(val.B)
			}
		case dynamic.Reference[*Schema]:
			if val.Ref != "" && s.Sub == nil || e.KeepRef {
				if b.Len() > 1 {
					b.Write([]byte{','})
				}
				bVal, err = json.Marshal(val)
				b.WriteString(strings.Trim(string(bVal), "{}"))
			}
			continue
		default:
			bVal, err = json.Marshal(val)
		}

		if err != nil {
			return nil, err
		}

		name := strings.Split(ft.Tag.Get("json"), ",")[0]

		if b.Len() > 1 {
			b.Write([]byte{','})
		}

		b.WriteString(fmt.Sprintf(`"%v":`, name))
		b.Write(bVal)
	}

	b.WriteRune('}')
	return b.Bytes(), nil
}

func (e *Encoder) hasVisited(s *Schema) bool {
	if e.visited == nil {
		e.visited = map[any]bool{}
		return false
	}
	return e.visited[identity(s)]
}

// toJSONList writes schemas with this encoder, so a circle through the list is found. A new encoder, like
// json.Marshal starts for each of them, doesn't know the schemas it is already in.
func (e *Encoder) toJSONList(list []*Schema) ([]byte, error) {
	var b bytes.Buffer
	b.WriteRune('[')
	for i, item := range list {
		if i > 0 {
			b.WriteRune(',')
		}
		v, err := e.toJSONOrNull(item)
		if err != nil {
			return nil, err
		}
		b.Write(v)
	}
	b.WriteRune(']')
	return b.Bytes(), nil
}

func (e *Encoder) toJSONMap(m map[string]*Schema) ([]byte, error) {
	var b bytes.Buffer
	b.WriteRune('{')
	for i, name := range slices.Sorted(maps.Keys(m)) {
		if i > 0 {
			b.WriteRune(',')
		}
		key, err := json.Marshal(name)
		if err != nil {
			return nil, err
		}
		v, err := e.toJSONOrNull(m[name])
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteRune(':')
		b.Write(v)
	}
	b.WriteRune('}')
	return b.Bytes(), nil
}

func (e *Encoder) toJSONOrNull(s *Schema) ([]byte, error) {
	if s == nil {
		return []byte("null"), nil
	}
	return e.ToJSON(s)
}

// isHidden reports whether the field has no name in the output. Sub, the target of a reference, is one of
// them: it isn't written, so it isn't encoded either, although it is as large as the schema that refers to it.
func isHidden(ft reflect.StructField, tagKey string) bool {
	return strings.Split(ft.Tag.Get(tagKey), ",")[0] == "-"
}

func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Interface, reflect.Pointer:
		return v.IsZero()
	default:
		return false
	}
}
