package compiler_test

import (
	"fmt"
	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
	r "github.com/stretchr/testify/require"
	"mokapi/config/dynamic"
	"mokapi/js/compiler"
	"testing"
)

func TestCompiler_SyntaxErrorPosition(t *testing.T) {
	c, err := compiler.New()
	require.NoError(t, err)

	for name, compile := range map[string]func(string, string) (*goja.Program, error){
		"script": c.Compile,
		"module": c.CompileModule,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := compile("test.ts", "const a: number = 1\nconst b = )\n")

			var se *dynamic.SourceError
			require.ErrorAs(t, err, &se)
			require.Equal(t, &dynamic.SourceError{
				Line:    2,
				Column:  11,
				Message: `unexpected ")"`,
				Err:     se.Err,
			}, se)
			require.EqualError(t, err, `script error: unexpected ")": test.ts:2:10`)
		})
	}
}

// Some syntax errors are only found by goja, after TypeScript and modules were transformed.
func TestCompiler_SyntaxErrorOfGojaHasPosition(t *testing.T) {
	c, err := compiler.New()
	r.NoError(t, err)

	// goja rejects async generators, esbuild keeps them
	_, err = c.CompileModule("test.ts", "const a: number = 1;\nasync function* f() {}")
	requireSyntaxError(t, err, 2)

	// a return outside of a function is valid CommonJS for esbuild
	_, err = c.Compile("test.ts", "const a: number = 1;\n  return a")
	requireSyntaxError(t, err, 2)
}

func requireSyntaxError(t *testing.T, err error, line int) {
	t.Helper()
	var se *dynamic.SourceError
	r.ErrorAs(t, err, &se)
	r.Equal(t, line, se.Line)
	r.Positive(t, se.Column)
	r.Contains(t, se.Message, "SyntaxError: ")
	r.NotContains(t, se.Message, "test.ts")
	r.ErrorContains(t, err, fmt.Sprintf("test.ts:%d:", line))
}
