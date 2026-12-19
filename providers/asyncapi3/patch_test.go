package asyncapi3_test

import (
	"mokapi/config/dynamic"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestConfig_Patch_Info(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "patch description, version, terms and license",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", "")),
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithInfoExt("term", "licName", "foo.bar")),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "bar", result.Info.Description)
				require.Equal(t, "1.0", result.Info.Version)
				require.NotNil(t, result.Info.License)
				require.Equal(t, "term", result.Info.TermsOfService)
				require.Equal(t, "licName", result.Info.License.Name)
				require.Equal(t, "foo.bar", result.Info.License.Url)
			},
		},
		{
			name: "patch description version is overwritten",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithInfoExt("term", "licName", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "other", "2.0"),
					asyncapi3test.WithInfoExt("foo", "otherName", "bar.foo")),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "other", result.Info.Description)
				require.Equal(t, "2.0", result.Info.Version)
				require.Equal(t, "foo", result.Info.TermsOfService)
				require.Equal(t, "otherName", result.Info.License.Name)
				require.Equal(t, "bar.foo", result.Info.License.Url)
			},
		},
		{
			name: "patch contact",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				asyncapi3test.NewConfig(asyncapi3test.WithContact("foo", "foo.bar", "info@foo.bar")),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.NotNil(t, result.Info.Contact)
				require.Equal(t, "foo", result.Info.Contact.Name)
				require.Equal(t, "foo.bar", result.Info.Contact.Url)
				require.Equal(t, "info@foo.bar", result.Info.Contact.Email)
			},
		},
		{
			name: "patch contact",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithContact("", "", "")),
				asyncapi3test.NewConfig(asyncapi3test.WithContact("foo", "foo.bar", "info@foo.bar")),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.NotNil(t, result.Info.Contact)
				require.Equal(t, "foo", result.Info.Contact.Name)
				require.Equal(t, "foo.bar", result.Info.Contact.Url)
				require.Equal(t, "info@foo.bar", result.Info.Contact.Email)
			},
		},
		{
			name: "patch contact is overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithContact("foo", "foo.bar", "info@foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithContact("mokapi", "mokapi.io", "info@mokapi.io")),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.NotNil(t, result.Info.Contact)
				require.Equal(t, "mokapi", result.Info.Contact.Name)
				require.Equal(t, "mokapi.io", result.Info.Contact.Url)
				require.Equal(t, "info@mokapi.io", result.Info.Contact.Email)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

