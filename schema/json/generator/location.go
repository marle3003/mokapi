package generator

import (
	"mokapi/schema/json/schema"
	"strings"

	"github.com/brianvoe/gofakeit/v7"
)

func locations() []*Node {
	return []*Node{
		{
			Name:       "country",
			Attributes: []string{"country", "countryName"},
			DependsOn:  []string{locationKey},
			Fake:       fakeCountry,
		},
		{
			Name:       "countryCode",
			Attributes: []string{"countryCode", "countryIso", "countryIsoCode"},
			DependsOn:  []string{locationKey},
			Fake:       fakeCountryCode,
		},
		{
			Name:       "timezone",
			Attributes: []string{"timezone", "tz"},
			DependsOn:  []string{locationKey},
			Fake:       fakeTimezone,
		},
		{
			Name:       "longitude",
			Attributes: []string{"longitude"},
			Fake:       fakeLongitude,
		},
		{
			Name:       "latitude",
			Attributes: []string{"latitude"},
			Fake:       fakeLatitude,
		},
	}
}

func fakeCountry(r *Request) (any, error) {
	c := locationOf(r)
	v, ok := nameOrCode(r.Schema, c.name, c.code)
	if !ok {
		return nil, NotSupported
	}

	r.Context.Values["country"] = v
	return v, nil
}

func fakeCountryCode(r *Request) (any, error) {
	c := locationOf(r)
	v, ok := firstFitting(r.Schema, c.code, strings.ToLower(c.code))
	if !ok {
		return nil, NotSupported
	}
	return v, nil
}

func fakeTimezone(r *Request) (any, error) {
	return fakeOneOfCountry(r, func(c *country) []string { return c.timezones })
}

// fakeOneOfCountry picks a value of the country of the record, e.g. one of its timezones, that
// is valid for the schema.
func fakeOneOfCountry(r *Request, valuesOf func(c *country) []string) (any, error) {
	v, ok := randomFitting(r.Schema, valuesOf(locationOf(r)))
	if !ok {
		return nil, NotSupported
	}
	return v, nil
}

// nameOrCode returns the name, the code or the lower case code, whichever is valid for the
// schema first. A pattern is usually meant for a code, a name would match an unanchored pattern
// by accident, so the code comes first then.
func nameOrCode(s *schema.Schema, name, code string) (string, bool) {
	if s != nil && s.Pattern != "" {
		return firstFitting(s, code, strings.ToLower(code), name)
	}
	return firstFitting(s, name, code, strings.ToLower(code))
}

// firstFitting returns the first candidate that is valid for the schema.
func firstFitting(s *schema.Schema, candidates ...string) (string, bool) {
	valid := validCandidates(s, candidates)
	if len(valid) == 0 {
		return "", false
	}
	return valid[0], true
}

func fakeLongitude(r *Request) (any, error) {
	v := gofakeit.Longitude()
	r.Context.Values["longitude"] = v
	return v, nil
}

func fakeLatitude(r *Request) (any, error) {
	v := gofakeit.Latitude()
	r.Context.Values["latitude"] = v
	return v, nil
}
