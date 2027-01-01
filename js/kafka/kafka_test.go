package kafka_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	"mokapi/js/kafka"
	"mokapi/js/require"
	"testing"
	"time"

	"github.com/dop251/goja"
	r "github.com/stretchr/testify/require"
)

func TestKafka(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, vm *goja.Runtime, host *enginetest.Host)
	}{
		{
			name: "produce no parameter",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					r.Equal(t, "mokapi-script", args.ClientId)
					r.Equal(t, "64613435-3062-6462-3033-316532633233", args.ScriptFile)
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce()
				`)
				r.NoError(t, err)
			},
		},
		{
			name: "produce empty args",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({})
				`)
				r.NoError(t, err)
			},
		},
		{
			name: "messages contains wrong type",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({ messages: [ [] ] })
				`)
				r.EqualError(t, err, "invalid type in messages: expected Object but got Array at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},

		{
			name: "messages with messageId",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var produced *common.KafkaProduceArgs
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					produced = args
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({ topic: 'orders', messages: [{ messageId: 'orderCreated' }, { key: 'k' }] })
				`)
				r.NoError(t, err)
				r.Equal(t, "orderCreated", produced.Messages[0].MessageId)
				r.Equal(t, "", produced.Messages[1].MessageId)
			},
		},
		{
			name: "messageId of wrong type in messages",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({ messages: [{ messageId: 12 }] })
				`)
				r.EqualError(t, err, "unexpected type for 'messageId': expected string, got Integer at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "top-level messageId is not supported",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				var produced *common.KafkaProduceArgs
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					produced = args
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({ topic: 'orders', messageId: 'orderCreated' })
				`)
				r.NoError(t, err)
				r.Equal(t, "", produced.Messages[0].MessageId)
			},
		},
		{
			name: "produce client error throws",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					return nil, fmt.Errorf("TEST ERROR")
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({})
				`)
				r.EqualError(t, err, "TEST ERROR at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},
		{
			name: "panic should not crash",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					panic("TEST")
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({})
				`)
				r.EqualError(t, err, "TEST at mokapi/js/kafka.(*Module).Produce-fm (native)")
			},
		},

		{
			name: "auto create topic",
			test: func(t *testing.T, vm *goja.Runtime, host *enginetest.Host) {
				host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					r.Equal(t, true, args.AllowAutoTopicCreation)
					return &common.KafkaProduceResult{}, nil
				}}

				_, err := vm.RunString(`
					const kafka = require("mokapi/kafka")
					kafka.produce({ allowAutoTopicCreation: true })
				`)
				r.NoError(t, err)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			vm := goja.New()
			host := &enginetest.Host{}
			js.EnableInternal(vm, host, &eventloop.EventLoop{}, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
			req, err := require.NewRegistry(nil)
			r.NoError(t, err)
			req.Enable(vm)
			req.RegisterNativeModule("mokapi/kafka", kafka.Require)

			tc.test(t, vm, host)
		})
	}
}

func TestKafka_ProduceAsync(t *testing.T) {
	testcases := []struct {
		name   string
		script string
		client func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error)
		state  string // "fulfilled" or "rejected"
		result any    // exported value or rejection reason of the promise
		thrown string // part of the exception when the call itself must throw
	}{
		{
			name:   "resolves with the client result",
			script: `kafka.produceAsync({ topic: 'foo', messages: [{ value: 'hello' }] })`,
			client: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
				return &common.KafkaProduceResult{}, nil
			},
			state:  "fulfilled",
			result: &common.KafkaProduceResult{},
		},
		{
			name:   "invalid argument throws synchronously",
			script: `kafka.produceAsync({ messages: [ [] ] })`,
			thrown: "invalid type in messages: expected Object but got Array",
		},
		{
			name:   "invalid retry throws synchronously",
			script: `kafka.produceAsync({ retry: { maxRetryTime: 'foo' } })`,
			thrown: "parse maxRetryTime failed",
		},
		{
			name:   "client error rejects the promise",
			script: `kafka.produceAsync({ topic: 'foo', messages: [{ value: 'hello' }] })`,
			client: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
				return nil, fmt.Errorf("TEST ERROR")
			},
			state:  "rejected",
			result: "TEST ERROR",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			vm := goja.New()
			host := &enginetest.Host{}
			loop := eventloop.New(vm, host)
			loop.StartLoop()
			defer loop.Stop()
			js.EnableInternal(vm, host, loop, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
			req, err := require.NewRegistry(nil)
			r.NoError(t, err)
			req.Enable(vm)
			req.RegisterNativeModule("mokapi/kafka", kafka.Require)
			host.KafkaClientTest = &enginetest.KafkaClient{ProduceFunc: tc.client}

			type outcome struct {
				state string
				value any
			}
			settled := make(chan outcome, 1)
			_, err = loop.RunSync(func(vm *goja.Runtime) (goja.Value, error) {
				_ = vm.Set("settled", func(state string, v any) { settled <- outcome{state, v} })
				return vm.RunString(`const kafka = require("mokapi/kafka");` + tc.script +
					`.then(v => settled('fulfilled', v), e => settled('rejected', e))`)
			})
			if tc.thrown != "" {
				r.ErrorContains(t, err, tc.thrown)
				return
			}
			r.NoError(t, err)

			select {
			case o := <-settled:
				r.Equal(t, outcome{tc.state, tc.result}, o)
			case <-time.After(5 * time.Second):
				t.Fatal("promise was not settled")
			}
		})
	}
}

