package generator

import (
	"fmt"
	"math"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"strconv"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func TestCurrency(t *testing.T) {
	testcases := []struct {
		name string
		req  *Request
		test func(t *testing.T, v any, err error)
	}{
		{
			name: "currency",
			req: &Request{
				Path:   []string{"currency"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "BIF", v)
			},
		},
		{
			name: "currency object no properties",
			req: &Request{
				Path:   []string{"currency"},
				Schema: schematest.New("object"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"code": "BIF", "name": "Burundi Franc"}, v)
			},
		},
		{
			name: "currency object no properties",
			req: &Request{
				Path: []string{"currency"},
				Schema: schematest.New("object",
					schematest.WithProperty("code", nil),
					schematest.WithProperty("name", nil),
					schematest.WithRequired("code", "name"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"code": "BIF", "name": "Burundi Franc"}, v)
			},
		},
		{
			name: "price",
			req: &Request{
				Path:   []string{"price"},
				Schema: schematest.New("number"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, 99.9, v)
			},
		},
		{
			name: "price with max=99",
			req: &Request{
				Path:   []string{"price"},
				Schema: schematest.New("number", schematest.WithMaximum(99)),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, 10.7, v)
			},
		},
		{
			name: "price object",
			req: &Request{
				Path: []string{"price"},
				Schema: schematest.New("object",
					schematest.WithProperty("value", schematest.New("integer")),
					schematest.WithProperty("currency", schematest.New("string")),
					schematest.WithProperty("currencyName", schematest.New("string")),
					schematest.WithRequired("value", "currency", "currencyName"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"currency":     "HTG",
					"currencyName": "Haiti Gourde",
					"value":        int64(99),
				}, v)
			},
		},
		{
			name: "price object using amount",
			req: &Request{
				Path: []string{"price"},
				Schema: schematest.New("object",
					schematest.WithProperty("amount", schematest.New("number")),
					schematest.WithProperty("currency", schematest.New("string")),
					schematest.WithProperty("currencyName", schematest.New("string")),
					schematest.WithRequired("amount", "currency", "currencyName"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"currency":     "HTG",
					"currencyName": "Haiti Gourde",
					"amount":       99.9,
				}, v)
			},
		},
		{
			name: "credit_card",
			req: &Request{
				Schema: schematest.New("object",
					schematest.WithProperty("credit_card", schematest.New("number")),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"credit_card": 4.28241936002255e+14,
				}, v)
			},
		},
		{
			name: "creditCard",
			req: &Request{
				Schema: schematest.New("object",
					schematest.WithProperty("creditCard", schematest.New("number")),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"creditCard": 4.28241936002255e+14,
				}, v)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			gofakeit.Seed(1234567)
			Seed(1234567)

			v, err := New(tc.req)
			tc.test(t, v, err)
		})
	}
}

func TestCurrency_Location(t *testing.T) {
	t.Run("currency of the country", func(t *testing.T) {
		for _, c := range countries {
			v, err := New(requestIn(c.code, "currency", schematest.New("string")))
			require.NoError(t, err)
			require.Equal(t, c.currency, v)
		}
	})

	t.Run("currency object of the country", func(t *testing.T) {
		for _, c := range countries {
			v, err := New(requestIn(c.code, "currency", schematest.New("object")))
			require.NoError(t, err)
			m := v.(map[string]any)
			require.Equal(t, c.currency, m["code"])
			require.NotEmpty(t, m["name"], c.currency)
		}
	})

	t.Run("currency name follows the currency of the country", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("currency", nil),
			schematest.WithProperty("currencyName", nil),
			schematest.WithRequired("currency", "currencyName"),
		)
		r := NewRequest(nil, s, nil)
		r.Context.Values[locationKey] = "CH"

		v, err := New(r)
		require.NoError(t, err)
		require.Equal(t, "CHF", v.(map[string]any)["currency"])
	})

	t.Run("currency does not choose a country", func(t *testing.T) {
		r := NewRequest([]string{"currency"}, schematest.New("string"), nil)

		_, err := New(r)
		require.NoError(t, err)
		require.Nil(t, existingLocation(r))
	})

	t.Run("currency follows the country of the address in an object", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("country", nil),
			schematest.WithProperty("currency", nil),
			schematest.WithRequired("country", "currency"),
		)
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			require.Equal(t, countryByName(t, m["country"].(string)).currency, m["currency"], "%v", m)
		}
	})
}

func fakeMoney(t *testing.T, name string, s *schema.Schema) any {
	t.Helper()
	v, err := New(NewRequest([]string{name}, s, nil))
	require.NoError(t, err)
	return v
}

// requireCents checks that a price has at most two decimals.
func requireCents(t *testing.T, v float64) {
	t.Helper()
	cents := v * 100
	require.InDelta(t, math.Round(cents), cents, 1e-6, "%v has more than two decimals", v)
}

