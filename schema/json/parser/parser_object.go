package parser

import (
	"errors"
	"fmt"
	"maps"
	"mokapi/schema/json/schema"
	"mokapi/sortedmap"
	"reflect"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
)

func (p *Parser) parseObject(data any, s *schema.Schema, evaluated map[string]bool) (*sortedmap.LinkedHashMap[string, any], error) {
	if m, ok := data.(*sortedmap.LinkedHashMap[string, any]); ok {
		return p.parseLinkedMap(m, s, evaluated)
	} else if m, ok := data.(map[string]any); ok {
		return p.parseStringMap(m, s, evaluated)
	}

	v := reflect.ValueOf(data)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}

	switch v.Kind() {
	case reflect.Struct:
		return p.parseStruct(v, s, evaluated)
	case reflect.Map:
		return p.parseMap(v, s, evaluated)
	default:
		return nil, &ErrorDetail{
			Message: fmt.Sprintf("invalid type, expected object but got %v", toType(data)),
			Field:   "type",
		}
	}
}

func (p *Parser) parseLinkedMap(m *sortedmap.LinkedHashMap[string, any], s *schema.Schema, evaluated map[string]bool) (*sortedmap.LinkedHashMap[string, any], error) {
	obj := sortedmap.NewLinkedHashMap()
	var err ErrorList

	if s.HasProperties() {
		for it := s.Properties.Iter(); it.Next(); {
			name := it.Key()
			prop := it.Value()
			v, ok := m.Get(it.Key())
			if !ok {
				if prop != nil && prop.Default != nil {
					obj.Set(name, prop.Default)
					evaluated[name] = true
				}
				continue
			}

			d, valErr := p.parse(v, prop)
			if valErr != nil {
				err = append(err, &locatedError{data: []string{name}, schema: name, err: valErr})
			}
			obj.Set(name, d)
			evaluated[name] = true
		}
	}

	if len(s.PatternProperties) > 0 {
		for it := m.Iter(); it.Next(); {
			key := it.Key()
			value := it.Value()
			if match, pErr := p.ValidatePatternProperty(key, value, s.PatternProperties); pErr != nil {
				err = append(err, &locatedError{schema: "patternProperties", err: pErr})
			} else if match {
				obj.Set(key, value)
				evaluated[key] = true
			}
		}
	}

	if !s.IsFreeForm() {
		var additionalProps []string
		for it := m.Iter(); it.Next(); {
			name := it.Key()
			if _, found := obj.Get(name); !found {
				if s.AdditionalProperties.IsFalse() {
					if !p.ValidateAdditionalProperties {
						continue
					}
					additionalProps = append(additionalProps, name)
					continue
				}

				d, valErr := p.parse(it.Value(), s.AdditionalProperties)
				if valErr != nil {
					err = append(err, &locatedError{data: []string{name}, schema: "additionalProperties/" + name, err: valErr})
				}
				obj.Set(name, d)
				evaluated[name] = true
			}
		}
		if len(additionalProps) > 0 {
			for _, prop := range additionalProps {
				err = append(err, errAdditionalProperty(prop))
			}
		}
	} else {
		for it := m.Iter(); it.Next(); {
			name := fmt.Sprintf("%v", it.Key())
			if _, found := obj.Get(name); !found {
				obj.Set(name, it.Value())
			}
		}
	}

	valErr := p.validateObject(obj, s)
	if valErr != nil {
		err = append(err, valErr)
	}

	if len(err) > 0 {
		return obj, &err
	}

	return obj, nil
}

func (p *Parser) parseStruct(v reflect.Value, s *schema.Schema, evaluated map[string]bool) (*sortedmap.LinkedHashMap[string, any], error) {
	t := v.Type()
	obj := sortedmap.NewLinkedHashMap()
	for i := 0; i < v.NumField(); i++ {
		ft := t.Field(i)
		if ft.PkgPath != "" {
			continue
		}
		name := unTitle(ft.Name)
		tag := ft.Tag.Get("json")
		if len(tag) > 0 {
			name = strings.Split(tag, ",")[0]
		}
		val := v.Field(i)

		if prop := s.Properties.Get(name); prop != nil || s.IsFreeForm() {
			d, err := p.parse(val.Interface(), prop)
			if err != nil {
				return nil, &locatedError{data: []string{name}, err: err}
			}
			obj.Set(name, d)
			evaluated[name] = true
		}
	}

	valErr := p.validateObject(obj, s)
	if valErr != nil {
		return nil, valErr
	}

	return obj, nil
}

