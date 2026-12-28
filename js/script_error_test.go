package js_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"runtime"
	"strings"
	"testing"

	r "github.com/stretchr/testify/require"
)

func sourceError(t *testing.T, err error) *dynamic.SourceError {
	t.Helper()
	var se *dynamic.SourceError
	r.ErrorAs(t, err, &se)
	return se
}

func TestScript_ErrorPosition(t *testing.T) {
	testcases := []struct {
		name    string
		path    string
		source  string
		message string
		line    int
		column  int
		// rejected is an error of a promise, its text is the reason only
		rejected bool
	}{
		{
			name:    "throw in top-level code",
			path:    "/mocks/test.js",
			source:  "const a = 1\n\nthrow new Error('setup failed')",
			message: "Error: setup failed",
			line:    3,
			column:  7,
		},
		{
			name:    "throw in the default function",
			path:    "/mocks/test.js",
			source:  "export default function() {\n  throw new Error('boom')\n}",
			message: "Error: boom",
			line:    2,
			column:  9,
		},
		{
			name:    "typescript line",
			path:    "/mocks/test.ts",
			source:  "interface Order {\n  id: number\n  status: string\n}\n\nexport default function() {\n  const o: Order = { id: 1, status: 'x' }\n  fail(o)\n}\nfunction fail(o: Order) {\n  throw new Error(o.status)\n}",
			message: "Error: x",
			line:    11,
			column:  9,
		},
		{
			name:    "thrown string",
			path:    "/mocks/test.js",
			source:  "\nthrow 'just text'",
			message: "just text",
			line:    2,
			column:  1,
		},
		{
			name:    "error of a Go function",
			path:    "/mocks/test.js",
			source:  "\nrequire('')",
			message: "missing argument",
			line:    2,
		},
		{
			name:     "throw in the async default function",
			rejected: true,
			path:     "/mocks/test.js",
			source:   "export default async function() {\n  throw new Error('rejected')\n}",
			message:  "Error: rejected",
			line:     2,
			column:   9,
		},
		{
			name:     "throw after await",
			rejected: true,
			path:     "/mocks/test.js",
			source:   "export default async function() {\n  await new Promise(resolve => setTimeout(resolve, 1))\n  throw new Error('late')\n}",
			message:  "Error: late",
			line:     3,
			column:   9,
		},
		{
			name:     "typescript line of an async function",
			rejected: true,
			path:     "/mocks/test.ts",
			source:   "interface Order {\n  status: string\n}\n\nexport default async function() {\n  const o: Order = { status: 'x' }\n  throw new Error(o.status)\n}",
			message:  "Error: x",
			line:     7,
			column:   9,
		},
		{
			name:     "rejected string",
			rejected: true,
			path:     "/mocks/test.js",
			source:   "export default async function() {\n  throw 'just text'\n}",
			message:  "just text",
		},
		{
			name:     "rejected without a reason",
			rejected: true,
			path:     "/mocks/test.js",
			source:   "export default function() {\n  return Promise.reject()\n}",
			message:  "undefined",
		},
		{
			name:    "missing module",
			path:    "/mocks/test.js",
			source:  "\nimport x from './foo'",
			message: "module ./foo not found",
			line:    2,
		},
		{
			name:    "compile error",
			path:    "/mocks/test.ts",
			source:  "const a: number = 1\nconst b = )\n",
			message: "unexpected \")\"",
			line:    2,
			column:  11,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := jstest.New(jstest.WithPathSource(tc.path, tc.source), js.WithHost(&enginetest.Host{}))
			r.NoError(t, err)
			defer s.Close()

			err = s.Run()

			message, line := dynamic.DescribeError(err, dynamic.ConfigInfo{})
			r.Equal(t, tc.message, message)
			r.Equal(t, tc.line, line, "line of %v", err)
			if tc.rejected {
				r.EqualError(t, err, tc.message)
			} else if tc.column > 0 {
				// the text of the error counts the column from 0, the playground shows it that way
				r.ErrorContains(t, err, fmt.Sprintf("%v:%v:%v", tc.path, tc.line, tc.column-1))
			}
			if tc.column > 0 {
				r.Equal(t, tc.column, sourceError(t, err).Column, "column of %v", err)
			}
		})
	}
}

// The same rule as for a synchronous error: the line is the one of the script, not of the module.
func TestScript_ErrorPositionInModule(t *testing.T) {
	host := &enginetest.Host{OpenFileFunc: func(file, _ string) (string, string, error) {
		if strings.HasSuffix(file, "module.js") {
			return "file:/mocks/module.js", "\n\n\nexport function fail() { throw new Error('in module') }", nil
		}
		return "", "", fmt.Errorf("not found")
	}}

	for _, async := range []string{"", "async "} {
		t.Run(async, func(t *testing.T) {
			source := "import { fail } from './module.js'\nexport default " + async + "function() {\n  fail()\n}"
			s, err := jstest.New(jstest.WithPathSource("/mocks/test.js", source), js.WithHost(host))
			r.NoError(t, err)
			defer s.Close()

			err = s.Run()

			message, line := dynamic.DescribeError(err, dynamic.ConfigInfo{})
			r.Equal(t, "Error: in module", message)
			r.Equal(t, 3, line, "line of %v", err)
		})
	}
}

func TestScript_HandlerBeforeErrorAnswers(t *testing.T) {
	var handler common.EventHandlerFunc
	host := &enginetest.Host{OnHttpFunc: func(_ common.HttpFilter, do common.EventHandlerFunc, _ common.EventArgs) {
		handler = do
	}}
	s, err := jstest.New(jstest.WithSource(`
import { on } from 'mokapi'
on('http', (request, response) => { response.data = 'answered'; return true })
throw new Error('setup failed')`), js.WithHost(host))
	r.NoError(t, err)

	r.Error(t, s.Run())

	res := &common.HttpEventResponse{}
	_, err = handler(&common.EventContext{Args: []any{&common.HttpEventRequest{}, res}})
	r.NoError(t, err)
	r.Equal(t, "answered", *res.Data.(*string))
	s.Close()
}

func TestScript_ClosedAfterErrorStopsItsLoop(t *testing.T) {
	count := runtime.NumGoroutine()
	s, err := jstest.New(jstest.WithSource(`throw new Error('setup failed')`), js.WithHost(&enginetest.Host{}))
	r.NoError(t, err)

	r.Error(t, s.Run())
	r.True(t, s.CanClose())
	s.Close()

	jstest.RequireGoroutinesAtMost(t, count)
}
