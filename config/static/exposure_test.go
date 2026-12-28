package static_test

import (
	"fmt"
	"mokapi/config/static"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// fieldOf returns the field of the static config at a path of Go field names, e.g. "Providers.Http.Proxy".
func fieldOf(t *testing.T, path string) reflect.StructField {
	t.Helper()
	typ := reflect.TypeOf(static.Config{})
	var field reflect.StructField
	for _, name := range strings.Split(path, ".") {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Map {
			typ = typ.Elem()
		}
		var ok bool
		field, ok = typ.FieldByName(name)
		require.True(t, ok, "no field %s", name)
		typ = field.Type
	}
	return field
}

// Every field that can hold a value has a class, so adding a field without one fails here
// instead of showing the value of a secret in the dashboard.
func TestExposure_EveryFieldHasAClass(t *testing.T) {
	var check func(typ reflect.Type, path string)
	check = func(typ reflect.Type, path string) {
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			name := path + f.Name
			elem := f.Type
			for elem.Kind() == reflect.Pointer || elem.Kind() == reflect.Slice || elem.Kind() == reflect.Map {
				elem = elem.Elem()
			}
			// a struct has the classes of its fields, except one that also takes a single value like a path
			_, hasValue := reflect.PointerTo(elem).MethodByName("Set")
			if elem.Kind() == reflect.Struct && !hasValue {
				check(elem, name+".")
				continue
			}
			_, ok := static.ClassOf(f)
			require.True(t, ok, "%s has no class, add the tag expose:\"plain|path|url|material|count\" to the field", name)
		}
	}
	check(reflect.TypeOf(static.Config{}), "")
}

func TestExposure_Classes(t *testing.T) {
	cases := map[string]static.Class{
		"Log.Level":                                         static.ClassPlain,
		"Providers.File.Filenames":                          static.ClassPath,
		"Providers.Git.Urls":                                static.ClassUrl,
		"Providers.Git.Repositories.Url":                    static.ClassUrl,
		"Providers.Git.Repositories.Auth.GitHub.PrivateKey": static.ClassMaterial,
		"Providers.Http.Proxy":                              static.ClassUrl,
		"Providers.Http.Ca":                                 static.ClassMaterial,
		"Providers.Npm.Packages.Name":                       static.ClassPath,
		"RootCaCert":                                        static.ClassMaterial,
		"RootCaKey":                                         static.ClassMaterial,
		"Certificates.Static.Cert":                          static.ClassMaterial,
		"Certificates.Static.Key":                           static.ClassMaterial,
		"Configs":                                           static.ClassCount,
		"JavaScript.Modules.Aliases":                        static.ClassPath,
		"Args":                                              static.ClassPath,
	}
	for path, class := range cases {
		got, ok := static.ClassOf(fieldOf(t, path))
		require.True(t, ok, path)
		require.Equal(t, class, got, path)
	}
}

