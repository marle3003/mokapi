package util

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/js/eventloop"
	"mokapi/lib"
	"time"

	"github.com/dop251/goja"
)

func JsType(v any) string {
	return lib.TypeFrom(v)
}

// MessageId converts an exported messageId property of a message or option object.
// An absent messageId (undefined or null) selects no message.
func MessageId(v any) (string, error) {
	switch id := v.(type) {
	case nil:
		return "", nil
	case string:
		return id, nil
	default:
		return "", fmt.Errorf("unexpected type for 'messageId': expected string, got %s", JsType(v))
	}
}

func GetScriptFile(vm *goja.Runtime) *dynamic.Config {
	return vm.Get("mokapi/internal").(*goja.Object).Get("file").Export().(*dynamic.Config)
}

// CurrentCause returns the id of the event whose handler, job or continuation is running, "" if
// there is none. Call it on the event loop, before work moves to another goroutine.
func CurrentCause(vm *goja.Runtime) string {
	return vm.Get("mokapi/internal").(*goja.Object).Get("loop").Export().(*eventloop.EventLoop).Cause()
}

func DefaultRetryArgs() common.RetryArgs {
	return common.RetryArgs{
		MaxRetryTime:     3 * time.Minute,
		InitialRetryTime: 500 * time.Millisecond,
		Retries:          10,
		Factor:           2,
	}
}

func ConvertToRetryArgs(m map[string]any) (common.RetryArgs, error) {
	retryArgs := DefaultRetryArgs()
	if i, ok := m["maxRetryTime"]; ok {
		switch v := i.(type) {
		case int64:
			retryArgs.MaxRetryTime = time.Duration(v) * time.Millisecond
		case string:
			d, err := time.ParseDuration(v)
			if err != nil {
				return retryArgs, fmt.Errorf("parse maxRetryTime failed: %w", err)
			}
			retryArgs.MaxRetryTime = d
		default:
			return retryArgs, fmt.Errorf("type %T for maxRetryTime not supported", v)
		}

	}
	if i, ok := m["initialRetryTime"]; ok {
		switch v := i.(type) {
		case int64:
			retryArgs.InitialRetryTime = time.Duration(v) * time.Millisecond
		case string:
			d, err := time.ParseDuration(v)
			if err != nil {
				return retryArgs, fmt.Errorf("parse initialRetryTime failed: %w", err)
			}
			retryArgs.InitialRetryTime = d
		default:
			return retryArgs, fmt.Errorf("type %T for initialRetryTime not supported", v)
		}
	}
	if v, ok := m["retries"]; ok {
		retryArgs.Retries = int(v.(int64))
	}
	if v, ok := m["factor"]; ok {
		retryArgs.Factor = int(v.(int64))
	}

	return retryArgs, nil
}
