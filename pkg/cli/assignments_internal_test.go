package cli

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFlagAssignments(t *testing.T) {
	parse := func(t *testing.T, args []string, register func(fs *FlagSet)) *FlagSet {
		t.Helper()
		fs := (&Command{}).Flags()
		register(fs)
		_, err := parseFlags(args, "MOKAPI_", fs)
		require.NoError(t, err)
		return fs
	}
	level := func(fs *FlagSet) { fs.String("log-level", "info", FlagDoc{}) }

	t.Run("environment variable has its real name", func(t *testing.T) {
		t.Setenv("MOKAPI_LOG_LEVEL", "debug")
		fs := parse(t, nil, level)

		require.Equal(t,
			[]assignment{{Source: SourceEnv, Name: "MOKAPI_LOG_LEVEL", Values: []string{"debug"}, value: "debug"}},
			fs.Lookup("log-level").assignments)
	})

	t.Run("name of an environment variable is not changed to upper case", func(t *testing.T) {
		t.Setenv("mokapi_log_level", "debug")
		fs := parse(t, nil, level)

		require.Equal(t, "mokapi_log_level", fs.Lookup("log-level").assignments[0].Name)
	})

	t.Run("CLI flag has its name as typed", func(t *testing.T) {
		fs := parse(t, []string{"--log-level", "debug"}, level)

		require.Equal(t,
			[]assignment{{Source: SourceCli, Name: "--log-level", Values: []string{"debug"}, value: "debug"}},
			fs.Lookup("log-level").assignments)
	})

	t.Run("CLI flag with equal sign", func(t *testing.T) {
		fs := parse(t, []string{"--log-level=debug"}, level)

		require.Equal(t, "--log-level", fs.Lookup("log-level").assignments[0].Name)
		require.Equal(t, []string{"debug"}, fs.Lookup("log-level").assignments[0].Values)
	})

	t.Run("CLI flag over environment variable: the environment variable is lost", func(t *testing.T) {
		t.Setenv("MOKAPI_LOG_LEVEL", "warn")
		fs := parse(t, []string{"--log-level", "debug"}, level)

		a := fs.Lookup("log-level").assignments
		require.Len(t, a, 2)
		require.True(t, a[0].lost)
		require.Equal(t, SourceEnv, a[0].Source)
		require.Equal(t, "warn", a[0].value)
		require.False(t, a[1].lost)
		require.Equal(t, SourceCli, a[1].Source)
	})

	t.Run("set twice by the CLI: the first is lost", func(t *testing.T) {
		fs := parse(t, []string{"--log-level", "warn", "--log-level", "debug"}, level)

		a := fs.Lookup("log-level").assignments
		require.Len(t, a, 2)
		require.True(t, a[0].lost)
		require.Equal(t, []string{"warn"}, a[0].Values)
		require.False(t, a[1].lost)
	})

	t.Run("alias is the same flag and records once", func(t *testing.T) {
		fs := parse(t, []string{"--cli-input", "x.yaml"}, func(fs *FlagSet) {
			fs.File("config-file", FlagDoc{})
			fs.Alias("config-file", "cli-input")
		})

		require.Same(t, fs.Lookup("config-file"), fs.Lookup("cli-input"))
		a := fs.Lookup("config-file").assignments
		require.Len(t, a, 1)
		require.Equal(t, "--cli-input", a[0].Name)
	})

	t.Run("short form", func(t *testing.T) {
		fs := parse(t, []string{"-f"}, func(fs *FlagSet) { fs.BoolShort("force", "f", false, FlagDoc{}) })

		a := fs.Lookup("force").assignments
		require.Len(t, a, 1)
		require.Equal(t, "-f", a[0].Name)
		require.Equal(t, []string{""}, a[0].Values)
		require.Equal(t, true, a[0].value)
	})

	t.Run("--no-flag", func(t *testing.T) {
		fs := parse(t, []string{"--no-force"}, func(fs *FlagSet) { fs.Bool("force", true, FlagDoc{}) })

		a := fs.Lookup("force").assignments
		require.Len(t, a, 1)
		require.Equal(t, "--no-force", a[0].Name)
		require.Equal(t, []string{"false"}, a[0].Values)
		require.Equal(t, false, a[0].value)
	})

	t.Run("a value the flag rejects is not recorded", func(t *testing.T) {
		fs := (&Command{}).Flags()
		fs.Int("port", 80, FlagDoc{})

		_, err := parseFlags([]string{"--port", "x"}, "MOKAPI_", fs)

		require.Error(t, err)
		require.Empty(t, fs.Lookup("port").assignments)
	})

	t.Run("an empty number does not replace the number of the environment", func(t *testing.T) {
		t.Setenv("MOKAPI_PORT", "5")
		fs := parse(t, []string{"--port="}, func(fs *FlagSet) { fs.Int("port", 80, FlagDoc{}) })

		a := fs.Lookup("port").assignments
		require.Len(t, a, 1)
		require.Equal(t, SourceEnv, a[0].Source)
		require.False(t, a[0].lost)
	})

	t.Run("dynamic flag", func(t *testing.T) {
		fs := parse(t, []string{"--event-store-orders-size", "5", "--event-store-orders-size", "6"}, func(fs *FlagSet) {
			fs.DynamicInt("event-store-<name>-size", FlagDoc{})
		})

		a := fs.Lookup("event-store-orders-size").assignments
		require.Len(t, a, 2)
		require.True(t, a[0].lost)
		require.Equal(t, 6, a[1].value)
	})

	t.Run("list flag", func(t *testing.T) {
		list := func(explode bool) func(fs *FlagSet) {
			return func(fs *FlagSet) { fs.StringSlice("list", nil, explode, FlagDoc{}) }
		}

		t.Run("same source adds single values", func(t *testing.T) {
			fs := parse(t, []string{"--list", "a", "--list", "b"}, list(false))

			a := fs.Lookup("list").assignments
			require.Len(t, a, 2)
			require.False(t, a[0].lost)
			require.False(t, a[1].lost)
			require.True(t, a[1].appended)
			require.Equal(t, []string{"a", "b"}, a[1].value)
		})

		t.Run("same source but a list of values replaces", func(t *testing.T) {
			fs := parse(t, []string{"--list", "a", "--list", "b,c"}, list(false))

			a := fs.Lookup("list").assignments
			require.True(t, a[0].lost)
			require.False(t, a[1].lost)
			require.False(t, a[1].appended)
		})

		t.Run("higher source replaces", func(t *testing.T) {
			t.Setenv("MOKAPI_LIST", "a")
			fs := parse(t, []string{"--list", "b"}, list(true))

			a := fs.Lookup("list").assignments
			require.True(t, a[0].lost)
			require.False(t, a[1].lost)
		})
	})
}
