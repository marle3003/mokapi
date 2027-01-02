package media

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetRandom(t *testing.T) {
	t.Run("range gives a precise type of that range", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			ct := GetRandom("multipart/*")

			require.Equal(t, "multipart", ct.Type)
			require.True(t, ct.IsPrecise(), ct.String())
		}
	})

	t.Run("any gives a precise type", func(t *testing.T) {
		require.True(t, GetRandom("*/*").IsPrecise())
	})

	t.Run("main type without known MIME types", func(t *testing.T) {
		require.Equal(t, "font/octet-stream", GetRandom("font/*").String())
	})
}
