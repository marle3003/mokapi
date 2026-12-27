package util_test

import (
	"mokapi/js/util"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

func TestHttpOptions(t *testing.T) {
	vm := goja.New()
	value := func(js string) goja.Value {
		v, err := vm.RunString(js)
		require.NoError(t, err)
		return v
	}

	t.Run("defaults", func(t *testing.T) {
		o := util.DefaultHttpClientOptions()
		require.Equal(t, 5, o.MaxRedirects)
		require.Equal(t, 60*time.Second, o.Timeout)
		require.False(t, o.Insecure)
	})

	t.Run("undefined and null are not set", func(t *testing.T) {
		require.False(t, util.IsSet(nil))
		require.False(t, util.IsSet(value(`undefined`)))
		require.False(t, util.IsSet(value(`null`)))
		require.True(t, util.IsSet(value(`0`)))
	})

	t.Run("maxRedirects", func(t *testing.T) {
		n, err := util.ParseMaxRedirects(value(`2`))
		require.NoError(t, err)
		require.Equal(t, 2, n)

		_, err = util.ParseMaxRedirects(value(`'2'`))
		require.EqualError(t, err, "unexpected type for 'maxRedirects': got String, expected Number")
	})
}
