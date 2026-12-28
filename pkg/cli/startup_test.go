package cli_test

import (
	"fmt"
	"mokapi/pkg/cli"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type startupConfig struct {
	Log        startupLog
	Api        startupApi
	Providers  startupProviders
	Event      startupEvent
	Configs    []string     `explode:"config"`
	RootCaKey  string       `yaml:"rootCaKey" json:"rootCaKey" name:"root-ca-key"`
	Retries    int          `yaml:"retries" json:"retries"`
	Verbose    bool         `yaml:"verbose" json:"verbose"`
	ConfigFile string       `yaml:"-" json:"-" flag:"config-file"`
	Dirs       []startupDir `yaml:"dirs" json:"dirs"`
}

type startupLog struct{ Level, Format string }

type startupApi struct {
	Port      int
	Dashboard bool
	Cors      startupCors
}

type startupCors struct {
	Origins []string `explode:"origin"`
}

type startupProviders struct {
	Git  startupGit
	Http startupHttp
}

type startupGit struct {
	Urls         []string         `explode:"url"`
	Repositories []startupGitRepo `explode:"repository"`
	PullInterval string           `yaml:"pullInterval" json:"pullInterval" name:"pull-interval"`
}

type startupGitRepo struct {
	Url   string
	Files []string `explode:"file"`
}

type startupHttp struct {
	Proxy string
	Ca    string
}

type startupEvent struct{ Store map[string]startupStore }

type startupStore struct {
	Size       int64
	StreamSize int64 `yaml:"streamSize" json:"streamSize" name:"stream-size"`
}

// startupDir can be set from a string, like a directory of Mokapi's file provider
type startupDir struct {
	Path  string
	Count int
}

func (d *startupDir) Set(v any) error {
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("expected string")
	}
	d.Path = s
	return nil
}

func newStartupConfig() *startupConfig {
	cfg := &startupConfig{}
	cfg.Log = startupLog{Level: "info", Format: "text"}
	cfg.Api.Port = 8080
	cfg.Api.Dashboard = true
	cfg.Api.Cors.Origins = []string{"*"}
	cfg.Event.Store = map[string]startupStore{"default": {Size: 100, StreamSize: 1000}}
	return cfg
}

func registerStartupFlags(cmd *cli.Command) {
	f := cmd.Flags()
	doc := cli.FlagDoc{}
	f.String("log-level", "info", doc)
	f.Int("api-port", 8080, doc)
	f.Bool("api-dashboard", true, doc)
	f.StringSlice("api-cors-origins", []string{"*"}, false, doc)
	f.StringSlice("api-cors-origin", nil, true, doc)
	f.Int("retries", 0, doc)
	f.BoolShort("verbose", "v", false, doc)
	f.StringSlice("providers-git-url", []string{}, true, doc)
	f.StringSlice("providers-git-urls", nil, false, doc)
	f.StringSlice("providers-git-repositories", nil, false, doc)
	f.DynamicString("providers-git-repositories[<index>]-url", doc)
	f.String("providers-git-pull-interval", "3m", doc)
	f.String("providers-git", "", doc)
	f.String("providers-http", "", doc)
	f.String("providers-http-proxy", "", doc)
	f.String("event-store", "", doc)
	f.DynamicInt("event-store-<name>-size", doc)
	f.StringSlice("config", []string{}, true, doc)
	f.String("root-ca-key", "", doc)
	f.File("config-file", doc)
	f.Alias("config-file", "cli-input")
	f.StringSlice("dirs", nil, false, doc)
}

type startupRun struct {
	args []string
	env  map[string]string
	// files are written to the directory of the config file search, by name
	files map[string]string
}

// start runs a command like Mokapi does: environment, flags and a config file in a directory, and returns the report.
func start(t *testing.T, r startupRun) (s *cli.Startup, cfg *startupConfig, dir string) {
	t.Helper()
	dir = t.TempDir()
	for name, content := range r.files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	for k, v := range r.env {
		t.Setenv(k, v)
	}
	cfg = newStartupConfig()
	cmd := &cli.Command{Name: "app", Config: cfg, EnvPrefix: "MOKAPI_"}
	cmd.Run = func(c *cli.Command, args []string) error { return nil }
	registerStartupFlags(cmd)
	cmd.SetConfigName("app")
	cmd.SetConfigPath(dir)
	args := r.args
	if args == nil {
		// without arguments, the command would read those of the test binary
		args = []string{}
	}
	cmd.SetArgs(args)

	require.NoError(t, cmd.Execute())
	return cmd.Startup(), cfg, dir
}