func TestExposure_Url(t *testing.T) {
	exposure := static.NewExposure(&static.Config{})
	field := fieldOf(t, "Providers.Http.Proxy")

	cases := []struct {
		name   string
		raw    string
		shown  string
		secret bool
	}{
		{name: "nothing to hide", raw: "https://example.com/repo.git", shown: "https://example.com/repo.git"},
		{name: "empty", raw: "", shown: ""},
		{name: "user and password", raw: "https://user:pw@example.com/repo.git", shown: "https://example.com/repo.git", secret: true},
		{name: "token as user", raw: "https://TOKEN@example.com/repo.git", shown: "https://example.com/repo.git", secret: true},
		{name: "empty user with a password", raw: "https://:pw@example.com", shown: "https://example.com", secret: true},
		{name: "query values keep their names", raw: "https://example.com/a.yaml?token=abc&v=1", shown: "https://example.com/a.yaml?token=••••••&v=••••••", secret: true},
		{name: "fragment", raw: "https://example.com/a.yaml#secret", shown: "https://example.com/a.yaml", secret: true},
		{name: "everything", raw: "https://u:p@example.com:8443/a?token=abc#frag", shown: "https://example.com:8443/a?token=••••••", secret: true},
		{name: "percent encoded value", raw: "https://example.com/a?token=%41%42", shown: "https://example.com/a?token=••••••", secret: true},
		{name: "percent encoded user", raw: "https://us%40er:p%3Aw@example.com", shown: "https://example.com", secret: true},
		{name: "query that is not key and value", raw: "https://example.com/a?abc123", shown: "https://example.com/a?••••••", secret: true},
		{name: "query with a name that is not a name", raw: "https://example.com/a?SECRET;y=1&b=2", shown: "https://example.com/a?••••••", secret: true},
		{name: "query with a semicolon", raw: "https://example.com/a?x=1;token=SECRET", shown: "https://example.com/a?x=••••••", secret: true},
		{name: "git over https", raw: "git+https://user:pw@example.com/repo.git", shown: "git+https://example.com/repo.git", secret: true},
		{name: "npm", raw: "npm://user:pw@registry.example.com/pkg", shown: "npm://registry.example.com/pkg", secret: true},
		{name: "file url", raw: "file:///tmp/repo", shown: "file:///tmp/repo"},
		{name: "scp like git url", raw: "git@example.com:org/repo.git", shown: static.Masked, secret: true},
		{name: "no scheme", raw: "user:pw@proxy:3128", shown: static.Masked, secret: true},
		{name: "host and port only", raw: "proxy:3128", shown: static.Masked, secret: true},
		{name: "host only", raw: "proxy", shown: static.Masked, secret: true},
		{name: "scheme relative", raw: "//user:pw@proxy:3128", shown: static.Masked, secret: true},
		{name: "opaque", raw: "https:user:pw@proxy", shown: static.Masked, secret: true},
		{name: "invalid", raw: "https://user:pw@exa%zzmple.com/", shown: static.Masked, secret: true},
		{name: "invalid port", raw: "https://user:pw@example.com:port/", shown: static.Masked, secret: true},
		{name: "comma in the user", raw: "https://tok,en@example.com/x", shown: "https://example.com/x", secret: true},
		{name: "comma in the password", raw: "https://user:12,34@example.com/x", shown: "https://example.com/x", secret: true},
		{name: "comma in the query", raw: "npm://example.com/p?a=1,secret", shown: "npm://example.com/p?a=••••••", secret: true},
		{name: "space in the fragment", raw: "https://example.com/x#a secret", shown: static.Masked, secret: true},
		{name: "at sign after the authority", raw: "https://user:12/34@example.com/x", shown: static.Masked, secret: true},
		{name: "several urls in one value", raw: "http://a:pw1@one.com/x,https://two.com/y", shown: static.Masked, secret: true},
		{name: "several urls separated by a space", raw: "http://a:pw1@one.com/x https://two.com/y", shown: static.Masked, secret: true},
		{name: "url that is not at the start", raw: "a.yaml,https://u:pw@example.com/x", shown: static.Masked, secret: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := exposure.Expose(field, tc.raw)
			require.Equal(t, tc.shown, got.Value)
			require.Equal(t, tc.secret, got.Secret)
		})
	}
}

// A file name or package can be given with a URL, and a scheme-less value is not a secret like a proxy is.
func TestExposure_Path(t *testing.T) {
	exposure := static.NewExposure(&static.Config{})
	field := fieldOf(t, "Providers.File.Filenames")

	cases := []struct {
		name   string
		raw    string
		shown  string
		secret bool
	}{
		{name: "relative file", raw: "./specs/petstore.yaml", shown: "./specs/petstore.yaml"},
		{name: "absolute file", raw: "/etc/mokapi/petstore.yaml", shown: "/etc/mokapi/petstore.yaml"},
		{name: "file name with spaces", raw: "my specs/petstore v2.yaml", shown: "my specs/petstore v2.yaml"},
		{name: "windows path", raw: `C:\specs\petstore.yaml`, shown: `C:\specs\petstore.yaml`},
		{name: "package", raw: "mokapi-msw-adapter", shown: "mokapi-msw-adapter"},
		{name: "scoped package with version", raw: "@scope/pkg@1.2.3", shown: "@scope/pkg@1.2.3"},
		{name: "url", raw: "https://user:pw@example.com/a.yaml?token=abc", shown: "https://example.com/a.yaml?token=••••••", secret: true},
		{name: "user and password as opaque url", raw: "user:pw@proxy:3128", shown: static.Masked, secret: true},
		{name: "opaque url", raw: "mailto:user:pw@example.com", shown: static.Masked, secret: true},
		{name: "single letter user as opaque url", raw: "u:pw@proxy:3128", shown: static.Masked, secret: true},
		{name: "scheme relative", raw: "//user:pw@proxy/a.yaml", shown: static.Masked, secret: true},
		{name: "scp like", raw: "git@example.com:org/repo.git", shown: static.Masked, secret: true},
		{name: "query on a name", raw: "a.yaml?token=abc", shown: static.Masked, secret: true},
		{name: "fragment on a name", raw: "a.yaml#abc", shown: static.Masked, secret: true},
		{name: "invalid", raw: "%zz", shown: static.Masked, secret: true},
		{name: "list of names", raw: "a.yaml, b.yaml", shown: "a.yaml, b.yaml"},
		{name: "list with an opaque url", raw: "a/b,user:pw@proxy:3128", shown: static.Masked, secret: true},
		{name: "list with a url", raw: "a.yaml,https://u:pw@example.com/x", shown: static.Masked, secret: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := exposure.Expose(field, tc.raw)
			require.Equal(t, tc.shown, got.Value)
			require.Equal(t, tc.secret, got.Secret)
		})
	}
}