func (p *Parser) parseStringMap(v map[string]any, s *schema.Schema, evaluated map[string]bool) (*sortedmap.LinkedHashMap[string, any], error) {
	obj := sortedmap.NewLinkedHashMap()
	var err ErrorList

	if s.HasProperties() {
		for it := s.Properties.Iter(); it.Next(); {
			name := it.Key()
			prop := it.Value()
			o, found := v[name]
			if !found {
				if prop != nil && prop.Default != nil {
					obj.Set(name, prop.Default)
					evaluated[name] = true
				}
				continue
			}
			d, valErr := p.parse(o, prop)
			if valErr != nil {
				err = append(err, &locatedError{data: []string{name}, schema: name, err: valErr})
			}
			obj.Set(name, d)
			evaluated[name] = true
		}
	}

	if len(s.PatternProperties) > 0 {
		for _, key := range slices.Sorted(maps.Keys(v)) {
			value := v[key]
			if match, pErr := p.ValidatePatternProperty(key, value, s.PatternProperties); pErr != nil {
				err = append(err, &locatedError{schema: "patternProperties", err: pErr})
			} else if match {
				obj.Set(key, value)
				evaluated[key] = true
			}
		}
	}

	if !s.IsFreeForm() {
		var additionalProps []string
		for _, name := range slices.Sorted(maps.Keys(v)) {
			o := v[name]
			if _, found := obj.Get(name); !found {
				if s.AdditionalProperties.IsFalse() {
					if !p.ValidateAdditionalProperties {
						continue
					}
					additionalProps = append(additionalProps, name)
					continue
				}

				d, valErr := p.parse(o, s.AdditionalProperties)
				if valErr != nil {
					err = append(err, &locatedError{data: []string{name}, schema: "additionalProperties/" + name, err: valErr})
				}
				obj.Set(name, d)
				evaluated[name] = true
			}
		}
		if len(additionalProps) > 0 {
			for _, prop := range additionalProps {
				err = append(err, errAdditionalProperty(prop))
			}
		}
	} else {
		for _, name := range slices.Sorted(maps.Keys(v)) {
			val := v[name]
			if _, found := obj.Get(name); !found {
				if e, ok := val.(Exportable); ok {
					val = e.Export()
				}
				obj.Set(name, val)
			}
		}
	}

	valErr := p.validateObject(obj, s)
	if valErr != nil {
		err = append(err, *valErr...)
	}

	if len(err) > 0 {
		return obj, &err
	}

	return obj, nil
}

