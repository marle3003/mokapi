package runtime_test

import (
	"mokapi/runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogData_Size(t *testing.T) {
	d := &runtime.LogData{Level: "info", Message: "server started"}
	require.Equal(t, 4+14, d.Size())
}