func TestExposure_Material(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(key, []byte("SECRET"), 0o600))
	pem := "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("SECRET", 100) + "\n-----END PRIVATE KEY-----\n"

	t.Run("path of a file", func(t *testing.T) {
		got := static.NewExposure(&static.Config{}).Expose(fieldOf(t, "RootCaKey"), key)
		require.Equal(t, static.Exposed{Value: key}, got)
	})

	t.Run("path that does not exist is content", func(t *testing.T) {
		got := static.NewExposure(&static.Config{}).Expose(fieldOf(t, "RootCaKey"), filepath.Join(dir, "missing.pem"))
		require.Equal(t, static.Exposed{Value: static.Masked, Secret: true}, got)
	})

	t.Run("content", func(t *testing.T) {
		for _, raw := range []string{"SECRET", "-----BEGIN PRIVATE KEY-----", pem} {
			got := static.NewExposure(&static.Config{}).Expose(fieldOf(t, "RootCaKey"), raw)
			require.Equal(t, static.Exposed{Value: static.Masked, Secret: true}, got)
		}
	})

	t.Run("certificate is masked like a key", func(t *testing.T) {
		got := static.NewExposure(&static.Config{}).Expose(fieldOf(t, "RootCaCert"), pem)
		require.Equal(t, static.Exposed{Value: static.Masked, Secret: true}, got)
	})

	t.Run("static certificate is relative to the config file", func(t *testing.T) {
		exposure := static.NewExposure(&static.Config{ConfigFile: filepath.Join(dir, "mokapi.yaml")})
		got := exposure.Expose(fieldOf(t, "Certificates.Static.Key"), "./key.pem")
		require.Equal(t, static.Exposed{Value: "./key.pem"}, got)
	})

	t.Run("root CA is relative to the working directory", func(t *testing.T) {
		// Mokapi reads the root CA without the directory of the config file
		exposure := static.NewExposure(&static.Config{ConfigFile: filepath.Join(dir, "mokapi.yaml")})
		got := exposure.Expose(fieldOf(t, "RootCaKey"), "./key.pem")
		require.Equal(t, static.Exposed{Value: static.Masked, Secret: true}, got)
	})

	t.Run("nothing set", func(t *testing.T) {
		got := static.NewExposure(&static.Config{}).Expose(fieldOf(t, "RootCaKey"), "")
		require.Equal(t, static.Exposed{}, got)
	})
}

func TestExposure_Count(t *testing.T) {
	exposure := static.NewExposure(&static.Config{})
	field := fieldOf(t, "Configs")

	cases := map[string]string{
		`{"a":1}`:                             "1 inline config, 7 bytes",
		strings.Repeat("x", 2458):             "1 inline config, 2.4 KB",
		strings.Repeat("x", 3<<20):            "1 inline config, 3.0 MB",
		`https://u:pw@example.com/a?t=SECRET`: "1 inline config, 35 bytes",
	}
	for raw, shown := range cases {
		got := exposure.Expose(field, raw)
		require.Equal(t, static.Exposed{Value: shown, Secret: true}, got)
		require.NotContains(t, got.Value, "SECRET")
	}
}

