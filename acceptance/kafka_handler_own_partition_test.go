package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/kafka"
	"mokapi/kafka/kafkatest"
	"mokapi/kafka/produce"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// TestKafkaHandlerOwnPartition runs outside TestAcceptance: while the handler blocks, the script
// of this Mokapi instance does not stop, and a failing run must not take other suites down.
func TestKafkaHandlerOwnPartition(t *testing.T) {
	suite.Run(t, new(KafkaHandlerOwnPartitionSuite))
}

// KafkaHandlerOwnPartitionSuite checks a message handler that produces to the topic and
// partition it handles, as a mock developer would write it to answer a record with another one.
type KafkaHandlerOwnPartitionSuite struct {
	BaseSuite
	httpPort, kafkaPort int
}

func (suite *KafkaHandlerOwnPartitionSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.kafkaPort = try.GetFreePort(), try.GetFreePort()
	ports := map[string]int{"HTTP": suite.httpPort, "KAFKA": suite.kafkaPort}

	dir := t.TempDir()
	for _, file := range []string{"asyncapi.yml", "openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("kafka-handler-own-partition", file))
		require.NoError(t, err)
		for name, port := range ports {
			content = bytes.ReplaceAll(content, []byte("__"+name+"__"), []byte(fmt.Sprint(port)))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	try.WaitFor(t, func() bool { return isListening(suite.kafkaPort) && suite.ping() == "pong" })
}

// TearDownSuite does not wait for Stop forever: a blocked handler may keep it from returning.
func (suite *KafkaHandlerOwnPartitionSuite) TearDownSuite() {
	stopped := make(chan struct{})
	go func() {
		suite.BaseSuite.TearDownSuite()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		suite.T().Log("Mokapi did not stop within 5s")
	}
}

func (suite *KafkaHandlerOwnPartitionSuite) ping() string {
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", suite.httpPort))
	if err != nil {
		return err.Error()
	}
	defer res.Body.Close()
	b := new(bytes.Buffer)
	_, _ = b.ReadFrom(res.Body)
	return b.String()
}

// TestHandlerProducesToOwnPartition verifies that the client gets its acknowledgement, both the
// record of the client and the one of the handler are stored, and the script still answers.
func (suite *KafkaHandlerOwnPartitionSuite) TestHandlerProducesToOwnPartition() {
	t := suite.T()
	c := kafkatest.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.kafkaPort), "test")
	c.Timeout = 3 * time.Second
	defer c.Close()

	r, err := c.Produce(0, &produce.Request{Topics: []produce.RequestTopic{{
		Name: "loop",
		Partitions: []produce.RequestPartition{{
			Index: 0,
			Record: kafka.RecordBatch{Records: []*kafka.Record{{
				Time:  time.Now(),
				Key:   kafka.NewBytes([]byte("k")),
				Value: kafka.NewBytes([]byte(`{"x": 0}`)),
			}}},
		}},
	}}})

	require.NoError(t, err, "client gets no acknowledgement for its produce request")
	require.Equal(t, kafka.None, r.Topics[0].Partitions[0].ErrorCode)
	require.Equal(t, "pong", suite.ping(), "script does not answer after the produce")
	require.Equal(t, int64(2), suite.cmd.App.Kafka.Get("Loop Service").Store.Topic("loop").Partition(0).Offset())
}
