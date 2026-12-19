package generator

import (
	"mokapi/schema/json/schema/schematest"
	"slices"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func TestLocation(t *testing.T) {
	testcases := []struct {
		name    string
		request *Request
		test    func(t *testing.T, v any, err error)
	}{
		{
			name: "country",
			request: &Request{
				Path:   []string{"country"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Canada", v)
			},
		},
		{
			name: "country_name",
			request: &Request{
				Path:   []string{"country_name"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Canada", v)
			},
		},
		{
			name: "country with pattern [A-Z]{2}",
			request: &Request{
				Path: []string{"country"},
				Schema: schematest.New("string",
					schematest.WithPattern("[A-Z]{2}")),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "CA", v)
			},
		},
		{
			name: "country with pattern [a-z]{2}",
			request: &Request{
				Path: []string{"country"},
				Schema: schematest.New("string",
					schematest.WithPattern("[a-z]{2}")),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "ca", v)
			},
		},
		{
			name: "country with pattern [a-zA-Z]{4}",
			request: &Request{
				Path: []string{"country"},
				Schema: schematest.New("string",
					schematest.WithPattern("^[a-zA-Z]{4}$")),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "cQOp", v)
			},
		},
		{
			name: "country maxlength 15",
			request: &Request{
				Path:   []string{"country"},
				Schema: schematest.New("string", schematest.WithMaxLength(15)),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Canada", v)
			},
		},
		{
			name: "countryName",
			request: &Request{
				Path:   []string{"countryName"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Canada", v)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			gofakeit.Seed(1234567)
			Seed(1234567)

			v, err := New(tc.request)
			tc.test(t, v, err)
		})
	}
}

func TestLocation_Country(t *testing.T) {
	t.Run("country is the English name of the record's country", func(t *testing.T) {
		for _, c := range countries {
			v, err := New(requestIn(c.code, "country", schematest.New("string")))
			require.NoError(t, err)
			require.Equal(t, c.name, v)
		}
	})

	t.Run("countryName and country_name follow the record", func(t *testing.T) {
		for _, name := range []string{"countryName", "country_name"} {
			v, err := New(requestIn("CH", name, nil))
			require.NoError(t, err)
			require.Equal(t, "Switzerland", v, name)
		}
	})

	t.Run("lone country picks a country", func(t *testing.T) {
		r := NewRequest([]string{"country"}, nil, nil)
		v, err := New(r)
		require.NoError(t, err)
		require.Equal(t, existingLocation(r).name, v)
	})

	t.Run("maxLength 2 gives the code", func(t *testing.T) {
		v, err := New(requestIn("CH", "country", schematest.New("string", schematest.WithMaxLength(2))))
		require.NoError(t, err)
		require.Equal(t, "CH", v)
	})

	t.Run("pattern [A-Z]{2} gives the code", func(t *testing.T) {
		v, err := New(requestIn("CH", "country", schematest.New("string", schematest.WithPattern("[A-Z]{2}"))))
		require.NoError(t, err)
		require.Equal(t, "CH", v)
	})

	t.Run("pattern [a-z]{2} gives the code in lower case", func(t *testing.T) {
		v, err := New(requestIn("CH", "country", schematest.New("string", schematest.WithPattern("[a-z]{2}"))))
		require.NoError(t, err)
		require.Equal(t, "ch", v)
	})

	t.Run("enum wins", func(t *testing.T) {
		s := schematest.New("string", schematest.WithEnum([]any{"Atlantis"}))
		v, err := New(requestIn("CH", "country", s))
		require.NoError(t, err)
		require.Equal(t, "Atlantis", v)
	})

	t.Run("no fitting value falls back", func(t *testing.T) {
		v, err := New(requestIn("CH", "country", schematest.New("string", schematest.WithPattern("^[0-9]{3}$"))))
		require.NoError(t, err)
		require.Regexp(t, `^[0-9]{3}$`, v)
	})
}

func TestLocation_CountryCode(t *testing.T) {
	t.Run("code of the record's country", func(t *testing.T) {
		for _, name := range []string{"countryCode", "country_code", "countryIso", "countryIsoCode"} {
			v, err := New(requestIn("CH", name, nil))
			require.NoError(t, err)
			require.Equal(t, "CH", v, name)
		}
	})

	t.Run("standalone countryCode is in the dataset", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			v, err := New(NewRequest([]string{"countryCode"}, schematest.New("string"), nil))
			require.NoError(t, err)
			_, ok := countryByCode(v.(string))
			require.True(t, ok, v)
		}
	})

	t.Run("pattern [a-z]{2} gives lower case", func(t *testing.T) {
		v, err := New(requestIn("CH", "countryCode", schematest.New("string", schematest.WithPattern("^[a-z]{2}$"))))
		require.NoError(t, err)
		require.Equal(t, "ch", v)
	})

	t.Run("enum wins", func(t *testing.T) {
		s := schematest.New("string", schematest.WithEnum([]any{"XX"}))
		v, err := New(requestIn("CH", "countryCode", s))
		require.NoError(t, err)
		require.Equal(t, "XX", v)
	})

	t.Run("country and countryCode of one record fit together", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("countryCode", nil),
			schematest.WithProperty("country", nil),
			schematest.WithRequired("countryCode", "country"),
		)
		for i := 0; i < 30; i++ {
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			c, ok := countryByCode(m["countryCode"].(string))
			require.True(t, ok)
			require.Equal(t, c.name, m["country"])
		}
	})
}