func TestConfig_Patch_Server(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "patch without server",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("description"))),
				asyncapi3test.NewConfig(),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, result.Servers.Len(), 1)
				require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
				require.Equal(t, "description", result.Servers.Lookup("foo").Value.Description)
			},
		},
		{
			name: "patch server",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("description"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, result.Servers.Len(), 1)
				require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
				require.Equal(t, "description", result.Servers.Lookup("foo").Value.Description)
			},
		},
		{
			name: "patch server url overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "bar.foo")),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, result.Servers.Len(), 1)
				require.Equal(t, "bar.foo", result.Servers.Lookup("foo").Value.Host)
			},
		},
		{
			name: "patch extend servers",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("description"))),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("bar", "kafka", "bar.foo", asyncapi3test.WithServerDescription("other"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, result.Servers.Len(), 2)
				require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
				require.Equal(t, "description", result.Servers.Lookup("foo").Value.Description)
				require.Equal(t, "bar.foo", result.Servers.Lookup("bar").Value.Host)
				require.Equal(t, "other", result.Servers.Lookup("bar").Value.Description)
			},
		},
		{
			name: "patch server description",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("mokapi"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, result.Servers.Len(), 1)
				require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
				require.Equal(t, "mokapi", result.Servers.Lookup("foo").Value.Description)
			},
		},
		{
			name: "patch server description is overwritten",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("description"))),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar", asyncapi3test.WithServerDescription("mokapi"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, result.Servers.Len(), 1)
				require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
				require.Equal(t, "mokapi", result.Servers.Lookup("foo").Value.Description)
			},
		},
		{
			name: "patch server bindings LogRetentionBytes",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionBytes: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRetentionBytes)
			},
		},
		{
			name: "patch server bindings LogRetentionBytes overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionBytes: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionBytes: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRetentionBytes)
			},
		},
		{
			name: "patch server bindings LogRetentionMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionMs: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRetentionMs)
			},
		},
		{
			name: "patch server bindings LogRetentionMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRetentionMs)
			},
		},
		{
			name: "patch server bindings LogRetentionCheckIntervalMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionCheckIntervalMs: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRetentionCheckIntervalMs)
			},
		},
		{
			name: "patch server bindings LogRetentionCheckIntervalMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionCheckIntervalMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRetentionCheckIntervalMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRetentionCheckIntervalMs)
			},
		},
		{
			name: "patch server bindings LogSegmentDeleteDelayMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogSegmentDeleteDelayMs: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogSegmentDeleteDelayMs)
			},
		},
		{
			name: "patch server bindings LogSegmentDeleteDelayMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogSegmentDeleteDelayMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogSegmentDeleteDelayMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogSegmentDeleteDelayMs)
			},
		},
		{
			name: "patch server bindings LogRollMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRollMs: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRollMs)
			},
		},
		{
			name: "patch server bindings LogRollMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRollMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogRollMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogRollMs)
			},
		},
		{
			name: "patch server bindings LogSegmentBytes",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogSegmentBytes: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogSegmentBytes)
			},
		},
		{
			name: "patch server bindings LogSegmentBytes overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogSegmentBytes: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{LogSegmentBytes: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.LogSegmentBytes)
			},
		},
		{
			name: "patch server bindings GroupInitialRebalanceDelayMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{GroupInitialRebalanceDelayMs: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.GroupInitialRebalanceDelayMs)
			},
		},
		{
			name: "patch server bindings GroupInitialRebalanceDelayMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{GroupInitialRebalanceDelayMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{GroupInitialRebalanceDelayMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.GroupInitialRebalanceDelayMs)
			},
		},
		{
			name: "patch server bindings GroupMinSessionTimeoutMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar")),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{GroupMinSessionTimeoutMs: 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.GroupMinSessionTimeoutMs)
			},
		},
		{
			name: "patch server bindings GroupMinSessionTimeoutMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{GroupMinSessionTimeoutMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar",
					asyncapi3test.WithKafkaServerBinding(asyncapi3.BrokerBindings{GroupMinSessionTimeoutMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Servers.Lookup("foo").Value.Bindings.Kafka.GroupMinSessionTimeoutMs)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

func TestConfig_Patch_Channel(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "patch description",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithChannelDescription("bar"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Channels, 1)
				require.Equal(t, "bar", result.Channels["foo"].Value.Description)
			},
		},
		{
			name: "add channel",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithChannelDescription("bar"))),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("bar",
					asyncapi3test.WithChannelDescription("foo"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Channels, 2)
				require.Equal(t, "bar", result.Channels["foo"].Value.Description)
				require.Equal(t, "foo", result.Channels["bar"].Value.Description)
			},
		},
		{
			name: "add channel Partition",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 5}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, 5, result.Channels["foo"].Value.Bindings.Kafka.Partitions)
			},
		},
		{
			name: "add channel Partition",
			configs: []*asyncapi3.Config{
				{
					Channels: map[string]*asyncapi3.ChannelRef{
						"foo": {
							Value: &asyncapi3.Channel{},
						},
					},
				},
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 5}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, 5, result.Channels["foo"].Value.Bindings.Kafka.Partitions)
			},
		},
		{
			name: "add channel Partition overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, 1, result.Channels["foo"].Value.Bindings.Kafka.Partitions)
			},
		},
		{
			name: "add channel RetentionBytes",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{RetentionBytes: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.RetentionBytes)
			},
		},
		{
			name: "add channel RetentionBytes overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{RetentionBytes: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{RetentionBytes: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.RetentionBytes)
			},
		},
		{
			name: "add channel RetentionMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{RetentionMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.RetentionMs)
			},
		},
		{
			name: "add channel RetentionMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{RetentionMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{RetentionMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.RetentionMs)
			},
		},
		{
			name: "add channel SegmentBytes",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{SegmentBytes: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.SegmentBytes)
			},
		},
		{
			name: "add channel SegmentBytes overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{SegmentBytes: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{SegmentBytes: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.SegmentBytes)
			},
		},
		{
			name: "add channel SegmentMs",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{SegmentMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.SegmentMs)
			},
		},
		{
			name: "add channel SegmentMs overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{SegmentMs: 5}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{SegmentMs: 1}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, int64(1), result.Channels["foo"].Value.Bindings.Kafka.SegmentMs)
			},
		},
		{
			name: "add channel ValueSchemaValidation",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{ValueSchemaValidation: new(true)}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, true, *result.Channels["foo"].Value.Bindings.Kafka.ValueSchemaValidation)
			},
		},
		{
			name: "add channel ValueSchemaValidation overwrite",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{ValueSchemaValidation: new(true)}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{ValueSchemaValidation: new(false)}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, false, *result.Channels["foo"].Value.Bindings.Kafka.ValueSchemaValidation)
			},
		},
		{
			name: "patch without SchemaValidation keeps false",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{
						Partitions:            1,
						ValueSchemaValidation: new(false),
						KeySchemaValidation:   new(false),
					}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 2}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				kafka := result.Channels["foo"].Value.Bindings.Kafka
				require.Equal(t, 2, kafka.Partitions)
				require.False(t, kafka.IsValueSchemaValidation())
				require.False(t, kafka.IsKeySchemaValidation())
			},
		},
		{
			name: "patch KeySchemaValidation false overwrites true",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{KeySchemaValidation: new(true)}),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{KeySchemaValidation: new(false)}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				kafka := result.Channels["foo"].Value.Bindings.Kafka
				require.False(t, kafka.IsKeySchemaValidation())
				require.True(t, kafka.IsValueSchemaValidation())
			},
		},
		{
			name: "patch SchemaValidation does not share the pointer with the patch",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{ValueSchemaValidation: new(false)}),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				kafka := result.Channels["foo"].Value.Bindings.Kafka
				*kafka.ValueSchemaValidation = true
				require.True(t, kafka.IsValueSchemaValidation())
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

