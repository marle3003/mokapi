package mokapi

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"testing"

	"github.com/stretchr/testify/require"
)

// Every type of file that Mokapi registers is found by its header, also if the header is the
// last member, as in a JSON file with sorted keys. The types are registered by init.
func TestRegisteredHeaders_AnyPositionInJson(t *testing.T) {
	testcases := []struct{ header, version string }{
		{"openapi", "3.0.0"},
		{"asyncapi", "2.6.0"},
		{"asyncapi", "3.0.0"},
		{"swagger", "2.0"},
		{"ldap", "1.0"},
		{"smtp", "1.0"},
		{"mail", "1.0"},
	}

	for _, tc := range testcases {
		t.Run(tc.header+" "+tc.version, func(t *testing.T) {
			raw := `{"info": {"title": "x"}, "` + tc.header + `": "` + tc.version + `"}`
			c := dynamictest.NewConfig(nil,
				dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file.json"))),
				dynamictest.WithRaw([]byte(raw)),
			)

			require.NoError(t, dynamic.Parse(c, &dynamictest.Reader{}))
			require.NotNil(t, c.Data(), "the header isn't recognized")
		})
	}
}

// The version of these formats can be a number, as it is usually written in YAML.
func TestRegisteredHeaders_NumberAsVersion(t *testing.T) {
	testcases := []struct{ name, file, raw, err string }{
		{"ldap", "file.json", `{"info": {}, "ldap": 1.0}`, ""},
		{"smtp", "file.json", `{"info": {}, "smtp": 1.0}`, ""},
		{"mail", "file.json", `{"info": {}, "mail": 1.0}`, "field 'mail' expected type string, but got number"},
		{"ldap in yaml", "file.yaml", "ldap: 1.0\n", ""},
		{"smtp in yaml", "file.yaml", "smtp: 1.0\n", ""},
		{"mail in yaml", "file.yaml", "mail: 1.0\ninfo:\n  title: x\n", ""},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := dynamictest.NewConfig(nil,
				dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl(tc.file))),
				dynamictest.WithRaw([]byte(tc.raw)),
			)

			err := dynamic.Parse(c, &dynamictest.Reader{})
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, c.Data())
		})
	}
}

// A data file with e.g. an email address under the name of a header stays data, so a script can
// open it, wherever the member stands.
func TestRegisteredHeaders_DataFileIsNoSpecification(t *testing.T) {
	testcases := []struct{ name, file, raw string }{
		{"mail last", "user.json", `{"id": 1, "mail": "bob@mokapi.io"}`},
		{"mail first", "user.json", `{"mail": "bob@mokapi.io", "id": 1}`},
		{"mail is an object", "user.json", `{"id": 1, "mail": {"address": "bob@mokapi.io"}}`},
		{"mail in yaml", "user.yaml", "id: 1\nmail: bob@mokapi.io\n"},
		{"smtp is a host", "settings.json", `{"port": 25, "smtp": "smtp.mokapi.io"}`},
		{"ldap is a url", "settings.json", `{"port": 389, "ldap": "ldap://mokapi.io"}`},
		{"smtp is an ip address", "settings.json", `{"port": 25, "smtp": "192.168.1.10"}`},
		{"smtp is a port", "settings.json", `{"host": {}, "smtp": 25}`},
		{"ldap is a port", "settings.json", `{"ldap": 389}`},
		{"mail is a count", "stats.json", `{"id": 1, "mail": 3}`},
		{"smtp is an ip address in yaml", "settings.yaml", "port: 25\nsmtp: 192.168.1.10\n"},
		{"ldap is a port in yaml", "settings.yaml", "ldap: 389\n"},
		{"mail is an object in yaml", "user.yaml", "mail:\n  address: bob@mokapi.io\n"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := dynamictest.NewConfig(nil,
				dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl(tc.file))),
				dynamictest.WithRaw([]byte(tc.raw)),
			)

			require.NoError(t, dynamic.Parse(c, &dynamictest.Reader{}))
			require.Nil(t, c.Data())
		})
	}
}
