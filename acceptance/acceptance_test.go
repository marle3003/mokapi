package acceptance

import (
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net"
	"net/http"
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
	suite.Run(t, new(GitRefSuite))
	suite.Run(t, new(GitRefReloadSuite))
	suite.Run(t, new(HttpScriptingSuite))
	suite.Run(t, new(WebhookSuite))
	suite.Run(t, new(MqttScriptingSuite))
	suite.Run(t, new(MqttBindingsScriptingSuite))
	suite.Run(t, new(MqttBindingsSuite))
	suite.Run(t, new(MqttEnforcementSuite))
	suite.Run(t, new(MailScriptingSuite))
	suite.Run(t, new(WebsocketScriptingSuite))
	suite.Run(t, new(LdapScriptingSuite))
}

// waitForScript waits until the fixture script of a simulation endpoint has run. The script
// registers /sim/ready last, the OpenAPI mock alone answers it with 'not-ready'.
func waitForScript(t *testing.T, baseUrl string) {
	t.Helper()
	try.WaitFor(t, func() bool {
		res, err := http.Get(baseUrl + "/sim/ready")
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

type BaseSuite struct {
	suite.Suite
	cmd *Cmd
	cfg *static.Config
}

func (suite *BaseSuite) initCmd(cfg *static.Config) {
	logrus.SetOutput(io.Discard)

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
