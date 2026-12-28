package lua_test

import (
	"mokapi/config/dynamic"
	"mokapi/engine/enginetest"
	"mokapi/lua"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScript_ErrorMessageHasNoPosition(t *testing.T) {
	testcases := []struct {
		name    string
		source  string
		message string
	}{
		{name: "error at run time", source: `error("boom")`, message: "boom"},
		{name: "syntax error", source: `local = 1`, message: "syntax error"},
		{name: "compile error", source: `local x = 1 goto nowhere`, message: "no visible label 'nowhere' for <goto>"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := lua.New("/mocks/test.lua", tc.source, &enginetest.Host{})
			require.NoError(t, err)
			defer s.Close()

			err = s.Run()

			var se *dynamic.SourceError
			require.ErrorAs(t, err, &se)
			require.Contains(t, se.Message, tc.message)
			require.NotContains(t, se.Message, "<string>")
			require.NotContains(t, se.Message, "stack traceback")
			require.Zero(t, se.Line)
			require.Contains(t, se.Error(), `syntax error "/mocks/test.lua"`)
		})
	}
}
