package mokapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mokapi/engine/common"
	"mokapi/js/eventloop"
	"mokapi/js/util"
	"net/http"
	"reflect"
	"time"

	"github.com/dop251/goja"
	log "github.com/sirupsen/logrus"
)

type onArgs struct {
	tags       map[string]string
	track      func(args ...goja.Value) (bool, error)
	isTrackSet bool
	priority   int
}

func (m *Module) On(event string, do goja.Value, vArgs goja.Value) {
	eventArgs, err := getOnArgs(m.vm, vArgs)
	if err != nil {
		panic(m.vm.ToValue(err.Error()))
	}

	f := getHandler(do, eventArgs, m.vm, m.loop)

	switch event {
	case "http":
		m.host.OnHttp(common.HttpFilter{}, f, common.EventArgs{Tags: eventArgs.tags, Priority: eventArgs.priority})
	case "kafka":
		m.host.OnKafka(common.KafkaFilter{}, f, common.EventArgs{Tags: eventArgs.tags, Priority: eventArgs.priority})
	case "mqtt":
		m.host.OnMqtt(common.MqttFilter{}, f, common.EventArgs{Tags: eventArgs.tags, Priority: eventArgs.priority})
	case "websocket":
		m.host.OnWebsocket(common.WebsocketFilter{}, f, common.EventArgs{Tags: eventArgs.tags, Priority: eventArgs.priority})
	case "smtp":
		m.host.OnMail(common.MailFilter{}, f, common.EventArgs{Tags: eventArgs.tags, Priority: eventArgs.priority})
	case "ldap":
		m.host.OnLdap(common.LdapFilter{Operation: common.LdapSearch}, f, common.EventArgs{Tags: eventArgs.tags, Priority: eventArgs.priority})
	default:
		log.Error(fmt.Errorf("unknown event: %s", event))
	}
}

func getHandler(do goja.Value, args onArgs, vm *goja.Runtime, loop *eventloop.EventLoop) common.EventHandlerFunc {
	return func(ctx *common.EventContext) (bool, error) {
		origin, err := hashOf(ctx.Args)
		if err != nil {
			return false, err
		}
		wasStreaming := isStreaming(ctx.Args)

		var r goja.Value
		var params []goja.Value
		r, err = loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
			for _, v := range ctx.Args {
				params = append(params, ArgToJs(v, vm))
			}

			call, _ := goja.AssertFunction(do)
			v, err := call(goja.Undefined(), params...)
			if err != nil {
				return nil, err
			}
			return v, nil
		}, &eventloop.JobContext{EventLogger: ctx.EventLogger, Cause: ctx.EventId})

		if err != nil {
			return false, err
		}

		if r != goja.Undefined() {
			return r.ToBoolean(), nil
		}

		if args.isTrackSet {
			return trackOnLoop(loop, args, params)
		}

		newHashes, err := hashOf(ctx.Args)
		if err != nil {
			return false, err
		}

		// taking over the stream changes the response, even if no field is different
		startedStream := !wasStreaming && isStreaming(ctx.Args)
		return haveChanges(origin, newHashes) || startedStream, nil
	}
}

func isStreaming(args []any) bool {
	for _, arg := range args {
		if res, ok := arg.(*common.HttpEventResponse); ok && res.Streaming {
			return true
		}
	}
	return false
}

// trackOnLoop calls the track function on the loop, because it is a goja function.
func trackOnLoop(loop *eventloop.EventLoop, args onArgs, params []goja.Value) (bool, error) {
	var changed bool
	var trackErr error
	if _, err := loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
		changed, trackErr = args.track(params...)
		return nil, nil
	}); err != nil {
		return false, err
	}
	return changed, trackErr
}

func getOnArgs(vm *goja.Runtime, args goja.Value) (onArgs, error) {
	if args != nil && !goja.IsUndefined(args) && !goja.IsNull(args) {
		result := onArgs{tags: map[string]string{}}

		if args.ExportType().Kind() != reflect.Map {
			return onArgs{}, fmt.Errorf("unexpected type for args: %v", util.JsType(args.Export()))
		}
		params := args.ToObject(vm)
		for _, k := range params.Keys() {
			switch k {
			case "tags":
				tagsV := params.Get(k)
				if goja.IsUndefined(tagsV) || goja.IsNull(tagsV) {
					continue
				}
				if tagsV.ExportType().Kind() != reflect.Map {
					return onArgs{}, fmt.Errorf("unexpected type for tags: %v", util.JsType(tagsV.Export()))
				}
				tagsO := tagsV.ToObject(vm)
				for _, key := range tagsO.Keys() {
					result.tags[key] = tagsO.Get(key).String()
				}
			case "track":
				v := params.Get(k)
				if goja.IsUndefined(v) || goja.IsNull(v) {
					continue
				}
				if v.ExportType().Kind() == reflect.Bool {
					result.isTrackSet = true
					result.track = func(args ...goja.Value) (bool, error) {
						return v.ToBoolean(), nil
					}
				} else if f, ok := goja.AssertFunction(v); ok {
					result.isTrackSet = true
					result.track = func(args ...goja.Value) (bool, error) {
						r, err := f(goja.Undefined(), args...)
						if err != nil {
							return true, fmt.Errorf("failed to call track function: %v", err)
						}
						if r.ExportType().Kind() == reflect.Bool {
							return r.ToBoolean(), nil
						}
						return true, fmt.Errorf("unexpected return type for track: %v", util.JsType(r.Export()))
					}
				} else {
					return onArgs{}, fmt.Errorf("unexpected type for track: %v", util.JsType(v.Export()))
				}
			case "priority":
				v := params.Get(k)
				if goja.IsUndefined(v) || goja.IsNull(v) {
					continue
				}
				if v.ExportType().Kind() != reflect.Int64 {
					return onArgs{}, fmt.Errorf("unexpected type for priority: %v", util.JsType(v.Export()))
				}
				result.priority = int(v.ToInteger())
			}
		}
		return result, nil
	}
	return onArgs{}, nil
}