func TestLocation_ConstWins(t *testing.T) {
	t.Run("const wins on a location property", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("country", schematest.New("string", schematest.WithConst("Narnia"))),
			schematest.WithProperty("city", nil),
			schematest.WithRequired("country", "city"),
		)
		for seed := int64(1); seed <= 20; seed++ {
			Seed(seed)
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			require.Equal(t, "Narnia", v.(map[string]any)["country"])
		}
	})
}

func TestLocation_Timezone(t *testing.T) {
	t.Run("zone of the record's country", func(t *testing.T) {
		ch, _ := countryByCode("CH")
		for _, name := range []string{"timezone", "tz", "time_zone"} {
			v, err := New(requestIn("CH", name, schematest.New("string")))
			require.NoError(t, err, name)
			require.Equal(t, ch.timezones[0], v, name)
		}
	})

	t.Run("all zones of a country are picked", func(t *testing.T) {
		Seed(5)
		us, _ := countryByCode("US")
		seen := map[any]struct{}{}
		for i := 0; i < 200; i++ {
			v, err := New(requestIn("US", "timezone", nil))
			require.NoError(t, err)
			seen[v] = struct{}{}
		}
		require.Len(t, seen, len(us.timezones))
	})

	t.Run("standalone timezone belongs to a country of the dataset", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			v, err := New(NewRequest([]string{"timezone"}, schematest.New("string"), nil))
			require.NoError(t, err)
			require.True(t, isTimezoneOfAnyCountry(v.(string)), v)
		}
	})

	t.Run("enum wins", func(t *testing.T) {
		s := schematest.New("string", schematest.WithEnum([]any{"UTC"}))
		v, err := New(requestIn("CH", "timezone", s))
		require.NoError(t, err)
		require.Equal(t, "UTC", v)
	})

	t.Run("a too short maxLength falls back to a random string", func(t *testing.T) {
		v, err := New(requestIn("CH", "timezone", schematest.New("string", schematest.WithMaxLength(3))))
		require.NoError(t, err)
		require.LessOrEqual(t, len(v.(string)), 3)
	})

	t.Run("a pattern that no zone matches falls back to the pattern", func(t *testing.T) {
		v, err := New(requestIn("CH", "timezone", schematest.New("string", schematest.WithPattern("^[0-9]{3}$"))))
		require.NoError(t, err)
		require.Regexp(t, `^[0-9]{3}$`, v)
	})

	t.Run("timezone and city of one record fit in both orders", func(t *testing.T) {
		for _, names := range [][]string{{"timezone", "city"}, {"city", "timezone"}} {
			s := schematest.New("object",
				schematest.WithProperty(names[0], nil),
				schematest.WithProperty(names[1], nil),
				schematest.WithRequired(names...),
			)
			for i := 0; i < 30; i++ {
				v, err := New(NewRequest(nil, s, nil))
				require.NoError(t, err)
				m := v.(map[string]any)
				c := countryOfCity(t, m["city"].(string))
				require.Contains(t, c.timezones, m["timezone"])
			}
		}
	})

	t.Run("nested address and parent share the country", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("timezone", nil),
			schematest.WithProperty("address", schematest.New("object",
				schematest.WithProperty("countryCode", nil),
				schematest.WithRequired("countryCode"),
			)),
			schematest.WithRequired("timezone", "address"),
		)
		for i := 0; i < 30; i++ {
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			c, ok := countryByCode(m["address"].(map[string]any)["countryCode"].(string))
			require.True(t, ok)
			require.Contains(t, c.timezones, m["timezone"])
		}
	})
}

func isTimezoneOfAnyCountry(zone string) bool {
	for _, c := range countries {
		if slices.Contains(c.timezones, zone) {
			return true
		}
	}
	return false
}

// countryOfCity returns the country that has a city with the given name, cities are unique
// across the dataset.
func countryOfCity(t *testing.T, name string) *country {
	t.Helper()
	for _, c := range countries {
		if c.hasCity(name) {
			return c
		}
	}
	require.FailNow(t, "unknown city", name)
	return nil
}
