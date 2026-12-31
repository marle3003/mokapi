package parser

import (
	"fmt"
	log "github.com/sirupsen/logrus"
	"mokapi/schema/json/schema"
)

func checkValueIsInEnum(i interface{}, enum []interface{}, entrySchema *schema.Schema) error {
	return (&Parser{ConvertToSortedMap: true}).checkIsInEnum(i, enum, entrySchema)
}

// checkArrayIsInEnum checks the values of the enum with the items of s, which can lead back to s and its enum.
func (p *Parser) checkArrayIsInEnum(value any, s *schema.Schema) error {
	entrySchema := &schema.Schema{Type: schema.Types{"array"}}
	if !p.isChecking("enum", s) {
		entrySchema.Items = s.Items
	}
	return p.whileChecking("enum", s).checkIsInEnum(value, s.Enum, entrySchema)
}

func (p *Parser) checkIsInEnum(i interface{}, enum []interface{}, entrySchema *schema.Schema) error {
	found := false
	for _, e := range enum {
		v, err := p.parse(e, entrySchema)
		if err != nil {
			log.Errorf("unable to parse enum value %v to %v: %v", ToString(e), entrySchema, err)
			continue
		}
		if compare(i, v) {
			found = true
			break
		}
	}
	if !found {
		return &ErrorDetail{
			Message: fmt.Sprintf("value '%v' does not match one in the enumeration %v", ToString(i), ToString(enum)),
			Field:   "enum",
		}
	}

	return nil
}