func valueOf(t *testing.T, s *cli.Startup, key string) cli.StartupValue {
	t.Helper()
	for _, v := range s.Values {
		if v.KeyString() == key {
			return v
		}
	}
	require.Failf(t, "no value", "%s is not in %v", key, keysOf(s.Values))
	return cli.StartupValue{}
}

func hasValue(s *cli.Startup, key string) bool {
	for _, v := range s.Values {
		if v.KeyString() == key {
			return true
		}
	}
	return false
}

func defaultOf(t *testing.T, s *cli.Startup, key string) cli.StartupValue {
	t.Helper()
	for _, v := range s.Defaults {
		if v.KeyString() == key {
			return v
		}
	}
	require.Failf(t, "no default", "%s is not in %v", key, keysOf(s.Defaults))
	return cli.StartupValue{}
}

func hasDefault(s *cli.Startup, key string) bool {
	for _, v := range s.Defaults {
		if v.KeyString() == key {
			return true
		}
	}
	return false
}

func keysOf(values []cli.StartupValue) []string {
	var keys []string
	for _, v := range values {
		keys = append(keys, v.KeyString())
	}
	return keys
}

func replaced(source cli.Source, name, value string) cli.ReplacedValue {
	return cli.ReplacedValue{Source: source, Name: name, Value: value}
}

func TestStartup_Sources(t *testing.T) {
	t.Run("environment variable", func(t *testing.T) {
		s, _, _ := start(t, startupRun{env: map[string]string{"MOKAPI_LOG_LEVEL": "debug"}})

		require.Equal(t, cli.StartupValue{
			Key: []string{"log", "level"}, Value: "debug", Source: cli.SourceEnv, Name: "MOKAPI_LOG_LEVEL",
		}, valueOf(t, s, "log.level"))
	})

	t.Run("flag", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--log-level", "debug"}})

		require.Equal(t, cli.StartupValue{
			Key: []string{"log", "level"}, Value: "debug", Source: cli.SourceCli, Name: "--log-level",
		}, valueOf(t, s, "log.level"))
	})

	t.Run("config file has no name", func(t *testing.T) {
		s, _, _ := start(t, startupRun{files: map[string]string{"app.yaml": "log:\n  level: warn\n"}})

		require.Equal(t, cli.StartupValue{
			Key: []string{"log", "level"}, Value: "warn", Source: cli.SourceFile,
		}, valueOf(t, s, "log.level"))
	})

	t.Run("set by the file, the environment and a flag", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--log-level", "debug"},
			env:   map[string]string{"MOKAPI_LOG_LEVEL": "info"},
			files: map[string]string{"app.yaml": "log:\n  level: warn\n"},
		})

		require.Equal(t, cli.StartupValue{
			Key: []string{"log", "level"}, Value: "debug", Source: cli.SourceCli, Name: "--log-level",
			Replaces: []cli.ReplacedValue{
				replaced(cli.SourceEnv, "MOKAPI_LOG_LEVEL", "info"),
				replaced(cli.SourceFile, "", "warn"),
			},
		}, valueOf(t, s, "log.level"))
	})

	t.Run("set twice by flags", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--log-level", "warn", "--log-level", "debug"}})

		v := valueOf(t, s, "log.level")
		require.Equal(t, "debug", v.Value)
		require.Equal(t, []cli.ReplacedValue{replaced(cli.SourceCli, "--log-level", "warn")}, v.Replaces)
	})

	t.Run("a value equal to the default is a set value", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--log-level", "info"}})

		require.Equal(t, "info", valueOf(t, s, "log.level").Value)
		require.False(t, hasDefault(s, "log.level"))
	})

	t.Run("0 and false are set values", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--retries", "0", "--no-api-dashboard"}})

		require.Equal(t, "0", valueOf(t, s, "retries").Value)
		require.Equal(t, "false", valueOf(t, s, "api.dashboard").Value)
		require.Equal(t, "--no-api-dashboard", valueOf(t, s, "api.dashboard").Name)
	})

	t.Run("a number of the file is shown as written", func(t *testing.T) {
		s, _, _ := start(t, startupRun{files: map[string]string{"app.yaml": "api:\n  port: 9090\n  dashboard: false\n"}})

		require.Equal(t, "9090", valueOf(t, s, "api.port").Value)
		require.Equal(t, "false", valueOf(t, s, "api.dashboard").Value)
	})

	t.Run("short form is one value without replaced values", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"-v"}})

		v := valueOf(t, s, "verbose")
		require.Equal(t, "-v", v.Name)
		require.Empty(t, v.Replaces)
	})

	t.Run("alias is one value without replaced values", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "other.yaml")
		require.NoError(t, os.WriteFile(path, nil, 0o600))

		s, _, _ := start(t, startupRun{args: []string{"--cli-input", path}})

		v := valueOf(t, s, "configFile")
		require.Equal(t, "--cli-input", v.Name)
		require.Equal(t, path, v.Value)
		require.Empty(t, v.Replaces)
		require.Equal(t, path, s.ConfigFile)
	})

	t.Run("the environment variable keeps its real name", func(t *testing.T) {
		s, _, _ := start(t, startupRun{env: map[string]string{"mokapi_log_level": "debug"}})

		require.Equal(t, "mokapi_log_level", valueOf(t, s, "log.level").Name)
	})

	t.Run("a value that lost against another source of the same flag", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args: []string{"--providers-http", "proxy=http://cli"},
			env:  map[string]string{"MOKAPI_PROVIDERS_HTTP": "proxy=http://env,ca=env-ca"},
		})

		proxy := valueOf(t, s, "providers.http.proxy")
		require.Equal(t, "http://cli", proxy.Value)
		require.Equal(t, []cli.ReplacedValue{replaced(cli.SourceEnv, "MOKAPI_PROVIDERS_HTTP", "http://env")}, proxy.Replaces)
		// the environment didn't reach the config, so it isn't shown as set
		require.False(t, hasValue(s, "providers.http.ca"))
	})
}

