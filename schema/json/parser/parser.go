package parser

import (
	"fmt"
	"mokapi/schema/json/schema"
	"mokapi/sortedmap"
	"unicode"
)

type Parser struct {
	Schema *schema.Schema

	ConvertStringToNumber  bool
	ConvertStringToBoolean bool
	ConvertToSortedMap     bool
	// To avoid having to filter out additional properties in the JavaScript scripts by the developer,
	// this option is offered in the parser. For example response.data = { ... }
	ValidateAdditionalProperties bool
	// JSON schema: By default, format is just an annotation and does not affect validation.
	SkipValidationFormatKeyword bool
	// PartialObjects accepts objects with missing properties: the keywords required and
	// dependentRequired are not checked and oneOf takes the first matching subschema, because
	// without the missing properties several subschemas may match. Everything else is still
	// validated. The keywords if and not keep checking required, otherwise their condition
	// would always hold.
	PartialObjects bool

	// applying holds the schemas that are applied to the value that is validated now, see applied.
	applying *applied
}

// withStrictRequired returns a copy that checks required again. It is used for schemas that
// act as a condition (if, not).
func (p *Parser) withStrictRequired() *Parser {
	strict := *p
	strict.PartialObjects = false
	return &strict
}

type Exportable interface {
	Export() any
}

func (p *Parser) ParseWith(data any, schema *schema.Schema) (any, error) {
	v, err := p.parse(data, schema)
	if err != nil {
		return v, &Error{err: err}
	}

	return v, nil
}

func (p *Parser) Parse(data any) (any, error) {
	v, err := p.parse(data, p.Schema)
	if err != nil {
		return v, &Error{err: err}
	}

	return v, nil
}

// parse validates a value of its own, a property, an item or a name, against s. No schema is applied to it yet.
func (p *Parser) parse(data any, s *schema.Schema) (any, error) {
	return p.within(s, nil).validate(data, s)
}

// parseSame validates the value that is already being validated against s, a schema of allOf, anyOf, oneOf,
// not, if, then, else or dependentSchemas.
func (p *Parser) parseSame(data any, s *schema.Schema) (any, error) {
	return p.within(s, p.applying).validate(data, s)
}

func (p *Parser) validate(data any, s *schema.Schema) (any, error) {
	if e, ok := data.(Exportable); ok {
		data = e.Export()
	}

	if s == nil {
		return data, nil
	}

	if s.Boolean != nil {
		if *s.Boolean {
			return data, nil
		}
		return data, errAlwaysFails()
	}

	if data == nil {
		if s.IsNullable() {
			return nil, nil
		} else if s.Default != nil {
			data = s.Default
		}
	}

	evaluatedProperties := map[string]bool{}
	evaluatedItems := map[int]bool{}

	var v any
	var err error
	if len(s.Type) == 0 {
		t := toType(data)
		v, err = p.parseType(data, s, t, evaluatedProperties, evaluatedItems)
		if err != nil {
			return nil, err
		}
	}

	for _, typeName := range s.Type {
		vt, errT := p.parseType(data, s, typeName, evaluatedProperties, evaluatedItems)
		if errT != nil && err != nil && typeName == "null" {
			// null error has a lower priority.
			continue
		}
		if errT != nil {
			err = errT
			continue
		}
		v = vt
		err = nil
		break
	}

	if err != nil {
		return nil, err
	}

	if len(s.AnyOf) > 0 {
		v, err = p.ParseAny(s, v, evaluatedProperties)
		if err != nil {
			return nil, err
		}
	}
	if len(s.AllOf) > 0 {
		v, err = p.ParseAll(s, v, evaluatedProperties)
		if err != nil {
			return nil, err
		}
	}
	if len(s.OneOf) > 0 {
		v, err = p.ParseOne(s, v, evaluatedProperties)
		if err != nil {
			return nil, err
		}
	}

	v, err = p.evaluateUnevaluatedProperties(v, s, evaluatedProperties)
	if err != nil {
		return nil, err
	}
	v, err = p.evaluateUnevaluatedItems(v, s, evaluatedItems)
	if err != nil {
		return nil, err
	}

	if m, ok := v.(*sortedmap.LinkedHashMap[string, any]); ok {
		if p.ConvertToSortedMap {
			v = m
		} else {
			v = m.Map()
		}
	}

	return v, nil
}

