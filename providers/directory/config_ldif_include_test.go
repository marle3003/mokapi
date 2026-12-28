package directory_test

import (
	"errors"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/providers/directory"
	"mokapi/server"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// A directory config includes LDIF files through the Reader. The ConfigWatcher uses the value
// given to Read only as a type hint, so the records must come from the config that Read returns.
func TestConfig_LdifIncludeReadByConfigWatcher(t *testing.T) {
	logrus.SetOutput(io.Discard)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "users.ldif"), []byte("dn: cn=user\ncn: user\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "directory.json"), []byte(`{"files": ["./users.ldif"]}`), 0o600))

	w := server.NewConfigWatcher(&static.Config{})
	c, err := w.Read(&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "directory.json"))}, &directory.Config{})
	require.NoError(t, err)

	cfg := c.Data().(*directory.Config)
	entry, ok := cfg.Entries.Get("cn=user")
	require.True(t, ok, "record of the included LDIF file")
	require.Equal(t, []string{"user"}, entry.Attributes["cn"])
	require.Len(t, c.Refs.List(false), 1, "LDIF file is a reference of the directory")
}

// A referenced file with an error has to stay a reference, its fix loads the directory again.
func TestConfig_BrokenFileStaysReference(t *testing.T) {
	broken := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///mocks/broken"))}
	reader := dynamictest.ReaderFunc(func(*url.URL, any) (*dynamic.Config, error) {
		return broken, errors.New("TEST ERROR")
	})
	newConfig := func() *dynamic.Config {
		return &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///mocks/directory.json"))}
	}

	testcases := []struct {
		name  string
		parse func(config *dynamic.Config) error
	}{
		{
			name: "LDIF file of the directory",
			parse: func(config *dynamic.Config) error {
				return (&directory.Config{Files: []string{"./users.ldif"}}).Parse(config, reader)
			},
		},
		{
			name: "file of an attribute",
			parse: func(config *dynamic.Config) error {
				config.Raw = []byte("dn: cn=user\ndescription:< file:./description.txt\n")
				return (&directory.Ldif{}).Parse(config, reader)
			},
		},
		{
			name: "thumbnail",
			parse: func(config *dynamic.Config) error {
				e := directory.Entry{Attributes: map[string][]string{"thumbnailphoto": {"file:./user.jpg"}}}
				return e.Parse(config, reader)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			config := newConfig()

			err := tc.parse(config)

			require.ErrorContains(t, err, "TEST ERROR")
			require.Equal(t, []*dynamic.Config{broken}, config.Refs.List(false))
		})
	}
}
