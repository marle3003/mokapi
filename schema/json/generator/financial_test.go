package generator

import (
	"mokapi/schema/json/schema/schematest"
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
				require.Equal(t, 750983.89, v)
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
				require.Equal(t, 74.34, v)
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
					"value":        int64(98999),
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
					"amount":       750983.89,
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
