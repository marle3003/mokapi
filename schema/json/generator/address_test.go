package generator

import (
	"mokapi/schema/json/schema/schematest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAddress(t *testing.T) {
	testcases := []struct {
		name    string
		request *Request
		test    func(t *testing.T, v any, err error)
	}{
		{
			name: "city",
			request: &Request{
				Path: []string{"city"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Ottawa", v)
			},
		},
		{
			name: "city",
			request: &Request{
				Path:   []string{"city"},
				Schema: schematest.New("integer"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(3282), v)
			},
		},
		{
			name: "city array",
			request: &Request{
				Path: []string{"cities"}, Schema: schematest.New("array", schematest.WithMinItems(1))},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{"Berlin"}, v)
			},
		},
		{
			name: "zip",
			request: &Request{
				Path: []string{"zip"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "J2V 2M1", v)
			},
		},
		{
			name: "zip with pattern should use pattern",
			request: &Request{
				Path:   []string{"zip"},
				Schema: schematest.New("string", schematest.WithPattern("[0-9]{4}")),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "8029", v)
			},
		},
		{
			name: "zipCode",
			request: &Request{
				Path: []string{"zipCode"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "J2V 2M1", v)
			},
		},
		{
			name: "postcode any type",
			request: &Request{
				Path: []string{"postcode"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "J2V 2M1", v)
			},
		},
		{
			name: "postcode integer",
			request: &Request{
				Path:   []string{"postcode"},
				Schema: schematest.New("integer"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(360022), v)
			},
		},
		{
			name: "postcode number",
			request: &Request{
				Path:   []string{"postcode"},
				Schema: schematest.New("number"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, float64(360022), v)
			},
		},
		{
			name: "postcode string min and max",
			request: &Request{
				Path:   []string{"postcode"},
				Schema: schematest.New("string", schematest.WithMinLength(5), schematest.WithMaxLength(5)),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "93600", v)
			},
		},
		{
			name: "zip with min & max",
			request: &Request{
				Path: []string{"zip"},
				Schema: schematest.New("integer",
					schematest.WithMinimum(1000),
					schematest.WithMaximum(9999),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(9360), v)
			},
		},
		{
			name:    "postcodes",
			request: &Request{Path: []string{"postcodes"}},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{}, v)
			},
		},
		{
			name: "postcodes with min & max",
			request: &Request{
				Path: []string{"postcodes"},
				Schema: schematest.New("array",
					schematest.WithMinItems(1),
					schematest.WithItems(
						"integer",
						schematest.WithMinimum(1000),
						schematest.WithMaximum(9999),
					)),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{int64(9360)}, v)
			},
		},
		{
			name: "postal_code",
			request: &Request{
				Path: []string{"postal_code"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "J2V 2M1", v)
			},
		},
		{
			name: "longitude",
			request: &Request{
				Path: []string{"longitude"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, 90.354201, v)
			},
		},
		{
			name: "latitude",
			request: &Request{
				Path: []string{"latitude"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, 45.1771, v)
			},
		},
		{
			name: "coAddress",
			request: &Request{
				Path:   []string{"coAddress"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Aria Hernandez", v)
			},
		},
		{
			name: "street",
			request: &Request{
				Path:   []string{"street"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "73 King Street", v)
			},
		},
		{
			name: "address - country",
			request: &Request{
				Path: []string{"address"},
				Schema: schematest.New("object",
					schematest.WithProperty("country", schematest.New("string", schematest.WithMaxLength(2))),
					schematest.WithRequired("country"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"country": "CA"}, v)
			},
		},
		{
			name: "open address",
			request: &Request{
				Path: []string{"address"},
				Schema: schematest.New("object",
					schematest.WithProperty("line1", schematest.New("string")),
					schematest.WithProperty("line2", schematest.New("string")),
					schematest.WithProperty("line3", schematest.New("string")),
					schematest.WithProperty("country", schematest.New("string")),
					schematest.WithRequired("line1", "line2", "line3", "country"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"line1":   "Emily Nelson",
					"line2":   "44 Bloor Street",
					"line3":   "Winnipeg MB R3C 0A5",
					"country": "Canada",
				}, v)
			},
		},
		{
			name: "houseNumber",
			request: &Request{
				Path: []string{"address"},
				Schema: schematest.New("object",
					schematest.WithProperty("houseNumber", schematest.New("string")),
					schematest.WithRequired("houseNumber"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"houseNumber": "10"}, v)
			},
		},
		{
			name: "houseNumber",
			request: &Request{
				Path: []string{"address"},
				Schema: schematest.New("object",
					schematest.WithProperty("houseNumber", schematest.New("integer", schematest.WithMinimum(110))),
					schematest.WithRequired("houseNumber"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"houseNumber": int64(32824)}, v)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			Seed(1234567)

			v, err := New(tc.request)
			tc.test(t, v, err)
		})
	}
}