func TestStartup_Lists(t *testing.T) {
	t.Run("a list replaces the list of the file", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{
			args:  []string{"--providers-git-urls", "x,y"},
			files: map[string]string{"app.yaml": "providers:\n  git:\n    urls: [a, b, c]\n"},
		})

		require.Equal(t, []string{"x", "y"}, cfg.Providers.Git.Urls)
		first := valueOf(t, s, "providers.git.urls[0]")
		require.Equal(t, "x", first.Value)
		require.Equal(t, []cli.ReplacedValue{
			replaced(cli.SourceFile, "", "a"), replaced(cli.SourceFile, "", "b"), replaced(cli.SourceFile, "", "c"),
		}, first.Replaces)
		second := valueOf(t, s, "providers.git.urls[1]")
		require.Equal(t, "y", second.Value)
		require.Empty(t, second.Replaces)
		require.False(t, hasValue(s, "providers.git.urls[2]"))
	})

	t.Run("a lost list of the same flag is listed at the first item", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--providers-git-urls", "x"},
			env:   map[string]string{"MOKAPI_PROVIDERS_GIT_URLS": "e1,e2"},
			files: map[string]string{"app.yaml": "providers:\n  git:\n    urls: [a]\n"},
		})

		require.Equal(t, []cli.ReplacedValue{
			replaced(cli.SourceEnv, "MOKAPI_PROVIDERS_GIT_URLS", "e1"),
			replaced(cli.SourceEnv, "MOKAPI_PROVIDERS_GIT_URLS", "e2"),
			replaced(cli.SourceFile, "", "a"),
		}, valueOf(t, s, "providers.git.urls[0]").Replaces)
	})

	t.Run("a flag set several times adds to its list", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--providers-git-urls", "a", "--providers-git-urls", "b"}})

		a, b := valueOf(t, s, "providers.git.urls[0]"), valueOf(t, s, "providers.git.urls[1]")
		require.Equal(t, "a", a.Value)
		require.Equal(t, "b", b.Value)
		require.Empty(t, a.Replaces)
		require.Empty(t, b.Replaces)
	})

	t.Run("a flag that adds to a list replaces nothing", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{
			args:  []string{"--config", "b"},
			files: map[string]string{"app.yaml": "configs: [a]\n"},
		})

		require.Equal(t, []string{"a", "b"}, cfg.Configs)
		require.Equal(t, cli.StartupValue{Key: []string{"configs", "[0]"}, Value: "a", Source: cli.SourceFile}, valueOf(t, s, "configs[0]"))
		require.Equal(t, cli.StartupValue{Key: []string{"configs", "[1]"}, Value: "b", Source: cli.SourceCli, Name: "--config"}, valueOf(t, s, "configs[1]"))
	})

	t.Run("a flag that adds to a list keeps the default", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{args: []string{"--api-cors-origin", "http://localhost"}})

		require.Equal(t, []string{"*", "http://localhost"}, cfg.Api.Cors.Origins)
		require.Equal(t, "http://localhost", valueOf(t, s, "api.cors.origins[1]").Value)
		require.Equal(t, "*", defaultOf(t, s, "api.cors.origins[0]").Value)
	})

	t.Run("a flag that lost and adds to a list is replaced at its first item", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--config", "cli"},
			env:   map[string]string{"MOKAPI_CONFIG": "env"},
			files: map[string]string{"app.yaml": "configs: [a, b]\n"},
		})

		item := valueOf(t, s, "configs[2]")
		require.Equal(t, "cli", item.Value)
		require.Equal(t, []cli.ReplacedValue{replaced(cli.SourceEnv, "MOKAPI_CONFIG", "env")}, item.Replaces)
	})

	t.Run("a list replaces the default list", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--api-cors-origins", "http://a"}})

		require.Equal(t, "http://a", valueOf(t, s, "api.cors.origins[0]").Value)
		require.False(t, hasDefault(s, "api.cors.origins[0]"))
	})

	t.Run("a scalar of the file is added to the list", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{files: map[string]string{"app.yaml": "api:\n  cors:\n    origins: http://localhost\n"}})

		require.Equal(t, []string{"*", "http://localhost"}, cfg.Api.Cors.Origins)
		require.Equal(t, cli.SourceFile, valueOf(t, s, "api.cors.origins[1]").Source)
		require.Equal(t, "*", defaultOf(t, s, "api.cors.origins[0]").Value)
	})

	t.Run("an empty value of the environment doesn't replace the list", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{
			env:   map[string]string{"MOKAPI_PROVIDERS_GIT_URLS": ""},
			files: map[string]string{"app.yaml": "providers:\n  git:\n    urls: [a]\n"},
		})

		require.Equal(t, []string{"a"}, cfg.Providers.Git.Urls)
		v := valueOf(t, s, "providers.git.urls[0]")
		require.Equal(t, cli.SourceFile, v.Source)
		require.Empty(t, v.Replaces)
	})

	t.Run("a JSON list replaces the list of the file", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--providers-git", `{"urls":["x","y"]}`},
			files: map[string]string{"app.yaml": "providers:\n  git:\n    urls: [a, b, c]\n"},
		})

		first := valueOf(t, s, "providers.git.urls[0]")
		require.Equal(t, cli.StartupValue{
			Key: []string{"providers", "git", "urls", "[0]"}, Value: "x", Source: cli.SourceCli, Name: "--providers-git",
			Replaces: []cli.ReplacedValue{
				replaced(cli.SourceFile, "", "a"), replaced(cli.SourceFile, "", "b"), replaced(cli.SourceFile, "", "c"),
			},
		}, first)
		require.Equal(t, "y", valueOf(t, s, "providers.git.urls[1]").Value)
		require.False(t, hasValue(s, "providers.git.urls[2]"))
	})

	t.Run("a list of the file replaces the list of the file", func(t *testing.T) {
		s, _, _ := start(t, startupRun{files: map[string]string{"app.yaml": "providers:\n  git:\n    urls: [a, b]\n"}})

		require.Equal(t, "a", valueOf(t, s, "providers.git.urls[0]").Value)
		require.Equal(t, "b", valueOf(t, s, "providers.git.urls[1]").Value)
	})
}