func TestConfig_Patch_Message(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "patch info",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo"))),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithMessageInfo("name", "title", "summary", "description"),
						asyncapi3test.WithContentType("application/json")),
				)),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				msg := result.Channels["foo"].Value.Messages["foo"].Value
				require.Equal(t, "name", msg.Name)
				require.Equal(t, "title", msg.Title)
				require.Equal(t, "summary", msg.Summary)
				require.Equal(t, "description", msg.Description)
				require.Equal(t, "application/json", msg.ContentType)
			},
		},
		{
			name: "patch payload",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo"),
				)),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithPayload(schematest.New("string")),
					))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				msg := result.Channels["foo"].Value.Messages["foo"].Value
				r := msg.Payload.Value.(*schema.Schema)
				require.Equal(t, "string", r.Type.String())
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

func TestConfig_Patch_Components(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "patch add server",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				{Components: &asyncapi3.Components{Servers: map[string]*asyncapi3.ServerRef{"foo": {Value: &asyncapi3.Server{Protocol: "kafka"}}}}},
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Servers, 1)
				s := result.Components.Servers["foo"]
				require.Equal(t, "kafka", s.Value.Protocol)
			},
		},
		{
			name: "patch server",
			configs: []*asyncapi3.Config{
				{Components: &asyncapi3.Components{Servers: map[string]*asyncapi3.ServerRef{"foo": {Value: &asyncapi3.Server{Protocol: "kafka"}}}}},
				{Components: &asyncapi3.Components{Servers: map[string]*asyncapi3.ServerRef{"foo": {Value: &asyncapi3.Server{Protocol: "kafka", ProtocolVersion: "1.0"}}}}},
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Servers, 1)
				s := result.Components.Servers["foo"].Value
				require.Equal(t, "kafka", s.Protocol)
				require.Equal(t, "1.0", s.ProtocolVersion)
			},
		},
		{
			name: "patch add schema",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				asyncapi3test.NewConfig(asyncapi3test.WithComponentSchema("foo", schematest.New("number"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Schemas, 1)
				s := result.Components.Schemas["foo"].Value.(*schema.Schema)
				require.Equal(t, "number", s.Type.String())
			},
		},
		{
			name: "patch add additional schema",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithComponentSchema("foo", schematest.New("number"))),
				asyncapi3test.NewConfig(asyncapi3test.WithComponentSchema("bar", schematest.New("string"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Schemas, 2)
				s := result.Components.Schemas["foo"].Value.(*schema.Schema)
				require.Equal(t, "number", s.Type.String())
				s = result.Components.Schemas["bar"].Value.(*schema.Schema)
				require.Equal(t, "string", s.Type.String())
			},
		},
		{
			name: "patch schema",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithComponentSchema("foo", schematest.New("number"))),
				asyncapi3test.NewConfig(asyncapi3test.WithComponentSchema("foo", schematest.New("number", schematest.WithFormat("double")))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Schemas, 1)
				s := result.Components.Schemas["foo"].Value.(*schema.Schema)
				require.Equal(t, "number", s.Type.String())
				require.Equal(t, "double", s.Format)
			},
		},
		{
			name: "patch add message",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				asyncapi3test.NewConfig(asyncapi3test.WithComponentMessage("foo", asyncapi3test.NewMessage(asyncapi3test.WithMessageInfo("name", "", "", "")))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Messages, 1)
				msg := result.Components.Messages["foo"].Value
				require.Equal(t, "name", msg.Name)
			},
		},
		{
			name: "patch message",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithComponentMessage("foo", asyncapi3test.NewMessage(asyncapi3test.WithMessageInfo("name", "", "", "")))),
				asyncapi3test.NewConfig(asyncapi3test.WithComponentMessage("foo", asyncapi3test.NewMessage(asyncapi3test.WithMessageInfo("", "title", "", "")))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Components.Messages, 1)
				msg := result.Components.Messages["foo"].Value
				require.Equal(t, "title", msg.Title)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