func TestAddress_Location(t *testing.T) {
	t.Run("city is a city of the country", func(t *testing.T) {
		for _, c := range countries {
			for i := 0; i < 20; i++ {
				v, err := New(requestIn(c.code, "city", nil))
				require.NoError(t, err)
				require.True(t, c.hasCity(v.(string)), "%v is not a city of %v", v, c.code)
			}
		}
	})

	t.Run("lone city picks a country and keeps it", func(t *testing.T) {
		r := NewRequest([]string{"city"}, nil, nil)
		v, err := New(r)
		require.NoError(t, err)

		c := existingLocation(r)
		require.NotNil(t, c)
		require.True(t, c.hasCity(v.(string)))
	})

	t.Run("city with maxLength 3 falls back", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			v, err := New(NewRequest([]string{"city"}, schematest.New("string", schematest.WithMaxLength(3)), nil))
			require.NoError(t, err)
			require.LessOrEqual(t, len(v.(string)), 3)
		}
	})

	t.Run("city integer schema is unchanged", func(t *testing.T) {
		v, err := New(requestIn("CH", "city", schematest.New("integer")))
		require.NoError(t, err)
		require.IsType(t, int64(0), v)
	})

	t.Run("zip matches the format of every country", func(t *testing.T) {
		for _, c := range countries {
			re := zipRegexp(c.zipFormat)
			for i := 0; i < 20; i++ {
				for _, name := range []string{"zip", "zipCode", "postalCode"} {
					v, err := New(requestIn(c.code, name, nil))
					require.NoError(t, err)
					require.Regexp(t, re, v, c.code)
				}
			}
		}
	})

	t.Run("zip belongs to the city of the record", func(t *testing.T) {
		for _, c := range countries {
			for _, ct := range c.cities {
				r := requestIn(c.code, "zip", nil)
				r.Context.Values["city"] = ct.name

				v, err := New(r)
				require.NoError(t, err)
				require.Equal(t, ct.zip, v)
			}
		}
	})

	t.Run("zip of a city from another country uses the country format", func(t *testing.T) {
		r := requestIn("CH", "zip", nil)
		r.Context.Values["city"] = "Tokyo"

		v, err := New(r)
		require.NoError(t, err)
		require.Regexp(t, zipRegexp("####"), v)
	})

	t.Run("zip is generated after city in an object", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("zip", nil),
			schematest.WithProperty("city", nil),
			schematest.WithRequired("zip", "city"),
		)
		for i := 0; i < 30; i++ {
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			found := false
			for _, c := range countries {
				for _, ct := range c.cities {
					if ct.name == m["city"] && ct.zip == m["zip"] {
						found = true
					}
				}
			}
			require.True(t, found, "zip does not belong to city: %v", m)
		}
	})

	t.Run("zip integer schema gives an integer", func(t *testing.T) {
		v, err := New(requestIn("CH", "zip", schematest.New("integer")))
		require.NoError(t, err)
		require.IsType(t, int64(0), v)
	})

	t.Run("zip integer schema with letters in the format falls back", func(t *testing.T) {
		v, err := New(requestIn("CA", "zip", schematest.New("integer")))
		require.NoError(t, err)
		require.IsType(t, int64(0), v)
	})

	t.Run("zip with pattern does not choose a country", func(t *testing.T) {
		r := NewRequest([]string{"zip"}, schematest.New("string", schematest.WithPattern("^[0-9]{4}$")), nil)

		v, err := New(r)
		require.NoError(t, err)
		require.Regexp(t, `^[0-9]{4}$`, v)
		require.Nil(t, existingLocation(r))
	})

	t.Run("street has a number and a street of the country", func(t *testing.T) {
		for _, c := range countries {
			for i := 0; i < 20; i++ {
				v, err := New(requestIn(c.code, "street", nil))
				require.NoError(t, err)
				found := false
				for _, name := range c.streets {
					if c.numberFirst && strings.HasSuffix(v.(string), " "+name) ||
						!c.numberFirst && strings.HasPrefix(v.(string), name+" ") {
						found = true
					}
				}
				require.True(t, found, "%v is not a street of %v", v, c.code)
			}
		}
	})

	t.Run("street with maxLength falls back", func(t *testing.T) {
		v, err := New(requestIn("DE", "street", schematest.New("string", schematest.WithMaxLength(4))))
		require.NoError(t, err)
		require.LessOrEqual(t, len(v.(string)), 4)
	})
}

