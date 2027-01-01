package engine_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	opSchema "mokapi/providers/openapi/schema"
	opSchematest "mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	avro "mokapi/schema/avro/schema"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/schema/schematest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestKafkaClient(t *testing.T) {
	logrus.SetOutput(io.Discard)

	createCfg := func(topic string, msg *asyncapi3.Message) *asyncapi3.Config {
		ch := asyncapi3test.NewChannel(
			asyncapi3test.UseMessage("foo",
				&asyncapi3.MessageRef{Value: msg},
			),
		)

		return asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("foo", "", ""),
			asyncapi3test.AddChannel(topic, ch),
			asyncapi3test.WithComponentMessage("foo", msg),
			asyncapi3test.WithOperation("sendAction",
				asyncapi3test.WithOperationAction("send"),
				asyncapi3test.WithOperationChannel(ch),
				asyncapi3test.UseOperationMessage(msg),
			),
		)
	}

	testcases := []struct {
		name string
		cfg  func() *asyncapi3.Config
		test func(t *testing.T, e *engine.Engine, app *runtime.App)
	}{
		{
			name: "produce empty parameters",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string", schematest.WithMinLength(3))),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				hook := test.NewGlobal()

				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						const result = produce({ })
						console.log(result)
					}
				`))

				require.NoError(t, err)
				require.Contains(t, hook.LastEntry().Message, `"api":"foo","topic":"foo"`)

				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "byxlsTI5ydf y", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"fnsy"`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "produce with topic and cluster set",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string", schematest.WithMinLength(3))),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo', cluster: 'foo' })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "byxlsTI5ydf y", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"fnsy"`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "produce but cluster not found",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({
							cluster: 'foo2',
							retry: { retries: 0 }
						})
					}
				`))

				require.EqualError(t, err, "kafka cluster 'foo2' not found at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "produce but topic not found",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ 
							topic: 'foo2',
							cluster: 'foo',
							retry: { retries: 0 }
						})
					}
				`))

				require.EqualError(t, err, "kafka topic 'foo2' not found at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "produce with specific message",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ 
							messages: [
								{
									key: 'foo',
									data: 'bar',
								}
							]
						})
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "foo", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"bar"`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "produce with specific message value not validating against schema",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ 
							messages: [
								{
									key: 'foo',
									// value is not validate by Mokapi
									value: int32ToBytes(123),
								}
							]
						})
					}
					function int32ToBytes (int) {
					  return [
						int & 0xff,
						(int >> 8) & 0xff,
						(int >> 16) & 0xff,
						(int >> 24) & 0xff
					  ]
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "foo", kafka.BytesToString(b.Records[0].Key))
				val := make([]byte, 4)
				_, _ = b.Records[0].Value.Seek(0, 0)
				_, err = b.Records[0].Value.Read(val)
				require.NoError(t, err)
				require.Equal(t, []byte{123, 0, 0, 0}, val)
				require.Equal(t, 123, int(binary.LittleEndian.Uint32(val)))
			},
		},
		{
			name: "produce with partition",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				cfg := createCfg("foo", msg)
				cfg.Channels["foo"].Value.Bindings = &asyncapi3.ChannelBindings{
					Kafka: asyncapi3.TopicBindings{Partitions: 10},
				}

				return cfg
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({
							messages: [
								{
									key: 'foo',
									data: 'bar',
									partition: 5
								}
							]
						})
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(5).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "foo", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"bar"`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "produce with header",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({
							messages: [
								{
									headers: {
										foo: 'bar'
									}
								}
							]
						})
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Len(t, b.Records[0].Headers, 1)
				require.Equal(t, "foo", b.Records[0].Headers[0].Key)
				require.Equal(t, "bar", string(b.Records[0].Headers[0].Value))
			},
		},
		{
			name: "multiple messages",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						const result = produce({
							topic: 'foo',
							messages: [
								{ key: 'key1', data: 'foo'},
								{ key: 'key2', data: 'bar'}
							],
						})
						console.log(result)
					}
				`))
				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "key1", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"foo"`, kafka.BytesToString(b.Records[0].Value))
				require.Equal(t, "key2", kafka.BytesToString(b.Records[1].Key))
				require.Equal(t, `"bar"`, kafka.BytesToString(b.Records[1].Value))

				require.Equal(t, float64(2), app.Monitor.Kafka.Messages.Sum(metrics.NewQuery()))
			},
		},
		{
			name: "multiple clusters only topic is set",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				for i := range 3 {
					_, _ = app.Kafka.Add(getConfig(
						asyncapi3test.NewConfig(asyncapi3test.WithInfo(fmt.Sprintf("x%v", i), "", ""))), e)
				}

				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo' })
					}
				`))
				require.NoError(t, err)

				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Len(t, b.Records, 1)
			},
		},
		{
			name: "two cluster same topic",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				cfg := createCfg("foo", nil)
				cfg.Info.Name = "Other Cluster"
				_, _ = app.Kafka.Add(getConfig(cfg), e)

				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo' })
					}
				`))
				require.EqualError(t, err, "ambiguous topic foo. Specify the cluster at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "trigger event",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				hook := test.NewGlobal()

				err := e.AddScript(newScript("test.js", `
					import { on } from 'mokapi'
					import { produceAsync } from 'mokapi/kafka'
					export default async function() {
						on('kafka', function(message) {
							console.log(message)
							message.value = '"mokapi"'
							message.headers = { version: '1.0' }
							return true
						})
						await produceAsync({ topic: 'foo', messages: [ { data: 'bar' } ] })
					}
				`))
				require.NoError(t, err)

				require.Equal(t, `{"api":"foo","topic":"foo","partition":0,"offset":0,"key":"fnsy","value":"\"bar\"","schemaId":0,"headers":{}}`, hook.LastEntry().Message)

				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "\"mokapi\"", string(readBytes(b.Records[0].Value)))
				require.Len(t, b.Records[0].Headers, 1)
				version, found := getHeader("version", b.Records[0].Headers)
				require.True(t, found, "version header not found")
				require.Equal(t, []byte("1.0"), version.Value)
			},
		},
		{
			name: "trigger event add header",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { on } from 'mokapi'
					import { produceAsync } from 'mokapi/kafka'
					export default async function() {
						on('kafka', function(message) {
							message.headers = { version: '1.0' }
							return true
						})
						await produceAsync({ topic: 'foo', messages: [ { headers: { foo: 'bar' } } ] })
					}
				`))
				require.NoError(t, err)

				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.Len(t, b.Records[0].Headers, 2)
				require.Contains(t, b.Records[0].Headers, kafka.RecordHeader{
					Key:   "foo",
					Value: []byte("bar"),
				})
				require.Contains(t, b.Records[0].Headers, kafka.RecordHeader{
					Key:   "version",
					Value: []byte("1.0"),
				})
			},
		},
		{
			name: "remove all headers",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { on } from 'mokapi'
					import { produceAsync } from 'mokapi/kafka'
					export default async function() {
						on('kafka', function(message) {
							message.headers = null
							return true
						})
						await produceAsync({ topic: 'foo', messages: [ { headers: { foo: 'bar' } } ] })
					}
				`))
				require.NoError(t, err)

				b, _ := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Len(t, b.Records[0].Headers, 0)
			},
		},
		{
			name: "validation error",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayload(schematest.New("string")),
					asyncapi3test.WithKey(schematest.New("string")),
					asyncapi3test.WithContentType("application/json"),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				logrus.SetOutput(io.Discard)
				hook := test.NewGlobal()

				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo', messages: [{ data: 12 }] })
					}
				`))
				require.EqualError(t, err, "failed to produce message to Kafka topic 'foo': message validation failed:\n\n1 validation error:\n\t- /: invalid type, expected string but got integer (type) at mokapi/js/kafka.(*Module).Produce-fm (native)")

				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Len(t, b.Records, 0, "no record should be written")

				// logs
				require.Len(t, hook.Entries, 2)
				require.Equal(t, "js error(test.js): failed to produce message to Kafka topic 'foo': message validation failed:\n\n1 validation error:\n\t- /: invalid type, expected string but got integer (type)", hook.LastEntry().Message)
			},
		},
		{
			name: "test retry",
			cfg: func() *asyncapi3.Config {
				return nil
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				logrus.SetOutput(io.Discard)
				logrus.SetLevel(logrus.DebugLevel)
				hook := test.NewGlobal()

				go func() {
					time.Sleep(time.Second * 3)

					msg := asyncapi3test.NewMessage(
						asyncapi3test.WithPayload(schematest.New("string")),
						asyncapi3test.WithKey(schematest.New("string")),
					)

					ch := asyncapi3test.NewChannel(
						asyncapi3test.UseMessage("foo",
							&asyncapi3.MessageRef{Value: msg},
						),
					)

					cfg := asyncapi3test.NewConfig(
						asyncapi3test.WithInfo("retry", "", ""),
						asyncapi3test.AddChannel("retry", ch),
						asyncapi3test.WithComponentMessage("foo", msg),
						asyncapi3test.WithOperation("sendAction",
							asyncapi3test.WithOperationAction("send"),
							asyncapi3test.WithOperationChannel(ch),
							asyncapi3test.UseOperationMessage(msg),
						),
					)
					_, _ = app.Kafka.Add(getConfig(cfg), e)
				}()

				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'retry', messages: [{ data: 'foo' }], retry: { retries: 4 } })
					}
				`))
				require.NoError(t, err)

				b, errCode := app.Kafka.Get("retry").Store.Topic("retry").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Len(t, b.Records, 1, "message should be written despite validation error")
				require.Equal(t, `"foo"`, kafka.BytesToString(b.Records[0].Value))
				msg := getMessages(hook)
				require.Contains(t, msg, "kafka topic 'retry' not found. Retry in 500ms")
				require.Contains(t, msg, "kafka topic 'retry' not found. Retry in 1s")
			},
		},
		{
			name: "channel does not define a message",
			cfg: func() *asyncapi3.Config {
				ch := asyncapi3test.NewChannel()

				return asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "", ""),
					asyncapi3test.AddChannel("foo", ch),
				)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo', messages: [{ data: 'foo' }] })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "gbrmarxhk", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"foo"`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "channel does not define a message produce without defining a message",
			cfg: func() *asyncapi3.Config {
				ch := asyncapi3test.NewChannel()

				return asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "", ""),
					asyncapi3test.AddChannel("foo", ch),
				)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo' })
					}
				`))

				require.EqualError(t, err, "failed to produce message to Kafka topic 'foo': channel defines no message schema; define a message payload in the channel or provide an explicit message at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "no payload is defined and produce with value and nil",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage()
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo', messages: [{ data: 'foo' }] })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "gbrmarxhk", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `"foo"`, kafka.BytesToString(b.Records[0].Value))

				err = e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo', messages: [{  }] })
					}
				`))

				require.NoError(t, err)
				b, errCode = app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(1, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "ijbptapwy", kafka.BytesToString(b.Records[0].Key))
				f, err := strconv.ParseFloat(kafka.BytesToString(b.Records[0].Value), 64)
				require.NoError(t, err)
				require.InDelta(t, 971925.8521882962, f, 0.000001)
			},
		},
		{
			name: "content-type is xml with OpenAPI schema using XML",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/xml"),

					asyncapi3test.WithPayloadOpenAPI(opSchematest.New("object",
						opSchematest.WithXml(&opSchema.Xml{Name: "foo"}),
						opSchematest.WithProperty(
							"id",
							opSchematest.New(
								"string",
								opSchematest.WithXml(&opSchema.Xml{Attribute: new(true)}),
							),
						),
						opSchematest.WithRequired("id"),
					)),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ messages: [{ key: 'foo', data: { id: '123456' } }] })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "foo", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `<foo id="123456"></foo>`, kafka.BytesToString(b.Records[0].Value))

				err = e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo', messages: [{  }] })
					}
				`))

				require.NoError(t, err)
				b, errCode = app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(1, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "gbrmarxhk", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `<foo id="b4ddf623-4ea6-48e5-9292-541f028d1fdb"></foo>`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "content-type is xml with OpenAPI schema using XML but data is not valid",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/xml"),

					asyncapi3test.WithPayloadOpenAPI(opSchematest.New("object",
						opSchematest.WithXml(&opSchema.Xml{Name: "foo"}),
						opSchematest.WithProperty(
							"id",
							opSchematest.New(
								"string",
								opSchematest.WithXml(&opSchema.Xml{Attribute: new(true)}),
							),
						),
						opSchematest.WithRequired("id"),
					)),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ messages: [{ data: { foo: 'bar' } }] })
					}
				`))
				require.EqualError(t, err, "failed to produce message to Kafka topic 'foo': message validation failed:\n\n1 validation error:\n\t- /: required properties are missing: id (required) at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "content-type is xml with OpenAPI schema using XML using value",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("application/xml"),

					asyncapi3test.WithPayloadOpenAPI(opSchematest.New("object",
						opSchematest.WithXml(&opSchema.Xml{Name: "foo"}),
						opSchematest.WithProperty(
							"id",
							opSchematest.New(
								"string",
								opSchematest.WithXml(&opSchema.Xml{Attribute: new(true)}),
							),
						),
						opSchematest.WithRequired("id"),
					)),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ messages: [{ value: '<foo>bar</foo>' }] })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "gbrmarxhk", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `<foo>bar</foo>`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "avro payload read from a spec generates a value",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithContentType("avro/binary"),
					asyncapi3test.WithPayloadMulti("application/vnd.apache.avro;version=1.9.0", &asyncapi3.AvroRef{
						Schema: &avro.Schema{Type: []interface{}{"string"}},
					}),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ messages: [{ }] })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.NotEmpty(t, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "using data=nil",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayloadOpenAPI(
						opSchematest.NewAny(
							opSchematest.New("object",
								opSchematest.WithProperty(
									"id",
									opSchematest.New(
										"string",
										opSchematest.WithXml(&opSchema.Xml{Attribute: new(true)}),
									),
								),
								opSchematest.WithRequired("id"),
							),
							opSchematest.New("null"),
						),
					),
				)
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ messages: [{ data: null }] })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, "gbrmarxhk", kafka.BytesToString(b.Records[0].Key))
				require.Equal(t, `null`, kafka.BytesToString(b.Records[0].Value))
			},
		},
		{
			name: "using value=null",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(asyncapi3test.WithPayloadOpenAPI(opSchematest.New("string")))
				return createCfg("foo", msg)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						const result = produce({ messages: [{ value: null }] })
						if (result.messages[0].value !== '') {
							throw new Error('unexpected value: ' + result.messages[0].value)
						}
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Store.Topic("foo").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Nil(t, b.Records[0].Value)
			},
		},
		{
			name: "using auto create topic",
			cfg: func() *asyncapi3.Config {
				msg := asyncapi3test.NewMessage(
					asyncapi3test.WithPayloadOpenAPI(
						opSchematest.New("string"),
					),
				)

				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithParameter("param", &asyncapi3.Parameter{}),
					asyncapi3test.UseMessage("foo",
						&asyncapi3.MessageRef{Value: msg},
					),
				)

				return asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "", ""),
					asyncapi3test.AddChannel("foo.{param}", ch),
					asyncapi3test.WithComponentMessage("foo", msg),
					asyncapi3test.WithOperation("sendAction",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.UseOperationMessage(msg),
					),
				)
			},
			test: func(t *testing.T, e *engine.Engine, app *runtime.App) {
				err := e.AddScript(newScript("test.js", `
					import { produce } from 'mokapi/kafka'
					export default function() {
						produce({ topic: 'foo.bar', messages: [{ data: 'hello' }], allowAutoTopicCreation: true, retry: { retries: 0 } })
					}
				`))

				require.NoError(t, err)
				b, errCode := app.Kafka.Get("foo").Topic("foo.bar").Partition(0).Read(0, 1000)
				require.Equal(t, kafka.None, errCode)
				require.NotNil(t, b)
				require.Equal(t, `"hello"`, kafka.BytesToString(b.Records[0].Value))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			generator.Seed(11)

			app := runtime.New(&static.Config{}, &dynamictest.Reader{})
			e := enginetest.NewEngine(
				engine.WithKafkaClient(engine.NewKafkaClient(app)),
				engine.WithDefaultLogger(),
			)

			cfg := tc.cfg()
			if cfg != nil {
				_, err := app.Kafka.Add(getConfig(cfg), e)
				require.NoError(t, err)
			}

			tc.test(t, e, app)
		})
	}
}

