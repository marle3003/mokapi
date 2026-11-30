package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/kafka"
	"mokapi/kafka/fetch"
	"mokapi/kafka/kafkatest"
	"mokapi/kafka/produce"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
)

// KafkaScriptingSuite runs the script of the Kafka scripting page (docs/kafka/scripting.md)
// unchanged and checks it with a real Kafka client, as a mock developer would.
// Every task of the script uses its own topic, because all tests share one Mokapi.
type KafkaScriptingSuite struct {
	BaseSuite
	httpPort, kafkaPort int
}

func (suite *KafkaScriptingSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.kafkaPort = try.GetFreePort(), try.GetFreePort()
	ports := map[string]int{"HTTP": suite.httpPort, "KAFKA": suite.kafkaPort}

	// the ports are only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"asyncapi.yml", "openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("kafka-scripting", file))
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

	waitForScript(t, suite.baseUrl())
	try.WaitFor(t, func() bool { return isListening(suite.kafkaPort) })
}

func (suite *KafkaScriptingSuite) partition(topic string) *store.Partition {
	return suite.cmd.App.Kafka.Get("Order Service").Store.Topic(topic).Partition(0)
}

func (suite *KafkaScriptingSuite) client() *kafkatest.Client {
	return kafkatest.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.kafkaPort), "test")
}

func (suite *KafkaScriptingSuite) baseUrl() string {
	return fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort)
}

func (suite *KafkaScriptingSuite) post(path string) {
	try.Request(suite.T(), http.MethodPost, suite.baseUrl()+path,
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(`{"id": 1, "product": "keyboard"}`),
		try.HasStatusCode(http.StatusNoContent))
}

// produceAsClient writes one record to topic like a Kafka producer of the application under test.
func (suite *KafkaScriptingSuite) produceAsClient(topic, key, value string) kafka.ErrorCode {
	c := suite.client()
	defer c.Close()
	r, err := c.Produce(0, &produce.Request{Topics: []produce.RequestTopic{{
		Name: topic,
		Partitions: []produce.RequestPartition{{
			Index: 0,
			Record: kafka.RecordBatch{Records: []*kafka.Record{{
				Time:  time.Now(),
				Key:   kafka.NewBytes([]byte(key)),
				Value: kafka.NewBytes([]byte(value)),
			}}},
		}},
	}}})
	require.NoError(suite.T(), err)
	return r.Topics[0].Partitions[0].ErrorCode
}

// fetchFrom returns the records of a topic written since offset.
func (suite *KafkaScriptingSuite) fetchFrom(topic string, offset int64) []*kafka.Record {
	c := suite.client()
	defer c.Close()
	r, err := c.Fetch(12, &fetch.Request{
		MaxBytes:  100000,
		MinBytes:  1,
		MaxWaitMs: 5000,
		Topics: []fetch.Topic{{
			Name:       topic,
			Partitions: []fetch.RequestPartition{{Index: 0, FetchOffset: offset, MaxBytes: 100000}},
		}},
	})
	require.NoError(suite.T(), err)
	return r.Topics[0].Partitions[0].RecordSet.Records
}

func headerValue(r *kafka.Record, name string) (string, bool) {
	for _, h := range r.Headers {
		if h.Key == name {
			return string(h.Value), true
		}
	}
	return "", false
}

// TestHttpRequestProducesMessage verifies that POST /orders writes the order to the topic orders.
func (suite *KafkaScriptingSuite) TestHttpRequestProducesMessage() {
	start := suite.partition("orders").Offset()

	suite.post("/orders")

	records := suite.fetchFrom("orders", start)
	require.Len(suite.T(), records, 1)
	require.Equal(suite.T(), "1", kafka.BytesToString(records[0].Key))
	require.JSONEq(suite.T(), `{"id": 1, "product": "keyboard"}`, kafka.BytesToString(records[0].Value))
}

// TestPeriodicMessagesArrive verifies that every() produces right away and then repeatedly.
func (suite *KafkaScriptingSuite) TestPeriodicMessagesArrive() {
	try.WaitFor(suite.T(), func() bool { return suite.partition("stock-levels").Offset() >= 2 })

	records := suite.fetchFrom("stock-levels", 0)
	require.GreaterOrEqual(suite.T(), len(records), 2)
	require.Contains(suite.T(), kafka.BytesToString(records[0].Value), `"product":"keyboard"`)
}

// TestHandlerAddsHeaderAndChangesValue verifies that the stored record has the header and the
// value set by the handler, not the ones the client sent.
func (suite *KafkaScriptingSuite) TestHandlerAddsHeaderAndChangesValue() {
	start := suite.partition("payments").Offset()

	code := suite.produceAsClient("payments", "order-7", `{"orderId": 7, "amount": 9.5, "currency": "eur"}`)

	require.Equal(suite.T(), kafka.None, code)
	records := suite.fetchFrom("payments", start)
	require.Len(suite.T(), records, 1)
	require.JSONEq(suite.T(), `{"orderId": 7, "amount": 9.5, "currency": "EUR"}`, kafka.BytesToString(records[0].Value))
	correlationId, ok := headerValue(records[0], "correlationId")
	require.True(suite.T(), ok, "header correlationId is missing")
	require.Equal(suite.T(), "order-7", correlationId)
}

// TestHandlerRepliesOnOtherTopic verifies that a message on order-placed leads to exactly one
// reply on order-confirmed.
func (suite *KafkaScriptingSuite) TestHandlerRepliesOnOtherTopic() {
	start := suite.partition("order-confirmed").Offset()

	code := suite.produceAsClient("order-placed", "order-3", `{"orderId": 3}`)

	require.Equal(suite.T(), kafka.None, code)
	records := suite.fetchFrom("order-confirmed", start)
	require.Len(suite.T(), records, 1)
	require.Equal(suite.T(), "order-3", kafka.BytesToString(records[0].Key))
	require.JSONEq(suite.T(), `{"orderId": 3, "status": "confirmed"}`, kafka.BytesToString(records[0].Value))
}

// TestInvalidValueIsStoredUnvalidated verifies that a script can write a message that violates
// the schema with value, while the same payload is rejected when a client sends it.
func (suite *KafkaScriptingSuite) TestInvalidValueIsStoredUnvalidated() {
	start := suite.partition("orders").Offset()

	suite.post("/orders/invalid")

	records := suite.fetchFrom("orders", start)
	require.Len(suite.T(), records, 1)
	require.Equal(suite.T(), `{"id": "not-a-number"}`, kafka.BytesToString(records[0].Value))

	offset := suite.partition("orders").Offset()
	code := suite.produceAsClient("orders", "broken", `{"id": "not-a-number"}`)
	require.Equal(suite.T(), kafka.InvalidRecord, code)
	require.Equal(suite.T(), offset, suite.partition("orders").Offset())
}