func TestStartup_ListOfStructs(t *testing.T) {
	file := "providers:\n  git:\n    repositories:\n      - url: r0\n      - url: r1\n"

	t.Run("the environment sets the url of an item over the list flag", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{
			args: []string{"--providers-git-repositories", "url=cli"},
			env:  map[string]string{"MOKAPI_PROVIDERS_GIT_REPOSITORIES_0_URL": "env"},
		})

		require.Equal(t, "env", cfg.Providers.Git.Repositories[0].Url)
		require.Equal(t, cli.StartupValue{
			Key: []string{"providers", "git", "repositories", "[0]", "url"}, Value: "env", Source: cli.SourceEnv,
			Name:     "MOKAPI_PROVIDERS_GIT_REPOSITORIES_0_URL",
			Replaces: []cli.ReplacedValue{replaced(cli.SourceCli, "--providers-git-repositories", "cli")},
		}, valueOf(t, s, "providers.git.repositories[0].url"))
	})

	t.Run("an index flag keeps the source of the other items", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{
			args:  []string{"--providers-git-repositories[1]-url", "cli"},
			files: map[string]string{"app.yaml": file},
		})

		require.Equal(t, "r0", cfg.Providers.Git.Repositories[0].Url)
		require.Equal(t, cli.SourceFile, valueOf(t, s, "providers.git.repositories[0].url").Source)
		changed := valueOf(t, s, "providers.git.repositories[1].url")
		require.Equal(t, "cli", changed.Value)
		require.Equal(t, cli.SourceCli, changed.Source)
		require.Equal(t, []cli.ReplacedValue{replaced(cli.SourceFile, "", "r1")}, changed.Replaces)
	})

	t.Run("a list flag replaces the items of the file", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--providers-git-repositories", "url=cli"},
			files: map[string]string{"app.yaml": file},
		})

		first := valueOf(t, s, "providers.git.repositories[0].url")
		require.Equal(t, "cli", first.Value)
		require.Equal(t, []cli.ReplacedValue{replaced(cli.SourceFile, "", "r0"), replaced(cli.SourceFile, "", "r1")}, first.Replaces)
		require.False(t, hasValue(s, "providers.git.repositories[1].url"))
	})

	t.Run("a value that sets a struct from a string", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{args: []string{"--dirs", "/mocks"}})

		require.Equal(t, "/mocks", cfg.Dirs[0].Path)
		require.Equal(t, cli.StartupValue{
			Key: []string{"dirs", "[0]"}, Value: "/mocks", Source: cli.SourceCli, Name: "--dirs",
		}, valueOf(t, s, "dirs[0]"))
	})

	t.Run("a failed attempt to bind leaves no values behind", func(t *testing.T) {
		// the JSON sets the path, then fails for count, the value setter takes the whole text
		raw := `{"path":"/mocks","count":"many"}`
		s, cfg, _ := start(t, startupRun{args: []string{"--dirs", raw}})

		require.Equal(t, raw, cfg.Dirs[0].Path)
		require.False(t, hasValue(s, "dirs[0].path"))
		require.Equal(t, raw, valueOf(t, s, "dirs[0]").Value)
		require.Len(t, s.Values, 1)
	})
}

