package acceptance

import (
	"bytes"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

func TestAcceptance(t *testing.T) {
	suite.Run(t, new(PetStoreSuite))
	suite.Run(t, new(KafkaSuite))
	suite.Run(t, new(KafkaMessageIdSuite))
	suite.Run(t, new(KafkaScriptingSuite))
	suite.Run(t, new(ConfigErrorsSuite))
	suite.Run(t, new(RefCycleSuite))
	suite.Run(t, new(RefSharedFileSuite))
	suite.Run(t, new(MailSuite))
	suite.Run(t, new(MailReloadSuite))
	suite.Run(t, new(MailScriptSuite))
	suite.Run(t, new(LdapScriptSuite))
	suite.Run(t, new(LdapSuite))
	suite.Run(t, new(LdapReloadSuite))
	suite.Run(t, new(MqttSuite))
	suite.Run(t, new(MqttReloadSuite))
	suite.Run(t, new(WebsocketSuite))
	suite.Run(t, new(WebsocketReloadSuite))
	suite.Run(t, new(HttpSuite))
	suite.Run(t, new(DelaySuite))
	suite.Run(t, new(StreamSuite))
	suite.Run(t, new(StreamScriptSuite))
	suite.Run(t, new(JobsSuite))
	suite.Run(t, new(FakerSuite))
	suite.Run(t, new(RequestUrlSuite))
	suite.Run(t, new(EmailAddressSuite))
	suite.Run(t, new(FakerLocationSuite))
	suite.Run(t, new(FakerPersonSuite))
	suite.Run(t, new(FakerCommonFieldsSuite))
	suite.Run(t, new(FakerContextSuite))
	suite.Run(t, new(HttpValidateSuite))
	suite.Run(t, new(WebsocketValidateSuite))
	suite.Run(t, new(HttpPatchSuite))
	suite.Run(t, new(SecurityUnknownSchemeSuite))
	suite.Run(t, new(SecurityEmptyOperationSuite))
	suite.Run(t, new(OpenApiPatchVersionsSuite))
	suite.Run(t, new(AsyncApiVersionsSuite))
	suite.Run(t, new(AsyncApiPatchSuite))
	suite.Run(t, new(GitRefSuite))
	suite.Run(t, new(GitRefReloadSuite))
	suite.Run(t, new(HttpScriptingSuite))
	suite.Run(t, new(HttpOverrideSuite))
	suite.Run(t, new(WebhookSuite))
	suite.Run(t, new(MqttScriptingSuite))
	suite.Run(t, new(MqttBindingsScriptingSuite))
	suite.Run(t, new(MqttBindingsSuite))
	suite.Run(t, new(MqttEnforcementSuite))
	suite.Run(t, new(MailScriptingSuite))
	suite.Run(t, new(WebsocketScriptingSuite))
	suite.Run(t, new(LdapScriptingSuite))
	suite.Run(t, new(ApiCorsSuite))
	suite.Run(t, new(PlaygroundSuite))
	suite.Run(t, new(PlaygroundOffSuite))
	suite.Run(t, new(PlaygroundTemplatesSuite))
	suite.Run(t, new(SearchReloadSuite))
	suite.Run(t, new(SearchFailedRequestSuite))
	suite.Run(t, new(ScriptCallsOwnApiSuite))
	suite.Run(t, new(SystemSuite))
}

// waitForScript waits until the fixture script of a simulation endpoint has run. The script
// registers /sim/ready last, the OpenAPI mock alone answers it with 'not-ready'.
func waitForScript(t *testing.T, baseUrl string) {
	t.Helper()
	waitForReadyRoute(t, baseUrl, "/sim/ready")
}

// waitForReadyRoute waits until the script that registers path has run. Scripts are loaded
// asynchronously and register such a route as the last step.
func waitForReadyRoute(t *testing.T, baseUrl, path string) {
	t.Helper()
	try.WaitFor(t, func() bool {
		res, err := http.Get(baseUrl + path)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b) == "ready"
	})
}

// waitForPort waits until address accepts TCP connections. Mokapi binds a server port only
// after the config watcher has delivered the OpenAPI spec, so right after Start it is closed.
func waitForPort(t *testing.T, address string) {
	t.Helper()
	try.WaitFor(t, func() bool {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	})
}

// writeFixtures copies the files of a fixture folder (not its sub folders) into a new directory
// for Mokapi and replaces the placeholders (__HTTP__, __MQTT__) with the ports of the test, which
// are only known at runtime.
func writeFixtures(t *testing.T, srcDir string, ports map[string]int) string {
	t.Helper()
	entries, err := os.ReadDir(srcDir)
	require.NoError(t, err)

	dir := t.TempDir()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		require.NoError(t, err)
		for name, port := range ports {
			content = bytes.ReplaceAll(content, []byte("__"+name+"__"), []byte(fmt.Sprint(port)))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, entry.Name()), content, 0o600))
	}
	return dir
}

type BaseSuite struct {
	suite.Suite
	cmd *Cmd
	cfg *static.Config
}

func (suite *BaseSuite) initCmd(cfg *static.Config) {
	logrus.SetOutput(io.Discard)

	// The health server binds port 8080 by default; on the API port it can't collide with
	// another run.
	cfg.Health.Port = cfg.Api.Port
	suite.cfg = cfg
	cmd, err := Start(cfg)
	require.NoError(suite.T(), err)
	suite.cmd = cmd
}

func (suite *BaseSuite) TearDownSuite() {
	if suite.cmd != nil {
		suite.cmd.Stop()
	}
}