func (p *Parser) parseType(data any, s *schema.Schema, typeName string, evaluatedProperties map[string]bool, evaluatedItems map[int]bool) (any, error) {
	switch data.(type) {
	case []any:
		if typeName != "array" {
			return nil, &ErrorDetail{
				Message: fmt.Sprintf("invalid type, expected %v but got %v", s.Type, toType(data)),
				Field:   "type",
			}
		}
	case map[string]any:
		if typeName != "object" {
			return nil, &ErrorDetail{
				Message: fmt.Sprintf("invalid type, expected %v but got %v", s.Type, toType(data)),
				Field:   "type",
			}
		}
	case struct{}:
		if typeName != "object" {
			return nil, &ErrorDetail{
				Message: fmt.Sprintf("invalid type, expected %v but got %v", s.Type, toType(data)),
				Field:   "type",
			}
		}
	}

	var err error
	switch typeName {
	case "string":
		data, err = p.ParseString(data, s)
	case "number":
		data, err = p.ParseNumber(data, s)
	case "integer":
		data, err = p.ParseInteger(data, s)
	case "boolean":
		data, err = p.parseBoolean(data, s)
	case "array":
		data, err = p.ParseArray(data, s, evaluatedItems)
	case "object":
		data, err = p.parseObject(data, s, evaluatedProperties)
	case "null":
		if data != nil {
			return nil, &ErrorDetail{
				Message: fmt.Sprintf("invalid type, expected %v but got %v", s.Type, toType(data)),
				Field:   "type",
			}
		}
	}

	if s.Const != nil {
		s2 := *s
		s2.Const = nil
		p2 := Parser{ConvertToSortedMap: true, applying: p.applying}
		c, constErr := p2.parseSame(*s.Const, &s2)
		if constErr != nil {
			return data, &ErrorComposition{
				Message: "const value does not match schema",
				Field:   "const",
				Errors:  ErrorList{constErr},
			}
		}
		if err == nil && !compare(data, c) {
			return data, &ErrorDetail{
				Message: fmt.Sprintf("value '%v' does not match const '%v'", ToString(data), ToString(c)),
				Field:   "const",
			}
		}
	}

	// data can be the nil of another type after an error, there is nothing to check
	if err == nil && s.Not != nil && !p.isApplying(s.Not) {
		if _, notErr := p.withStrictRequired().parseSame(data, s.Not); notErr == nil {
			return nil, &ErrorDetail{
				Message: "is valid against schema",
				Field:   "not",
			}
		}
	}

	return data, err
}

func errAlwaysFails() error {
	return &ErrorDetail{
		Message: "schema always fails validation",
		Field:   "valid",
	}
}

// UnTitle returns a copy of the string s with first letter mapped to its Unicode lower case
func unTitle(s string) string {
	for i, v := range s {
		return string(unicode.ToLower(v)) + s[i+1:]
	}
	return s
}

func (p *Parser) evaluateUnevaluatedProperties(data any, schema *schema.Schema, evaluatedProperties map[string]bool) (any, error) {
	if schema.UnevaluatedProperties == nil {
		return data, nil
	}
	var err ErrorList

	if object, ok := data.(*sortedmap.LinkedHashMap[string, any]); ok {
		for it := object.Iter(); it.Next(); {
			name := it.Key()
			val := it.Value()
			if _, evaluated := evaluatedProperties[name]; !evaluated {
				if schema.UnevaluatedProperties.Boolean != nil && !*schema.UnevaluatedProperties.Boolean {
					err = append(err, &ErrorDetail{
						Message: fmt.Sprintf("property %s not successfully evaluated and schema does not allow unevaluated properties", name),
						Field:   "unevaluatedProperties",
					})
				} else {
					v, evalErr := p.parse(val, schema.UnevaluatedProperties)
					if evalErr != nil {
						err = append(err, wrapErrorDetail(evalErr, &ErrorDetail{Field: "unevaluatedProperties"}))
					} else {
						object.Set(name, v)
					}
				}
			}
		}
	}

	if len(err) > 0 {
		return nil, &err
	}

	return data, nil
}

func (p *Parser) evaluateUnevaluatedItems(data any, schema *schema.Schema, evaluatedItems map[int]bool) (any, error) {
	if schema.UnevaluatedItems == nil {
		return data, nil
	}
	var err ErrorList

	if arr, ok := data.([]any); ok {
		for i, val := range arr {
			if _, evaluated := evaluatedItems[i]; !evaluated {
				if schema.UnevaluatedItems.Boolean != nil && !*schema.UnevaluatedItems.Boolean {
					err = append(err, &ErrorDetail{
						Message: fmt.Sprintf("item at index %v has not been successfully evaluated and the schema does not allow unevaluated items", i),
						Field:   "unevaluatedItems",
					})
				} else {
					v, evalErr := p.parse(val, schema.UnevaluatedItems)
					if evalErr != nil {
						err = append(err, wrapErrorDetail(
							evalErr,
							&ErrorDetail{
								Message: fmt.Sprintf("item at index %v has not been successfully evaluated and the schema does not allow unevaluated items", i),
								Field:   "unevaluatedItems",
							},
						))
					} else {
						arr[i] = v
					}
				}
			}
		}
	}

	if len(err) > 0 {
		return nil, &err
	}

	return data, nil
}