func readBytes(b kafka.Bytes) []byte {
	_, _ = b.Seek(0, io.SeekStart)
	buf := new(bytes.Buffer)
	_, err := buf.ReadFrom(b)
	if err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func getConfig(c *asyncapi3.Config) *dynamic.Config {
	u, _ := url.Parse("foo.bar")
	cfg := dynamictest.NewConfig(c)
	cfg.Info.Url = u
	err := c.Parse(cfg, &dynamictest.Reader{})
	if err != nil {
		panic(err)
	}
	return cfg
}

func getMessages(hook *test.Hook) []string {
	var result []string
	for _, e := range hook.Entries {
		result = append(result, e.Message)
	}
	return result
}

func getHeader(name string, headers []kafka.RecordHeader) (kafka.RecordHeader, bool) {
	for _, h := range headers {
		if h.Key == name {
			return h, true
		}
	}
	return kafka.RecordHeader{}, false
}

func TestKafkaClient_Produce_MessageId(t *testing.T) {
	logrus.SetOutput(io.Discard)

	// topic "orders" with two messages: orderCreated and orderDeleted define their own key schema,
	// orderNotified has none, ping has no payload at all.
	newConfig := func() *asyncapi3.Config {
		created := asyncapi3test.NewMessage(
			asyncapi3test.WithPayload(schematest.New("object",
				schematest.WithProperty("event", schematest.New("string", schematest.WithEnumValues("created"))),
				schematest.WithRequired("event"),
			)),
			asyncapi3test.WithKey(schematest.New("string", schematest.WithPattern("created-[0-9]{3}"))),
		)
		deleted := asyncapi3test.NewMessage(
			asyncapi3test.WithPayload(schematest.New("object",
				schematest.WithProperty("event", schematest.New("string", schematest.WithEnumValues("deleted"))),
				schematest.WithRequired("event"),
			)),
			asyncapi3test.WithKey(schematest.New("string", schematest.WithPattern("deleted-[0-9]{3}"))),
		)
		notified := asyncapi3test.NewMessage(
			asyncapi3test.WithPayload(schematest.New("object",
				schematest.WithProperty("event", schematest.New("string", schematest.WithEnumValues("notified"))),
				schematest.WithRequired("event"),
			)),
		)
		ping := asyncapi3test.NewMessage()

		ch := asyncapi3test.NewChannel(
			asyncapi3test.WithChannelAddress("orders"),
			asyncapi3test.UseMessage("orderCreated", &asyncapi3.MessageRef{Value: created}),
			asyncapi3test.UseMessage("orderDeleted", &asyncapi3.MessageRef{Value: deleted}),
			asyncapi3test.UseMessage("orderNotified", &asyncapi3.MessageRef{Value: notified}),
			asyncapi3test.UseMessage("ping", &asyncapi3.MessageRef{Value: ping}),
		)
		return asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("foo", "", ""),
			asyncapi3test.AddChannel("orders", ch),
			asyncapi3test.WithOperation("sendAction",
				asyncapi3test.WithOperationAction("send"),
				asyncapi3test.WithOperationChannel(ch),
				asyncapi3test.UseOperationMessage(created),
				asyncapi3test.UseOperationMessage(deleted),
				asyncapi3test.UseOperationMessage(notified),
				asyncapi3test.UseOperationMessage(ping),
			),
		)
	}

	produce := func(app *runtime.App, messages ...common.KafkaMessage) (*common.KafkaProduceResult, error) {
		for i := range messages {
			messages[i].Partition = 0
		}
		return engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{Topic: "orders", Messages: messages})
	}
	records := func(t *testing.T, app *runtime.App) []*kafka.Record {
		b, errCode := app.Kafka.Get("foo").Store.Topic("orders").Partition(0).Read(0, 10000)
		require.Equal(t, kafka.None, errCode)
		return b.Records
	}
	set := func(b []byte) common.Optional[[]byte] { return common.Optional[[]byte]{IsSet: true, Value: b} }

	testcases := []struct {
		name string
		test func(t *testing.T, app *runtime.App)
	}{
		{
			name: "payload and key are generated from the selected message",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderDeleted"})

				require.NoError(t, err)
				r := records(t, app)
				require.Len(t, r, 1)
				require.Equal(t, `{"event":"deleted"}`, kafka.BytesToString(r[0].Value))
				require.Regexp(t, `^deleted-[0-9]{3}$`, kafka.BytesToString(r[0].Key))
			},
		},
		{
			name: "key falls back to the default key schema if the message defines none",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderNotified"})

				require.NoError(t, err)
				r := records(t, app)
				require.Equal(t, `{"event":"notified"}`, kafka.BytesToString(r[0].Value))
				require.Regexp(t, `^[a-z]{9}$`, kafka.BytesToString(r[0].Key))
			},
		},
		{
			name: "explicit key is kept",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderDeleted", Key: "order-1"})

				require.NoError(t, err)
				require.Equal(t, "order-1", kafka.BytesToString(records(t, app)[0].Key))
			},
		},
		{
			name: "mixed messages in one call",
			test: func(t *testing.T, app *runtime.App) {
				result, err := produce(app,
					common.KafkaMessage{MessageId: "orderCreated"},
					common.KafkaMessage{MessageId: "orderDeleted"},
					common.KafkaMessage{MessageId: "orderCreated"},
				)

				require.NoError(t, err)
				require.Len(t, result.Messages, 3)
				r := records(t, app)
				require.Len(t, r, 3)
				require.Equal(t, `{"event":"created"}`, kafka.BytesToString(r[0].Value))
				require.Equal(t, `{"event":"deleted"}`, kafka.BytesToString(r[1].Value))
				require.Equal(t, `{"event":"created"}`, kafka.BytesToString(r[2].Value))
			},
		},
		{
			name: "data is encoded with the selected message",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{
					MessageId: "orderDeleted",
					Data:      common.Optional[any]{IsSet: true, Value: map[string]any{"event": "deleted"}},
				})

				require.NoError(t, err)
				require.Equal(t, `{"event":"deleted"}`, kafka.BytesToString(records(t, app)[0].Value))
			},
		},
		{
			name: "data is validated against the selected message only",
			test: func(t *testing.T, app *runtime.App) {
				// valid for orderCreated, but orderDeleted is selected
				_, err := produce(app, common.KafkaMessage{
					MessageId: "orderDeleted",
					Data:      common.Optional[any]{IsSet: true, Value: map[string]any{"event": "created"}},
				})

				require.Error(t, err)
				require.Contains(t, err.Error(), "failed to produce message to Kafka topic 'orders'")
				require.Empty(t, records(t, app))
			},
		},
		{
			name: "value is not validated but the selected message determines the key",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderDeleted", Value: set([]byte("not json"))})

				require.NoError(t, err)
				r := records(t, app)
				require.Equal(t, "not json", kafka.BytesToString(r[0].Value))
				require.Regexp(t, `^deleted-[0-9]{3}$`, kafka.BytesToString(r[0].Key))
			},
		},
		{
			name: "unknown messageId is an error without fallback",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderCreatd"})

				require.EqualError(t, err, "failed to produce message to Kafka topic 'orders': message 'orderCreatd' not found in channel 'orders'")
				require.Empty(t, records(t, app))
			},
		},
		{
			name: "unknown messageId with value is an error",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderCreatd", Value: set(nil)})

				require.Error(t, err)
				require.Contains(t, err.Error(), "message 'orderCreatd' not found in channel 'orders'")
			},
		},
		{
			name: "tombstone with messageId has no value",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "orderDeleted", Key: "order-1", Value: set(nil)})

				require.NoError(t, err)
				r := records(t, app)
				require.Len(t, r, 1)
				require.Equal(t, "order-1", kafka.BytesToString(r[0].Key))
				require.Nil(t, r[0].Value)
			},
		},
		{
			name: "tombstone without messageId has no value",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{Key: "order-1", Value: set(nil)})

				require.NoError(t, err)
				r := records(t, app)
				require.Len(t, r, 1)
				require.Equal(t, "order-1", kafka.BytesToString(r[0].Key))
				require.Nil(t, r[0].Value)
			},
		},
		{
			name: "selected message without payload produces null",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{MessageId: "ping", Key: "p"})

				require.NoError(t, err)
				r := records(t, app)
				require.Len(t, r, 1)
				require.Nil(t, r[0].Value)
			},
		},
		{
			name: "without messageId a message of the channel is chosen",
			test: func(t *testing.T, app *runtime.App) {
				_, err := produce(app, common.KafkaMessage{})

				require.NoError(t, err)
				r := records(t, app)
				require.Len(t, r, 1)
				require.Regexp(t, `^\{"event":"(created|deleted|notified)"\}$`, kafka.BytesToString(r[0].Value))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			generator.Seed(11)

			app := runtime.New(&static.Config{}, &dynamictest.Reader{})
			e := enginetest.NewEngine(engine.WithKafkaClient(engine.NewKafkaClient(app)))
			_, err := app.Kafka.Add(getConfig(newConfig()), e)
			require.NoError(t, err)

			tc.test(t, app)
		})
	}
}