func TestStartup_Maps(t *testing.T) {
	t.Run("a flag sets one field of an entry of the file", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{
			args:  []string{"--event-store-orders-size", "9"},
			files: map[string]string{"app.yaml": "event:\n  store:\n    orders:\n      size: 5\n      streamSize: 7\n"},
		})

		require.Equal(t, startupStore{Size: 9, StreamSize: 7}, cfg.Event.Store["orders"])
		size := valueOf(t, s, "event.store.orders.size")
		require.Equal(t, cli.StartupValue{
			Key: []string{"event", "store", "orders", "size"}, Value: "9", Source: cli.SourceCli, Name: "--event-store-orders-size",
			Replaces: []cli.ReplacedValue{replaced(cli.SourceFile, "", "5")},
		}, size)
		require.Equal(t, cli.SourceFile, valueOf(t, s, "event.store.orders.streamSize").Source)
	})

	t.Run("the file replaces the whole entry", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{files: map[string]string{"app.yaml": "event:\n  store:\n    default:\n      size: 5\n"}})

		require.Equal(t, startupStore{Size: 5}, cfg.Event.Store["default"])
		require.Equal(t, "5", valueOf(t, s, "event.store.default.size").Value)
		require.False(t, hasDefault(s, "event.store.default.size"))
		// the entry of the file has no stream size, so the default of the entry doesn't apply
		require.False(t, hasDefault(s, "event.store.default.streamSize"))
	})

	t.Run("a flag over the default entry keeps the other default", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--event-store-default-size", "5"}})

		require.False(t, hasDefault(s, "event.store.default.size"))
		require.Equal(t, "1000", defaultOf(t, s, "event.store.default.streamSize").Value)
	})

	t.Run("a name with a dot stays one segment", func(t *testing.T) {
		s, _, _ := start(t, startupRun{files: map[string]string{"app.yaml": "event:\n  store:\n    my.api:\n      size: 5\n"}})

		for _, v := range s.Values {
			if v.Value == "5" {
				require.Equal(t, []string{"event", "store", "my.api", "size"}, v.Key)
				return
			}
		}
		require.Fail(t, "value not found")
	})
}