func TestConfig_Patch_HeaderFieldsOfFirstConfigWin(t *testing.T) {
	first := &asyncapi3.Config{Version: "3.0.0", Id: "first", DefaultContentType: "application/xml", Info: asyncapi3.Info{Name: "foo"}}
	second := &asyncapi3.Config{Version: "3.1.0", Id: "second", DefaultContentType: "application/json", Info: asyncapi3.Info{Name: "foo"}}

	result := &asyncapi3.Config{}
	result.Patch(first)
	result.Patch(second)

	require.Equal(t, "3.0.0", result.Version)
	require.Equal(t, "first", result.Id)
	require.Equal(t, "application/xml", result.DefaultContentType)
	require.Equal(t, "foo", result.Info.Name)
}

func TestConfig_Patch_OneSideWithoutValue(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "contact only in first config",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithContact("foo", "foo.bar", "info@foo.bar")),
				asyncapi3test.NewConfig(),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "foo", result.Info.Contact.Name)
			},
		},
		{
			name: "license only in first config",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithInfoExt("", "MIT", "foo.bar")),
				asyncapi3test.NewConfig(),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "MIT", result.Info.License.Name)
			},
		},
		{
			name: "kafka topic configs only in patch config",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 3}))),
				asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithKafkaChannelBindingFrom(map[string]any{"retention.ms": 1}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				b := result.Channels["foo"].Value.Bindings.Kafka
				require.True(t, b.IsSet())
				require.Equal(t, int64(1), b.RetentionMs)
				require.Equal(t, 1, b.Partitions)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				require.NotPanics(t, func() { c.Patch(p) })
			}
			tc.test(t, c)
		})
	}
}

func TestConfig_Patch_Operations(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*asyncapi3.Config
		test    func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "add operation",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(),
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo",
					asyncapi3test.WithOperationAction("send"), asyncapi3test.WithOperationTitle("bar"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Operations, 1)
				require.Equal(t, "bar", result.Operations["foo"].Value.Title)
			},
		},
		{
			name: "add additional operation",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send"))),
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("bar", asyncapi3test.WithOperationAction("receive"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Operations, 2)
				require.Equal(t, "send", result.Operations["foo"].Value.Action)
				require.Equal(t, "receive", result.Operations["bar"].Value.Action)
			},
		},
		{
			name: "patch operation",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo",
					asyncapi3test.WithOperationAction("send"), asyncapi3test.WithOperationTitle("title"))),
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo",
					asyncapi3test.WithOperationAction("send"),
					asyncapi3test.WithOperationSummary("summary"), asyncapi3test.WithOperationDescription("description"))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Len(t, result.Operations, 1)
				op := result.Operations["foo"].Value
				require.Equal(t, "title", op.Title)
				require.Equal(t, "summary", op.Summary)
				require.Equal(t, "description", op.Description)
			},
		},
		{
			name: "patch operation binding",
			configs: []*asyncapi3.Config{
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send"))),
				asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send"),
					asyncapi3test.WithOperationBinding(asyncapi3.KafkaOperationBinding{ClientId: schematest.New("string")}))),
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "string", result.Operations["foo"].Value.Bindings.Kafka.ClientId.Type.String())
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

// An operation lists its messages by reference to the messages of its channel. A patch
// replaces that list (messages: [] means no messages), a patch without messages keeps it.
func TestConfig_Patch_OperationMessages(t *testing.T) {
	// newConfig has the channel "ch" with the messages "a" and "b" and the operation "op" on it.
	// messages nil leaves "messages" out, an empty list is "messages: []".
	newConfig := func(messages []string) *asyncapi3.Config {
		ch := asyncapi3test.NewChannel(asyncapi3test.WithMessage("a"), asyncapi3test.WithMessage("b"))
		c := asyncapi3test.NewConfig(
			asyncapi3test.AddChannel("ch", ch),
			asyncapi3test.WithOperation("op", asyncapi3test.WithOperationAction("send"), asyncapi3test.WithOperationChannel(ch)),
		)
		if messages != nil {
			op := c.Operations["op"].Value
			op.Messages = []*asyncapi3.MessageRef{}
			for _, name := range messages {
				op.Messages = append(op.Messages, &asyncapi3.MessageRef{Value: ch.Messages[name].Value})
			}
		}
		return c
	}

	testcases := []struct {
		name     string
		first    []string
		patch    []string
		expected []string
	}{
		{name: "patch sets a subset of the channel messages", first: nil, patch: []string{"b"}, expected: []string{"b"}},
		{name: "patch replaces the messages", first: []string{"a"}, patch: []string{"b"}, expected: []string{"b"}},
		{name: "patch sets no messages", first: nil, patch: []string{}, expected: []string{}},
		{name: "patch sets no messages to operation with messages", first: []string{"a"}, patch: []string{}, expected: []string{}},
		{name: "patch without messages keeps messages", first: []string{"a"}, patch: nil, expected: []string{"a"}},
		{name: "patch without messages keeps no messages", first: []string{}, patch: nil, expected: []string{}},
		{name: "patch without messages keeps all messages", first: nil, patch: nil, expected: nil},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := newConfig(tc.first)
			c.Patch(newConfig(tc.patch))

			op := c.Operations["op"].Value
			if tc.expected == nil {
				require.Nil(t, op.Messages)
				return
			}
			require.NotNil(t, op.Messages)
			require.Len(t, op.Messages, len(tc.expected))
			for i, name := range tc.expected {
				// the refs point to the messages of c, not to the ones of the patch
				require.Same(t, c.Channels["ch"].Value.Messages[name].Value, op.Messages[i].Value)
			}
		})
	}
}

