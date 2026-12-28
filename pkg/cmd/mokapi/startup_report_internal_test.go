package mokapi

import (
	"encoding/json"
	"fmt"
	"mokapi/api"
	"mokapi/config/static"
	"mokapi/pkg/cli"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// startupReportOf starts the command like Mokapi does until it runs, and returns the report the dashboard gets.
func startupReportOf(t *testing.T, args ...string) (api.StartupReport, string) {
	t.Helper()
	var report api.StartupReport
	cmd := NewCmdMokapi()
	cmd.SetArgs(append([]string{"--no-health-enabled"}, args...))
	cmd.Run = func(cmd *cli.Command, args []string) error {
		cfg := cmd.Config.(*static.Config)
		if err := applyPositionalArgs(cmd, cfg, args); err != nil {
			return err
		}
		report = newStartupReport(cmd, cfg)
		return nil
	}
	require.NoError(t, cmd.Execute())
	body, err := json.Marshal(report)
	require.NoError(t, err)
	return report, string(body)
}

func valueOf(t *testing.T, report api.StartupReport, key string) api.StartupValue {
	t.Helper()
	for _, v := range report.Values {
		if v.Key == key {
			return v
		}
	}
	require.Fail(t, "no value", key)
	return api.StartupValue{}
}

func TestStartupReport_PositionalArguments(t *testing.T) {
	report, _ := startupReportOf(t,
		"--providers-file-filename", "flag.yaml",
		"--",
		"./petstore.yaml",
		"https://example.com/a.yaml",
		"git+https://example.com/repo.git",
		"npm://my-package",
		"./second.yaml",
	)

	require.Equal(t, api.StartupValue{Key: "providers.file.filenames[0]", Value: "flag.yaml", Source: "cli", Name: "--providers-file-filename"},
		valueOf(t, report, "providers.file.filenames[0]"))
	require.Equal(t, api.StartupValue{Key: "providers.file.filenames[1]", Value: "./petstore.yaml", Source: "arg"},
		valueOf(t, report, "providers.file.filenames[1]"))
	require.Equal(t, "./second.yaml", valueOf(t, report, "providers.file.filenames[2]").Value)
	require.Equal(t, api.StartupValue{Key: "providers.http.urls[0]", Value: "https://example.com/a.yaml", Source: "arg"},
		valueOf(t, report, "providers.http.urls[0]"))
	// the report shows what Mokapi uses
	require.Equal(t, api.StartupValue{Key: "providers.git.urls[0]", Value: "https://example.com/repo.git", Source: "arg"},
		valueOf(t, report, "providers.git.urls[0]"))
	require.Equal(t, api.StartupValue{Key: "providers.npm.packages[0].name", Value: "npm://my-package", Source: "arg"},
		valueOf(t, report, "providers.npm.packages[0].name"))
}

// An argument that is neither a known URL nor a path ends up in the file names, e.g. user:pw@proxy:3128.
func TestStartupReport_PositionalArgumentsAreMasked(t *testing.T) {
	_, body := startupReportOf(t,
		"--",
		"user:SECRET_PW@proxy:3128",
		"https://user:SECRET_PW2@example.com/a.yaml?token=SECRET_TOKEN#SECRET_FRAGMENT",
		"git+https://user:SECRET_PW3@example.com/repo.git",
		"npm://user:SECRET_PW4@example.com/pkg",
	)

	require.NotContains(t, body, "SECRET")
	require.Contains(t, body, `"value":"https://example.com/a.yaml?token=••••••"`)
	require.Contains(t, body, `"value":"https://example.com/repo.git"`)
}

func TestStartupReport_NothingSet(t *testing.T) {
	// there is no config file in the working directory
	wd, err := os.Getwd()
	require.NoError(t, err)

	report, body := startupReportOf(t)

	require.Empty(t, report.ConfigFile)
	require.Contains(t, report.Searched, filepath.Join(wd, "mokapi.yaml"))
	require.Contains(t, report.Searched, filepath.Join("/etc/mokapi", "mokapi.json"))
	require.NotEmpty(t, report.Values)
	for _, v := range report.Values {
		if v.Source == "cli" {
			// --no-health-enabled of the helper
			require.Equal(t, "health.enabled", v.Key)
			continue
		}
		require.Equal(t, "default", v.Source, v.Key)
		require.Empty(t, v.Name)
		require.Empty(t, v.Replaces)
	}
	require.NotContains(t, body, `"configFile"`)
	require.Equal(t, "info", valueOf(t, report, "log.level").Value)
}

func TestStartupReport_Masking(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}
	keyFile := write("key.pem", "SECRET_KEY_FILE")
	staticKey := write("static-key.pem", "SECRET_STATIC_KEY_FILE")
	configFile := write("mokapi.yaml", fmt.Sprintf(`
rootCaCert: "-----BEGIN CERTIFICATE-----\nSECRET_CERT\n-----END CERTIFICATE-----"
rootCaKey: %q
providers:
  http:
    proxy: http://user:SECRET_PROXY_PW@proxy.example.com:3128
    ca: SECRET_CA
  git:
    repositories:
      - url: https://user:SECRET_GIT_PW@example.com/repo.git?token=SECRET_GIT_QUERY
        auth:
          gitHub:
            appId: 1
            privateKey: SECRET_GITHUB_KEY
certificates:
  static:
    - cert: SECRET_STATIC_CERT
      key: ./static-key.pem
configs:
  - '{"openapi":"3.0.0","info":{"title":"SECRET_INLINE"}}'
`, keyFile))
	_ = staticKey
	t.Setenv("MOKAPI_PROVIDERS_HTTP_PROXY", "http://user:SECRET_ENV_PW@proxy.example.com:3128")

	report, body := startupReportOf(t,
		"--config-file", configFile,
		"--providers-http-proxy", "proxy.example.com:3128",
		"--root-ca-key", "file://"+keyFile,
		"--config", `{"openapi":"3.0.0","info":{"title":"SECRET_INLINE_FLAG"}}`,
	)

	require.NotContains(t, body, "SECRET")

	t.Run("path of key is shown, content is not", func(t *testing.T) {
		v := valueOf(t, report, "rootCaKey")
		require.Equal(t, "file://"+keyFile, v.Value)
		require.False(t, v.Secret)
		require.Equal(t, "cli", v.Source)
		require.Equal(t, keyFile, v.Replaces[0].Value, "the replaced path of the config file is shown")
		require.Equal(t, "••••••", valueOf(t, report, "rootCaCert").Value)
		require.True(t, valueOf(t, report, "rootCaCert").Secret)
	})

	t.Run("static certificate is relative to the config file", func(t *testing.T) {
		require.Equal(t, "./static-key.pem", valueOf(t, report, "certificates.static[0].key").Value)
		require.Equal(t, "••••••", valueOf(t, report, "certificates.static[0].cert").Value)
	})

	t.Run("replaced values are masked as the value", func(t *testing.T) {
		proxy := valueOf(t, report, "providers.http.proxy")
		require.Equal(t, "••••••", proxy.Value, "no scheme")
		require.True(t, proxy.Secret)
		require.Equal(t, "cli", proxy.Source)
		require.Len(t, proxy.Replaces, 2)
		require.Equal(t, api.ReplacedValue{Source: "env", Name: "MOKAPI_PROVIDERS_HTTP_PROXY", Value: "http://proxy.example.com:3128"}, proxy.Replaces[0])
		require.Equal(t, api.ReplacedValue{Source: "file", Value: "http://proxy.example.com:3128"}, proxy.Replaces[1])
	})

	t.Run("url", func(t *testing.T) {
		v := valueOf(t, report, "providers.git.repositories[0].url")
		require.Equal(t, "https://example.com/repo.git?token=••••••", v.Value)
		require.True(t, v.Secret)
	})

	t.Run("inline configs show number and size", func(t *testing.T) {
		require.True(t, strings.HasPrefix(valueOf(t, report, "configs[0]").Value, "1 inline config, "))
		require.True(t, strings.HasPrefix(valueOf(t, report, "configs[1]").Value, "1 inline config, "))
	})

	t.Run("a field that is not secret", func(t *testing.T) {
		v := valueOf(t, report, "providers.git.repositories[0].auth.gitHub.appId")
		require.Equal(t, api.StartupValue{Key: v.Key, Value: "1", Source: "file"}, v)
	})
}

// The tag of the field is gitHub,github: both names bind, and the report uses the first one.
func TestStartupReport_GitHubKeyInTheFile(t *testing.T) {
	for _, name := range []string{"github", "gitHub"} {
		t.Run(name, func(t *testing.T) {
			configFile := filepath.Join(t.TempDir(), "mokapi.yaml")
			require.NoError(t, os.WriteFile(configFile, []byte("providers:\n  git:\n    repositories:\n      - url: https://example.com/repo.git\n        auth:\n          "+name+":\n            appId: 7\n            privateKey: SECRET_KEY\n"), 0o600))

			report, body := startupReportOf(t, "--config-file", configFile)

			require.NotContains(t, body, "SECRET")
			require.Equal(t, "7", valueOf(t, report, "providers.git.repositories[0].auth.gitHub.appId").Value)
			require.Equal(t, "••••••", valueOf(t, report, "providers.git.repositories[0].auth.gitHub.privateKey").Value)
		})
	}
}
