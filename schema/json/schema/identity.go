package schema

import "reflect"

// Identity tells which schema s is, so that a walk through the schemas finds a copy of a schema again on its
// path. A schema that only refers to another one is that one, however often it was copied. A schema that has
// keywords of its own is neither its target nor a schema that looks like it: its copies share the keywords it was
// read with, so they are the same.
func (s *Schema) Identity() any {
	if s.identity != nil {
		return s.identity
	}
	for steps := 0; s.Sub != nil && s.Sub != s && s.isEmpty() && steps < 100; steps++ {
		s = s.Sub
	}
	if !s.isEmpty() {
		return reflect.ValueOf(s.m).Pointer()
	}
	return s
}

// SetIdentity tells that s is the schema id. It is for a schema that is converted from another format and was
// not read with keywords of its own, so its copies would not know each other. Clone keeps it.
func (s *Schema) SetIdentity(id any) {
	s.identity = id
}