// A message that only the patch's channel has ends up in the channel of c, and the
// operation refers to that very message.
func TestConfig_Patch_OperationMessageOnlyInPatchChannel(t *testing.T) {
	newConfig := func(opts ...asyncapi3test.ChannelOptions) (*asyncapi3.Config, *asyncapi3.Channel) {
		ch := asyncapi3test.NewChannel(opts...)
		c := asyncapi3test.NewConfig(
			asyncapi3test.AddChannel("ch", ch),
			asyncapi3test.WithOperation("op", asyncapi3test.WithOperationAction("send"), asyncapi3test.WithOperationChannel(ch)),
		)
		return c, ch
	}
	c, _ := newConfig(asyncapi3test.WithMessage("a"))
	patch, patchCh := newConfig(asyncapi3test.WithMessage("b"))
	patch.Operations["op"].Value.Messages = []*asyncapi3.MessageRef{{Value: patchCh.Messages["b"].Value}}

	c.Patch(patch)

	op := c.Operations["op"].Value
	require.Len(t, op.Messages, 1)
	require.Same(t, c.Channels["ch"].Value.Messages["b"].Value, op.Messages[0].Value)
	require.NotSame(t, patchCh.Messages["b"].Value, op.Messages[0].Value)
}

// Patch adds the entries of every Components map, not only servers, schemas and messages.
func TestConfig_Patch_ComponentsOfAllKinds(t *testing.T) {
	newConfig := func(key string) *asyncapi3.Config {
		return asyncapi3test.NewConfig(
			asyncapi3test.WithComponentServer(key, &asyncapi3.Server{Host: key}),
			asyncapi3test.WithComponentTag(key, &asyncapi3.Tag{Name: key}),
			asyncapi3test.WithComponentChannel(key, &asyncapi3.Channel{Address: key}),
			asyncapi3test.WithComponentSchema(key, schematest.New("string")),
			asyncapi3test.WithComponentMessage(key, &asyncapi3.Message{Name: key}),
			asyncapi3test.WithComponentOperation(key, &asyncapi3.Operation{Title: key}),
			asyncapi3test.WithComponentParameter(key, &asyncapi3.Parameter{Default: key}),
			asyncapi3test.WithComponentCorrelationId(key, &asyncapi3.CorrelationId{Location: key}),
			asyncapi3test.WithComponentExternalDoc(key, &asyncapi3.ExternalDoc{Url: key}),
			asyncapi3test.WithComponentOperationTrait(key, &asyncapi3.OperationTrait{Title: key}),
			asyncapi3test.WithComponentMessageTrait(key, &asyncapi3.MessageTrait{Name: key}),
		)
	}
	result := &asyncapi3.Config{}

	result.Patch(newConfig("a"))
	result.Patch(newConfig("b"))

	c := result.Components
	require.Equal(t, "b", c.Servers["b"].Value.Host)
	require.Equal(t, "b", c.Tags["b"].Value.Name)
	require.Equal(t, "b", c.Channels["b"].Value.Address)
	require.NotNil(t, c.Schemas["b"].Value)
	require.Equal(t, "b", c.Messages["b"].Value.Name)
	require.Equal(t, "b", c.Operations["b"].Value.Title)
	require.Equal(t, "b", c.Parameters["b"].Value.Default)
	require.Equal(t, "b", c.CorrelationIds["b"].Value.Location)
	require.Equal(t, "b", c.ExternalDocs["b"].Value.Url)
	require.Equal(t, "b", c.OperationTraits["b"].Value.Title)
	require.Equal(t, "b", c.MessageTraits["b"].Value.Name)
	for _, m := range []int{len(c.Servers), len(c.Tags), len(c.Channels), len(c.Schemas), len(c.Messages), len(c.Operations),
		len(c.Parameters), len(c.CorrelationIds), len(c.ExternalDocs), len(c.OperationTraits), len(c.MessageTraits)} {
		require.Equal(t, 2, m)
	}
}

