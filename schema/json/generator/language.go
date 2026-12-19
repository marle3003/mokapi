package generator

import (
	"github.com/brianvoe/gofakeit/v7"
)

func languages() []*Node {
	return []*Node{
		{
			Name:       "language",
			Attributes: []string{"language"},
			Fake:       fakeLanguage,
		},
		{
			Name:       "locale",
			Attributes: []string{"locale"},
			DependsOn:  []string{locationKey},
			Fake:       fakeLocale,
		},
	}
}

func fakeLanguage(r *Request) (any, error) {
	s := r.Schema
	if s != nil && s.MaxLength != nil {
		if *s.MaxLength == 2 {
			// ISO-639-1
			return gofakeit.LanguageAbbreviation(), nil
		}
		if *s.MaxLength == 5 {
			// BCP-47
			return gofakeit.LanguageBCP(), nil
		}
		if *s.MaxLength > 5 {
			// BCP-47
			return gofakeit.Language(), nil
		}
	}
	return gofakeit.LanguageAbbreviation(), nil
}

// fakeLocale returns a BCP 47 tag of the country of the record, e.g. de-CH. It is not tied to
// the language node, which gives a plain language code.
func fakeLocale(r *Request) (any, error) {
	return fakeOneOfCountry(r, func(c *country) []string { return c.locales })
}
