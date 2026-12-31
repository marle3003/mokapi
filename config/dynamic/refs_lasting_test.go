package dynamic

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// A reference that a value decoded from the content of a file adds lasts, because the load of the file itself
// doesn't decode the value. It lasts as long as the content of the file is the same.

func newLastingConfig(path, raw string) *Config {
	return &Config{Info: ConfigInfo{Url: &url.URL{Scheme: "file", Path: path}}, Raw: []byte(raw)}
}

// decodedView is the view that a value decoded from the content of file is parsed on.
func decodedView(file *Config) *Config {
	return &Config{Info: file.Info, origin: file, decoding: true}
}

func refPaths(c *Config) []string {
	var paths []string
	for _, ref := range c.Refs.List(false) {
		paths = append(paths, ref.Info.Path())
	}
	return paths
}

func TestRefs_LastingReference(t *testing.T) {
	t.Run("stays while a load with the same content doesn't use it", func(t *testing.T) {
		file, shared := newLastingConfig("/p.yaml", "v1"), newLastingConfig("/third.yaml", "")
		file.BeginLoad().Succeeded()
		AddRef(decodedView(file), shared)

		file.BeginLoad().Succeeded()

		require.Equal(t, []string{"file:///third.yaml"}, refPaths(file))
		require.Len(t, shared.Listeners.List(), 1, "a change of the shared file still reloads the file")
	})

	t.Run("is removed by a load with other content", func(t *testing.T) {
		file, shared := newLastingConfig("/p.yaml", "v1"), newLastingConfig("/third.yaml", "")
		file.BeginLoad().Succeeded()
		AddRef(decodedView(file), shared)

		file.Raw = []byte("v2")
		file.BeginLoad().Succeeded()

		require.Empty(t, refPaths(file))
		require.Empty(t, shared.Listeners.List())
	})

	t.Run("is removed by the first successful load with other content after a failed one", func(t *testing.T) {
		file, shared := newLastingConfig("/p.yaml", "v1"), newLastingConfig("/third.yaml", "")
		file.BeginLoad().Succeeded()
		AddRef(decodedView(file), shared)
		file.Raw = []byte("v2")
		file.BeginLoad().Failed("broken", 0)
		require.Equal(t, []string{"file:///third.yaml"}, refPaths(file), "a load that fails keeps all references")

		file.Raw = []byte("v3")
		file.BeginLoad().Succeeded()

		require.Empty(t, refPaths(file))
	})

	t.Run("is a lasting one also if the file uses it itself", func(t *testing.T) {
		file, shared := newLastingConfig("/p.yaml", "v1"), newLastingConfig("/third.yaml", "")
		file.BeginLoad().Succeeded()
		AddRef(decodedView(file), shared)

		file.BeginLoad()
		AddRef(file, shared)
		file.BeginLoad().Succeeded()

		require.Equal(t, []string{"file:///third.yaml"}, refPaths(file))
	})

	t.Run("a reference of the file itself is removed as before", func(t *testing.T) {
		file, shared := newLastingConfig("/p.yaml", "v1"), newLastingConfig("/third.yaml", "")
		load := file.BeginLoad()
		AddRef(file, shared)
		load.Succeeded()

		file.BeginLoad().Succeeded()

		require.Empty(t, refPaths(file))
	})
}
