package parser

import (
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

	var reasons ErrorList
	for i, one := range s.AnyOf {
		if p.isApplying(one) {
			continue
		}
		result, err := p.parseSame(data, one)
		if err == nil {
			return result, nil
		}
		reasons = append(reasons, errOfEntry(i, err))
	}

	return nil, errMatchesNoneOfAny(reasons)
}

func (p *Parser) parseAnyObject(m *sortedmap.LinkedHashMap[string, any], s *schema.Schema, evaluated map[string]bool) (any, error) {
	var result *sortedmap.LinkedHashMap[string, any]
	p2 := *p
	p2.ValidateAdditionalProperties = true
	var reasons ErrorList

	for i, one := range s.AnyOf {
		if one == nil {
			result = m
			continue
		}
		if p.isApplying(one) {
			continue
		}

		eval := map[string]bool{}
		obj, err := p2.within(one, p.applying).parseObjectWithComposition(m, one, eval)
		if err != nil {
			reasons = append(reasons, errOfEntry(i, err))
			continue
		}

		v, err := p.evaluateUnevaluatedProperties(obj, one, eval)
		if err != nil {
			reasons = append(reasons, errOfEntry(i, err))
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
		return nil, errMatchesNoneOfAny(reasons)
	}

	return result, nil
}

func errMatchesNoneOfAny(reasons ErrorList) error {
	return &ErrorDetail{
		Message: "does not match any schemas",
		Field:   "anyOf",
		Errors:  reasons,
	}
}
