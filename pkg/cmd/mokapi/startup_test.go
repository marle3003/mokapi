package mokapi_test

import (
	"mokapi/pkg/cli"
	"mokapi/pkg/cmd/mokapi"
	"testing"

	"github.com/stretchr/testify/require"
)

// The masking looks up the field of the config for each key of the report, so each key must have one.
func TestStartup_EveryKeyHasAField(t *testing.T) {
	path := createTempFile(t, "mokapi.yaml", `
log:
  level: warn
api:
  port: 9090
  cors:
    origins: http://localhost
rootCaCert: cert
rootCaKey: key
certificates:
  static:
    - cert: c
      key: k
providers:
  git:
    pullInterval: 1m
    repositories:
      - url: https://example.com/repo.git
        files: [a.yaml]
        auth:
          github:
            appId: 1
            privateKey: key
  http:
    urls: [http://localhost/a.yaml]
    proxy: http://proxy
    ca: ca
    tlsSkipVerify: true
  npm:
    packages:
      - name: pkg
        files: [a.yaml]
event:
  store:
    my.api:
      size: 5
javascript:
  modules:
    aliases:
      a: b
configs:
  - '{"openapi":"3.0.0"}'
`)
	t.Setenv("MOKAPI_EVENT_STORE_DEFAULT_SIZE", "500")
	t.Setenv("MOKAPI_PROVIDERS_GIT_REPOSITORIES_0_URL", "https://example.com/other.git")

	cmd := mokapi.NewCmdMokapi()
	cmd.SetArgs([]string{"--config-file", path, "--no-health-enabled", "--providers-file-filename", "a.yaml",
		"--config", `{"openapi":"3.0.0"}`, "--event-store-orders-size", "5", "--providers-http", "proxy=http://p"})
	cmd.Run = func(cmd *cli.Command, args []string) error { return nil }

	require.NoError(t, cmd.Execute())

	startup := cmd.Startup()
	require.NotEmpty(t, startup.Values)
	require.NotEmpty(t, startup.Defaults)
	for _, v := range append(startup.Values, startup.Defaults...) {
		_, ok := startup.Field(v.Key)
		require.True(t, ok, "no field for %s", v.KeyString())
	}
}