func TestStartup_StructFromOneValue(t *testing.T) {
	t.Run("JSON", func(t *testing.T) {
		s, cfg, _ := start(t, startupRun{args: []string{"--providers-http", `{"proxy":"http://p","ca":"c"}`}})

		require.Equal(t, "http://p", cfg.Providers.Http.Proxy)
		require.Equal(t, cli.StartupValue{
			Key: []string{"providers", "http", "proxy"}, Value: "http://p", Source: cli.SourceCli, Name: "--providers-http",
		}, valueOf(t, s, "providers.http.proxy"))
		require.Equal(t, "c", valueOf(t, s, "providers.http.ca").Value)
	})

	t.Run("shorthand", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--providers-http", "proxy=http://p,ca=c"}})

		require.Equal(t, "http://p", valueOf(t, s, "providers.http.proxy").Value)
		require.Equal(t, "c", valueOf(t, s, "providers.http.ca").Value)
	})

	t.Run("a shorthand replaces a value of the file", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--providers-http", "proxy=http://p"},
			files: map[string]string{"app.yaml": "providers:\n  http:\n    proxy: http://file\n    ca: file-ca\n"},
		})

		require.Equal(t, []cli.ReplacedValue{replaced(cli.SourceFile, "", "http://file")}, valueOf(t, s, "providers.http.proxy").Replaces)
		require.Equal(t, cli.SourceFile, valueOf(t, s, "providers.http.ca").Source)
	})

	t.Run("a file: value is shown as written, not as its content", func(t *testing.T) {
		dir := t.TempDir()
		key := filepath.Join(dir, "key.pem")
		require.NoError(t, os.WriteFile(key, []byte("CONTENT-OF-THE-FILE"), 0o600))
		raw := "file://" + key

		s, cfg, _ := start(t, startupRun{args: []string{"--root-ca-key", raw}})

		require.Equal(t, "CONTENT-OF-THE-FILE", cfg.RootCaKey)
		require.Equal(t, raw, valueOf(t, s, "rootCaKey").Value)
	})

	t.Run("a file: value with JSON content shows the values of the content", func(t *testing.T) {
		dir := t.TempDir()
		content := filepath.Join(dir, "http.json")
		require.NoError(t, os.WriteFile(content, []byte(`{"proxy":"http://from-file"}`), 0o600))

		s, _, _ := start(t, startupRun{args: []string{"--providers-http", "file://" + content}})

		require.Equal(t, "http://from-file", valueOf(t, s, "providers.http.proxy").Value)
	})
}

