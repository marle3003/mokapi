package generator

import (
	"mokapi/schema/json/schema/schematest"
	"net/mail"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func TestStringEmail(t *testing.T) {
	testcases := []struct {
		name string
		req  *Request
		test func(t *testing.T, v interface{}, err error)
	}{
		{
			name: "email",
			req: &Request{
				Path:   []string{"email"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "annalise.hermann@elliott.org", v)
			},
		},
		{
			name: "email no schema",
			req: &Request{
				Path: []string{"email"},
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "annalise.hermann@elliott.org", v)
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

func TestEmailAddressProperty(t *testing.T) {
	t.Run("uses the person name like email does", func(t *testing.T) {
		v, err := New(&Request{
			Schema: schematest.New("object",
				schematest.WithProperty("firstName", schematest.New("string")),
				schematest.WithProperty("lastName", schematest.New("string")),
				schematest.WithProperty("emailAddress", schematest.New("string")),
				schematest.WithRequired("firstName", "lastName", "emailAddress"),
			),
		})

		require.NoError(t, err)
		obj := v.(map[string]any)
		first := strings.ToLower(obj["firstName"].(string))
		last := strings.ToLower(obj["lastName"].(string))
		require.True(t, strings.HasPrefix(obj["emailAddress"].(string), first+"."+last+"@"), "%v", obj)
	})

	t.Run("compound and spelled variants are emails", func(t *testing.T) {
		for _, name := range []string{"customerEmailAddress", "emailAddress", "email_address"} {
			t.Run(name, func(t *testing.T) {
				Seed(1234567)

				v, err := New(&Request{Path: []string{name}, Schema: schematest.New("string")})

				require.NoError(t, err)
				_, err = mail.ParseAddress(v.(string))
				require.NoError(t, err, "%v", v)
			})
		}
	})

	t.Run("array items are emails", func(t *testing.T) {
		v, err := New(&Request{
			Path: []string{"emailAddresses"},
			Schema: schematest.New("array",
				schematest.WithItems("string"),
				schematest.WithMinItems(3),
				schematest.WithMaxItems(3),
			),
		})

		require.NoError(t, err)
		items := v.([]any)
		require.Len(t, items, 3)
		for _, item := range items {
			_, err = mail.ParseAddress(item.(string))
			require.NoError(t, err, "%v", item)
		}
	})
}

func TestFakeEmailDomain(t *testing.T) {
	email := func(values map[string]any) string {
		Seed(1234567)
		r := &Request{Path: []string{"email"}, Schema: schematest.New("string"), Context: &Context{Values: values}}
		v, err := New(r)
		require.NoError(t, err)
		return v.(string)
	}
	domainOfEmail := func(s string) string { return s[strings.LastIndex(s, "@")+1:] }

	testcases := []struct {
		name   string
		values map[string]any
		domain string
	}{
		{"company", map[string]any{"company": "Golden Helix"}, "goldenhelix.com"},
		{"domain", map[string]any{"domain": "Example.org"}, "example.org"},
		{"website", map[string]any{"website": "www.golden-helix.com"}, "golden-helix.com"},
		{"website as url", map[string]any{"website": "https://www.golden-helix.com/x"}, "golden-helix.com"},
		{"website wins over domain and company", map[string]any{"website": "a.com", "domain": "b.com", "company": "C"}, "a.com"},
		{"domain wins over company", map[string]any{"domain": "b.com", "company": "C"}, "b.com"},
		{"company without usable letters is ignored", map[string]any{"company": "&&"}, ""},
		{"website without host is ignored", map[string]any{"website": "", "company": "Golden Helix"}, "goldenhelix.com"},
		{"company of another type is ignored", map[string]any{"company": 12}, ""},
	}
	for _, tc := range testcases {
		t.Run("without names, "+tc.name, func(t *testing.T) {
			got := email(tc.values)
			_, err := mail.ParseAddress(got)
			require.NoError(t, err)
			if tc.domain == "" {
				require.Equal(t, "annalise.hermann@elliott.org", got, "unchanged")
			} else {
				require.Equal(t, tc.domain, domainOfEmail(got))
			}
		})

		t.Run("with names, "+tc.name, func(t *testing.T) {
			values := map[string]any{"firstname": "Laura", "lastname": "Keller"}
			for k, v := range tc.values {
				values[k] = v
			}
			got := email(values)
			require.True(t, strings.HasPrefix(got, "laura.keller@"), got)
			if tc.domain != "" {
				require.Equal(t, tc.domain, domainOfEmail(got))
			}
		})
	}

	t.Run("without any source the person email is unchanged", func(t *testing.T) {
		Seed(1234567)
		withDomain := email(map[string]any{"firstname": "Laura", "lastname": "Keller"})
		require.Equal(t, "laura.keller@central24-7.biz", withDomain)
	})
}
