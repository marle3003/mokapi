package schema

import "slices"

// CanOnlyBeString reports whether every value of the schema is a string or null. It is false if
// the schema doesn't say so, e.g. without any keyword.
func (s *Schema) CanOnlyBeString() bool {
	return canOnlyBeString(s, map[any]bool{})
}

// canOnlyBeString keeps the answer of each schema in seen. Schemas can refer to each other in a
// circle, so a schema counts as not only a string until its answer is known. Inside such a circle
// the answer can depend on the order, which at worst gives a string JSON quotes.
func canOnlyBeString(s *Schema, seen map[any]bool) bool {
	if s == nil {
		return false
	}
	id := identity(s)
	if result, ok := seen[id]; ok {
		return result
	}
	seen[id] = false

	isString := func(s *Schema) bool { return canOnlyBeString(s, seen) }
	all := func(list []*Schema) bool {
		return len(list) > 0 && !slices.ContainsFunc(list, func(s *Schema) bool { return !isString(s) })
	}

	result := false
	switch {
	case len(s.Type) > 0:
		result = s.Type.IsString() &&
			!slices.ContainsFunc(s.Type, func(t string) bool { return t != "string" && t != "null" })
	case s.Const != nil:
		result = isStringOrNull(*s.Const)
	case len(s.Enum) > 0:
		result = !slices.ContainsFunc(s.Enum, func(v any) bool { return !isStringOrNull(v) })
	default:
		// a value has to match every entry of allOf, so one string is enough
		result = slices.ContainsFunc(s.AllOf, isString) || all(s.AnyOf) || all(s.OneOf)
	}
	seen[id] = result
	return result
}

func isStringOrNull(v any) bool {
	_, ok := v.(string)
	return ok || v == nil
}