func TestKafkaClient_Produce_ConfigRemovedWhileScriptIsRunning(t *testing.T) {
	logrus.SetOutput(io.Discard)

	// a cluster whose last file was removed keeps its store but has no config snapshot (nil)
	newConfig := func(name string) *asyncapi3.Config {
		return asyncapi3test.NewConfig(
			asyncapi3test.WithInfo(name, "", ""),
			asyncapi3test.WithChannel("sensors", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
		)
	}
	removed := func() runtimetest.Options {
		cfg := newConfig("foo")
		st := store.New(cfg, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())
		return runtimetest.WithKafkaInfo("foo", runtime.NewKafkaInfo(nil, st))
	}

	t.Run("cluster given returns not found", func(t *testing.T) {
		require.NotPanics(t, func() {
			app := runtimetest.NewApp(removed())

			_, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{Cluster: "foo", Topic: "sensors"})

			require.EqualError(t, err, "kafka API 'foo' not found")
		})
	})

	t.Run("cluster searched by topic skips it", func(t *testing.T) {
		require.NotPanics(t, func() {
			app := runtimetest.NewApp(removed())

			_, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{Topic: "sensors"})

			require.EqualError(t, err, "kafka topic 'sensors' not found")
		})
	})

	t.Run("no cluster and no topic returns not found", func(t *testing.T) {
		require.NotPanics(t, func() {
			app := runtimetest.NewApp(removed())

			_, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{})

			require.EqualError(t, err, "kafka topic '' not found")
		})
	})

	t.Run("cluster searched by topic is not ambiguous with a removed cluster", func(t *testing.T) {
		app := runtimetest.NewApp(removed(), runtimetest.WithKafka(newConfig("bar")))

		result, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{
			Topic:    "sensors",
			Messages: []common.KafkaMessage{{Value: common.Optional[[]byte]{Value: []byte("hello"), IsSet: true}}},
		})

		require.NoError(t, err)
		require.Equal(t, "bar", result.Api)
	})
}

