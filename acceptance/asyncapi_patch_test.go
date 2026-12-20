package acceptance

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"os"
	"path/filepath"

	"github.com/stretchr/testify/require"
)

// AsyncApiPatchSuite checks that a patch file that only changes the info of a service (no servers,
// no channels) is merged into the service with the same title, for AsyncAPI 2.6 and 3.0 and for
// Kafka and MQTT.
type AsyncApiPatchSuite struct {
	BaseSuite
}

const patchedDescription = "Patched description"

func (suite *AsyncApiPatchSuite) SetupSuite() {
	dir := suite.T().TempDir()
	port := func() int { return try.GetFreePort() }

	suite.write(dir, "kafka26-kafka.yaml", fmt.Sprintf(`asyncapi: '2.6.0'
info:
  title: Kafka26
  version: 1.0.0
servers:
  broker:
    url: localhost:%d
    protocol: kafka
channels:
  orders:
    subscribe:
      message:
        payload:
          type: string
`, port()))
	suite.write(dir, "kafka26-z-patch.yaml", infoPatch("2.6.0", "Kafka26"))

	suite.write(dir, "kafka30-kafka.yaml", fmt.Sprintf(`asyncapi: '3.0.0'
info:
  title: Kafka30
  version: 1.0.0
servers:
  broker:
    host: localhost:%d
    protocol: kafka
channels:
  orders: {}
`, port()))
	suite.write(dir, "kafka30-z-patch.yaml", infoPatch("3.0.0", "Kafka30"))

	suite.write(dir, "mqtt26-mqtt.yaml", fmt.Sprintf(`asyncapi: '2.6.0'
info:
  title: Mqtt26
  version: 1.0.0
servers:
  broker:
    url: localhost:%d
    protocol: mqtt
channels:
  orders:
    subscribe:
      message:
        payload:
          type: string
`, port()))
	suite.write(dir, "mqtt26-z-patch.yaml", infoPatch("2.6.0", "Mqtt26"))

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

func infoPatch(version, title string) string {
	return fmt.Sprintf("asyncapi: '%s'\ninfo:\n  title: %s\n  version: 1.0.0\n  description: %s\n",
		version, title, patchedDescription)
}

func (suite *AsyncApiPatchSuite) write(dir, name, content string) {
	suite.Require().NoError(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
}

func (suite *AsyncApiPatchSuite) TestKafkaAsyncApi26InfoPatch() {
	suite.assertKafkaDescription("Kafka26")
}

func (suite *AsyncApiPatchSuite) TestKafkaAsyncApi30InfoPatch() {
	suite.assertKafkaDescription("Kafka30")
}

func (suite *AsyncApiPatchSuite) TestMqttAsyncApi26InfoPatch() {
	t := suite.T()
	try.WaitFor(t, func() bool { return suite.cmd.App.Mqtt.Get("Mqtt26") != nil })
	require.Eventually(t, func() bool {
		cfg := suite.cmd.App.Mqtt.Get("Mqtt26").Config()
		return cfg != nil && cfg.Info.Description == patchedDescription
	}, 3e9, 50e6, "info patch must be merged into the MQTT service")
}

func (suite *AsyncApiPatchSuite) assertKafkaDescription(title string) {
	t := suite.T()
	try.WaitFor(t, func() bool { return suite.cmd.App.Kafka.Get(title) != nil })
	require.Eventually(t, func() bool {
		cfg := suite.cmd.App.Kafka.Get(title).Config()
		return cfg != nil && cfg.Info.Description == patchedDescription
	}, 3e9, 50e6, "info patch must be merged into the Kafka service")
}
