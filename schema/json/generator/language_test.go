package generator

import (
	"mokapi/schema/json/schema/schematest"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func TestLanguage(t *testing.T) {
	testcases := []struct {
		name string
		req  *Request
		test func(t *testing.T, v interface{}, err error)
	}{
		{
			name: "language",
			req: &Request{
				Path:   []string{"language"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "bm", v)
			},
		},
		{
			name: "language with max=2",
			req: &Request{
				Path: []string{"language"},
				Schema: schematest.New("string",
					schematest.WithMaxLength(2),
				),
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "bm", v)
			},
		},
		{
			name: "language with max=5",
			req: &Request{
				Path:   []string{"language"},
				Schema: schematest.New("string", schematest.WithMaxLength(5)),
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "de-DE", v)
			},
		},
		{
			name: "language with max=15",
			req: &Request{
				Path:   []string{"language"},
				Schema: schematest.New("string", schematest.WithMaxLength(15)),
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "Bambara", v)
			},
		},
		{
			name: "language but no schema",
			req: &Request{
				Path: []string{"language"},
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "bm", v)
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

func TestLocale(t *testing.T) {
	t.Run("locale of the record's country", func(t *testing.T) {
		v, err := New(requestIn("JP", "locale", schematest.New("string")))
		require.NoError(t, err)
		require.Equal(t, "ja-JP", v)
	})

	t.Run("all locales of a country are picked", func(t *testing.T) {
		Seed(5)
		seen := map[any]struct{}{}
		for i := 0; i < 200; i++ {
			v, err := New(requestIn("CH", "locale", nil))
			require.NoError(t, err)
			seen[v] = struct{}{}
		}
		require.Equal(t, map[any]struct{}{"de-CH": {}, "fr-CH": {}, "it-CH": {}}, seen)
	})

	t.Run("standalone locale is a locale of the dataset", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			v, err := New(NewRequest([]string{"locale"}, schematest.New("string"), nil))
			require.NoError(t, err)
			require.Regexp(t, `^[a-z]{2,3}-[A-Z]{2}$`, v)
			_, ok := countryByCode(v.(string)[len(v.(string))-2:])
			require.True(t, ok, v)
		}
	})

	t.Run("enum wins", func(t *testing.T) {
		s := schematest.New("string", schematest.WithEnum([]any{"en"}))
		v, err := New(requestIn("CH", "locale", s))
		require.NoError(t, err)
		require.Equal(t, "en", v)
	})

	t.Run("a pattern filters the locales", func(t *testing.T) {
		Seed(2)
		for i := 0; i < 30; i++ {
			v, err := New(requestIn("CH", "locale", schematest.New("string", schematest.WithPattern("^(de|fr)-"))))
			require.NoError(t, err)
			require.Regexp(t, `^(de|fr)-CH$`, v)
		}
	})

	t.Run("a too short maxLength falls back to a random string", func(t *testing.T) {
		v, err := New(requestIn("CH", "locale", schematest.New("string", schematest.WithMaxLength(2))))
		require.NoError(t, err)
		require.LessOrEqual(t, len(v.(string)), 2)
	})

	t.Run("locale and countryCode of one record fit in both orders", func(t *testing.T) {
		for _, names := range [][]string{{"locale", "countryCode"}, {"countryCode", "locale"}} {
			s := schematest.New("object",
				schematest.WithProperty(names[0], nil),
				schematest.WithProperty(names[1], nil),
				schematest.WithRequired(names...),
			)
			for i := 0; i < 30; i++ {
				v, err := New(NewRequest(nil, s, nil))
				require.NoError(t, err)
				m := v.(map[string]any)
				require.True(t, strings.HasSuffix(m["locale"].(string), "-"+m["countryCode"].(string)), "%v", m)
			}
		}
	})

	t.Run("timezone and locale of one record fit", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("timezone", nil),
			schematest.WithProperty("locale", nil),
			schematest.WithRequired("timezone", "locale"),
		)
		for i := 0; i < 30; i++ {
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			code := m["locale"].(string)[3:]
			c, ok := countryByCode(code)
			require.True(t, ok)
			require.Contains(t, c.timezones, m["timezone"])
		}
	})

	t.Run("language is not tied to the locale", func(t *testing.T) {
		v, err := New(requestIn("CH", "language", schematest.New("string", schematest.WithMaxLength(2))))
		require.NoError(t, err)
		require.Len(t, v, 2)
	})
}
