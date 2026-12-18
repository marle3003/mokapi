package generator

import (
	"mokapi/schema/json/schema"
	"regexp"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/stretchr/testify/require"
)

// zipRegexp turns a zip format like "#### ??" into a regular expression.
func zipRegexp(format string) *regexp.Regexp {
	var sb strings.Builder
	sb.WriteString("^")
	for _, c := range format {
		switch c {
		case '#':
			sb.WriteString(`\d`)
		case '?':
			sb.WriteString(`[A-Z]`)
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	sb.WriteString("$")
	return regexp.MustCompile(sb.String())
}

func TestCountries(t *testing.T) {
	t.Run("15 countries with unique codes", func(t *testing.T) {
		codes := map[string]struct{}{}
		for _, c := range countries {
			require.Len(t, c.code, 2, c.name)
			codes[c.code] = struct{}{}
		}
		require.Len(t, countries, 15)
		require.Len(t, codes, 15)
	})

	t.Run("every country is complete", func(t *testing.T) {
		for _, c := range countries {
			require.NotEmpty(t, c.name, c.code)
			require.NotEmpty(t, c.callingCode, c.code)
			require.Len(t, c.currency, 3, c.code)
			require.Greater(t, c.nationalPhoneLength, 0, c.code)
			require.NotEmpty(t, c.zipFormat, c.code)
			require.GreaterOrEqual(t, len(c.streets), 8, c.code)
			require.GreaterOrEqual(t, len(c.cities), 6, c.code)
		}
	})

	t.Run("zip of every city matches the zip format of its country", func(t *testing.T) {
		for _, c := range countries {
			re := zipRegexp(c.zipFormat)
			for _, city := range c.cities {
				require.Regexp(t, re, city.zip, "%v %v", c.code, city.name)
			}
		}
	})

	t.Run("every city has a state with name and code", func(t *testing.T) {
		for _, c := range countries {
			for _, city := range c.cities {
				require.NotEmpty(t, city.state.name, "%v %v", c.code, city.name)
				require.NotEmpty(t, city.state.code, "%v %v", c.code, city.name)
			}
		}
	})

	t.Run("every country has timezones that exist", func(t *testing.T) {
		for _, c := range countries {
			require.NotEmpty(t, c.timezones, c.code)
			for _, tz := range c.timezones {
				_, err := time.LoadLocation(tz)
				require.NoError(t, err, "%v %v", c.code, tz)
			}
		}
	})

	t.Run("every country has locales with its own region", func(t *testing.T) {
		re := regexp.MustCompile(`^[a-z]{2,3}-[A-Z]{2}$`)
		for _, c := range countries {
			require.NotEmpty(t, c.locales, c.code)
			for _, l := range c.locales {
				require.Regexp(t, re, l, c.code)
				require.True(t, strings.HasSuffix(l, "-"+c.code), "%v %v", c.code, l)
			}
		}
	})

	t.Run("country by code", func(t *testing.T) {
		c, ok := countryByCode("CH")
		require.True(t, ok)
		require.Equal(t, "Switzerland", c.name)
		require.Equal(t, "CHF", c.currency)
	})

	t.Run("country by unknown code", func(t *testing.T) {
		c, ok := countryByCode("XX")
		require.False(t, ok)
		require.Nil(t, c)
	})
}

func countryByName(t *testing.T, name string) *country {
	t.Helper()
	for _, c := range countries {
		if c.name == name {
			return c
		}
	}
	require.FailNow(t, "unknown country", name)
	return nil
}

func (c *country) hasCity(name string) bool {
	for _, ct := range c.cities {
		if ct.name == name {
			return true
		}
	}
	return false
}

// requestIn returns a request for a property of a record located in the country with the given code.
func requestIn(code string, path string, s *schema.Schema) *Request {
	r := NewRequest([]string{path}, s, nil)
	r.Context.Values[locationKey] = code
	return r
}

func (c *country) hasState(name string) bool {
	for _, ct := range c.cities {
		if ct.state.name == name {
			return true
		}
	}
	return false
}
