package static_test

import (
	"encoding/json"
	"mokapi/config/static"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestYaml(t *testing.T) {
	testcases := []struct {
		name string
		data string
		test func(t *testing.T, cfg *static.Config)
	}{
		{
			name: "directories as string array",
			data: `
providers:
  file:
    directories:
      - ./dir
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, []static.FileConfig{{Path: "./dir"}}, cfg.Providers.File.Directories)
			},
		},
		{
			name: "directories as file config",
			data: `
providers:
  file:
    directories:
      - path: ./dir
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, []static.FileConfig{{Path: "./dir"}}, cfg.Providers.File.Directories)
			},
		},
		{
			name: "directories as mixed",
			data: `
providers:
  file:
    directories:
      - path: ./dir
        include: ['*.js']
      - ./foo
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, []static.FileConfig{
					{Path: "./dir", Include: []string{"*.js"}},
					{Path: "./foo"},
				}, cfg.Providers.File.Directories)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg *static.Config
			err := yaml.Unmarshal([]byte(tc.data), &cfg)
			require.NoError(t, err)
			tc.test(t, cfg)
		})
	}
}

func TestJson(t *testing.T) {
	testcases := []struct {
		name string
		data string
		test func(t *testing.T, cfg *static.Config)
	}{
		{
			name: "directories as string array",
			data: `{
"providers": {
  "file": {
    "directories": ["./dir"]
  }
}}
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, []static.FileConfig{{Path: "./dir"}}, cfg.Providers.File.Directories)
			},
		},
		{
			name: "directories as file config",
			data: `{
"providers": {
  "file": {
    "directories": [{"path":"./dir"}]
  }
}}
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, []static.FileConfig{{Path: "./dir"}}, cfg.Providers.File.Directories)
			},
		},
		{
			name: "directories as mixed",
			data: `{
"providers": {
  "file": {
    "directories": [{"path":"./dir","include":["*.js"]}, "./foo"]
  }
}}
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, []static.FileConfig{
					{Path: "./dir", Include: []string{"*.js"}},
					{Path: "./foo"},
				}, cfg.Providers.File.Directories)
			},
		},
		{
			name: "JavaScript aliases",
			data: `{
"javascript": {
  "modules": {
    "aliases": {
      "foo": "bar"
    }
  }
}}
`,
			test: func(t *testing.T, cfg *static.Config) {
				require.Equal(t, map[string]string{
					"foo": "bar",
				}, cfg.JavaScript.Modules.Aliases)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg *static.Config
			err := json.Unmarshal([]byte(tc.data), &cfg)
			require.NoError(t, err)
			tc.test(t, cfg)
		})
	}
}

// A copy-pasted name tag silently binds two fields to the same flag, so one of them can never be set.
func TestConfig_NameTagsAreUniquePerStruct(t *testing.T) {
	var check func(t *testing.T, typ reflect.Type)
	check = func(t *testing.T, typ reflect.Type) {
		seen := map[string]string{}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if name := field.Tag.Get("name"); name != "" {
				other, found := seen[name]
				require.False(t, found, "%s: fields %s and %s share name tag %q", typ.Name(), other, field.Name, name)
				seen[name] = field.Name
			}
			if field.Type.Kind() == reflect.Struct {
				check(t, field.Type)
			}
		}
	}
	check(t, reflect.TypeOf(static.Config{}))
}

func TestEvent_StoreSizes(t *testing.T) {
	testcases := []struct {
		name       string
		store      map[string]static.Store
		size       int64
		streamSize int64
	}{
		{
			name:       "no entries gives built-in values",
			store:      nil,
			size:       100,
			streamSize: 1000,
		},
		{
			name:       "default applies to every API",
			store:      map[string]static.Store{"default": {Size: 200, StreamSize: 2000}},
			size:       200,
			streamSize: 2000,
		},
		{
			name: "API entry overrides default",
			store: map[string]static.Store{
				"default":  {Size: 200, StreamSize: 2000},
				"Chat API": {Size: 250, StreamSize: 5000},
			},
			size:       250,
			streamSize: 5000,
		},
		{
			name: "partial API entry falls back per field to default",
			store: map[string]static.Store{
				"default":  {Size: 200, StreamSize: 2000},
				"Chat API": {StreamSize: 5000},
			},
			size:       200,
			streamSize: 5000,
		},
		{
			name: "partial API entry falls back per field to built-in value",
			store: map[string]static.Store{
				"Chat API": {Size: 250},
			},
			size:       250,
			streamSize: 1000,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			e := static.Event{Store: tc.store}
			require.Equal(t, tc.size, e.SizeOf("Chat API"))
			require.Equal(t, tc.streamSize, e.StreamSizeOf("Chat API"))
		})
	}
}