func TestConfig_Patch_NilEntriesInPatchConfig(t *testing.T) {
	result := asyncapi3test.NewConfig(
		asyncapi3test.WithServer("foo", "kafka", "foo.bar"),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("foo")),
		asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send")),
	)
	patch := asyncapi3test.NewConfig()
	patch.Servers.Set("foo", nil)
	patch.Channels = map[string]*asyncapi3.ChannelRef{"foo": {}}
	patch.Operations = map[string]*asyncapi3.OperationRef{"foo": nil}

	require.NotPanics(t, func() { result.Patch(patch) })

	require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
	require.Contains(t, result.Channels["foo"].Value.Messages, "foo")
	require.Equal(t, "send", result.Operations["foo"].Value.Action)
}

func TestConfig_Patch_PayloadOfOtherSchemaFormat(t *testing.T) {
	multi := func() *asyncapi3.SchemaRef {
		return &asyncapi3.SchemaRef{Value: &asyncapi3.MultiSchemaFormat{
			Format: "application/schema+json;version=draft-07",
			Schema: &asyncapi3.SchemaRef{Value: schematest.New("string")},
		}}
	}
	first := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
		asyncapi3test.WithMessage("foo", asyncapi3test.WithPayload(schematest.New("number")))))
	patch := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
		asyncapi3test.WithMessage("foo", asyncapi3test.UsePayload(multi()))))

	first.Patch(patch)

	payload := first.Channels["foo"].Value.Messages["foo"].Value.Payload
	require.Equal(t, multi(), payload)
	require.NotSame(t, patch.Channels["foo"].Value.Messages["foo"].Value.Payload, payload)
}

func TestMultiSchemaFormat_Patch(t *testing.T) {
	newPatch := func() *asyncapi3.MultiSchemaFormat {
		return &asyncapi3.MultiSchemaFormat{
			Format: "application/schema+json;version=draft-07",
			Schema: &asyncapi3.SchemaRef{Value: schematest.New("object", schematest.WithProperty("foo", schematest.New("string")))},
		}
	}
	patch := newPatch()

	m := &asyncapi3.MultiSchemaFormat{}
	m.Patch(patch)
	m.Patch(&asyncapi3.MultiSchemaFormat{Schema: &asyncapi3.SchemaRef{Value: schematest.New("object",
		schematest.WithProperty("bar", schematest.New("string")))}})
	m.Schema.Value.(*schema.Schema).Properties.Get("foo").Type[0] = "changed"

	require.Equal(t, patch.Format, m.Format)
	require.Equal(t, 2, m.Schema.Value.(*schema.Schema).Properties.Len())
	require.Equal(t, newPatch(), patch, "the patch is not changed")
}

func TestConfig_Patch_RefWithoutValue(t *testing.T) {
	result := asyncapi3test.NewConfig()
	result.Channels = map[string]*asyncapi3.ChannelRef{"foo": {}}
	patch := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo", asyncapi3test.WithChannelDescription("bar")))
	result.Components = &asyncapi3.Components{Messages: map[string]*asyncapi3.MessageRef{"foo": {}}}
	patch.Components = &asyncapi3.Components{Messages: map[string]*asyncapi3.MessageRef{"foo": {Value: &asyncapi3.Message{Name: "name"}}}}

	result.Patch(patch)

	require.Equal(t, "bar", result.Channels["foo"].Value.Description)
	require.NotSame(t, patch.Channels["foo"].Value, result.Channels["foo"].Value)
	require.Equal(t, "name", result.Components.Messages["foo"].Value.Name)
	require.NotSame(t, patch.Components.Messages["foo"].Value, result.Components.Messages["foo"].Value)
}

func TestConfig_Patch_KafkaBindingSchemas(t *testing.T) {
	first := asyncapi3test.NewConfig(
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("foo")),
		asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send")),
	)
	key := schematest.New("string")
	patch := asyncapi3test.NewConfig(
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("foo",
			asyncapi3test.WithKafkaMessageBinding(asyncapi3.KafkaMessageBinding{Key: &asyncapi3.SchemaRef{Value: key}}))),
		asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send"),
			asyncapi3test.WithOperationBinding(asyncapi3.KafkaOperationBinding{GroupId: schematest.New("string"), ClientId: schematest.New("string")})),
	)
	first.Channels["foo"].Value.Messages["foo"].Value.Bindings = &asyncapi3.MessageBinding{}
	first.Operations["foo"].Value.Bindings = &asyncapi3.OperationBindings{}

	first.Patch(patch)

	msgKey := first.Channels["foo"].Value.Messages["foo"].Value.Bindings.Kafka.Key.Value.(*schema.Schema)
	require.Equal(t, key, msgKey)
	require.NotSame(t, key, msgKey)
	op := first.Operations["foo"].Value.Bindings.Kafka
	require.Equal(t, "string", op.GroupId.Type.String())
	require.Equal(t, "string", op.ClientId.Type.String())
	require.NotSame(t, patch.Operations["foo"].Value.Bindings.Kafka.GroupId, op.GroupId)
}