func TestKafkaClient_Produce_NoApiOrTopic(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		app  func() *runtime.App
	}{
		{
			name: "no API loaded",
			app:  func() *runtime.App { return runtimetest.NewApp() },
		},
		{
			name: "API without topics",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithKafka(asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.NotPanics(t, func() {
				_, err := engine.NewKafkaClient(tc.app()).Produce(&common.KafkaProduceArgs{})

				require.EqualError(t, err, "kafka topic '' not found")
			})
		})
	}

	t.Run("not found is retried", func(t *testing.T) {
		app := runtimetest.NewApp()
		// set after the app is created, adding an API changes the log level
		logrus.SetLevel(logrus.DebugLevel)
		hook := test.NewGlobal()

		_, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{
			Retry: common.RetryArgs{Retries: 2, InitialRetryTime: time.Millisecond, MaxRetryTime: time.Second, Factor: 2},
		})

		require.EqualError(t, err, "kafka topic '' not found")
		require.Contains(t, getMessages(hook), "kafka topic '' not found. Retry in 1ms")
	})
}

func TestKafkaClient_Produce_Api(t *testing.T) {
	logrus.SetOutput(io.Discard)

	newApp := func() *runtime.App {
		return runtimetest.NewApp(runtimetest.WithKafka(asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("foo", "", ""),
			asyncapi3test.WithChannel("sensors", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
			asyncapi3test.AddChannel("readings.{id}", asyncapi3test.NewChannel(
				asyncapi3test.WithParameter("id", &asyncapi3.Parameter{}),
				asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string"))),
			)),
		)))
	}
	message := common.KafkaMessage{Value: common.Optional[[]byte]{Value: []byte("hello"), IsSet: true}}

	testcases := []struct {
		name string
		args common.KafkaProduceArgs
		// topic is the topic of the result
		topic string
		err   string
	}{
		{name: "topic only", args: common.KafkaProduceArgs{Topic: "sensors"}, topic: "sensors"},
		{name: "cluster given", args: common.KafkaProduceArgs{Cluster: "foo", Topic: "sensors"}, topic: "sensors"},
		{
			name:  "topic matching a channel address with parameters",
			args:  common.KafkaProduceArgs{Topic: "readings.1", AllowAutoTopicCreation: true},
			topic: "readings.1",
		},
		{name: "unknown cluster", args: common.KafkaProduceArgs{Cluster: "bar", Topic: "sensors"}, err: "kafka cluster 'bar' not found"},
		{name: "unknown topic with cluster", args: common.KafkaProduceArgs{Cluster: "foo", Topic: "x"}, err: "kafka topic 'x' not found"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			args := tc.args
			args.Messages = []common.KafkaMessage{message}

			result, err := engine.NewKafkaClient(newApp()).Produce(&args)

			if tc.err != "" {
				require.EqualError(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "foo", result.Api)
			require.Equal(t, tc.topic, result.Topic)
		})
	}

	t.Run("neither cluster nor topic", func(t *testing.T) {
		app := runtimetest.NewApp(runtimetest.WithKafka(asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("foo", "", ""),
			asyncapi3test.WithChannel("sensors", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
		)))

		result, err := engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{Messages: []common.KafkaMessage{message}})

		require.NoError(t, err)
		require.Equal(t, "foo", result.Api)
		require.Equal(t, "sensors", result.Topic)
	})
}