func TestExposure_Plain(t *testing.T) {
	got := static.NewExposure(&static.Config{}).Expose(fieldOf(t, "Log.Level"), "debug")
	require.Equal(t, static.Exposed{Value: "debug"}, got)
}

// A value without a field or class could be anything, so it is masked.
func TestExposure_NoClass(t *testing.T) {
	exposure := static.NewExposure(&static.Config{})
	for _, field := range []reflect.StructField{
		{},
		{Name: "Secret", Tag: `expose:"unknown"`},
		{Name: "Secret", Tag: `json:"secret"`},
	} {
		got := exposure.Expose(field, "SECRET")
		require.Equal(t, static.Exposed{Value: static.Masked, Secret: true}, got, fmt.Sprint(field.Tag))
	}
}

// The binder replaces the value of a flag like file:///key.pem by the content of the file,
// so the value is a path, not the content.
func TestExposure_FileReference(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(key, []byte("SECRET"), 0o600))
	exposure := static.NewExposure(&static.Config{ConfigFile: filepath.Join(t.TempDir(), "mokapi.yaml")})

	t.Run("key from a file", func(t *testing.T) {
		raw := "file://" + key
		got := exposure.ExposeFileReference(fieldOf(t, "RootCaKey"), raw, key)
		require.Equal(t, static.Exposed{Value: raw}, got)
	})

	t.Run("relative path is relative to the working directory", func(t *testing.T) {
		// the binder reads the file without the directory of the config file
		wd, err := os.Getwd()
		require.NoError(t, err)
		rel, err := filepath.Rel(wd, key)
		require.NoError(t, err)
		raw := "file:./" + rel
		got := exposure.ExposeFileReference(fieldOf(t, "Certificates.Static.Key"), raw, "./"+rel)
		require.Equal(t, static.Exposed{Value: raw}, got)
	})

	t.Run("file that is gone", func(t *testing.T) {
		raw := "file://" + filepath.Join(dir, "missing.pem")
		got := exposure.ExposeFileReference(fieldOf(t, "RootCaKey"), raw, filepath.Join(dir, "missing.pem"))
		require.Equal(t, static.Exposed{Value: static.Masked, Secret: true}, got)
	})

	t.Run("other fields keep their class", func(t *testing.T) {
		got := exposure.ExposeFileReference(fieldOf(t, "Providers.Http.Proxy"), "file:///etc/proxy.txt", "/etc/proxy.txt")
		require.Equal(t, static.Exposed{Value: "file:///etc/proxy.txt"}, got)
		got = exposure.ExposeFileReference(fieldOf(t, "Log.Level"), "file:///etc/level", "/etc/level")
		require.Equal(t, static.Exposed{Value: "file:///etc/level"}, got)
	})
}

// Whatever characters a secret has, no part of it is in the output, alone or as the second item of a list.
func TestExposure_NoPartOfASecretIsShown(t *testing.T) {
	exposure := static.NewExposure(&static.Config{})
	fields := map[string]reflect.StructField{
		"url":  fieldOf(t, "Providers.Http.Proxy"),
		"path": fieldOf(t, "Providers.File.Filenames"),
	}
	places := map[string]string{
		"user":     "https://%s:pw@host.example/x",
		"password": "https://user:%s@host.example/x",
		"query":    "https://host.example/x?token=%s",
		"fragment": "https://host.example/x#%s",
		"opaque":   "user:%s@proxy:3128",
	}
	lists := map[string]string{"alone": "%s", "comma": "https://ok.example/a,%s", "space": "https://ok.example/a %s", "comma and space": "a.yaml, %s"}

	for class, field := range fields {
		for place, template := range places {
			for _, c := range []string{",", " ", ";", "&", "=", "@", ":", "/", "?", "#", "%"} {
				secret := fmt.Sprintf(template, "SEC"+c+"RET")
				for list, format := range lists {
					raw := fmt.Sprintf(format, secret)
					got := exposure.Expose(field, raw)
					require.NotContains(t, got.Value, "SEC", "%s %s %s %q: %q", class, place, list, c, raw)
					require.NotContains(t, got.Value, "RET", "%s %s %s %q: %q", class, place, list, c, raw)
				}
			}
		}
	}
}
