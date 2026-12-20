package schema

import "mokapi/media"

// IsJsonContent reports whether the schema describes a string that contains JSON, which is
// described by ContentSchema.
func (s *Schema) IsJsonContent() bool {
	return s != nil &&
		s.IsString() &&
		s.ContentSchema != nil &&
		s.ContentEncoding == "" &&
		media.ParseContentType(s.ContentMediaType).IsJson()
}
