package util

import (
	"fmt"
	"mokapi/engine/common"
	"reflect"
	"time"

	"github.com/dop251/goja"
)

// DefaultHttpClientOptions are the options of a script call that sets none of them.
func DefaultHttpClientOptions() common.HttpClientOptions {
	return common.HttpClientOptions{MaxRedirects: 5, Timeout: 60 * time.Second}
}

// IsSet tells whether a script passed a value for an option. Undefined and null mean "not set".
func IsSet(v goja.Value) bool {
	return v != nil && !goja.IsUndefined(v) && !goja.IsNull(v)
}

// ParseTimeout reads a `timeout` option of a script call (HTTP request, webhook, SMTP send): a
// number is milliseconds, a string a duration such as '5s'.
func ParseTimeout(v goja.Value) (time.Duration, error) {
	switch v.ExportType().Kind() {
	case reflect.Int64:
		return time.Duration(v.ToInteger()) * time.Millisecond, nil
	case reflect.String:
		d, err := time.ParseDuration(v.String())
		if err != nil {
			return 0, fmt.Errorf("expected duration for timeout: %w", err)
		}
		return d, nil
	default:
		return 0, fmt.Errorf("unexpected type for 'timeout': got %s, expected Number or String", JsType(v))
	}
}

// ParseInsecure reads the `insecure` option of an HTTP request.
func ParseInsecure(v goja.Value) (bool, error) {
	if v.ExportType().Kind() != reflect.Bool {
		return false, fmt.Errorf("unexpected type for 'insecure': got %s, expected Boolean", JsType(v))
	}
	return v.ToBoolean(), nil
}

// ParseMaxRedirects reads the `maxRedirects` option of an HTTP request.
func ParseMaxRedirects(v goja.Value) (int, error) {
	if v.ExportType().Kind() != reflect.Int64 {
		return 0, fmt.Errorf("unexpected type for 'maxRedirects': got %s, expected Number", JsType(v))
	}
	return int(v.ToInteger()), nil
}
