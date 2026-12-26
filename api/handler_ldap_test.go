package api

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/directory"
	"mokapi/runtime"
	"mokapi/runtime/runtimetest"
	"mokapi/try"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHandler_Ldap(t *testing.T) {
	mustTime := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}

	testcases := []struct {
		name         string
		app          func() *runtime.App
		requestUrl   string
		contentType  string
		responseBody string
	}{
		{
			name: "get ldap services",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithLdap(
					&directory.Config{Info: directory.Info{Name: "foo", Description: "bar", Version: "1.0"}},
				))
			},
			requestUrl:   "http://foo.api/api/services",
			contentType:  "application/json",
			responseBody: `[{"name":"foo","description":"bar","version":"1.0","type":"ldap","metrics":{"requests_total":0,"request_timestamp":0}}]`,
		},
		{
			name: "get ldap service",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				cfg := dynamictest.NewConfig(&directory.Config{
					Info:    directory.Info{Name: "foo", Description: "bar", Version: "1.0"},
					Address: "0.0.0.0:389",
				}, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")
				app.Ldap.Add(cfg, enginetest.NewEngine())
				return app
			},
			requestUrl:   "http://foo.api/api/services/ldap/foo",
			contentType:  "application/json",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","server":"0.0.0.0:389","configs":[{"id":"64613435-3062-6462-3033-316532633233","url":"file://foo.yml","provider":"test","time":"2023-12-27T13:01:30Z"}]}`,
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(tc.app(), static.Api{})

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", tc.contentType),
				try.HasBody(tc.responseBody))
		})
	}
}

func TestHandler_Ldap_ServiceHasNoItems(t *testing.T) {
	app := runtimetest.NewApp(runtimetest.WithLdap(
		&directory.Config{Info: directory.Info{Name: "foo", Version: "1.0"}},
	))

	try.Handler(t,
		http.MethodGet,
		"http://foo.api/api/services",
		nil,
		"",
		New(app, static.Api{}),
		try.HasStatusCode(200),
		try.HasBody(`[{"name":"foo","version":"1.0","type":"ldap","metrics":{"requests_total":0,"request_timestamp":0}}]`))
}

// An info without a config snapshot is what a request sees when the last file of a directory is
// removed while the request is running.
func TestHandler_Ldap_ConfigRemoved(t *testing.T) {
	newApp := func() *runtime.App {
		return runtimetest.NewApp(
			runtimetest.WithLdap(&directory.Config{Info: directory.Info{Name: "bar", Version: "1.0"}}),
			runtimetest.WithLdapInfo("foo", &runtime.LdapInfo{}),
		)
	}

	t.Run("service list skips it", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services",
			nil,
			"",
			New(newApp(), static.Api{}),
			try.HasStatusCode(200),
			try.HasBody(`[{"name":"bar","version":"1.0","type":"ldap","metrics":{"requests_total":0,"request_timestamp":0}}]`))
	})

	t.Run("service returns 404", func(t *testing.T) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/ldap/foo",
			nil,
			"",
			New(newApp(), static.Api{}),
			try.HasStatusCode(404))
	})

	t.Run("service returns 404 after the file was removed from the store", func(t *testing.T) {
		app := runtimetest.NewApp()
		file := dynamictest.NewConfig(&directory.Config{Info: directory.Info{Name: "foo"}}, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
		info := app.Ldap.Add(file, enginetest.NewEngine())
		app.Ldap.Remove(file)

		require.Nil(t, info.Config())
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/services/ldap/foo",
			nil,
			"",
			New(app, static.Api{}),
			try.HasStatusCode(404))
	})
}

func TestHandler_Ldap_Entry(t *testing.T) {
	const alice = "cn=alice,ou=people,dc=example,dc=com"

	newApp := func() *runtime.App {
		entries := directory.NewEntryStore()
		entries.Set(alice, directory.Entry{Dn: alice, Attributes: map[string][]string{
			"cn":                 {"alice", "Alice A"},
			"userPassword":       {"secret", "other"},
			"USERPASSWORD;x-foo": {"secret2"},
			"description":        {"userPassword is not here"},
		}})
		entries.Set("", directory.Entry{Dn: "", Attributes: map[string][]string{"objectClass": {"top"}}})
		return runtimetest.NewApp(runtimetest.WithLdap(&directory.Config{Info: directory.Info{Name: "foo"}, Entries: entries}))
	}
	get := func(t *testing.T, app *runtime.App, path string, conditions ...try.ResponseCondition) {
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/ldap/"+path, nil, "", New(app, static.Api{}), conditions...)
	}

	t.Run("attributes with several values, passwords are masked in any case and with options", func(t *testing.T) {
		get(t, newApp(), "foo/entry?dn="+url.QueryEscape(alice),
			try.HasStatusCode(200),
			try.HasHeader("Content-Type", "application/json"),
			try.HasBody(`{"dn":"cn=alice,ou=people,dc=example,dc=com","attributes":{"USERPASSWORD;x-foo":["********"],"cn":["alice","Alice A"],"description":["userPassword is not here"],"userPassword":["********","********"]}}`))
	})

	t.Run("DN is compared like the directory does: case and spaces", func(t *testing.T) {
		get(t, newApp(), "foo/entry?dn="+url.QueryEscape("CN=Alice, OU=People ,dc=Example,DC=com"),
			try.HasStatusCode(200),
			try.AssertBody(func(t *testing.T, body string) {
				require.Contains(t, body, `"dn":"cn=alice,ou=people,dc=example,dc=com"`)
			}))
	})

	t.Run("the root entry has an empty DN", func(t *testing.T) {
		get(t, newApp(), "foo/entry?dn=",
			try.HasStatusCode(200),
			try.HasBody(`{"dn":"","attributes":{"objectClass":["top"]}}`))
	})

	t.Run("unknown DN", func(t *testing.T) {
		get(t, newApp(), "foo/entry?dn="+url.QueryEscape("cn=bob,dc=example,dc=com"), try.HasStatusCode(404))
	})

	t.Run("unknown service", func(t *testing.T) {
		get(t, newApp(), "bar/entry?dn="+url.QueryEscape(alice), try.HasStatusCode(404))
	})

	t.Run("without parameter dn", func(t *testing.T) {
		get(t, newApp(), "foo/entry",
			try.HasStatusCode(400),
			try.HasBody(`{"message":"missing query parameter 'dn'"}`))
	})

	t.Run("a service without config snapshot", func(t *testing.T) {
		app := runtimetest.NewApp(runtimetest.WithLdapInfo("foo", &runtime.LdapInfo{}))
		get(t, app, "foo/entry?dn=", try.HasStatusCode(404))
	})

	t.Run("an entry changed by a client", func(t *testing.T) {
		app := newApp()
		get(t, app, "foo/entry?dn="+url.QueryEscape(alice), try.HasStatusCode(200))

		store := app.Ldap.Get("foo").Config().Entries
		store.Set(alice, directory.Entry{Dn: alice, Attributes: map[string][]string{"cn": {"alice"}, "mail": {"alice@example.com"}}})

		get(t, app, "foo/entry?dn="+url.QueryEscape(alice),
			try.HasStatusCode(200),
			try.HasBody(`{"dn":"cn=alice,ou=people,dc=example,dc=com","attributes":{"cn":["alice"],"mail":["alice@example.com"]}}`))
	})

	t.Run("the service is still served", func(t *testing.T) {
		get(t, newApp(), "foo", try.HasStatusCode(200))
	})
}
