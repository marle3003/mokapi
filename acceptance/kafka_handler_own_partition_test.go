package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/kafka"
	"mokapi/kafka/fetch"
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

func (suite *KafkaHandlerOwnPartitionSuite) client() *kafkatest.Client {
	c := kafkatest.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.kafkaPort), "test")
	c.Timeout = 3 * time.Second
	return c
}

func (suite *KafkaHandlerOwnPartitionSuite) produce(c *kafkatest.Client, key string) *produce.Response {
	r, err := c.Produce(0, &produce.Request{Topics: []produce.RequestTopic{{
		Name: "loop",
		Partitions: []produce.RequestPartition{{
			Index: 0,
			Record: kafka.RecordBatch{Records: []*kafka.Record{{
				Time:  time.Now(),
				Key:   kafka.NewBytes([]byte(key)),
				Value: kafka.NewBytes([]byte(`{"x": 0}`)),
			}}},
		}},
	}}})
	require.NoError(suite.T(), err, "client gets no acknowledgement for its produce request")
	require.Equal(suite.T(), kafka.None, r.Topics[0].Partitions[0].ErrorCode)
	return r
}

func (suite *KafkaHandlerOwnPartitionSuite) fetchKeys(c *kafkatest.Client, offset int64) []string {
	r, err := c.Fetch(12, &fetch.Request{
		MaxBytes:  100000,
		MinBytes:  1,
		MaxWaitMs: 5000,
		Topics: []fetch.Topic{{
			Name:       "loop",
			Partitions: []fetch.RequestPartition{{Index: 0, FetchOffset: offset, MaxBytes: 100000}},
		}},
	})
	require.NoError(suite.T(), err)
	var keys []string
	for _, rec := range r.Topics[0].Partitions[0].RecordSet.Records {
		keys = append(keys, kafka.BytesToString(rec.Key))
	}
	return keys
}

// TestHandlerProducesToOwnPartition verifies that the client gets its acknowledgement for every
// produce, the reply of the handler is stored before the record of the client, and the script
// still answers.
func (suite *KafkaHandlerOwnPartitionSuite) TestHandlerProducesToOwnPartition() {
	t := suite.T()
	c := suite.client()
	defer c.Close()
	partition := suite.cmd.App.Kafka.Get("Loop Service").Store.Topic("loop").Partition(0)

	suite.produce(c, "first")

	require.Equal(t, "pong", suite.ping(), "script does not answer after the produce")
	require.Equal(t, int64(2), partition.Offset())
	require.Equal(t, []string{"reply", "first"}, suite.fetchKeys(c, 0))

	suite.produce(c, "second")

	require.Equal(t, int64(4), partition.Offset())
	require.Equal(t, []string{"reply", "second"}, suite.fetchKeys(c, 2))
}