// Two messages match the data: the first message of the channel in the document is used, every time.
func TestKafkaClient_Produce_DataSelectsFirstMatchingMessageInDocumentOrder(t *testing.T) {
	logrus.SetOutput(io.Discard)

	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info: {title: foo, version: '1.0'}
channels:
  readings:
    address: readings
    messages:
      temperature:
        contentType: application/json
        payload: {type: object}
        bindings:
          kafka: {key: {type: string, const: temperature}}
      humidity:
        contentType: application/json
        payload: {type: object}
        bindings:
          kafka: {key: {type: string, const: humidity}}
`), &cfg))
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	e := enginetest.NewEngine(engine.WithKafkaClient(engine.NewKafkaClient(app)))
	_, err := app.Kafka.Add(getConfig(cfg), e)
	require.NoError(t, err)

	const runs = 30
	for i := 0; i < runs; i++ {
		_, err = engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{
			Topic: "readings",
			Messages: []common.KafkaMessage{{
				Partition: 0,
				Data:      common.Optional[any]{IsSet: true, Value: map[string]any{"value": 1}},
			}},
		})
		require.NoError(t, err)
	}

	b, errCode := app.Kafka.Get("foo").Store.Topic("readings").Partition(0).Read(0, 100000)
	require.Equal(t, kafka.None, errCode)
	require.Len(t, b.Records, runs)
	for _, r := range b.Records {
		require.Equal(t, "temperature", kafka.BytesToString(r.Key))
	}
}

// A raw value is decoded by the content type of the message, so JSON bytes select the message with
// the object schema, not the one with the string schema before it.
func TestKafkaClient_Produce_RawValueSelectsMessageByContentType(t *testing.T) {
	logrus.SetOutput(io.Discard)

	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info: {title: foo, version: '1.0'}
channels:
  readings:
    address: readings
    messages:
      text:
        contentType: application/json
        payload: {type: string}
        bindings:
          kafka: {key: {type: string, const: text}}
      reading:
        contentType: application/json
        payload: {type: object}
        bindings:
          kafka: {key: {type: string, const: reading}}
`), &cfg))
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	e := enginetest.NewEngine(engine.WithKafkaClient(engine.NewKafkaClient(app)))
	_, err := app.Kafka.Add(getConfig(cfg), e)
	require.NoError(t, err)

	_, err = engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{
		Topic: "readings",
		Messages: []common.KafkaMessage{{
			Value: common.Optional[[]byte]{IsSet: true, Value: []byte(`{"a":1}`)},
		}},
	})
	require.NoError(t, err)

	b, errCode := app.Kafka.Get("foo").Store.Topic("readings").Partition(0).Read(0, 100000)
	require.Equal(t, kafka.None, errCode)
	require.Len(t, b.Records, 1)
	require.Equal(t, "reading", kafka.BytesToString(b.Records[0].Key))
	require.Equal(t, `{"a":1}`, kafka.BytesToString(b.Records[0].Value))
}