func TestConfig_Patch_NilEntriesInResultConfig(t *testing.T) {
	testcases := []struct {
		name  string
		first func() *asyncapi3.Config
		patch func() *asyncapi3.Config
		test  func(t *testing.T, result *asyncapi3.Config)
	}{
		{
			name: "server",
			first: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Servers.Set("foo", nil)
				return c
			},
			patch: func() *asyncapi3.Config {
				return asyncapi3test.NewConfig(asyncapi3test.WithServer("foo", "kafka", "foo.bar"))
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "foo.bar", result.Servers.Lookup("foo").Value.Host)
			},
		},
		{
			name: "channel",
			first: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Channels = map[string]*asyncapi3.ChannelRef{"foo": nil}
				return c
			},
			patch: func() *asyncapi3.Config {
				return asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo", asyncapi3test.WithChannelDescription("bar")))
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "bar", result.Channels["foo"].Value.Description)
			},
		},
		{
			name: "message of channel",
			first: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo"))
				c.Channels["foo"].Value.Messages = map[string]*asyncapi3.MessageRef{"bar": nil}
				return c
			},
			patch: func() *asyncapi3.Config {
				return asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
					asyncapi3test.WithMessage("bar", asyncapi3test.WithContentType("application/json"))))
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "application/json", result.Channels["foo"].Value.Messages["bar"].Value.ContentType)
			},
		},
		{
			name: "operation",
			first: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Operations = map[string]*asyncapi3.OperationRef{"foo": nil}
				return c
			},
			patch: func() *asyncapi3.Config {
				return asyncapi3test.NewConfig(asyncapi3test.WithOperation("foo", asyncapi3test.WithOperationAction("send")))
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "send", result.Operations["foo"].Value.Action)
			},
		},
		{
			name: "component message",
			first: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Components = &asyncapi3.Components{Messages: map[string]*asyncapi3.MessageRef{"foo": nil}}
				return c
			},
			patch: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Components = &asyncapi3.Components{Messages: map[string]*asyncapi3.MessageRef{"foo": {Value: &asyncapi3.Message{Name: "name"}}}}
				return c
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.Equal(t, "name", result.Components.Messages["foo"].Value.Name)
			},
		},
		{
			name: "component schema",
			first: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Components = &asyncapi3.Components{Schemas: map[string]*asyncapi3.SchemaRef{"foo": nil}}
				return c
			},
			patch: func() *asyncapi3.Config {
				c := asyncapi3test.NewConfig()
				c.Components = &asyncapi3.Components{Schemas: map[string]*asyncapi3.SchemaRef{"foo": {Value: schematest.New("string")}}}
				return c
			},
			test: func(t *testing.T, result *asyncapi3.Config) {
				require.NotNil(t, result.Components.Schemas["foo"])
				require.Equal(t, schematest.New("string"), result.Components.Schemas["foo"].Value)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			result := tc.first()
			require.NotPanics(t, func() { result.Patch(tc.patch()) })
			tc.test(t, result)
		})
	}
}

func TestConfig_Patch_NilEntriesInBothConfigs(t *testing.T) {
	first := asyncapi3test.NewConfig()
	first.Channels = map[string]*asyncapi3.ChannelRef{"foo": nil}
	first.Operations = map[string]*asyncapi3.OperationRef{"foo": nil}
	first.Components = &asyncapi3.Components{Schemas: map[string]*asyncapi3.SchemaRef{"foo": nil}}
	patch := asyncapi3test.NewConfig()
	patch.Channels = map[string]*asyncapi3.ChannelRef{"foo": nil}
	patch.Operations = map[string]*asyncapi3.OperationRef{"foo": nil}
	patch.Components = &asyncapi3.Components{Schemas: map[string]*asyncapi3.SchemaRef{"foo": nil}}

	require.NotPanics(t, func() { first.Patch(patch) })
}

func TestSchemaRef_Patch_WithoutValue(t *testing.T) {
	testcases := []struct {
		name  string
		r     *asyncapi3.SchemaRef
		patch *asyncapi3.SchemaRef
	}{
		{
			name:  "patch has no value",
			r:     &asyncapi3.SchemaRef{Value: schematest.New("string")},
			patch: &asyncapi3.SchemaRef{},
		},
		{
			name:  "patch has only a reference",
			r:     &asyncapi3.SchemaRef{Value: schematest.New("string")},
			patch: &asyncapi3.SchemaRef{Reference: dynamic.Reference[*asyncapi3.SchemaRef]{Ref: "#/components/schemas/foo"}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.NotPanics(t, func() { tc.r.Patch(tc.patch) })
			require.Equal(t, schematest.New("string"), tc.r.Value, "keeps the existing value")
		})
	}
}

func TestConfig_Patch_PayloadWithoutValue(t *testing.T) {
	first := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
		asyncapi3test.WithMessage("foo", asyncapi3test.WithPayload(schematest.New("string")))))
	patch := asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo",
		asyncapi3test.WithMessage("foo", asyncapi3test.UsePayload(&asyncapi3.SchemaRef{}))))

	require.NotPanics(t, func() { first.Patch(patch) })
	require.Equal(t, schematest.New("string"), first.Channels["foo"].Value.Messages["foo"].Value.Payload.Value)
}

