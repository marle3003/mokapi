package kafka

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/js/eventloop"
	"mokapi/js/util"

	"github.com/dop251/goja"
	log "github.com/sirupsen/logrus"
)

type Module struct {
	host common.Host
	rt   *goja.Runtime
	loop *eventloop.EventLoop
}

func Require(vm *goja.Runtime, module *goja.Object) {
	o := vm.Get("mokapi/internal").(*goja.Object)
	host := o.Get("host").Export().(common.Host)
	loop := o.Get("loop").Export().(*eventloop.EventLoop)
	f := &Module{
		rt:   vm,
		host: host,
		loop: loop,
	}
	obj := module.Get("exports").(*goja.Object)
	_ = obj.Set("produce", f.Produce)
	_ = obj.Set("produceAsync", f.ProduceAsync)
}

func (m *Module) Produce(v goja.Value) any {
	defer util.ThrowPanic(m.rt)

	args := m.prepareProduce(v)
	result, err := m.execute(args)
	if err != nil {
		panic(m.rt.ToValue(err.Error()))
	}
	return result
}

func (m *Module) ProduceAsync(v goja.Value) any {
	args := m.prepareProduce(v)
	return util.RunAsync(m.rt, m.loop, func() (*common.KafkaProduceResult, error) {
		return m.execute(args)
	}, nil)
}

// prepareProduce converts the JavaScript arguments to plain Go values. It has to run on the
// event loop because it reads from the goja runtime. Invalid input throws.
func (m *Module) prepareProduce(v goja.Value) *common.KafkaProduceArgs {
	defer util.ThrowPanic(m.rt)

	args, err := m.mapParams(v)
	if err != nil {
		panic(m.rt.ToValue(err.Error()))
	}
	return args
}

// execute only calls the Kafka client and must not touch the goja runtime.
func (m *Module) execute(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
	result, err := m.host.KafkaClient().Produce(args)
	if err != nil {
		log.Errorf("js error(%s): %s", m.host.Name(), err)
		return nil, err
	}
	return result, nil
}

func (m *Module) mapParams(args goja.Value) (*common.KafkaProduceArgs, error) {
	file := util.GetScriptFile(m.rt)
	opt := &common.KafkaProduceArgs{
		ClientId:   "mokapi-script",
		ScriptFile: file.Info.Key(),
		CausedBy:   util.CurrentCause(m.rt),
		Retry:      util.DefaultRetryArgs(),
	}

	if args != nil && !goja.IsUndefined(args) && !goja.IsNull(args) {
		params := args.ToObject(m.rt)
		var message *common.KafkaMessage
		for _, k := range params.Keys() {
			switch k {
			case "cluster":
				cluster := params.Get(k)
				if goja.IsUndefined(cluster) || goja.IsNull(cluster) {
					continue
				}
				opt.Cluster = cluster.String()
			case "topic":
				topic := params.Get(k)
				if goja.IsUndefined(topic) || goja.IsNull(topic) {
					continue
				}
				opt.Topic = topic.String()
			case "partition":
				if message == nil {
					message = &common.KafkaMessage{}
				}
				m.warnDeprecatedAttribute("partition")

				partition := params.Get(k)
				if goja.IsUndefined(partition) || goja.IsNull(partition) {
					continue
				}
				message.Partition = int(partition.ToInteger())
			case "key":
				if message == nil {
					message = &common.KafkaMessage{Partition: -1}
				}
				m.warnDeprecatedAttribute("key")

				key := params.Get(k)
				if goja.IsUndefined(key) || goja.IsNull(key) {
					continue
				}
				message.Key = key.Export()
			case "value":
				if message == nil {
					message = &common.KafkaMessage{Partition: -1}
				}
				m.warnDeprecatedAttribute("value")

				value := params.Get(k)
				if goja.IsUndefined(value) || goja.IsNull(value) {
					continue
				}
				message.Data = common.Optional[any]{Value: value.Export(), IsSet: true}
			case "headers":
				if message == nil {
					message = &common.KafkaMessage{Partition: -1}
				}
				m.warnDeprecatedAttribute("headers")

				headers := params.Get(k)
				if goja.IsUndefined(headers) || goja.IsNull(headers) {
					continue
				}
				message.Headers = map[string]string{}
				if header, ok := headers.Export().(map[string]any); ok {
					for k, v := range header {
						message.Headers[k] = v.(string)
					}
				}
			case "messages":
				records := params.Get(k).Export().([]any)
				for _, item := range records {
					rec, ok := item.(map[string]any)
					if !ok {
						return nil, fmt.Errorf("invalid type in messages: expected Object but got %v", util.JsType(item))
					}
					r := common.KafkaMessage{Partition: -1}
					var err error
					if r.MessageId, err = util.MessageId(rec["messageId"]); err != nil {
						return nil, err
					}
					if k, ok := rec["key"]; ok {
						r.Key = k
					}
					if v, ok := rec["value"]; ok {
						switch val := v.(type) {
						case nil:
							r.Value = common.Optional[[]byte]{IsSet: true}
						case []byte:
							r.Value = common.Optional[[]byte]{Value: val, IsSet: true}
						case string:
							r.Value = common.Optional[[]byte]{Value: []byte(val), IsSet: true}
						case []any:
							b := make([]byte, len(val))
							for i, item := range val {
								if num, ok := item.(int64); ok {
									b[i] = byte(num)
								} else {
									return nil, fmt.Errorf("invalid type in messages: byte numbers: %v", item)
								}
							}
							r.Value = common.Optional[[]byte]{Value: b, IsSet: true}
						default:
							r.Value = common.Optional[[]byte]{Value: []byte(fmt.Sprintf("%v", v)), IsSet: true}
						}
					}
					if d, ok := rec["data"]; ok {
						r.Data = common.Optional[any]{Value: d, IsSet: true}
					}
					if h, ok := rec["headers"]; ok {
						r.Headers = map[string]string{}
						if header, ok := h.(map[string]any); ok {
							for k, v := range header {
								r.Headers[k] = v.(string)
							}
						}
					}
					if p, ok := rec["partition"]; ok {
						if i, ok := p.(int64); ok {
							r.Partition = int(i)
						}
					}
					opt.Messages = append(opt.Messages, r)
				}
			case "retry":
				retry := params.Get(k).Export().(map[string]any)
				var err error
				opt.Retry, err = util.ConvertToRetryArgs(retry)
				if err != nil {
					return nil, err
				}
			case "allowAutoTopicCreation":
				opt.AllowAutoTopicCreation = params.Get(k).Export().(bool)
			}
		}
		if message != nil {
			opt.Messages = append(opt.Messages, *message)
		} else if len(opt.Messages) == 0 {
			opt.Messages = append(opt.Messages, common.KafkaMessage{})
		}
	}
	return opt, nil
}

func (m *Module) warnDeprecatedAttribute(name string) {
	m.host.Warn(fmt.Sprintf("DEPRECATED: '%v' should not be used anymore: check https://mokapi.io/docs/javascript-api/mokapi-kafka/produceargs for more info in %v", name, m.host.Name()))
}
