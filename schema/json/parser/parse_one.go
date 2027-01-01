package parser

import (
	"fmt"
	"maps"
	"mokapi/schema/json/schema"
	"mokapi/sortedmap"
)

func (p *Parser) ParseOne(s *schema.Schema, data any, evaluated map[string]bool) (any, error) {
	if m, ok := data.(*sortedmap.LinkedHashMap[string, any]); ok {
		p2 := *p
		p2.ValidateAdditionalProperties = true
		return p2.parseOneObject(m, s, evaluated)
	}

	var result any
	var reasons ErrorList
	validIndex := -1
	for index, one := range s.OneOf {
		if p.isApplying(one) {
			continue
		}
		next, err := p.parseSame(data, one)
		if err != nil {
			reasons = append(reasons, errOfEntry(index, err))
			continue
		}
		if result != nil {
			return nil, errMatchesMoreThanOne(validIndex, index)
		}
		result = next
		validIndex = index
		if p.PartialObjects {
			break
		}
	}

	if result == nil {
		return nil, errMatchesNoneOfOne(reasons)
	}
	return result, nil
}

func (p *Parser) parseOneObject(m *sortedmap.LinkedHashMap[string, any], s *schema.Schema, evaluated map[string]bool) (any, error) {
	var result any
	var reasons ErrorList
	validIndex := -1

	for index, one := range s.OneOf {
		if p.isApplying(one) {
			continue
		}
		if one == nil {
			if result != nil {
				return nil, errMatchesMoreThanOne(validIndex, index)
			}
			result = m
			validIndex = index
			if p.PartialObjects {
				break
			}
			continue
		}

		eval := map[string]bool{}
		next, err := p.within(one, p.applying).parseObjectWithComposition(m, one, eval)
		if err != nil {
			reasons = append(reasons, errOfEntry(index, err))
			continue
		}

		v, err := p.evaluateUnevaluatedProperties(next, one, eval)
		if err != nil {
			reasons = append(reasons, errOfEntry(index, err))
			continue
		}
		next = v.(*sortedmap.LinkedHashMap[string, any])

		if result != nil {
			return nil, errMatchesMoreThanOne(validIndex, index)
		}

		result = next
		validIndex = index

		maps.Copy(evaluated, eval)
		if p.PartialObjects {
			break
		}
	}

	if result == nil {
		return nil, errMatchesNoneOfOne(reasons)
	}

	return result, nil
}

func errMatchesNoneOfOne(reasons ErrorList) error {
	return &ErrorDetail{
		Message: "valid against no schemas",
		Field:   "oneOf",
		Errors:  reasons,
	}
}

func errMatchesMoreThanOne(first, second int) error {
	return &ErrorDetail{
		Message: fmt.Sprintf("valid against more than one schema: valid schema indexes: %v, %v", first, second),
		Field:   "oneOf",
	}
}
