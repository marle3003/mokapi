package generator

import (
	"errors"
	"fmt"
	"mokapi/media"
	"mokapi/schema/encoding"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
)

const contentAttempts = 10

var applicationJson = media.ParseContentType("application/json")

// resolveContent returns a faker for a string that contains JSON described by contentSchema.
// It returns nil if the schema is not such a string, so the other rules apply.
// Const and enum are handled before, examples are selected here because name rules would win.
func (r *resolver) resolveContent(req *Request) (*faker, error) {
	s := req.Schema
	if !hasJsonContentSchema(s) {
		return nil, nil
	}

	// a nil path keeps the name of the property out of name matching inside the JSON
	content, err := r.resolve(req.With(nil, s.ContentSchema, nil), true)
	if err != nil {
		return nil, err
	}

	return newFaker(func() (any, error) {
		req.examples = examplesFromRequest(req)
		if len(req.examples) > 0 {
			if v, err := selectExample(req); err == nil {
				req.recordSource(SourceExamples, v)
				return v, nil
			}
		}

		var result string
		err := fakeWithRetries(contentAttempts, func() error {
			v, err := content.fake()
			if err != nil {
				return err
			}
			b, err := encoding.NewEncoder(s.ContentSchema).Write(v, applicationJson)
			if err != nil {
				return err
			}
			result = string(b)
			if _, err = (&parser.Parser{Schema: s}).Parse(result); err != nil {
				return &stringViolation{err: err}
			}
			return nil
		})
		if err != nil {
			return nil, contentError(s, err)
		}

		req.recordSource(SourceContentSchema, result)
		return result, nil
	}), nil
}

func hasJsonContentSchema(s *schema.Schema) bool {
	return s.IsString() &&
		s.ContentSchema != nil &&
		s.ContentEncoding == "" &&
		media.ParseContentType(s.ContentMediaType).IsJson()
}

// stringViolation is the error of the generated JSON string against the keywords of the string
// schema. Errors of generating or encoding the content are not a violation.
type stringViolation struct {
	err error
}

func (v *stringViolation) Error() string { return v.err.Error() }

func (v *stringViolation) Unwrap() error { return v.err }

// contentError names the keyword of the string that the generated JSON doesn't satisfy.
// Other errors are returned unchanged.
func contentError(s *schema.Schema, err error) error {
	var violation *stringViolation
	var detail *parser.ErrorDetail
	if !errors.As(err, &violation) || !errors.As(violation, &detail) {
		return err
	}
	switch detail.Field {
	case "minLength":
		return notSatisfied("minLength", *s.MinLength)
	case "maxLength":
		return notSatisfied("maxLength", *s.MaxLength)
	case "format":
		return notSatisfied("format", s.Format)
	case "pattern":
		return notSatisfied("pattern", s.Pattern)
	}
	return err
}

func notSatisfied(keyword string, value any) error {
	return fmt.Errorf("generated JSON for contentSchema does not satisfy %s %v", keyword, value)
}
