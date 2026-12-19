package generator

import (
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/sortedmap"
	"slices"
	"unicode/utf8"

	"github.com/brianvoe/gofakeit/v7"
)

// locationKey is the key in Context.Values that holds the ISO code of the country all location
// properties of a record belong to, e.g. city, zip, phone and country of one customer.
const locationKey = "$location"

// locationOf returns the country of the current record. The first call picks a random country
// and stores its code, so every other location property of the record uses the same one.
// A nested object sees the country of its parent, a country picked by the nested object is
// discarded with its context snapshot.
func locationOf(r *Request) *country {
	if c := existingLocation(r); c != nil {
		return c
	}
	c := pick(countries)
	r.Context.Values[locationKey] = c.code
	return c
}

// existingLocation returns the country of the current record or nil if no property has
// chosen one yet. It is used by properties that only follow a country but never choose it.
func existingLocation(r *Request) *country {
	code, ok := r.Context.Values[locationKey].(string)
	if !ok {
		return nil
	}
	c, _ := countryByCode(code)
	return c
}

// hasLocationConsumer reports whether a property of the object picks the country of the
// record. Such an object picks it before generating any property, so that properties of nested
// objects and properties generated later agree with it.
func hasLocationConsumer(fakes *sortedmap.LinkedHashMap[string, *faker]) bool {
	for it := fakes.Iter(); it.Next(); {
		n := it.Value().node
		if n != nil && slices.Contains(n.DependsOn, locationKey) {
			return true
		}
	}
	return false
}

// pick returns a random item of a non-empty list.
func pick[T any](items []T) T {
	return items[gofakeit.Number(0, len(items)-1)]
}

// fitting returns the items whose text satisfies the maxLength of the schema.
func fitting[T any](items []T, s *schema.Schema, text func(T) string) []T {
	if s == nil || s.MaxLength == nil {
		return items
	}
	var result []T
	for _, item := range items {
		if utf8.RuneCountInString(text(item)) <= *s.MaxLength {
			result = append(result, item)
		}
	}
	return result
}

// randomFitting returns a random candidate that is valid for the schema. Unlike firstFitting it
// does not prefer any candidate, so all fitting ones are equally likely.
func randomFitting(s *schema.Schema, candidates []string) (string, bool) {
	valid := validCandidates(s, candidates)
	if len(valid) == 0 {
		return "", false
	}
	return pick(valid), true
}

// validCandidates returns the candidates the schema accepts, in their original order.
func validCandidates(s *schema.Schema, candidates []string) []string {
	if s == nil {
		return candidates
	}
	p := parser.Parser{Schema: s}
	var valid []string
	for _, candidate := range candidates {
		if _, err := p.Parse(candidate); err == nil {
			valid = append(valid, candidate)
		}
	}
	return valid
}