func TestConfig_Patch_MqttBindings(t *testing.T) {
	base := mustParseYaml(t, `
servers:
  broker:
    bindings:
      mqtt:
        bindingVersion: 0.2.0
        clientId: base
        cleanSession: true
        lastWill: { topic: will, qos: 1, retain: true }
        keepAlive: 10
channels:
  ch:
    bindings:
      mqtt: { bindingVersion: 0.2.0 }
operations:
  op:
    action: send
    bindings:
      mqtt: { qos: 1, retain: true }
components:
  messages:
    msg:
      bindings:
        mqtt: { contentType: text/plain, payloadFormatIndicator: 1 }
`)
	patch := mustParseYaml(t, `
servers:
  broker:
    bindings:
      mqtt:
        clientId: patched
        cleanSession: false
        lastWill: { message: gone, qos: 0 }
        maximumPacketSize: 100
channels:
  ch:
    bindings:
      mqtt: { other: 1 }
operations:
  op:
    action: send
    bindings:
      mqtt: { retain: false, messageExpiryInterval: 5 }
components:
  messages:
    msg:
      bindings:
        mqtt:
          payloadFormatIndicator: 0
          responseTopic: reply
          correlationData: { type: string }
`)

	base.Patch(patch)

	s := base.Servers.Lookup("broker").Value.Bindings.Mqtt
	require.Equal(t, "patched", s.ClientId)
	require.Equal(t, false, *s.CleanSession, "false overwrites true")
	require.Equal(t, 10, *s.KeepAlive, "not set in patch stays")
	require.Equal(t, 100, *s.MaximumPacketSize)
	require.Equal(t, &asyncapi3.MqttLastWill{Topic: "will", Qos: intPtr(0), Message: "gone", Retain: boolPtr(true)}, s.LastWill)

	require.True(t, base.Channels["ch"].Value.Bindings.Mqtt.IsSet())

	o := base.Operations["op"].Value.Bindings.Mqtt
	require.Equal(t, 1, *o.Qos, "not set in patch stays")
	require.Equal(t, false, *o.Retain, "false overwrites true")
	require.Equal(t, 5, *o.MessageExpiryInterval)

	m := base.Components.Messages["msg"].Value.Bindings.Mqtt
	require.Equal(t, "text/plain", m.ContentType)
	require.Equal(t, 0, *m.PayloadFormatIndicator, "0 overwrites 1")
	require.NotNil(t, m.CorrelationData)
	require.NotNil(t, m.ResponseTopic)
}

func TestConfig_Patch_MqttBindings_IntoConfigWithoutBindings(t *testing.T) {
	base := mustParseYaml(t, `
operations:
  op:
    action: send
`)
	patch := mustParseYaml(t, `
servers:
  broker:
    bindings:
      mqtt: { keepAlive: 0 }
operations:
  op:
    action: send
    bindings:
      mqtt: { qos: 0 }
`)

	base.Patch(patch)

	require.Equal(t, 0, *base.Servers.Lookup("broker").Value.Bindings.Mqtt.KeepAlive)
	require.Equal(t, 0, *base.Operations["op"].Value.Bindings.Mqtt.Qos)
	// the result does not share values with the patch
	*base.Operations["op"].Value.Bindings.Mqtt.Qos = 2
	require.Equal(t, 0, *patch.Operations["op"].Value.Bindings.Mqtt.Qos)
}

// Messages of the first config come before the messages of the patch, whatever their names are.
func TestConfig_Patch_MessageOrder(t *testing.T) {
	load := func(doc string) *asyncapi3.Config {
		return parseOperationsConfig(t, doc, func(b []byte, v any) error { return yaml.Unmarshal(b, v) })
	}
	base := load(`
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      zeta:
        payload: {type: string}
      mid:
        payload: {type: string}
`)
	patch := load(`
asyncapi: "3.0.0"
channels:
  orders:
    messages:
      alpha:
        payload: {type: string}
      mid:
        description: patched
`)
	base.Patch(patch)

	ch := base.Channels["orders"].Value
	require.Equal(t, "patched", ch.Messages["mid"].Value.Description)
	for i := 0; i < 50; i++ {
		msg, err := ch.GetMessageByPayload("foo")
		require.NoError(t, err)
		require.Equal(t, "zeta", ch.MessageId(msg))
	}

	// without zeta and mid the new message of the patch is found
	delete(ch.Messages, "zeta")
	delete(ch.Messages, "mid")
	msg, err := ch.GetMessageByPayload("foo")
	require.NoError(t, err)
	require.Equal(t, "alpha", ch.MessageId(msg))
}
