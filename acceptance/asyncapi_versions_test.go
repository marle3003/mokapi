package acceptance

import (
	"mokapi/config/static"
	"mokapi/try"
	"testing"

	"github.com/stretchr/testify/assert"
)

type AsyncApiVersionsSuite struct{ BaseSuite }

func (suite *AsyncApiVersionsSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: "./asyncapi-versions"}}
	suite.initCmd(cfg)
}

// TestAsyncApiPatchVersionsAreLoaded verifies that documents with an unknown patch version of
// a supported minor version are loaded.
func (suite *AsyncApiVersionsSuite) TestAsyncApiPatchVersionsAreLoaded() {
	for _, title := range []string{"AsyncAPI 2.6.1", "AsyncAPI 3.1.4"} {
		suite.T().Run(title, func(t *testing.T) {
			try.WaitFor(t, func() bool { return suite.cmd.App.Mqtt.Get(title) != nil })
		})
	}
}

// TestAsyncApiUnknownMinorVersionIsNotLoaded verifies that documents with a minor version
// Mokapi doesn't support are rejected. Both supported documents are loaded first, so the
// rejected ones had their chance to be loaded as well.
func (suite *AsyncApiVersionsSuite) TestAsyncApiUnknownMinorVersionIsNotLoaded() {
	for _, title := range []string{"AsyncAPI 2.6.1", "AsyncAPI 3.1.4"} {
		try.WaitFor(suite.T(), func() bool { return suite.cmd.App.Mqtt.Get(title) != nil })
	}

	for _, title := range []string{"AsyncAPI 2.7.0", "AsyncAPI 3.2.0"} {
		assert.Nil(suite.T(), suite.cmd.App.Mqtt.Get(title), title)
	}
}
