package store_test

import (
	"context"
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/kafka/fetch"
	"mokapi/kafka/initProducerId"
	"mokapi/kafka/kafkatest"
	"mokapi/kafka/offset"
	"mokapi/kafka/produce"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema/schematest"
	"mokapi/try"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestProduce(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, s *store.Store, sm *events.StoreManager, m *monitor.Kafka)
	}{
		{
			name: "default",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithServer("foo", "kafka", "127.0.0.1"),
					asyncapi3test.WithChannel("foo")))
				g := s.GetOrCreateGroup("foo", &store.Broker{})
				g.Commit("foo", 0, 0)
				sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))

				rr := kafkatest.NewRecorder()
				r := kafkatest.NewRequest("kafkatest", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:  0,
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte("foo-1")),
											Value:   kafka.NewBytes([]byte("bar-1")),
											Headers: nil,
										},
										{
											Offset:  1,
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte("foo-2")),
											Value:   kafka.NewBytes([]byte("bar-2")),
											Headers: nil,
										},
									},
								},
							},
						},
						}}})
				m := monitor.New()
				r.Context = monitor.NewKafkaContext(r.Context, m.Kafka)
				s.ServeMessage(rr, r)

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.None, res.Topics[0].Partitions[0].ErrorCode)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)

				rr = kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("kafkatest", 3, &offset.Request{
					Topics: []offset.RequestTopic{
						{
							Name: "foo",
							Partitions: []offset.RequestPartition{
								{
									Timestamp: kafka.Latest,
								},
							},
						},
					}}))

				oRes, ok := rr.Message.(*offset.Response)
				require.True(t, ok)
				require.Equal(t, kafka.None, oRes.Topics[0].Partitions[0].ErrorCode)
				require.Equal(t, int64(2), oRes.Topics[0].Partitions[0].Offset)

				rr = kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("kafkatest", 3, &fetch.Request{
					MaxBytes: 1000,
					Topics: []fetch.Topic{
						{
							Name: "foo",
							Partitions: []fetch.RequestPartition{{
								MaxBytes: 1000,
							}},
						},
					}}))
				fRes, ok := rr.Message.(*fetch.Response)
				require.True(t, ok)
				require.Equal(t, kafka.None, fRes.ErrorCode)
				require.Equal(t, kafka.None, fRes.Topics[0].Partitions[0].ErrorCode)

				require.Len(t, fRes.Topics[0].Partitions[0].RecordSet.Records, 2)
				require.Equal(t, int64(2), fRes.Topics[0].Partitions[0].HighWatermark)

				record1 := fRes.Topics[0].Partitions[0].RecordSet.Records[0]
				require.Equal(t, int64(0), record1.Offset)
				require.Equal(t, "foo-1", kafkatest.BytesToString(record1.Key))
				require.Equal(t, "bar-1", kafkatest.BytesToString(record1.Value))

				record2 := fRes.Topics[0].Partitions[0].RecordSet.Records[1]
				require.Equal(t, int64(1), record2.Offset)
				require.Equal(t, "foo-2", kafkatest.BytesToString(record2.Key))
				require.Equal(t, "bar-2", kafkatest.BytesToString(record2.Value))

				// monitor
				time.Sleep(100 * time.Millisecond)
				require.Equal(t, 2.0, m.Kafka.Messages.WithLabel("test", "foo").Value())
				require.Less(t, 0.0, m.Kafka.LastMessage.WithLabel("test", "foo").Value())
				require.Equal(t, 2.0, m.Kafka.Lags.WithLabel("test", "foo", "foo", "0").Value())

				logs := sm.GetEvents(events.NewTraits().WithNamespace("kafka").WithName("test").With("topic", "foo"))
				require.Len(t, logs, 2)
				require.Equal(t, []byte("foo-2"), logs[0].Data.(*store.KafkaMessageLog).Key.Binary)
				require.Equal(t, []byte("bar-2"), logs[0].Data.(*store.KafkaMessageLog).Message.Binary)
				require.Equal(t, int64(1), logs[0].Data.(*store.KafkaMessageLog).Offset)
				require.Equal(t, "kafkatest", logs[0].Data.(*store.KafkaMessageLog).ClientId)
				require.Equal(t, "kafkatest", logs[0].Traits.Get("clientId"))

				require.Equal(t, int64(0), logs[1].Data.(*store.KafkaMessageLog).Offset)
				require.Equal(t, "kafkatest", logs[1].Data.(*store.KafkaMessageLog).ClientId)
			},
		},
		{
			name: "Base Offset",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithChannel("foo")))
				_, _ = s.Topic("foo").Partition(0).Write(kafka.RecordBatch{Records: []*kafka.Record{
					{
						Key:   kafka.NewBytes([]byte("foo")),
						Value: kafka.NewBytes([]byte("bar")),
					},
				},
				})

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("kafkatest", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte("foo-1")),
											Value:   kafka.NewBytes([]byte("bar-1")),
											Headers: nil,
										},
									},
								},
							},
						},
						}},
				}))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.None, res.Topics[0].Partitions[0].ErrorCode)
				require.Equal(t, int64(1), res.Topics[0].Partitions[0].BaseOffset)
			},
		},
		{
			name: "invalid message value format",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithChannel("foo",
						asyncapi3test.WithMessage("foo",
							asyncapi3test.WithContentType("application/json"),
							asyncapi3test.WithPayload(schematest.New("integer"))),
					),
				))

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("kafkatest", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:  0,
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte(`"foo-1"`)),
											Value:   kafka.NewBytes([]byte(`"bar-1"`)),
											Headers: nil,
										},
									},
								},
							},
						},
						}},
				}))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.InvalidRecord, res.Topics[0].Partitions[0].ErrorCode)
				require.Equal(t, "1 validation error:\n\t- /: invalid type, expected integer but got string (type)", res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)
			},
		},
		{
			name: "invalid client id",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithPayload(schematest.New("integer"))),
				)
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.WithOperation("foo",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.WithOperationBinding(asyncapi3.KafkaOperationBinding{ClientId: schematest.New("string", schematest.WithPattern("^[A-Z]{10}[0-5]$"))}),
					),
				))
				hook := test.NewGlobal()

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("kafkatest", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:  0,
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte(`"foo-1"`)),
											Value:   kafka.NewBytes([]byte(`4`)),
											Headers: nil,
										},
									},
								},
							},
						},
						}},
				}))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.UnknownServerError, res.Topics[0].Partitions[0].ErrorCode, "expected kafka error UnknownServerError")
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)
				require.Equal(t, "invalid producer clientId 'kafkatest' for topic foo: 1 validation error:\n\t- /: string 'kafkatest' does not match regex pattern '^[A-Z]{10}[0-5]$' (pattern)", res.Topics[0].Partitions[0].ErrorMessage)

				require.Equal(t, 1, len(hook.AllEntries()))
				require.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
				require.Equal(t, "kafka: failed to write to topic 'foo': invalid producer clientId 'kafkatest' for topic foo: 1 validation error:\n\t- /: string 'kafkatest' does not match regex pattern '^[A-Z]{10}[0-5]$' (pattern)", hook.LastEntry().Message)
			},
		},
		{
			name: "valid client id",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithPayload(schematest.New("integer"))),
				)
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.WithOperation("foo",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.WithOperationBinding(asyncapi3.KafkaOperationBinding{ClientId: schematest.New("string", schematest.WithPattern("^[A-Z]{10}[0-5]$"))}),
					),
				))
				hook := test.NewGlobal()

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:  0,
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte(`"foo-1"`)),
											Value:   kafka.NewBytes([]byte(`4`)),
											Headers: nil,
										},
									},
								},
							},
						},
						}},
				}))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.None, res.Topics[0].Partitions[0].ErrorCode, res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)
				require.Equal(t, "", res.Topics[0].Partitions[0].ErrorMessage)

				require.Equal(t, 0, len(hook.AllEntries()))
			},
		},
		{
			name: "no partitions",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 0}))
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.WithOperation("foo",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
					),
				))
				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{{}},
								},
							},
						},
						}},
				}))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.UnknownTopicOrPartition, res.Topics[0].Partitions[0].ErrorCode, "expected no kafka error")
			},
		},
		{
			name: "using producer Id",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithPayload(schematest.New("integer"))),
				)
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test", "", ""),
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.WithOperation("foo",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
					),
				))
				hook := test.NewGlobal()
				ctx := kafka.NewClientContext(context.Background(), "127.0.0.1:42424", "127.0.0.1:9092")
				sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &initProducerId.Request{}).WithContext(ctx))
				producerState := rr.Message.(*initProducerId.Response)
				rr = kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:         0,
											Time:           time.Now(),
											Key:            kafka.NewBytes([]byte(`"foo-1"`)),
											Value:          kafka.NewBytes([]byte(`4`)),
											Headers:        nil,
											ProducerId:     producerState.ProducerId,
											ProducerEpoch:  producerState.ProducerEpoch,
											SequenceNumber: 0,
										},
									},
								},
							},
						},
						}},
				}).WithContext(ctx))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.None, res.Topics[0].Partitions[0].ErrorCode, res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)
				require.Equal(t, "", res.Topics[0].Partitions[0].ErrorMessage)

				require.Equal(t, 0, len(hook.AllEntries()))

				logs := sm.GetEvents(events.NewTraits().WithNamespace("kafka").WithName("test").With("topic", "foo"))
				require.Len(t, logs, 1)
				require.Equal(t, `"foo-1"`, string(logs[0].Data.(*store.KafkaMessageLog).Key.Binary))
				require.Equal(t, "4", string(logs[0].Data.(*store.KafkaMessageLog).Message.Binary))
				require.Equal(t, int64(0), logs[0].Data.(*store.KafkaMessageLog).Offset)
				require.Equal(t, int64(1), logs[0].Data.(*store.KafkaMessageLog).ProducerId)
				require.Equal(t, int16(0), logs[0].Data.(*store.KafkaMessageLog).ProducerEpoch)
				require.Equal(t, int32(0), logs[0].Data.(*store.KafkaMessageLog).SequenceNumber)
			},
		},
		{
			name: "using producer Id but invalid sequence number, to high",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithPayload(schematest.New("integer"))),
				)
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.WithOperation("foo",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
					),
				))
				hook := test.NewGlobal()
				ctx := kafka.NewClientContext(context.Background(), "127.0.0.1:42424", "127.0.0.1:9092")

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &initProducerId.Request{}).WithContext(ctx))
				producerState := rr.Message.(*initProducerId.Response)
				rr = kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Index: 0,
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:         0,
											Time:           time.Now(),
											Key:            kafka.NewBytes([]byte(`"foo-1"`)),
											Value:          kafka.NewBytes([]byte(`4`)),
											Headers:        nil,
											ProducerId:     producerState.ProducerId,
											ProducerEpoch:  producerState.ProducerEpoch,
											SequenceNumber: 10,
										},
									},
								},
							},
						},
						}},
				}).WithContext(ctx))

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.OutOfOrderSequenceNumber, res.Topics[0].Partitions[0].ErrorCode, res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)
				require.Equal(t, "expected sequence number 0 but got 10", res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, "expected sequence number 0 but got 10", res.Topics[0].Partitions[0].RecordErrors[0].BatchIndexErrorMessage)

				require.Equal(t, 1, len(hook.AllEntries()))
				require.Equal(t, "kafka: failed to write to topic 'foo' partition 0: expected sequence number 0 but got 10", hook.LastEntry().Message)
			},
		},
		{
			name: "call produce twice for same sequence number",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithPayload(schematest.New("integer"))),
				)
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.WithOperation("foo",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
					),
				))
				hook := test.NewGlobal()
				ctx := kafka.NewClientContext(context.Background(), "127.0.0.1:42424", "127.0.0.1:9092")

				rr := kafkatest.NewRecorder()
				s.ServeMessage(rr, kafkatest.NewRequest("MOKAPITEST1", 3, &initProducerId.Request{}).WithContext(ctx))
				producerState := rr.Message.(*initProducerId.Response)
				rr = kafkatest.NewRecorder()
				r := kafkatest.NewRequest("MOKAPITEST1", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "foo", Partitions: []produce.RequestPartition{
							{
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:         0,
											Time:           time.Now(),
											Key:            kafka.NewBytes([]byte(`"foo-1"`)),
											Value:          kafka.NewBytes([]byte(`4`)),
											ProducerId:     producerState.ProducerId,
											ProducerEpoch:  producerState.ProducerEpoch,
											SequenceNumber: 0,
										},
									},
								},
							},
						},
						}},
				}).WithContext(ctx)
				s.ServeMessage(rr, r)
				s.ServeMessage(rr, r)

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "foo", res.Topics[0].Name)
				require.Equal(t, kafka.DuplicateSequenceNumber, res.Topics[0].Partitions[0].ErrorCode, res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)
				require.Equal(t, "message sequence number already received: 0", res.Topics[0].Partitions[0].ErrorMessage)
				require.Equal(t, "message sequence number already received: 0", res.Topics[0].Partitions[0].RecordErrors[0].BatchIndexErrorMessage)

				require.Equal(t, 1, len(hook.AllEntries()))
				require.Equal(t, "kafka: failed to write to topic 'foo' partition 0: message sequence number already received: 0", hook.LastEntry().Message)
			},
		},
		{
			name: "produce to channel using parameter",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, m *monitor.Kafka) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithServer("foo", "kafka", "127.0.0.1"),
					asyncapi3test.WithChannel("products.{region}",
						asyncapi3test.WithParameter(
							"region", &asyncapi3.Parameter{
								Enum: []string{"us", "eu"},
							},
						),
					),
				))
				_, err := s.NewTopic("products.us", s.Brokers()[0])
				require.NoError(t, err)

				g := s.GetOrCreateGroup("foo", s.Brokers()[0])
				g.Commit("foo", 0, 0)
				sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))

				rr := kafkatest.NewRecorder()
				r := kafkatest.NewRequest("kafkatest", 3, &produce.Request{
					Topics: []produce.RequestTopic{
						{Name: "products.us", Partitions: []produce.RequestPartition{
							{
								Record: kafka.RecordBatch{
									Records: []*kafka.Record{
										{
											Offset:  0,
											Time:    time.Now(),
											Key:     kafka.NewBytes([]byte("foo")),
											Value:   kafka.NewBytes([]byte("bar")),
											Headers: nil,
										},
									},
								},
							},
						},
						}}})
				r.WithContext(monitor.NewKafkaContext(r.Context, m))
				s.ServeMessage(rr, r)

				res, ok := rr.Message.(*produce.Response)
				require.True(t, ok)
				require.Equal(t, "products.us", res.Topics[0].Name)
				require.Equal(t, kafka.None, res.Topics[0].Partitions[0].ErrorCode)
				require.Equal(t, int64(0), res.Topics[0].Partitions[0].BaseOffset)

				logs := sm.GetEvents(events.NewTraits().WithNamespace("kafka").WithName("test").With("topic", "products.{region}"))
				require.Len(t, logs, 1)
				require.Equal(t, "namespace=kafka, name=test, clientId=kafkatest, instance=products.us, partition=0, topic=products.{region}, type=message", logs[0].Traits.String())
				data := logs[0].Data.(*store.KafkaMessageLog)
				require.Equal(t, "products.us", data.Topic)
				require.Equal(t, "foo", string(data.Key.Binary))
				require.Equal(t, "bar", string(data.Message.Binary))
				require.Equal(t, int64(0), data.Offset)
				require.Equal(t, "kafkatest", data.ClientId)
				require.Equal(t, "kafkatest", logs[0].Traits.Get("clientId"))

				try.WaitFor(t, func() bool {
					n := m.Messages.Sum(metrics.NewQuery())
					return n > 0
				})

				require.Equal(t, 1.0, m.Messages.Sum(metrics.NewQuery(metrics.ByLabel("instance", "products.us"))))
				require.Greater(t, m.LastMessage.Value(metrics.NewQuery(metrics.ByLabel("instance", "products.us"))), 1.0)
			},
		},
		{
			name: "a refused batch is one event with its first record",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, m *monitor.Kafka) {
				ch := asyncapi3test.NewChannel(asyncapi3test.WithMessage("foo"))
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test", "", ""),
					asyncapi3test.AddChannel("foo", ch),
					asyncapi3test.AddChannel("bar", asyncapi3test.NewChannel()),
					asyncapi3test.WithOperation("bar",
						asyncapi3test.WithOperationAction("send"),
						asyncapi3test.WithOperationChannel(ch),
						asyncapi3test.WithOperationBinding(asyncapi3.KafkaOperationBinding{ClientId: schematest.New("string", schematest.WithPattern("^[A-Z]+$"))}),
					),
				))
				sm.SetStore(5, events.NewTraits().WithNamespace("kafka").WithName("test"))
				batch := func() kafka.RecordBatch {
					return kafka.RecordBatch{Records: []*kafka.Record{
						{Key: kafka.NewBytes([]byte("first")), Value: kafka.NewBytes([]byte("1"))},
						{Key: kafka.NewBytes([]byte("second")), Value: kafka.NewBytes([]byte("2"))},
					}}
				}

				testcases := []struct {
					name      string
					topic     string
					partition int32
					traits    string
					reason    string
				}{
					{
						name:   "unknown topic",
						topic:  "unknown",
						traits: "namespace=kafka, name=test, clientId=kafkatest, partition=0, topic=unknown, type=message",
						reason: "unknown topic unknown",
					},
					{
						name:      "unknown partition",
						topic:     "bar",
						partition: 7,
						traits:    "namespace=kafka, name=test, clientId=kafkatest, partition=7, topic=bar, type=message",
						reason:    "unknown partition 7",
					},
					{
						name:   "invalid client id",
						topic:  "foo",
						traits: "namespace=kafka, name=test, clientId=kafkatest, partition=0, topic=foo, type=message",
						reason: "invalid producer clientId 'kafkatest' for topic foo: 1 validation error:\n\t- /: string 'kafkatest' does not match regex pattern '^[A-Z]+$' (pattern)",
					},
				}

				for _, tc := range testcases {
					t.Run(tc.name, func(t *testing.T) {
						r := kafkatest.NewRequest("kafkatest", 3, &produce.Request{
							Topics: []produce.RequestTopic{{Name: tc.topic, Partitions: []produce.RequestPartition{
								{Index: tc.partition, Record: batch()},
							}}},
						})
						r.Context = monitor.NewKafkaContext(r.Context, m)

						s.ServeMessage(kafkatest.NewRecorder(), r)

						logs := sm.GetEvents(events.NewTraits().WithNamespace("kafka").WithName("test").With("topic", tc.topic))
						require.Len(t, logs, 1)
						require.Equal(t, tc.traits, logs[0].Traits.String())
						data := logs[0].Data.(*store.KafkaMessageLog)
						require.Equal(t, tc.reason, data.Error)
						require.Empty(t, data.ValidationErrors, "no check of the value, key or a header")
						require.Equal(t, "first", string(data.Key.Binary))
						require.Equal(t, int64(-1), data.Offset)
						require.Equal(t, tc.topic, data.Topic)
						require.Equal(t, int(tc.partition), data.Partition)
						require.Equal(t, "test", data.Api)
					})
				}

				time.Sleep(100 * time.Millisecond)
				require.Equal(t, 0.0, m.Messages.Sum(metrics.NewQuery()), "a refused batch is no message")
				require.Equal(t, int64(0), s.Topic("foo").Partition(0).Offset())
			},
		},
		{
			name: "a refused batch without records has no event",
			test: func(t *testing.T, s *store.Store, sm *events.StoreManager, _ *monitor.Kafka) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithInfo("test", "", "")))
				sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))

				s.ServeMessage(kafkatest.NewRecorder(), kafkatest.NewRequest("kafkatest", 3, &produce.Request{
					Topics: []produce.RequestTopic{{Name: "unknown", Partitions: []produce.RequestPartition{{}}}},
				}))

				require.Empty(t, sm.GetEvents(events.NewTraits()))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			sm := &events.StoreManager{}
			m := monitor.NewKafka()
			s := store.New(asyncapi3test.NewConfig(), enginetest.NewEngine(), sm, m)
			defer s.Close()
			tc.test(t, s, sm, m)
		})
	}
}