func TestStartup_ConfigFile(t *testing.T) {
	t.Run("YAML", func(t *testing.T) {
		s, _, dir := start(t, startupRun{files: map[string]string{"app.yaml": "log:\n  level: warn\n"}})

		require.Equal(t, filepath.Join(dir, "app.yaml"), s.ConfigFile)
		require.Empty(t, s.Searched)
	})

	t.Run("JSON", func(t *testing.T) {
		s, _, dir := start(t, startupRun{files: map[string]string{"app.json": `{"log":{"level":"warn"},"providers":{"git":{"pullInterval":"1m"}}}`}})

		require.Equal(t, filepath.Join(dir, "app.json"), s.ConfigFile)
		require.Equal(t, cli.SourceFile, valueOf(t, s, "log.level").Source)
		require.Equal(t, "1m", valueOf(t, s, "providers.git.pullInterval").Value)
	})

	t.Run("by flag with the absolute path", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "other.yml")
		require.NoError(t, os.WriteFile(path, []byte("log:\n  level: warn\n"), 0o600))

		s, _, _ := start(t, startupRun{args: []string{"--config-file", path}})

		require.Equal(t, path, s.ConfigFile)
		require.Equal(t, "warn", valueOf(t, s, "log.level").Value)
	})

	t.Run("by flag with a relative path", func(t *testing.T) {
		t.Chdir(t.TempDir())
		require.NoError(t, os.WriteFile("other.yml", []byte("log:\n  level: warn\n"), 0o600))
		wd, err := os.Getwd()
		require.NoError(t, err)

		s, _, _ := start(t, startupRun{args: []string{"--config-file", "other.yml"}})

		require.Equal(t, filepath.Join(wd, "other.yml"), s.ConfigFile)
	})

	t.Run("by search, with the first extension that exists", func(t *testing.T) {
		s, _, dir := start(t, startupRun{files: map[string]string{"app.yml": "", "app.json": "{}"}})

		require.Equal(t, filepath.Join(dir, "app.yml"), s.ConfigFile)
	})

	t.Run("no file: the places that were searched", func(t *testing.T) {
		s, _, dir := start(t, startupRun{})

		require.Empty(t, s.ConfigFile)
		require.Equal(t, []string{
			filepath.Join(dir, "app.yaml"), filepath.Join(dir, "app.yml"), filepath.Join(dir, "app.json"),
		}, s.Searched)
	})

	t.Run("searched places are absolute", func(t *testing.T) {
		t.Chdir(t.TempDir())
		wd, err := os.Getwd()
		require.NoError(t, err)
		cmd := &cli.Command{Name: "app", Config: newStartupConfig()}
		cmd.Run = func(c *cli.Command, args []string) error { return nil }
		cmd.SetConfigPath(".")
		cmd.SetArgs([]string{})

		require.NoError(t, cmd.Execute())

		require.Equal(t, filepath.Join(wd, "app.yaml"), cmd.Startup().Searched[0])
	})
}

func TestStartup_Defaults(t *testing.T) {
	t.Run("values of the config", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		require.Equal(t, cli.StartupValue{Key: []string{"log", "level"}, Value: "info", Source: cli.SourceDefault}, defaultOf(t, s, "log.level"))
		require.Equal(t, "8080", defaultOf(t, s, "api.port").Value)
		require.Equal(t, "true", defaultOf(t, s, "api.dashboard").Value)
		require.Equal(t, "*", defaultOf(t, s, "api.cors.origins[0]").Value)
		require.Equal(t, "100", defaultOf(t, s, "event.store.default.size").Value)
	})

	t.Run("a zero number and false are defaults", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		require.Equal(t, "0", defaultOf(t, s, "retries").Value)
		require.Equal(t, "false", defaultOf(t, s, "verbose").Value)
	})

	t.Run("an empty value of the config is not a default", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		require.False(t, hasDefault(s, "rootCaKey"))
	})

	t.Run("the default of the flag fills a value that is empty in the config", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		require.Equal(t, "3m", defaultOf(t, s, "providers.git.pullInterval").Value)
	})

	t.Run("not the keys that are set", func(t *testing.T) {
		s, _, _ := start(t, startupRun{
			args:  []string{"--providers-git-pull-interval", "1m"},
			files: map[string]string{"app.yaml": "log:\n  level: warn\n"},
		})

		require.False(t, hasDefault(s, "providers.git.pullInterval"))
		require.False(t, hasDefault(s, "log.level"))
		require.True(t, hasDefault(s, "log.format"))
	})

	t.Run("not the fields that are not in the config file", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		require.False(t, hasDefault(s, "configFile"))
	})
}

func TestStartup_Order(t *testing.T) {
	s, _, _ := start(t, startupRun{args: []string{"--api-port", "1"}, files: map[string]string{
		"app.yaml": "configs: [c0, c1, c2, c3, c4, c5, c6, c7, c8, c9, c10]\nlog:\n  level: warn\n",
	}})

	keys := keysOf(s.Values)
	require.Equal(t, []string{"api.port", "configs[0]", "configs[1]"}, keys[:3])
	require.Equal(t, []string{"configs[9]", "configs[10]", "log.level"}, keys[len(keys)-3:])
}

