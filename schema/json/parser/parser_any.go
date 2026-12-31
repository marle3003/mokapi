package parser

import (
	"fmt"
	"maps"
	"mokapi/schema/json/schema"
	"mokapi/sortedmap"
)

func (p *Parser) ParseAny(s *schema.Schema, data any, evaluated map[string]bool) (any, error) {
	if m, ok := data.(*sortedmap.LinkedHashMap[string, any]); ok {
		p2 := *p
		p2.ValidateAdditionalProperties = true
		return p2.parseAnyObject(m, s, evaluated)
	}

	var result any
	var err error
	for _, one := range s.AnyOf {
		if p.isApplying(one) {
			continue
		}
		result, err = p.parseSame(data, one)
		if err == nil {
			return result, nil
		}
	}

	return nil, &ErrorDetail{
		Message: "does not match any schemas",
		Field:   "anyOf",
	}
}

func (p *Parser) parseAnyObject(m *sortedmap.LinkedHashMap[string, any], s *schema.Schema, evaluated map[string]bool) (any, error) {
	var result *sortedmap.LinkedHashMap[string, any]
	p2 := *p
	p2.ValidateAdditionalProperties = true
	var err error
	index := 0

	for i, one := range s.AnyOf {
		if one == nil {
			result = m
			continue
		}
		if p.isApplying(one) {
			continue
		}
		index = i

		eval := map[string]bool{}
		var obj *sortedmap.LinkedHashMap[string, any]
		obj, err = p2.within(one, p.applying).parseObjectWithComposition(m, one, eval)
		if err != nil {
			continue
		}

		var v any
		v, err = p.evaluateUnevaluatedProperties(obj, one, eval)
		if err != nil {
			continue
		}
		obj = v.(*sortedmap.LinkedHashMap[string, any])

		if result == nil {
			result = obj
		} else if obj != nil {
			for it := obj.Iter(); it.Next(); {
				if _, found := eval[it.Key()]; found {
					result.Set(it.Key(), it.Value())
				} else if _, found = result.Get(it.Key()); !found {
					result.Set(it.Key(), it.Value())
				}
			}
		}

		maps.Copy(evaluated, eval)
	}

	if result == nil {
		return nil, wrapErrorDetail(err, &ErrorDetail{
			Message: "does not match any schemas",
			Field:   fmt.Sprintf("anyOf/%d", index),
		})
	}

	return result, nil
}