func (p *Parser) parseMap(v reflect.Value, s *schema.Schema, evaluated map[string]bool) (*sortedmap.LinkedHashMap[string, any], error) {
	obj := sortedmap.NewLinkedHashMap()
	var err ErrorList

	if s.HasProperties() {
		for it := s.Properties.Iter(); it.Next(); {
			name := it.Key()
			prop := it.Value()
			o := v.MapIndex(reflect.ValueOf(name))
			if !o.IsValid() {
				if prop != nil && prop.Default != nil {
					obj.Set(name, prop.Default)
					evaluated[name] = true
				}
				continue
			}
			d, valErr := p.parse(o.Interface(), prop)
			if valErr != nil {
				err = append(err, &locatedError{data: []string{name}, schema: name, err: valErr})
			}
			obj.Set(name, d)
			evaluated[name] = true
		}
	}

	if len(s.PatternProperties) > 0 {
		for _, vk := range sortedKeys(v) {
			key := vk.String()
			value := v.MapIndex(vk).Interface()
			if match, pErr := p.ValidatePatternProperty(key, value, s.PatternProperties); pErr != nil {
				err = append(err, &locatedError{schema: "patternProperties", err: pErr})
			} else if match {
				obj.Set(key, value)
				evaluated[key] = true
			}
		}
	}

	if !s.IsFreeForm() {
		var additionalProps []string
		for _, k := range sortedKeys(v) {
			name := fmt.Sprintf("%v", k.Interface())
			if _, found := obj.Get(name); !found {
				if s.AdditionalProperties.IsFalse() {
					if !p.ValidateAdditionalProperties {
						continue
					}
					additionalProps = append(additionalProps, name)
					continue
				}

				o := v.MapIndex(k)
				d, valErr := p.parse(o.Interface(), s.AdditionalProperties)
				if valErr != nil {
					err = append(err, &locatedError{data: []string{name}, schema: "additionalProperties/" + name, err: valErr})
				}
				obj.Set(name, d)
				evaluated[name] = true
			}
		}
		if len(additionalProps) > 0 {
			for _, prop := range additionalProps {
				err = append(err, errAdditionalProperty(prop))
			}
		}
	} else {
		for _, k := range sortedKeys(v) {
			name := fmt.Sprintf("%v", k.Interface())
			if _, found := obj.Get(name); !found {
				o := v.MapIndex(k)
				val := o.Interface()
				if e, ok := val.(Exportable); ok {
					val = e.Export()
				}
				obj.Set(name, val)
			}
		}
	}

	valErr := p.validateObject(obj, s)
	if valErr != nil {
		err = append(err, *valErr...)
	}

	if len(err) > 0 {
		return obj, &err
	}

	return obj, nil
}

func (p *Parser) validateObject(obj *sortedmap.LinkedHashMap[string, any], s *schema.Schema) *ErrorList {
	var err ErrorList

	if s.MinProperties != nil && obj.Len() < *s.MinProperties {
		err = append(err, &ErrorDetail{
			Message: fmt.Sprintf("property count %v is less than minimum count of %v", obj.Len(), *s.MinProperties),
			Field:   "minProperties",
		})
	}
	if s.MaxProperties != nil && obj.Len() > *s.MaxProperties {
		err = append(err, &ErrorDetail{
			Message: fmt.Sprintf("property count %v exceeds maximum count of %v", obj.Len(), *s.MaxProperties),
			Field:   "maxProperties",
		})
	}

	if s.Required != nil && !p.PartialObjects {
		var required []string
		for _, p := range s.Required {
			if _, found := obj.Get(p); !found {
				required = append(required, p)
			}
		}
		if len(required) > 0 {
			err = append(err, &ErrorDetail{
				Message: fmt.Sprintf("required properties are missing: %v", strings.Join(required, ", ")),
				Field:   "required",
			})
		}
	}

	if s.PropertyNames != nil {
		for it := obj.Iter(); it.Next(); {
			name := it.Key()
			_, propErr := p.parse(name, s.PropertyNames)
			if propErr != nil {
				err = append(err, &locatedError{data: []string{name}, schema: "propertyNames", propertyName: name, err: propErr})
			}
		}
	}

	dependentRequired := p.dependentRequired(s)
	for _, k := range slices.Sorted(maps.Keys(dependentRequired)) {
		required := dependentRequired[k]
		if _, found := obj.Get(k); found {
			var missing []string
			for _, req := range required {
				if _, found = obj.Get(req); !found {
					missing = append(missing, req)
				}
			}
			if len(missing) > 0 {
				err = append(err, &ErrorDetail{
					Message: fmt.Sprintf("dependencies for property '%v' failed: missing required keys: %v.", k, strings.Join(missing, ", ")),
					Field:   "dependentRequired",
				})
			}
		}
	}

	for _, k := range slices.Sorted(maps.Keys(s.DependentSchemas)) {
		required := s.DependentSchemas[k]
		if _, found := obj.Get(k); found && !p.isApplying(required) {
			_, reqErr := p.parseSame(obj, required)
			if reqErr != nil {
				err = append(err, &locatedError{schema: "dependentSchemas/" + k, err: reqErr})
			}
		}
	}

	if s.If != nil && !p.isApplying(s.If) {
		if _, ifErr := p.withStrictRequired().parseSame(obj, s.If); ifErr == nil {
			if s.Then != nil && !p.isApplying(s.Then) {
				if _, thenErr := p.parseSame(obj, s.Then); thenErr != nil {
					err = append(err, &locatedError{schema: "then", message: "does not match schema", err: thenErr})
				}
			}
		} else if s.Else != nil && !p.isApplying(s.Else) {
			if _, elseErr := p.parseSame(obj, s.Else); elseErr != nil {
				err = append(err, &locatedError{schema: "else", message: "does not match schema", err: elseErr})
			}
		}
	}

	if len(s.Enum) > 0 {
		if enumErr := checkValueIsInEnum(obj, s.Enum, &schema.Schema{Type: schema.Types{"object"}}); enumErr != nil {
			err = append(err, enumErr)
		}
	}

	if len(err) > 0 {
		return &err
	}

	return nil
}