func TestEvent_SizeOrigin(t *testing.T) {
	testcases := []struct {
		name   string
		store  map[string]static.Store
		api    string
		origin static.SizeOrigin
	}{
		{name: "no entries", store: nil, api: "Chat API", origin: static.SizeFromBuiltIn},
		{name: "own entry", store: map[string]static.Store{"Chat API": {Size: 5}}, api: "Chat API", origin: static.SizeFromApi},
		{name: "default entry", store: map[string]static.Store{"default": {Size: 5}}, api: "Chat API", origin: static.SizeFromDefault},
		{name: "entry with only a stream size", store: map[string]static.Store{"Chat API": {StreamSize: 5}}, api: "Chat API", origin: static.SizeFromBuiltIn},
		{name: "entry with a negative size", store: map[string]static.Store{"Chat API": {Size: -1}, "default": {Size: 5}}, api: "Chat API", origin: static.SizeFromDefault},
		{name: "entry with size 0", store: map[string]static.Store{"Chat API": {Size: 0}}, api: "Chat API", origin: static.SizeFromBuiltIn},
		{name: "default asked for itself", store: map[string]static.Store{"default": {Size: 5}}, api: "default", origin: static.SizeFromDefault},
		{name: "default without entry", store: nil, api: "default", origin: static.SizeFromBuiltIn},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			e := static.Event{Store: tc.store}
			require.Equal(t, tc.origin, e.SizeOriginOf(tc.api))
		})
	}
}

func TestNewConfig_EventStoreDefaults(t *testing.T) {
	cfg := static.NewConfig()
	require.Equal(t, static.Store{Size: 100, StreamSize: 1000}, cfg.Event.Store["default"])
}

func TestYaml_StreamSize(t *testing.T) {
	var cfg *static.Config
	err := yaml.Unmarshal([]byte(`
event:
  store:
    default:
      size: 100
      streamSize: 1000
    Chat API:
      streamSize: 5000
`), &cfg)
	require.NoError(t, err)
	require.Equal(t, static.Store{Size: 100, StreamSize: 1000}, cfg.Event.Store["default"])
	require.Equal(t, static.Store{StreamSize: 5000}, cfg.Event.Store["Chat API"])
}

func TestNewConfig_ApiCorsOriginsDefault(t *testing.T) {
	require.Equal(t, []string{"*"}, static.NewConfig().Api.Cors.Origins)
}

func TestConfig_Parse_ApiCorsOrigins(t *testing.T) {
	testcases := []struct {
		name    string
		origins []string
		want    []string
		err     string
	}{
		{name: "default", origins: []string{"*"}, want: []string{"*"}},
		{name: "origin with port", origins: []string{"http://localhost:6006"}, want: []string{"http://localhost:6006"}},
		{name: "https without port", origins: []string{"https://storybook.example.com"}, want: []string{"https://storybook.example.com"}},
		{name: "trailing slash is removed", origins: []string{"http://localhost:6006/"}, want: []string{"http://localhost:6006"}},
		{name: "wildcard mixed with entries", origins: []string{"http://localhost:6006", "*"}, want: []string{"http://localhost:6006", "*"}},
		{name: "empty list stays empty", origins: []string{}, want: []string{}},
		{
			name:    "path",
			origins: []string{"http://localhost:6006/storybook"},
			err:     "invalid api cors origin 'http://localhost:6006/storybook': expected scheme://host[:port]",
		},
		{
			name:    "query",
			origins: []string{"http://localhost:6006?a=b"},
			err:     "invalid api cors origin 'http://localhost:6006?a=b': expected scheme://host[:port]",
		},
		{
			name:    "user info",
			origins: []string{"http://user@localhost:6006"},
			err:     "invalid api cors origin 'http://user@localhost:6006': expected scheme://host[:port]",
		},
		{
			name:    "missing scheme",
			origins: []string{"localhost:6006"},
			err:     "invalid api cors origin 'localhost:6006': expected scheme://host[:port]",
		},
		{
			name:    "missing host",
			origins: []string{"http://"},
			err:     "invalid api cors origin 'http://': expected scheme://host[:port]",
		},
		{
			name:    "null",
			origins: []string{"null"},
			err:     "invalid api cors origin 'null': expected scheme://host[:port]",
		},
		{
			name:    "host wildcard",
			origins: []string{"http://*.example.com"},
			err:     "invalid api cors origin 'http://*.example.com': expected scheme://host[:port]",
		},
		{
			name:    "list passed as one value with a space after the comma",
			origins: []string{"http://a,"},
			err:     "invalid api cors origin 'http://a,': expected scheme://host[:port]",
		},
		{
			name:    "invalid entry next to valid entry",
			origins: []string{"http://localhost:6006", "foo"},
			err:     "invalid api cors origin 'foo': expected scheme://host[:port]",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := static.NewConfig()
			cfg.Api.Cors.Origins = tc.origins

			err := cfg.Parse()

			if tc.err != "" {
				require.EqualError(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, cfg.Api.Cors.Origins)
		})
	}
}