// TestKafkaClient_Produce_ChainOfEvents verifies that a record is caused by the event of the
// script that produced it, and that a handler's own produce points to the record it handles.
func TestKafkaClient_Produce_ChainOfEvents(t *testing.T) {
	logrus.SetOutput(io.Discard)

	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	e := enginetest.NewEngine(engine.WithKafkaClient(engine.NewKafkaClient(app)))
	cfg := asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("foo", "", ""),
		asyncapi3test.WithChannel("a", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
		asyncapi3test.WithChannel("b", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
	)
	_, err := app.Kafka.Add(getConfig(cfg), e)
	require.NoError(t, err)
	require.NoError(t, e.AddScript(newScript("test.js", `
		import { on } from 'mokapi'
		import { produce } from 'mokapi/kafka'
		export default function() {
			on('kafka', (record) => {
				if (record.topic === 'a') {
					produce({ topic: 'b', messages: [{ data: 'reply' }] })
				}
			})
		}
	`)))

	_, err = engine.NewKafkaClient(app).Produce(&common.KafkaProduceArgs{
		Topic:    "a",
		CausedBy: "request-1",
		Messages: []common.KafkaMessage{{Data: common.Optional[any]{Value: "hello", IsSet: true}}},
	})
	require.NoError(t, err)

	byTopic := map[string]events.Event{}
	for _, evt := range app.Events.GetEvents(events.NewTraits().WithNamespace("kafka")) {
		byTopic[evt.Traits.Get("topic")] = evt
	}
	require.Equal(t, "request-1", byTopic["a"].CausedBy)
	require.NotEmpty(t, byTopic["a"].Id)
	require.Equal(t, byTopic["a"].Id, byTopic["b"].CausedBy)
	require.False(t, byTopic["b"].Time.Before(byTopic["a"].Time))
}

// TestKafkaClient_Produce_InHttpHandler verifies that a record produced inside on('http') is
// caused by the HTTP event, also when the script produces it later from a timer.
func TestKafkaClient_Produce_InHttpHandler(t *testing.T) {
	logrus.SetOutput(io.Discard)

	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	e := enginetest.NewEngine(engine.WithKafkaClient(engine.NewKafkaClient(app)))
	cfg := asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("foo", "", ""),
		asyncapi3test.WithChannel("now", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
		asyncapi3test.WithChannel("later", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
	)
	_, err := app.Kafka.Add(getConfig(cfg), e)
	require.NoError(t, err)
	require.NoError(t, e.AddScript(newScript("test.js", `
		import { on } from 'mokapi'
		import { produce } from 'mokapi/kafka'
		export default function() {
			on('http', () => {
				produce({ topic: 'now', messages: [{ data: 'a' }] })
				setTimeout(() => produce({ topic: 'later', messages: [{ data: 'b' }] }), 20)
			})
		}
	`)))

	e.EmitHttp("http-1", &common.HttpEventRequest{}, &common.HttpEventResponse{})

	require.Eventually(t, func() bool {
		return len(app.Events.GetEvents(events.NewTraits().WithNamespace("kafka"))) == 2
	}, 2*time.Second, 10*time.Millisecond)
	for _, evt := range app.Events.GetEvents(events.NewTraits().WithNamespace("kafka")) {
		require.Equal(t, "http-1", evt.CausedBy, "topic %v", evt.Traits.Get("topic"))
	}
}
