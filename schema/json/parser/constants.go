package parser

import (
	"fmt"
	"mokapi/schema/json/schema"
)

// constant is a list of the const and enum keywords whose values are checked against the schema they belong to. The
// schema can contain itself, and then the same keyword comes up again inside its own value. Checking that against
// the schema again would never end, so it is only compared.
// The list is never changed, a Parser that is shared between goroutines stays as it is.
type constant struct {
	keyword  string
	identity any
	outer    *constant
}

func (p *Parser) isChecking(keyword string, s *schema.Schema) bool {
	if p.checking == nil {
		return false
	}
	identity := s.Identity()
	for c := p.checking; c != nil; c = c.outer {
		if c.keyword == keyword && c.identity == identity {
			return true
		}
	}
	return false
}

// whileChecking returns a parser for the values of the keyword of s.
func (p *Parser) whileChecking(keyword string, s *schema.Schema) *Parser {
	return &Parser{
		ConvertToSortedMap: true,
		checking:           &constant{keyword: keyword, identity: s.Identity(), outer: p.checking},
	}
}

// checkConst compares a value with the const of s. written is the value as it came in, parsed the one with defaults and
// conversions, and err tells why it isn't valid for the rest of s. The const has to be valid for the rest of s as well.
func (p *Parser) checkConst(written, parsed any, err error, s *schema.Schema) error {
	c := *s.Const
	if !p.isChecking("const", s) {
		withoutConst := *s
		withoutConst.Const = nil
		p2 := p.whileChecking("const", s)
		p2.applying = p.applying
		var constErr error
		c, constErr = p2.parseSame(c, &withoutConst)
		if constErr != nil {
			return &ErrorComposition{
				Message: "const value does not match schema",
				Field:   "const",
				Errors:  ErrorList{constErr},
			}
		}
	}
	if err == nil && !compare(written, *s.Const) && !compare(parsed, c) {
		return &ErrorDetail{
			Message: fmt.Sprintf("value '%v' does not match const '%v'", ToString(parsed), ToString(c)),
			Field:   "const",
		}
	}
	return nil
}
