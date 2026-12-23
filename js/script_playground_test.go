package js_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"os"
	"path/filepath"
	"testing"

	r "github.com/stretchr/testify/require"
)

const playgroundImportError = "playground scripts can only import Mokapi modules"

// playgroundScript is a script of the dashboard playground: it has no folder and no files next to it.
func playgroundScript(name, source string) js.Option {
	return js.WithFile(&dynamic.Config{
		Info: dynamic.ConfigInfo{Provider: dynamic.PlaygroundProvider, Url: mustParse("playground:/" + name)},
		Raw:  []byte(source),
	})
}

func TestScript_Playground(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, host *enginetest.Host)
	}{
		{
			name: "relative import fails",
			test: func(t *testing.T, host *enginetest.Host) {
				s, err := jstest.New(playgroundScript("orders.js", `import x from './x'; export default function() {}`), js.WithHost(host))
				r.NoError(t, err)
				err = s.Run()
				r.ErrorContains(t, err, playgroundImportError)
				r.ErrorContains(t, err, "'./x' is not supported")
				r.ErrorContains(t, err, "mokapi/faker")
			},
		},
		{
			name: "node module import fails",
			test: func(t *testing.T, host *enginetest.Host) {
				s, err := jstest.New(playgroundScript("orders.js", `import _ from 'lodash'; export default function() {}`), js.WithHost(host))
				r.NoError(t, err)
				r.ErrorContains(t, s.Run(), "'lodash' is not supported")
			},
		},
		{
			name: "url import fails",
			test: func(t *testing.T, host *enginetest.Host) {
				host.OpenFileFunc = func(file, hint string) (string, string, error) {
					return file, "export default 1", nil
				}
				s, err := jstest.New(playgroundScript("orders.js", `import x from 'https://example.com/x.js'; export default function() {}`), js.WithHost(host))
				r.NoError(t, err)
				r.ErrorContains(t, s.Run(), "'https://example.com/x.js' is not supported")
			},
		},
		{
			name: "mokapi modules can be imported",
			test: func(t *testing.T, host *enginetest.Host) {
				s, err := jstest.New(playgroundScript("orders.js", `
import { sleep } from 'mokapi'
import { fake } from 'mokapi/faker'
import { produce } from 'mokapi/kafka'
export default function() { return typeof sleep + typeof fake + typeof produce }`), js.WithHost(host))
				r.NoError(t, err)
				v, err := s.RunDefault()
				r.NoError(t, err)
				r.Equal(t, "functionfunctionfunction", v.Export())
			},
		},
		{
			name: "open with relative path fails",
			test: func(t *testing.T, host *enginetest.Host) {
				host.OpenFileFunc = func(file, hint string) (string, string, error) {
					return file, "content", nil
				}
				s, err := jstest.New(playgroundScript("orders.js", `export default function() { return open('x.json') }`), js.WithHost(host))
				r.NoError(t, err)
				_, err = s.RunDefault()
				r.ErrorContains(t, err, "playground scripts have no folder: relative path 'x.json' is not supported")
			},
		},
		{
			name: "open with absolute path works",
			test: func(t *testing.T, host *enginetest.Host) {
				host.OpenFileFunc = func(file, hint string) (string, string, error) {
					return file, "content of " + file, nil
				}
				s, err := jstest.New(playgroundScript("orders.js", `export default function() { return open('/data/x.json') }`), js.WithHost(host))
				r.NoError(t, err)
				v, err := s.RunDefault()
				r.NoError(t, err)
				r.Equal(t, "content of /data/x.json", v.Export())
			},
		},
		{
			name: "mokapi/file read with relative path fails",
			test: func(t *testing.T, host *enginetest.Host) {
				s, err := jstest.New(playgroundScript("orders.js", `import { read } from 'mokapi/file'; export default function() { return read('x.json') }`), js.WithHost(host))
				r.NoError(t, err)
				_, err = s.RunDefault()
				r.ErrorContains(t, err, "relative path 'x.json' is not supported")
			},
		},
		{
			name: "mokapi/file read with absolute path works",
			test: func(t *testing.T, host *enginetest.Host) {
				p := filepath.Join(t.TempDir(), "x.json")
				r.NoError(t, os.WriteFile(p, []byte("hello"), 0o600))
				s, err := jstest.New(playgroundScript("orders.js", fmt.Sprintf(`import { read } from 'mokapi/file'; export default function() { return read(%q) }`, p)), js.WithHost(host))
				r.NoError(t, err)
				v, err := s.RunDefault()
				r.NoError(t, err)
				r.Equal(t, "hello", v.Export())
			},
		},
		{
			name: "file scripts still import relative files",
			test: func(t *testing.T, host *enginetest.Host) {
				host.OpenFileFunc = func(file, hint string) (string, string, error) {
					return file, "export const x = 'imported'", nil
				}
				s, err := jstest.New(jstest.WithPathSource("/scripts/test.js", `import { x } from './x'; export default function() { return x }`), js.WithHost(host))
				r.NoError(t, err)
				v, err := s.RunDefault()
				r.NoError(t, err)
				r.Equal(t, "imported", v.Export())
			},
		},
		{
			name: "typescript runtime error reports the line of the typescript source",
			test: func(t *testing.T, host *enginetest.Host) {
				// the interface is removed by the compiler, so the compiled code is shorter
				src := "interface Order {\n  id: number\n  status: string\n}\n\nexport default function() {\n}\nthrow new Error('boom')\n"
				s, err := jstest.New(playgroundScript("orders.ts", src), js.WithHost(host))
				r.NoError(t, err)
				err = s.Run()
				r.ErrorContains(t, err, "orders.ts:8:")
			},
		},
		{
			name: "typescript syntax error reports the line",
			test: func(t *testing.T, host *enginetest.Host) {
				s, err := jstest.New(playgroundScript("orders.ts", "const a: number = 1\nconst b = \n}\n"), js.WithHost(host))
				r.NoError(t, err)
				r.ErrorContains(t, s.Run(), "orders.ts:3:")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t, &enginetest.Host{})
		})
	}
}
