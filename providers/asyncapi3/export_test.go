package asyncapi3_test

import (
	"encoding/json"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestExport(t *testing.T) {
	testcases := []struct {
		name string
		cfg  *asyncapi3.Config
		test func(t *testing.T, jsonString, yamlString string, err error)
	}{
		{
			name: "server with global ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseServer("foo", &asyncapi3.ServerRef{
					Reference: dynamic.Reference[*asyncapi3.ServerRef]{
						Ref: "/foo",
					},
					Value: &asyncapi3.Server{Host: "localhost"},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","servers":{"foo":{"$ref":"#/components/servers/foo"}},"components":{"servers":{"foo":{"host":"localhost"}}}}`, jsonString)
			},
		},
		{
			name: "server local ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseServer("foo", &asyncapi3.ServerRef{
					Reference: dynamic.Reference[*asyncapi3.ServerRef]{
						Ref: "#/components/servers/foo",
					},
					Value: &asyncapi3.Server{Host: "localhost"},
				}),
				asyncapi3test.WithComponentServer("foo", &asyncapi3.Server{Host: "localhost"}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","servers":{"foo":{"$ref":"#/components/servers/foo"}},"components":{"servers":{"foo":{"host":"localhost"}}}}`, jsonString)
			},
		},
		{
			name: "server no ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseServer("foo", &asyncapi3.ServerRef{
					Value: &asyncapi3.Server{Host: "localhost"},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","servers":{"foo":{"host":"localhost"}}}`, jsonString)
			},
		},
		{
			name: "server with variables, only the fields that are set",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseServer("foo", &asyncapi3.ServerRef{
					Value: &asyncapi3.Server{
						Host: "localhost:{port}",
						Variables: map[string]*asyncapi3.ServerVariableRef{
							"port": {Value: &asyncapi3.ServerVariable{Default: "9092", Enum: []string{"9092", "9093"}}},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","servers":{"foo":{"host":"localhost:{port}","variables":{"port":{"enum":["9092","9093"],"default":"9092"}}}}}`, jsonString)
			},
		},
		{
			name: "server with variable ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseServer("foo", &asyncapi3.ServerRef{
					Value: &asyncapi3.Server{
						Host: "localhost:{port}",
						Variables: map[string]*asyncapi3.ServerVariableRef{
							"port": {
								Reference: dynamic.Reference[*asyncapi3.ServerVariableRef]{Ref: "#/components/serverVariables/port"},
								Value:     &asyncapi3.ServerVariable{Default: "9092"},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","servers":{"foo":{"host":"localhost:{port}","variables":{"port":{"$ref":"#/components/serverVariables/port"}}}},"components":{"serverVariables":{"port":{"default":"9092"}}}}`, jsonString)
			},
		},
		{
			name: "channel with global ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Reference: dynamic.Reference[*asyncapi3.ChannelRef]{
						Ref: "/foo",
					},
					Value: &asyncapi3.Channel{Description: "desc"},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"$ref":"#/components/channels/foo"}},"components":{"channels":{"foo":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel local ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Reference: dynamic.Reference[*asyncapi3.ChannelRef]{
						Ref: "#/components/servers/foo",
					},
					Value: &asyncapi3.Channel{Description: "desc"},
				}),
				asyncapi3test.WithComponentChannel("foo", &asyncapi3.Channel{Description: "desc"}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"$ref":"#/components/channels/foo"}},"components":{"channels":{"foo":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel no ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{Description: "desc"},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"description":"desc"}}}`, jsonString)
			},
		},
		{
			name: "channel with server ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseServer("bar", &asyncapi3.ServerRef{
					Value: &asyncapi3.Server{Host: "localhost"},
				}),
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Servers: []*asyncapi3.ServerRef{
							{
								Reference: dynamic.Reference[*asyncapi3.ServerRef]{
									Ref: "#/servers/bar",
								},
								Value: &asyncapi3.Server{Host: "localhost"},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","servers":{"bar":{"host":"localhost"}},"channels":{"foo":{"servers":[{"$ref":"#/servers/bar"}]}}}`, jsonString)
			},
		},
		{
			name: "channel with global message ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "/bar",
								},
								Value: &asyncapi3.Message{Description: "desc"},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel with local message ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "#/components/messages/bar",
								},
								Value: &asyncapi3.Message{Description: "desc"},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel with message ref and payload",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "#/components/messages/bar",
								},
								Value: asyncapi3test.NewMessage(
									asyncapi3test.UsePayload(&asyncapi3.SchemaRef{Value: schematest.New("string")}),
								),
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"payload":{"type":"string"}}}}}`, jsonString)
			},
		},
		{
			name: "channel with global correlationId",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "#/components/messages/bar",
								},
								Value: &asyncapi3.Message{
									CorrelationId: &asyncapi3.CorrelationIdRef{
										Reference: dynamic.Reference[*asyncapi3.CorrelationIdRef]{
											Ref: "/cor1",
										},
										Value: &asyncapi3.CorrelationId{
											Description: "desc",
										},
									},
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"correlationId":{"$ref":"#/components/correlationIds/cor1"}}},"correlationIds":{"cor1":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel with correlationId",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "#/components/messages/bar",
								},
								Value: &asyncapi3.Message{
									CorrelationId: &asyncapi3.CorrelationIdRef{
										Reference: dynamic.Reference[*asyncapi3.CorrelationIdRef]{
											Ref: "#/components/correlationIds/cor1",
										},
										Value: &asyncapi3.CorrelationId{
											Description: "desc",
										},
									},
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"correlationId":{"$ref":"#/components/correlationIds/cor1"}}},"correlationIds":{"cor1":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel with message trait",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "#/components/messages/bar",
								},
								Value: &asyncapi3.Message{
									Traits: []*asyncapi3.MessageTraitRef{
										{
											Reference: dynamic.Reference[*asyncapi3.MessageTraitRef]{
												Ref: "#/components/messageTraits/trait",
											},
											Value: &asyncapi3.MessageTrait{
												Description: "desc",
											},
										},
									},
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"traits":[{"$ref":"#/components/messageTraits/trait"}]}},"messageTraits":{"trait":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "message trait with the name of its message",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{Ref: "#/components/messages/order"},
								Value: &asyncapi3.Message{
									Traits: []*asyncapi3.MessageTraitRef{
										{
											Reference: dynamic.Reference[*asyncapi3.MessageTraitRef]{Ref: "#/components/messageTraits/order"},
											Value:     &asyncapi3.MessageTrait{Description: "desc"},
										},
									},
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Contains(t, jsonString, `"traits":[{"$ref":"#/components/messageTraits/order"}]`)
				require.Contains(t, jsonString, `"messageTraits":{"order":{"description":"desc"}}`)
			},
		},
		{
			name: "message trait with external docs",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Value: &asyncapi3.Message{
									Traits: []*asyncapi3.MessageTraitRef{
										{Value: &asyncapi3.MessageTrait{
											ExternalDocs: []*asyncapi3.ExternalDocRef{{Value: &asyncapi3.ExternalDoc{Url: "https://foo.bar"}}},
										}},
									},
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Contains(t, jsonString, `"traits":[{"externalDocs":[{`)
				require.Contains(t, jsonString, `"url":"https://foo.bar"`)
			},
		},
		{
			name: "channel with external docs",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Messages: map[string]*asyncapi3.MessageRef{
							"msg": {
								Reference: dynamic.Reference[*asyncapi3.MessageRef]{
									Ref: "#/components/messages/bar",
								},
								Value: &asyncapi3.Message{
									ExternalDocs: []*asyncapi3.ExternalDocRef{
										{
											Reference: dynamic.Reference[*asyncapi3.ExternalDocRef]{
												Ref: "#/components/messageTraits/ex",
											},
											Value: &asyncapi3.ExternalDoc{
												Description: "desc",
											},
										},
									},
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"messages":{"msg":{"$ref":"#/components/messages/bar"}}}},"components":{"messages":{"bar":{"externalDocs":[{"$ref":"#/components/externalDocs/ex"}]}},"externalDocs":{"ex":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "channel with parameter",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseChannel("foo", &asyncapi3.ChannelRef{
					Value: &asyncapi3.Channel{
						Parameters: map[string]*asyncapi3.ParameterRef{
							"param": {
								Reference: dynamic.Reference[*asyncapi3.ParameterRef]{
									Ref: "#/components/parameters/param",
								},
								Value: &asyncapi3.Parameter{
									Description: "desc",
								},
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"foo":{"parameters":{"param":{"$ref":"#/components/parameters/param"}}}},"components":{"parameters":{"param":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "operation with global channel",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseOperation("foo", &asyncapi3.OperationRef{
					Value: &asyncapi3.Operation{
						Channel: &asyncapi3.ChannelRef{
							Reference: dynamic.Reference[*asyncapi3.ChannelRef]{
								Ref: "#/components/messages/bar",
							},
							Value: &asyncapi3.Channel{
								Description: "desc",
							},
						},
					},
				}),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","operations":{"foo":{"channel":{"$ref":"#/components/channels/bar"}}},"components":{"channels":{"bar":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "operation with local channel",
			cfg: func() *asyncapi3.Config {
				ch := &asyncapi3.ChannelRef{
					Reference: dynamic.Reference[*asyncapi3.ChannelRef]{
						Ref: "#/components/channels/bar",
					},
					Value: &asyncapi3.Channel{
						Description: "desc",
					},
				}

				cfg := asyncapi3test.NewConfig(
					asyncapi3test.UseChannel("ch", ch),
					asyncapi3test.UseOperation("foo", &asyncapi3.OperationRef{
						Value: &asyncapi3.Operation{
							Channel: ch,
						},
					}),
					asyncapi3test.WithComponentChannel("bar", ch.Value),
				)
				return cfg
			}(),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","channels":{"ch":{"$ref":"#/components/channels/bar"}},"operations":{"foo":{"channel":{"$ref":"#/channels/ch"}}},"components":{"channels":{"bar":{"description":"desc"}}}}`, jsonString)
			},
		},
		{
			name: "operation with message schema ref",
			cfg: asyncapi3test.NewConfig(
				asyncapi3test.UseOperation("foo", &asyncapi3.OperationRef{
					Value: &asyncapi3.Operation{
						Messages: []*asyncapi3.MessageRef{
							{
								Value: asyncapi3test.NewMessage(
									asyncapi3test.UsePayload(
										&asyncapi3.SchemaRef{
											Reference: dynamic.Reference[*asyncapi3.SchemaRef]{
												Ref: "#/components/schemas/s1",
											},
											Value: schematest.New("string"),
										},
									),
								),
							},
						},
					},
				}),
				asyncapi3test.WithComponentSchema("s1", schematest.New("string")),
			),
			test: func(t *testing.T, jsonString, yamlString string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"asyncapi":"3.0.0","info":{"title":"test","version":"1.0"},"defaultContentType":"application/json","operations":{"foo":{"messages":[{"payload":{"$ref":"#/components/schemas/s1"}}]}},"components":{"schemas":{"s1":{"type":"string"}}}}`, jsonString)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			e := tc.cfg.Export()
			b, err := json.Marshal(e)
			tc.test(t, string(b), "", err)
		})
	}
}

const mqttSpec = `
asyncapi: 3.0.0
info:
  title: Smart Home
  version: 1.0.0
servers:
  broker:
    host: localhost:1883
    protocol: mqtt
    bindings:
      mqtt:
        bindingVersion: 0.2.0
        clientId: dashboard
        cleanSession: false
        lastWill:
          topic: will
          qos: 1
          message: gone
          retain: true
        keepAlive: 60
        sessionExpiryInterval: 30
        maximumPacketSize: 1200
channels:
  temperature:
    address: home/temperature
    bindings:
      mqtt:
        bindingVersion: 0.2.0
operations:
  publishReading:
    action: send
    channel:
      $ref: '#/channels/temperature'
    bindings:
      mqtt:
        bindingVersion: 0.2.0
        qos: 1
        retain: false
        messageExpiryInterval: 60
components:
  messages:
    reading:
      bindings:
        mqtt:
          bindingVersion: 0.2.0
          contentType: application/json
          payloadFormatIndicator: 1
          responseTopic: home/temperature/ack
          correlationData:
            type: string
            format: uuid
`

// A server with an inline variable and one from the components: reading the export again gives the same variables.
func TestExport_ServerVariablesRoundTrip(t *testing.T) {
	const spec = `
asyncapi: 3.0.0
info:
  title: Orders
  version: 1.0.0
servers:
  dev:
    host: '{stage}.example.com:{port}'
    protocol: kafka
    variables:
      port:
        default: '9092'
        enum: ['9092', '9093']
        description: port of the broker
        examples: ['9093']
      stage:
        $ref: '#/components/serverVariables/stage'
components:
  serverVariables:
    stage:
      default: dev
`
	read := func(t *testing.T, unmarshal func(*asyncapi3.Config) error) map[string]*asyncapi3.ServerVariable {
		cfg := &asyncapi3.Config{}
		require.NoError(t, unmarshal(cfg))
		require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))
		variables := map[string]*asyncapi3.ServerVariable{}
		for name, v := range cfg.Servers.Lookup("dev").Value.Variables {
			variables[name] = v.Value
		}
		return variables
	}
	want := map[string]*asyncapi3.ServerVariable{
		"port":  {Default: "9092", Enum: []string{"9092", "9093"}, Description: "port of the broker", Examples: []string{"9093"}},
		"stage": {Default: "dev"},
	}

	cfg := &asyncapi3.Config{}
	require.NoError(t, yaml.Unmarshal([]byte(spec), cfg))
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	e := cfg.Export()

	t.Run("json", func(t *testing.T) {
		b, err := json.Marshal(e)
		require.NoError(t, err)
		require.Equal(t, want, read(t, func(c *asyncapi3.Config) error { return json.Unmarshal(b, c) }))
	})

	t.Run("yaml", func(t *testing.T) {
		b, err := yaml.Marshal(e)
		require.NoError(t, err)
		require.Equal(t, want, read(t, func(c *asyncapi3.Config) error { return yaml.Unmarshal(b, c) }))
	})

	t.Run("the original is not changed", func(t *testing.T) {
		variables := cfg.Servers.Lookup("dev").Value.Variables
		require.Len(t, variables, 2)
		require.Equal(t, want["port"], variables["port"].Value)
		require.Equal(t, "#/components/serverVariables/stage", variables["stage"].Ref)
		require.Equal(t, want["stage"], variables["stage"].Value)
	})
}

func TestExport_MqttBindingsRoundTrip(t *testing.T) {
	cfg := &asyncapi3.Config{}
	require.NoError(t, yaml.Unmarshal([]byte(mqttSpec), cfg))
	// Parse resolves the $ref of the operation channel
	cfg.Channels["temperature"].Value.Config = cfg
	cfg.Operations["publishReading"].Value.Channel.Value = cfg.Channels["temperature"].Value
	cfg.Channels["temperature"].Value.Messages = map[string]*asyncapi3.MessageRef{"reading": cfg.Components.Messages["reading"]}

	e := cfg.Export()

	t.Run("json", func(t *testing.T) {
		b, err := json.Marshal(e)
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(b, &m))

		server := m["servers"].(map[string]any)["broker"].(map[string]any)["bindings"].(map[string]any)["mqtt"]
		require.Equal(t, map[string]any{
			"bindingVersion": "0.2.0", "clientId": "dashboard", "cleanSession": false,
			"lastWill":  map[string]any{"topic": "will", "qos": 1.0, "message": "gone", "retain": true},
			"keepAlive": 60.0, "sessionExpiryInterval": 30.0, "maximumPacketSize": 1200.0,
		}, server)
		channel := m["channels"].(map[string]any)["temperature"].(map[string]any)["bindings"].(map[string]any)["mqtt"]
		require.Equal(t, map[string]any{"bindingVersion": "0.2.0"}, channel)
		op := m["operations"].(map[string]any)["publishReading"].(map[string]any)["bindings"].(map[string]any)["mqtt"]
		require.Equal(t, map[string]any{"bindingVersion": "0.2.0", "qos": 1.0, "retain": false, "messageExpiryInterval": 60.0}, op)
		msg := m["channels"].(map[string]any)["temperature"].(map[string]any)["messages"].(map[string]any)["reading"].(map[string]any)["bindings"].(map[string]any)["mqtt"]
		require.Equal(t, map[string]any{
			"bindingVersion": "0.2.0", "contentType": "application/json", "payloadFormatIndicator": 1.0,
			"responseTopic":   "home/temperature/ack",
			"correlationData": map[string]any{"type": "string", "format": "uuid"},
		}, msg)

		// reading the export again gives the same typed values
		back := &asyncapi3.Config{}
		require.NoError(t, json.Unmarshal(b, back))
		require.Equal(t, 1, *back.Operations["publishReading"].Value.Bindings.Mqtt.Qos)
		require.Equal(t, "dashboard", back.Servers.Lookup("broker").Value.Bindings.Mqtt.ClientId)
	})

	t.Run("yaml", func(t *testing.T) {
		b, err := yaml.Marshal(e)
		require.NoError(t, err)
		back := &asyncapi3.Config{}
		require.NoError(t, yaml.Unmarshal(b, back))

		s := back.Servers.Lookup("broker").Value.Bindings.Mqtt
		require.Equal(t, "dashboard", s.ClientId)
		require.Equal(t, false, *s.CleanSession)
		require.Equal(t, "will", s.LastWill.Topic)
		require.Equal(t, 1200, *s.MaximumPacketSize)
		require.True(t, back.Channels["temperature"].Value.Bindings.Mqtt.IsSet())
		o := back.Operations["publishReading"].Value.Bindings.Mqtt
		require.Equal(t, false, *o.Retain)
		require.Equal(t, 60, *o.MessageExpiryInterval)
		m := back.Channels["temperature"].Value.Messages["reading"].Value.Bindings.Mqtt
		require.Equal(t, 1, *m.PayloadFormatIndicator)
		topic, err := m.ResponseTopic.JsonSchema()
		require.NoError(t, err)
		require.Equal(t, "home/temperature/ack", *topic.Const)
		require.Contains(t, string(b), "responseTopic: home/temperature/ack")
		require.Contains(t, string(b), "bindingVersion: 0.2.0")
	})
}

func TestExport_EmptyMqttBindingsAreNotWritten(t *testing.T) {
	cfg := &asyncapi3.Config{}
	require.NoError(t, yaml.Unmarshal([]byte(`
operations:
  foo:
    action: send
    bindings:
      kafka:
        clientId:
          type: string
`), cfg))

	b, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.NotContains(t, string(b), "mqtt")

	b, err = yaml.Marshal(cfg)
	require.NoError(t, err)
	require.NotContains(t, string(b), "mqtt")
}
