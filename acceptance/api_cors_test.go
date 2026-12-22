package acceptance

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"strings"

	"github.com/stretchr/testify/require"
)

// ApiCorsSuite verifies that api.cors.origins reaches the API server: a listed origin (e.g.
// Storybook) can use the API, any other web page can't read or write through it.
type ApiCorsSuite struct {
	BaseSuite
}

const (
	storybookOrigin = "http://localhost:6006"
	foreignOrigin   = "http://evil.example"
	produceBody     = `{"records": [{"key": "foo", "value": {"id": 1}}]}`
)

func (suite *ApiCorsSuite) SetupSuite() {
	dir := writeFixtures(suite.T(), "api-cors", map[string]int{"KAFKA": try.GetFreePort()})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Api.Cors.Origins = []string{storybookOrigin}
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

func (suite *ApiCorsSuite) apiUrl(path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/api%s", suite.cfg.Api.Port, path)
}

func (suite *ApiCorsSuite) TestListedOriginCanReadApi() {
	try.GetRequest(suite.T(), suite.apiUrl("/info"),
		map[string]string{"Origin": storybookOrigin},
		try.HasStatusCode(http.StatusOK),
		try.HasHeader("Access-Control-Allow-Origin", storybookOrigin),
		try.HasHeader("Vary", "Origin"),
	)
}

func (suite *ApiCorsSuite) TestForeignOriginCannotProduceKafkaMessage() {
	produceUrl := suite.apiUrl("/services/kafka/Api%20Cors%20Orders/topics/orders")
	try.WaitFor(suite.T(), func() bool {
		return suite.cmd.App.Kafka.Get("Api Cors Orders") != nil
	})
	partition := suite.cmd.App.Kafka.Get("Api Cors Orders").Store.Topic("orders").Partition(0)
	start := partition.Offset()

	try.Request(suite.T(), http.MethodPost, produceUrl,
		map[string]string{"Content-Type": "text/plain", "Origin": foreignOrigin},
		strings.NewReader(produceBody),
		try.HasStatusCode(http.StatusForbidden),
	)
	require.Equal(suite.T(), start, partition.Offset(), "the rejected request must not write a record")

	try.Request(suite.T(), http.MethodPost, produceUrl,
		map[string]string{"Content-Type": "application/json"},
		strings.NewReader(produceBody),
		try.HasStatusCode(http.StatusOK),
	)
	require.Equal(suite.T(), start+1, partition.Offset())
}