func TestKafka_Produce_MapsArguments(t *testing.T) {
	testcases := []struct {
		name    string
		options string
		check   func(t *testing.T, args *common.KafkaProduceArgs)
		err     string
	}{
		{
			name:    "deprecated message attributes",
			options: `{ topic: 'foo', partition: 2, key: 'k', value: 'v', headers: { a: 'b' } }`,
			check: func(t *testing.T, args *common.KafkaProduceArgs) {
				r.Len(t, args.Messages, 1)
				m := args.Messages[0]
				r.Equal(t, 2, m.Partition)
				r.Equal(t, "k", m.Key)
				r.Equal(t, common.Optional[any]{Value: "v", IsSet: true}, m.Data)
				r.Equal(t, map[string]string{"a": "b"}, m.Headers)
			},
		},
		{
			name:    "deprecated message attributes set to null are ignored",
			options: `{ partition: null, key: null, value: null, headers: null, cluster: null, topic: null }`,
			check: func(t *testing.T, args *common.KafkaProduceArgs) {
				r.Len(t, args.Messages, 1)
				r.Empty(t, args.Topic)
				r.Nil(t, args.Messages[0].Key)
				r.False(t, args.Messages[0].Data.IsSet)
			},
		},
		{
			name: "messages with value as string, bytes, byte array and other",
			options: `{ messages: [
				{ key: 'a', value: 'text', headers: { h: 'v' }, partition: 1, messageId: 'm' },
				{ value: [104, 105] },
				{ value: 42 },
				{ data: { id: 1 } }
			] }`,
			check: func(t *testing.T, args *common.KafkaProduceArgs) {
				r.Len(t, args.Messages, 4)
				r.Equal(t, []byte("text"), args.Messages[0].Value.Value)
				r.Equal(t, "m", args.Messages[0].MessageId)
				r.Equal(t, 1, args.Messages[0].Partition)
				r.Equal(t, map[string]string{"h": "v"}, args.Messages[0].Headers)
				r.Equal(t, []byte("hi"), args.Messages[1].Value.Value)
				r.Equal(t, []byte("42"), args.Messages[2].Value.Value)
				r.Equal(t, map[string]any{"id": int64(1)}, args.Messages[3].Data.Value)
			},
		},
		{
			name:    "messages with value null is a record without value",
			options: `{ messages: [ { key: 'k', value: null } ] }`,
			check: func(t *testing.T, args *common.KafkaProduceArgs) {
				r.Len(t, args.Messages, 1)
				r.Equal(t, common.Optional[[]byte]{Value: nil, IsSet: true}, args.Messages[0].Value)
			},
		},
		{
			name:    "messages with value undefined is a record without value",
			options: `{ messages: [ { key: 'k', value: undefined } ] }`,
			check: func(t *testing.T, args *common.KafkaProduceArgs) {
				r.Len(t, args.Messages, 1)
				r.Equal(t, common.Optional[[]byte]{Value: nil, IsSet: true}, args.Messages[0].Value)
			},
		},
		{
			name:    "retry and allowAutoTopicCreation",
			options: `{ allowAutoTopicCreation: true, retry: { retries: 2 } }`,
			check: func(t *testing.T, args *common.KafkaProduceArgs) {
				r.True(t, args.AllowAutoTopicCreation)
				r.Equal(t, 2, args.Retry.Retries)
			},
		},
		{
			name:    "message that is not an object",
			options: `{ messages: [ 'foo' ] }`,
			err:     "invalid type in messages: expected Object but got String",
		},
		{
			name:    "byte array with a non number",
			options: `{ messages: [ { value: [1, 'x'] } ] }`,
			err:     "invalid type in messages: byte numbers: x",
		},
		{
			name:    "invalid messageId",
			options: `{ messages: [ { messageId: 1 } ] }`,
			err:     "unexpected type for 'messageId'",
		},
		{
			name:    "invalid retry",
			options: `{ retry: { maxRetryTime: true } }`,
			err:     "type bool for maxRetryTime not supported",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			vm := goja.New()
			var got *common.KafkaProduceArgs
			host := &enginetest.Host{KafkaClientTest: &enginetest.KafkaClient{
				ProduceFunc: func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
					got = args
					return &common.KafkaProduceResult{}, nil
				},
			}}
			js.EnableInternal(vm, host, &eventloop.EventLoop{}, &dynamic.Config{Info: dynamictest.NewConfigInfo()})
			req, err := require.NewRegistry(nil)
			r.NoError(t, err)
			req.Enable(vm)
			req.RegisterNativeModule("mokapi/kafka", kafka.Require)

			_, err = vm.RunString(`require("mokapi/kafka").produce(` + tc.options + `)`)

			if tc.err != "" {
				r.ErrorContains(t, err, tc.err)
				return
			}
			r.NoError(t, err)
			tc.check(t, got)
		})
	}
}
