package generator

import (
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func TestCompany(t *testing.T) {
	testcases := []struct {
		name string
		req  *Request
		test func(t *testing.T, v any, err error)
	}{
		{
			name: "company",
			req: &Request{
				Path:   []string{"company"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Booz Allen Hamilton", v)
			},
		},
		{
			name: "companyName",
			req: &Request{
				Path:   []string{"companyName"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Booz Allen Hamilton", v)
			},
		},
		{
			name: "industry",
			req: &Request{
				Path:   []string{"industry"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Healthcare", v)
			},
		},
		{
			name: "organization",
			req: &Request{
				Path:   []string{"organization"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Booz Allen Hamilton", v)
			},
		},
		{
			name: "organization name",
			req: &Request{
				Path:   []string{"organization", "name"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Booz Allen Hamilton", v)
			},
		},
		{
			name: "organization fullName",
			req: &Request{
				Path:   []string{"organization", "fullName"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "Booz Allen Hamilton", v)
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

func TestCompanyWritesContext(t *testing.T) {
	testcases := []struct {
		name string
		path []string
		key  string
	}{
		{name: "company", path: []string{"company"}, key: "company"},
		{name: "company name", path: []string{"company", "name"}, key: "company"},
		{name: "company fullName", path: []string{"company", "fullName"}, key: "company"},
		{name: "companyName", path: []string{"companyName"}, key: "company"},
		{name: "organization", path: []string{"organization"}, key: "company"},
		{name: "organization name", path: []string{"organization", "name"}, key: "company"},
		{name: "organizationName", path: []string{"organizationName"}, key: "company"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			Seed(1234567)
			r := &Request{Path: tc.path, Schema: schematest.New("string")}

			v, err := New(r)

			require.NoError(t, err)
			require.Equal(t, v, r.Context.Value(tc.key))
		})
	}

	t.Run("nested write is discarded on Restore", func(t *testing.T) {
		Seed(1234567)
		r := &Request{Path: []string{"company"}, Schema: schematest.New("string"), Context: newContext()}
		r.Context.Snapshot()

		_, err := New(r)
		require.NoError(t, err)
		r.Context.Restore()

		require.False(t, r.Context.Has("company"))
	})
}

func TestCompanyChildNodesAreNamedForDependencies(t *testing.T) {
	names := map[string]bool{}
	for _, n := range companyNodes() {
		for _, c := range n.Children {
			names[c.Name] = true
		}
	}
	require.True(t, names["companyName"])
	require.True(t, names["organizationName"])
	require.False(t, names["name"])
}
