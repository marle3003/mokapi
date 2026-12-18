package asyncapi3_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/asyncapi3"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func mustParseYaml(t *testing.T, s string) *asyncapi3.Config {
	t.Helper()
	cfg := &asyncapi3.Config{}
	require.NoError(t, yaml.Unmarshal([]byte(s), cfg))
	return cfg
}

func TestMqttBindings_Traits(t *testing.T) {
	cfg := mustParseYaml(t, `
channels:
  ch:
    messages:
      msg:
        bindings:
          mqtt: { contentType: text/plain }
        traits:
          - $ref: '#/components/messageTraits/common'
      plain:
        traits:
          - $ref: '#/components/messageTraits/common'
operations:
  op:
    action: send
    bindings:
      mqtt: { qos: 0 }
    traits:
      - $ref: '#/components/operationTraits/common'
components:
  operationTraits:
    common:
      bindings:
        mqtt: { qos: 2, retain: true, messageExpiryInterval: 30 }
  messageTraits:
    common:
      bindings:
        mqtt:
          contentType: application/json
          payloadFormatIndicator: 1
          responseTopic: reply
`)

	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	o := cfg.Operations["op"].Value.Bindings.Mqtt
	require.Equal(t, 0, *o.Qos, "operation wins over trait")
	require.Equal(t, true, *o.Retain)
	require.Equal(t, 30, *o.MessageExpiryInterval)

	msg := cfg.Channels["ch"].Value.Messages["msg"].Value.Bindings.Mqtt
	require.Equal(t, "text/plain", msg.ContentType, "message wins over trait")
	require.Equal(t, 1, *msg.PayloadFormatIndicator)
	require.NotNil(t, msg.ResponseTopic)

	plain := cfg.Channels["ch"].Value.Messages["plain"].Value.Bindings.Mqtt
	require.Equal(t, "application/json", plain.ContentType, "message without bindings gets the trait bindings")
}

func TestMqttBindings_TraitWithoutBindings(t *testing.T) {
	cfg := mustParseYaml(t, `
channels:
  ch:
    messages:
      msg:
        bindings:
          mqtt: { contentType: text/plain }
        traits:
          - $ref: '#/components/messageTraits/common'
operations:
  op:
    action: send
    bindings:
      mqtt: { qos: 1 }
    traits:
      - $ref: '#/components/operationTraits/common'
components:
  operationTraits:
    common:
      description: no bindings
  messageTraits:
    common:
      description: no bindings
`)

	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	require.Equal(t, 1, *cfg.Operations["op"].Value.Bindings.Mqtt.Qos)
	require.Equal(t, "text/plain", cfg.Channels["ch"].Value.Messages["msg"].Value.Bindings.Mqtt.ContentType)
}

func TestMqttBindings_MessageSchemaReferences(t *testing.T) {
	cfg := mustParseYaml(t, `
channels:
  ch:
    messages:
      msg:
        bindings:
          mqtt:
            correlationData:
              $ref: '#/components/schemas/id'
components:
  schemas:
    id:
      type: string
      format: uuid
`)

	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	s, err := cfg.Channels["ch"].Value.Messages["msg"].Value.Bindings.Mqtt.CorrelationData.JsonSchema()
	require.NoError(t, err)
	require.Equal(t, "uuid", s.Format)
}

func TestMessageTrait_KafkaKeyIsInherited(t *testing.T) {
	cfg := mustParseYaml(t, `
channels:
  ch:
    messages:
      plain:
        traits:
          - $ref: '#/components/messageTraits/keyed'
      own:
        bindings:
          kafka: { key: { type: integer } }
        traits:
          - $ref: '#/components/messageTraits/keyed'
components:
  messageTraits:
    keyed:
      bindings:
        kafka: { key: { type: string } }
`)

	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	plain, err := cfg.Channels["ch"].Value.Messages["plain"].Value.Bindings.Kafka.Key.JsonSchema()
	require.NoError(t, err)
	require.Equal(t, "string", plain.Type.String(), "message without a key gets the key of the trait")
	own, err := cfg.Channels["ch"].Value.Messages["own"].Value.Bindings.Kafka.Key.JsonSchema()
	require.NoError(t, err)
	require.Equal(t, "integer", own.Type.String(), "message wins over trait")
}

func TestMessageTrait_MessagesDoNotShareBindings(t *testing.T) {
	cfg := mustParseYaml(t, `
channels:
  ch:
    messages:
      first:
        traits:
          - $ref: '#/components/messageTraits/common'
      second:
        traits:
          - $ref: '#/components/messageTraits/common'
components:
  messageTraits:
    common:
      bindings:
        mqtt: { contentType: application/json }
`)

	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	first := cfg.Channels["ch"].Value.Messages["first"].Value
	second := cfg.Channels["ch"].Value.Messages["second"].Value
	first.Bindings.Mqtt.ContentType = "text/plain"

	require.Equal(t, "application/json", second.Bindings.Mqtt.ContentType)
	require.Equal(t, "application/json", cfg.Components.MessageTraits["common"].Value.Bindings.Mqtt.ContentType)
}