func TestStartup_Arguments(t *testing.T) {
	t.Run("an argument is added to a list with the next index", func(t *testing.T) {
		s, _, _ := start(t, startupRun{files: map[string]string{"app.yaml": "providers:\n  git:\n    urls: [a]\n"}})

		s.AddArgument([]string{"providers", "git", "urls"}, "b")

		require.Equal(t, cli.StartupValue{
			Key: []string{"providers", "git", "urls", "[1]"}, Value: "b", Source: cli.SourceArg,
		}, valueOf(t, s, "providers.git.urls[1]"))
	})

	t.Run("an argument starts a list", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		s.AddArgument([]string{"providers", "git", "urls"}, "a")
		s.AddArgument([]string{"providers", "git", "urls"}, "b")

		require.Equal(t, "a", valueOf(t, s, "providers.git.urls[0]").Value)
		require.Equal(t, "b", valueOf(t, s, "providers.git.urls[1]").Value)
	})

	t.Run("an argument can be a field of an item", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		s.AddArgument([]string{"providers", "git", "repositories"}, "r", "url")

		require.Equal(t, []string{"providers", "git", "repositories", "[0]", "url"}, valueOf(t, s, "providers.git.repositories[0].url").Key)
	})

	t.Run("the next index counts a default", func(t *testing.T) {
		s, _, _ := start(t, startupRun{})

		s.AddArgument([]string{"api", "cors", "origins"}, "http://a")

		require.Equal(t, "[1]", valueOf(t, s, "api.cors.origins[1]").Key[3])
	})

	t.Run("arguments are in the order of the keys", func(t *testing.T) {
		s, _, _ := start(t, startupRun{args: []string{"--api-port", "1"}})

		s.AddArgument([]string{"providers", "git", "urls"}, "a")

		keys := keysOf(s.Values)
		require.Equal(t, []string{"api.port", "providers.git.urls[0]"}, keys)
	})
}

func TestStartup_Field(t *testing.T) {
	s, _, _ := start(t, startupRun{})

	testcases := []struct {
		key   []string
		field string
		found bool
	}{
		{key: []string{"log", "level"}, field: "Level", found: true},
		{key: []string{"rootCaKey"}, field: "RootCaKey", found: true},
		{key: []string{"providers", "git", "pullInterval"}, field: "PullInterval", found: true},
		{key: []string{"providers", "git", "repositories", "[0]", "url"}, field: "Url", found: true},
		{key: []string{"providers", "git", "urls", "[2]"}, field: "Urls", found: true},
		{key: []string{"event", "store", "my.api", "size"}, field: "Size", found: true},
		{key: []string{"configFile"}, field: "ConfigFile", found: true},
		{key: []string{"log", "unknown"}},
		{key: []string{"log", "level", "more"}},
		{key: nil},
	}
	for _, tc := range testcases {
		t.Run(fmt.Sprint(tc.key), func(t *testing.T) {
			f, ok := s.Field(tc.key)

			require.Equal(t, tc.found, ok)
			require.Equal(t, tc.field, f.Name)
		})
	}
}

func TestStartup_NoConfig(t *testing.T) {
	cmd := &cli.Command{Name: "app"}
	cmd.Run = func(c *cli.Command, args []string) error { return nil }
	cmd.SetArgs([]string{})

	require.NoError(t, cmd.Execute())

	require.Nil(t, cmd.Startup())
}

func TestStartup_KeyString(t *testing.T) {
	v := cli.StartupValue{Key: []string{"providers", "git", "repositories", "[0]", "files", "[1]"}}

	require.Equal(t, "providers.git.repositories[0].files[1]", v.KeyString())
}

// The binder replaces a value like these by the content of the file, the report needs the path.
func TestFilePath(t *testing.T) {
	testcases := []struct {
		value string
		path  string
		ok    bool
	}{
		{value: "file:///etc/mokapi/key.pem", path: "/etc/mokapi/key.pem", ok: true},
		{value: "file://localhost/key.pem", path: "localhost/key.pem", ok: true},
		{value: "file:key.pem", path: "key.pem", ok: true},
		{value: "/etc/mokapi/key.pem"},
		{value: "https://example.com/key.pem"},
		{value: "SECRET"},
		{value: ""},
	}
	for _, tc := range testcases {
		path, ok := cli.FilePath(tc.value)
		require.Equal(t, tc.ok, ok, tc.value)
		require.Equal(t, tc.path, path, tc.value)
	}
}
