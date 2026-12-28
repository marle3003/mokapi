package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/kafka"
	"mokapi/kafka/kafkatest"
	"mokapi/kafka/produce"
	"mokapi/try"
	"net/http"
	"time"

	"github.com/stretchr/testify/require"
)

// SystemSuite checks what someone who runs Mokapi sees over the REST API of the dashboard: which
// path and topic keep how many events, and how much memory they use.
type SystemSuite struct {
	BaseSuite
	httpPort, kafkaPort int
}

func (suite *SystemSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.kafkaPort = try.GetFreePort(), try.GetFreePort()

	// the ports are only known at runtime
	dir := writeFixtures(t, "system", map[string]int{"HTTP": suite.httpPort, "KAFKA": suite.kafkaPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	waitForPort(t, fmt.Sprintf("127.0.0.1:%d", suite.httpPort))
	waitForPort(t, fmt.Sprintf("127.0.0.1:%d", suite.kafkaPort))
}

// memoryStore is a store of the memory report as far as the tests read it.
type memoryStore struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Events int    `json:"events"`
	Max    int    `json:"max"`
	Bytes  int    `json:"bytes"`
}

type memoryGroup struct {
	Type   string        `json:"type"`
	Name   string        `json:"name"`
	Stores []memoryStore `json:"stores"`
}

func (suite *SystemSuite) fetchMemoryGroups() []memoryGroup {
	t := suite.T()
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/system/memory", suite.cfg.Api.Port))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var memory struct {
		EventStores struct {
			Groups []memoryGroup `json:"groups"`
		} `json:"eventStores"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&memory))
	return memory.EventStores.Groups
}

// findStore returns the store of kind and name in the group of type and name, nil if there is none.
func findStore(groups []memoryGroup, groupType, groupName, kind, name string) *memoryStore {
	for _, g := range groups {
		if g.Type != groupType || g.Name != groupName {
			continue
		}
		for _, s := range g.Stores {
			if s.Kind == kind && s.Name == name {
				return &s
			}
		}
	}
	return nil
}

func (suite *SystemSuite) produceOrder() {
	t := suite.T()
	c := kafkatest.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.kafkaPort), "test")
	defer c.Close()
	r, err := c.Produce(0, &produce.Request{Topics: []produce.RequestTopic{{
		Name: "orders",
		Partitions: []produce.RequestPartition{{
			Index: 0,
			Record: kafka.RecordBatch{Records: []*kafka.Record{{
				Time:  time.Now(),
				Key:   kafka.NewBytes([]byte("1")),
				Value: kafka.NewBytes([]byte(`{"orderId": 1}`)),
			}}},
		}},
	}}})
	require.NoError(t, err)
	require.Equal(t, kafka.ErrorCode(0), r.Topics[0].Partitions[0].ErrorCode)
}

// TestMemoryListsPathAndTopicWithEvents verifies that the report names the path and the topic that
// received events, with their count, their maximum and an estimated size.
func (suite *SystemSuite) TestMemoryListsPathAndTopicWithEvents() {
	t := suite.T()
	try.GetRequest(t, fmt.Sprintf("http://127.0.0.1:%d/pet", suite.httpPort), nil, try.HasStatusCode(http.StatusOK))
	suite.produceOrder()

	try.WaitFor(t, func() bool {
		groups := suite.fetchMemoryGroups()
		return findStore(groups, "http", "Pet Store", "path", "/pet") != nil &&
			findStore(groups, "kafka", "Order Service", "topic", "orders") != nil
	})

	groups := suite.fetchMemoryGroups()
	for _, expected := range []struct{ groupType, groupName, kind, name string }{
		{"http", "Pet Store", "path", "/pet"},
		{"kafka", "Order Service", "topic", "orders"},
	} {
		s := findStore(groups, expected.groupType, expected.groupName, expected.kind, expected.name)
		require.NotNil(t, s, expected.name)
		require.Equal(t, 1, s.Events, expected.name)
		require.Positive(t, s.Max, expected.name)
		require.Positive(t, s.Bytes, expected.name)
	}
}