func hashOf(v any) ([32]byte, error) {
	h := sha256.New()
	var sum [32]byte
	if err := json.NewEncoder(h).Encode(v); err != nil {
		return sum, fmt.Errorf("failed to marshal arg: %v", err)
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func haveChanges(origin, new [32]byte) bool {
	return !bytes.Equal(origin[:], new[:])
}

func ArgToJs(arg any, vm *goja.Runtime) goja.Value {
	switch v := (arg).(type) {
	case *common.HttpEventResponse:
		return vm.NewDynamicObject(&Proxy{
			target: reflect.ValueOf(v),
			vm:     vm,
			ToJSValue: func(vm *goja.Runtime, key string, val any) goja.Value {
				p := NewProxy(val, vm)

				switch key {
				case "headers":
					p.KeyNormalizer = http.CanonicalHeaderKey
				case "rebuild":
					return rebuild(vm, v)
				case "stream":
					return stream(vm, v)
				case "stopPropagation":
					return vm.ToValue(func() {
						v.StopPropagation = true
					})
				}

				switch val.(type) {
				case string, int, bool:
					return p.vm.ToValue(val)
				}

				return vm.NewDynamicObject(p)
			},
		})
	case *common.MailEventMessage:
		return mailEventMessageToJs(v, vm)
	default:
		return vm.ToValue(v)
	}
}

// mailEventMessageToJs exposes the mail as the Go struct, so that handlers change it in
// place, but returns time as a JavaScript Date, because goja converts time.Time to a Go
// object.
func mailEventMessageToJs(m *common.MailEventMessage, vm *goja.Runtime) goja.Value {
	return vm.ToValue(vm.NewProxy(vm.ToValue(m).ToObject(vm), &goja.ProxyTrapConfig{
		Get: func(target *goja.Object, prop string, _ goja.Value) goja.Value {
			if prop != "time" {
				return target.Get(prop)
			}
			date, err := vm.New(vm.Get("Date").ToObject(vm), vm.ToValue(m.Time.UnixMilli()))
			if err != nil {
				panic(vm.ToValue(err.Error()))
			}
			return date
		},
		Set: func(target *goja.Object, prop string, value goja.Value, _ goja.Value) bool {
			if prop != "time" {
				return target.Set(prop, value) == nil
			}
			t, ok := value.Export().(time.Time)
			if !ok {
				panic(vm.NewTypeError("time must be a Date"))
			}
			m.Time = t
			return true
		},
	}))
}

func rebuild(vm *goja.Runtime, res *common.HttpEventResponse) goja.Value {
	if res.Rebuild == nil {
		return vm.ToValue(func() {})
	}
	return vm.ToValue(func(statusCode goja.Value, contentType goja.Value) {
		s := int64(0)
		c := ""
		if statusCode != nil {
			if statusCode.ExportType().Kind() != reflect.Int64 {
				panic(fmt.Sprintf("response.rebuild failed: statusCode must be a number: got %v", util.JsType(statusCode.Export())))
			}

			s = statusCode.ToInteger()
		}
		if contentType != nil {
			if contentType.ExportType().Kind() != reflect.String {
				panic(fmt.Sprintf("response.rebuild failed: contentType must be a string: got %v", util.JsType(contentType.Export())))
			}

			c = contentType.String()
		}
		res.Rebuild(int(s), c)
	})
}

// stream returns response.stream(): it commits status code and headers and returns an
// HttpStream whose send() writes one item and flushes it.
func stream(vm *goja.Runtime, res *common.HttpEventResponse) goja.Value {
	return vm.ToValue(func(opts goja.Value) goja.Value {
		if res.Stream == nil {
			panic(vm.NewGoError(fmt.Errorf("response does not support streaming")))
		}
		s, err := res.Stream(streamOptions(vm, opts))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return newHttpStream(vm, s)
	})
}

// streamOptions reads the optional options object of response.stream().
func streamOptions(vm *goja.Runtime, v goja.Value) common.HttpStreamOptions {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return common.HttpStreamOptions{}
	}
	obj, ok := v.(*goja.Object)
	if !ok {
		panic(vm.NewTypeError("stream options must be an object"))
	}
	keepOpen := obj.Get("keepOpen")
	if keepOpen == nil || goja.IsUndefined(keepOpen) {
		return common.HttpStreamOptions{}
	}
	b, ok := keepOpen.Export().(bool)
	if !ok {
		panic(vm.NewTypeError("keepOpen must be a boolean"))
	}
	return common.HttpStreamOptions{KeepOpen: b}
}

func newHttpStream(vm *goja.Runtime, s common.HttpStream) goja.Value {
	obj := vm.NewObject()
	_ = obj.Set("send", func(call goja.FunctionCall) goja.Value {
		// the item is exported here on the loop, the stream never gets a goja value
		if err := s.Send(call.Argument(0).Export()); err != nil {
			panic(vm.NewGoError(err))
		}
		return goja.Undefined()
	})
	return obj
}