func (p *Parser) ValidatePatternProperty(name string, value any, patternProperties map[string]*schema.Schema) (bool, error) {
	for _, pattern := range slices.Sorted(maps.Keys(patternProperties)) {
		s := patternProperties[pattern]
		regex, err := regexp.Compile(pattern)
		if err != nil {
			var sErr *syntax.Error
			var msg string
			if errors.As(err, &sErr) {
				msg = sErr.Code.String()
			} else {
				msg = err.Error()
			}
			return false, &ErrorDetail{
				Message: fmt.Sprintf("validate string %s with regex pattern '%s' failed: error parsing regex: %s", strconv.Quote(name), pattern, msg),
				Field:   pattern,
				keyword: "patternProperties",
			}
		}
		if regex.MatchString(name) {
			if _, err := p.parse(value, s); err != nil {
				return true, &locatedError{data: []string{name}, schema: pattern, err: err}
			}
			return true, nil
		}
	}
	return false, nil
}

func errAdditionalProperty(name string) error {
	return &locatedError{data: []string{name}, err: &ErrorDetail{
		Message: fmt.Sprintf("property '%s' not defined and the schema does not allow additional properties", name),
		Field:   "additionalProperties",
	}}
}

func sortedKeys(m reflect.Value) []reflect.Value {
	keys := m.MapKeys()
	slices.SortFunc(keys, func(a, b reflect.Value) int {
		return strings.Compare(fmt.Sprint(a.Interface()), fmt.Sprint(b.Interface()))
	})
	return keys
}

// parseObjectWithComposition validates an object against s, an entry of allOf, anyOf or oneOf. It does what parse does
// for a value, but the properties that s has evaluated are reported to the composition.
func (p *Parser) parseObjectWithComposition(m *sortedmap.LinkedHashMap[string, any], s *schema.Schema, evaluated map[string]bool) (*sortedmap.LinkedHashMap[string, any], error) {
	if s.IsFalse() {
		return nil, errAlwaysFails()
	}
	if len(s.Type) > 0 && !s.IsObject() {
		return nil, &ErrorDetail{
			Message: fmt.Sprintf("invalid type, expected %v but got %v", s.Type.String(), toType(m)),
			Field:   "type",
		}
	}

	v, err := p.parseType(m, s, "object", evaluated, nil)
	if err != nil {
		return nil, err
	}
	if len(s.AnyOf) > 0 {
		if v, err = p.ParseAny(s, v, evaluated); err != nil {
			return nil, err
		}
	}
	if len(s.AllOf) > 0 {
		if v, err = p.ParseAll(s, v, evaluated); err != nil {
			return nil, err
		}
	}
	if len(s.OneOf) > 0 {
		if v, err = p.ParseOne(s, v, evaluated); err != nil {
			return nil, err
		}
	}

	if r, ok := v.(*sortedmap.LinkedHashMap[string, any]); ok {
		return r, nil
	}
	return m, nil
}

func (p *Parser) dependentRequired(s *schema.Schema) map[string][]string {
	if p.PartialObjects {
		return nil
	}
	return s.DependentRequired
}