func TestAddress_State(t *testing.T) {
	t.Run("state is the state of the city", func(t *testing.T) {
		for _, c := range countries {
			for _, ct := range c.cities {
				for _, name := range []string{"state", "region", "province"} {
					r := requestIn(c.code, name, nil)
					r.Context.Values["city"] = ct.name

					v, err := New(r)
					require.NoError(t, err)
					require.Equal(t, ct.state.name, v, "%v in %v", name, c.code)
				}
			}
		}
	})

	t.Run("state code with maxLength 2", func(t *testing.T) {
		r := requestIn("US", "state", schematest.New("string", schematest.WithMaxLength(2)))
		r.Context.Values["city"] = "Los Angeles"

		v, err := New(r)
		require.NoError(t, err)
		require.Equal(t, "CA", v)
	})

	t.Run("state of a city that is not in the country is a state of the country", func(t *testing.T) {
		r := requestIn("CH", "state", nil)
		r.Context.Values["city"] = "Tokyo"

		v, err := New(r)
		require.NoError(t, err)
		require.True(t, countryByName(t, "Switzerland").hasState(v.(string)), "%v", v)
	})

	t.Run("state without a location is not tied to a country", func(t *testing.T) {
		r := NewRequest([]string{"state"}, schematest.New("string", schematest.WithEnum([]any{"open", "closed"})), nil)

		v, err := New(r)
		require.NoError(t, err)
		require.Contains(t, []any{"open", "closed"}, v)
		require.Nil(t, existingLocation(r))
	})

	t.Run("state is generated after the city of the object", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("state", nil),
			schematest.WithProperty("city", nil),
			schematest.WithRequired("state", "city"),
		)
		for i := 0; i < 30; i++ {
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			found := false
			for _, c := range countries {
				for _, ct := range c.cities {
					if ct.name == m["city"] && ct.state.name == m["state"] {
						found = true
					}
				}
			}
			require.True(t, found, "state does not belong to city: %v", m)
		}
	})

	t.Run("state of an order is not affected", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("orderId", schematest.New("integer")),
			schematest.WithProperty("state", schematest.New("string", schematest.WithEnum([]any{"open", "closed"}))),
			schematest.WithRequired("orderId", "state"),
		)
		v, err := New(NewRequest(nil, s, nil))
		require.NoError(t, err)
		require.Contains(t, []any{"open", "closed"}, v.(map[string]any)["state"])
	})
}

func TestAddress_Record(t *testing.T) {
	t.Run("address of any type belongs to one country", func(t *testing.T) {
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"address"}, nil, nil))
			require.NoError(t, err)
			m := v.(map[string]any)

			c := countryByName(t, m["country"].(string))
			ct := c.cityNamed(m["city"])
			require.NotNil(t, ct, "%v", m)
			require.Equal(t, ct.zip, m["zip"])
			require.Equal(t, ct.state.name, m["state"])
			require.True(t, strings.HasPrefix(m["address"].(string), m["street"].(string)+", "+ct.name), "%v", m)
			require.Contains(t, m, "latitude")
			require.Contains(t, m, "longitude")
		}
	})

	t.Run("address of any type in a given country", func(t *testing.T) {
		v, err := New(requestIn("JP", "address", nil))
		require.NoError(t, err)
		require.Equal(t, "Japan", v.(map[string]any)["country"])
	})

	t.Run("line1 to line3 and country of an address belong to one country", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("line1", schematest.New("string")),
			schematest.WithProperty("line2", schematest.New("string")),
			schematest.WithProperty("line3", schematest.New("string")),
			schematest.WithProperty("country", schematest.New("string")),
			schematest.WithRequired("line1", "line2", "line3", "country"),
		)
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"address"}, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)

			c := countryByName(t, m["country"].(string))
			found := false
			for _, ct := range c.cities {
				if strings.HasPrefix(m["line3"].(string), ct.name+" ") && strings.HasSuffix(m["line3"].(string), " "+ct.zip) {
					found = true
				}
			}
			require.True(t, found, "line3 does not belong to %v: %v", c.code, m)
			require.Regexp(t, `\d`, m["line2"], "%v", m)
		}
	})
}
