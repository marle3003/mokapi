package parser

import "mokapi/schema/json/schema"

// applied is a list of the schemas that are applied to the value that is validated now. allOf, anyOf, oneOf, not,
// if, then, else and dependentSchemas apply a schema to the same value again, so a schema that leads back to one
// of them would never end. The list starts new for a property, an item or a name: such a value is smaller.
//
// The schemas are told by their identity, because a schema with a $ref is a copy. Two uses of a template with another
// $dynamicRef have the same one, but applied inside each other to the same value they are the same schema:
// $dynamicRef takes the outermost of them.
//
// The list is never changed, a Parser that is shared between goroutines stays as it is.
type applied struct {
	identity any
	outer    *applied
}

// isApplying tells whether s, or a copy of it, is already applied to the value.
func (p *Parser) isApplying(s *schema.Schema) bool {
	if s == nil || p.applying == nil {
		return false
	}
	identity := s.Identity()
	for a := p.applying; a != nil; a = a.outer {
		if a.identity == identity {
			return true
		}
	}
	return false
}

// within returns a parser that knows that s is applied to the value, after the schemas of outer. A schema without
// compositions needs no list, nothing leads from it back to the same value.
func (p *Parser) within(s *schema.Schema, outer *applied) *Parser {
	if !appliesSchemasToSameValue(s) {
		return p
	}
	p2 := *p
	p2.applying = &applied{identity: s.Identity(), outer: outer}
	return &p2
}

func appliesSchemasToSameValue(s *schema.Schema) bool {
	return s != nil && (len(s.AllOf) > 0 || len(s.AnyOf) > 0 || len(s.OneOf) > 0 || s.Not != nil ||
		s.If != nil || s.Then != nil || s.Else != nil || len(s.DependentSchemas) > 0 || s.Const != nil)
}