func TestMoney(t *testing.T) {
	t.Run("default range is 1 to 1000 with two decimals", func(t *testing.T) {
		for _, name := range []string{"price", "priceValue", "priceAmount", "amount", "total"} {
			for seed := int64(1); seed <= 100; seed++ {
				Seed(seed)
				v := fakeMoney(t, name, schematest.New("number")).(float64)
				require.GreaterOrEqual(t, v, 1.0, name)
				require.LessOrEqual(t, v, 1000.0, name)
				requireCents(t, v)
			}
		}
	})

	t.Run("without schema it is a number", func(t *testing.T) {
		v := fakeMoney(t, "price", nil)
		require.IsType(t, float64(0), v)
	})

	t.Run("same seed gives the same price", func(t *testing.T) {
		Seed(9)
		a := fakeMoney(t, "price", schematest.New("number"))
		Seed(9)
		b := fakeMoney(t, "price", schematest.New("number"))
		require.Equal(t, a, b)
	})

	t.Run("a price is not always the same", func(t *testing.T) {
		seen := map[any]struct{}{}
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			seen[fakeMoney(t, "price", schematest.New("number"))] = struct{}{}
		}
		require.Greater(t, len(seen), 40)
	})

	bounds := []struct {
		name     string
		opts     []schematest.SchemaOptions
		min, max float64
	}{
		{"only minimum", []schematest.SchemaOptions{schematest.WithMinimum(500)}, 500, 1000},
		{"only maximum", []schematest.SchemaOptions{schematest.WithMaximum(99)}, 1, 99},
		{"both", []schematest.SchemaOptions{schematest.WithMinimum(10), schematest.WithMaximum(20)}, 10, 20},
		{"minimum below the default", []schematest.SchemaOptions{schematest.WithMinimum(0)}, 0, 1000},
		{"minimum above the default maximum widens the maximum", []schematest.SchemaOptions{schematest.WithMinimum(5000)}, 5000, 6000},
		{"maximum below the default minimum starts at 0", []schematest.SchemaOptions{schematest.WithMaximum(0.5)}, 0, 0.5},
		{"exclusive maximum below the default minimum starts at 0", []schematest.SchemaOptions{schematest.WithExclusiveMaximum(0.5)}, 0, 0.5},
		{"negative maximum keeps the default width", []schematest.SchemaOptions{schematest.WithMaximum(-10)}, -1010, -10},
		{"decimal bounds", []schematest.SchemaOptions{schematest.WithMinimum(1.1), schematest.WithMaximum(1.3)}, 1.1, 1.3},
		{"single value", []schematest.SchemaOptions{schematest.WithMinimum(7.25), schematest.WithMaximum(7.25)}, 7.25, 7.25},
	}
	for _, tc := range bounds {
		t.Run(tc.name, func(t *testing.T) {
			for seed := int64(1); seed <= 100; seed++ {
				Seed(seed)
				v := fakeMoney(t, "amount", schematest.New("number", tc.opts...)).(float64)
				require.GreaterOrEqual(t, v, tc.min)
				require.LessOrEqual(t, v, tc.max)
				requireCents(t, v)
			}
		})
	}

	t.Run("integer with a maximum below 1 gives 0", func(t *testing.T) {
		for seed := int64(1); seed <= 20; seed++ {
			Seed(seed)
			require.Equal(t, int64(0), fakeMoney(t, "total", schematest.New("integer", schematest.WithMaximum(0.5))))
		}
	})

	t.Run("two conflicting bounds are an error", func(t *testing.T) {
		s := schematest.New("number", schematest.WithMinimum(10), schematest.WithMaximum(5))
		_, err := New(NewRequest([]string{"price"}, s, nil))
		require.Error(t, err)
	})

	t.Run("exclusive bounds are never reached", func(t *testing.T) {
		s := schematest.New("number", schematest.WithExclusiveMinimum(1), schematest.WithExclusiveMaximum(1.03))
		seen := map[any]struct{}{}
		for seed := int64(1); seed <= 100; seed++ {
			Seed(seed)
			v := fakeMoney(t, "price", s).(float64)
			require.Greater(t, v, 1.0)
			require.Less(t, v, 1.03)
			seen[v] = struct{}{}
		}
		require.Len(t, seen, 2)
	})

	t.Run("exclusive minimum 0 gives at least one cent", func(t *testing.T) {
		s := schematest.New("number", schematest.WithExclusiveMinimum(0), schematest.WithMaximum(0.02))
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			v := fakeMoney(t, "total", s).(float64)
			require.Greater(t, v, 0.0)
			require.LessOrEqual(t, v, 0.02)
		}
	})

	t.Run("no price with two decimals between exclusive bounds is an error", func(t *testing.T) {
		s := schematest.New("number", schematest.WithExclusiveMinimum(1), schematest.WithExclusiveMaximum(1.01))
		_, err := New(NewRequest([]string{"price"}, s, nil))
		require.Error(t, err)
	})

	multiples := []float64{5, 0.5, 0.05, 0.25}
	for _, m := range multiples {
		t.Run(fmt.Sprintf("multipleOf %v", m), func(t *testing.T) {
			for seed := int64(1); seed <= 200; seed++ {
				Seed(seed)
				s := schematest.New("number", schematest.WithMultipleOf(m), schematest.WithMaximum(20))
				v := fakeMoney(t, "amount", s).(float64)
				require.GreaterOrEqual(t, v, 1.0)
				require.LessOrEqual(t, v, 20.0)
				q := v / m
				require.InDelta(t, math.Round(q), q, 1e-6, "%v is not a multiple of %v", v, m)
			}
		})
	}

	t.Run("multipleOf reaches the maximum", func(t *testing.T) {
		s := schematest.New("number", schematest.WithMultipleOf(5), schematest.WithMinimum(5), schematest.WithMaximum(10))
		seen := map[any]struct{}{}
		for seed := int64(1); seed <= 100; seed++ {
			Seed(seed)
			seen[fakeMoney(t, "amount", s)] = struct{}{}
		}
		require.Equal(t, map[any]struct{}{5.0: {}, 10.0: {}}, seen)
	})

	t.Run("multipleOf with an exclusive maximum", func(t *testing.T) {
		s := schematest.New("number", schematest.WithMultipleOf(5), schematest.WithMinimum(5), schematest.WithExclusiveMaximum(10))
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			require.Equal(t, 5.0, fakeMoney(t, "amount", s))
		}
	})

	t.Run("no multiple in range is an error", func(t *testing.T) {
		s := schematest.New("number", schematest.WithMultipleOf(5000))
		_, err := New(NewRequest([]string{"price"}, s, nil))
		require.Error(t, err)
	})

	t.Run("integer", func(t *testing.T) {
		for seed := int64(1); seed <= 100; seed++ {
			Seed(seed)
			v := fakeMoney(t, "total", schematest.New("integer")).(int64)
			require.GreaterOrEqual(t, v, int64(1))
			require.LessOrEqual(t, v, int64(1000))
		}
	})

	t.Run("integer with bounds and multipleOf", func(t *testing.T) {
		s := schematest.New("integer", schematest.WithMinimum(0), schematest.WithMaximum(100), schematest.WithMultipleOf(25))
		seen := map[any]struct{}{}
		for seed := int64(1); seed <= 200; seed++ {
			Seed(seed)
			v := fakeMoney(t, "total", s).(int64)
			require.Zero(t, v%25)
			seen[v] = struct{}{}
		}
		require.Len(t, seen, 5)
	})

	t.Run("integer with exclusive bounds", func(t *testing.T) {
		s := schematest.New("integer", schematest.WithExclusiveMinimum(0), schematest.WithExclusiveMaximum(3))
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			v := fakeMoney(t, "total", s).(int64)
			require.True(t, v == 1 || v == 2, v)
		}
	})

	t.Run("integer int32", func(t *testing.T) {
		v := fakeMoney(t, "price", schematest.New("integer", schematest.WithFormat("int32")))
		require.IsType(t, int32(0), v)
	})

	t.Run("string has two decimals", func(t *testing.T) {
		for seed := int64(1); seed <= 100; seed++ {
			Seed(seed)
			v := fakeMoney(t, "price", schematest.New("string"))
			require.Regexp(t, `^\d+\.\d{2}$`, v)
			f, err := strconv.ParseFloat(v.(string), 64)
			require.NoError(t, err)
			require.GreaterOrEqual(t, f, 1.0)
			require.LessOrEqual(t, f, 1000.0)
		}
	})

	t.Run("string honours a pattern it fits", func(t *testing.T) {
		v := fakeMoney(t, "price", schematest.New("string", schematest.WithPattern(`^\d{3}\.\d{2}$`)))
		require.Regexp(t, `^\d{3}\.\d{2}$`, v)
	})

	t.Run("string with a pattern that does not fit falls back", func(t *testing.T) {
		v := fakeMoney(t, "price", schematest.New("string", schematest.WithPattern(`^EUR-[a-z]{3}$`)))
		require.Regexp(t, `^EUR-[a-z]{3}$`, v)
	})

	t.Run("string with a maxLength that is too short falls back", func(t *testing.T) {
		v := fakeMoney(t, "price", schematest.New("string", schematest.WithMaxLength(2)))
		require.LessOrEqual(t, len(v.(string)), 2)
	})

	t.Run("enum wins", func(t *testing.T) {
		s := schematest.New("number", schematest.WithEnum([]any{9.5}))
		require.Equal(t, 9.5, fakeMoney(t, "price", s))
	})

	t.Run("a boolean price is not supported", func(t *testing.T) {
		v := fakeMoney(t, "price", schematest.New("boolean"))
		require.IsType(t, true, v)
	})
}
