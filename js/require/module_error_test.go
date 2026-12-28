package require_test

import (
	"errors"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"net/url"
	"path/filepath"
	"testing"

	r "github.com/stretchr/testify/require"
)

// moduleHost opens the given files as the config watcher does: a file that has an error is
// returned together with it.
func moduleHost(files map[string]*dynamic.Config, broken map[string]error) *enginetest.Host {
	return &enginetest.Host{OpenFunc: func(file, hint string) (*dynamic.Config, error) {
		name := filepath.ToSlash(file)
		if c, ok := files[name]; ok {
			return c, broken[name]
		}
		return nil, errors.New("not found")
	}}
}

// moduleConfig is a text file as the config watcher publishes it. The url of the script is its
// path, so it has no scheme.
func moduleConfig(path, source string) *dynamic.Config {
	c := &dynamic.Config{
		Info: dynamictest.NewConfigInfo(dynamictest.WithUrl(path)),
		Raw:  []byte(source),
	}
	c.PublishContent()
	return c
}

func sourceError(t *testing.T, err error) *dynamic.SourceError {
	t.Helper()
	var se *dynamic.SourceError
	r.ErrorAs(t, err, &se)
	return se
}

func TestImport_ModuleError(t *testing.T) {
	testcases := []struct {
		name          string
		source        string
		files         map[string]string
		broken        map[string]error
		message       string
		line          int
		module        string
		moduleMessage string
		moduleLine    int
	}{
		{
			name:          "syntax error",
			source:        "\nimport x from './helper'",
			files:         map[string]string{"/mocks/helper.js": "\n\nconst = 1"},
			message:       "loaded module ./helper contains error: expected identifier but found \"=\"",
			line:          2,
			module:        "/mocks/helper.js",
			moduleMessage: "expected identifier but found \"=\"",
			moduleLine:    3,
		},
		{
			name:          "exception at the top level",
			source:        "\nconst x = require('./helper.ts')",
			files:         map[string]string{"/mocks/helper.ts": "const a: number = 1\nthrow new Error('broken helper')"},
			message:       "loaded module ./helper.ts contains error: Error: broken helper",
			line:          2,
			module:        "/mocks/helper.ts",
			moduleMessage: "Error: broken helper",
			moduleLine:    2,
		},
		{
			name:   "nested module",
			source: "\n\nimport x from './a.js'",
			files: map[string]string{
				"/mocks/a.js": "import y from './b.js'",
				"/mocks/b.js": "\nthrow new Error('b')",
			},
			message:       "loaded module ./a.js contains error: loaded module ./b.js contains error: Error: b",
			line:          3,
			module:        "/mocks/a.js",
			moduleMessage: "loaded module ./b.js contains error: Error: b",
			moduleLine:    1,
		},
		{
			name:          "missing nested module",
			source:        "import x from './a.js'",
			files:         map[string]string{"/mocks/a.js": "\nimport y from './missing.js'"},
			message:       "loaded module ./a.js contains error: module ./missing.js not found",
			line:          1,
			module:        "/mocks/a.js",
			moduleMessage: "module ./missing.js not found",
			moduleLine:    2,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]*dynamic.Config{}
			for path, source := range tc.files {
				files[path] = moduleConfig(path, source)
			}
			script := jstest.WithPathSource("/mocks/test.js", tc.source)
			s, err := jstest.New(script, js.WithHost(moduleHost(files, tc.broken)))
			r.NoError(t, err)
			defer s.Close()

			err = s.Run()

			se := sourceError(t, err)
			r.Equal(t, tc.message, se.Message)
			r.Equal(t, tc.line, se.Line, "line of %v", err)

			state := files[tc.module].LoadState()
			r.NotNil(t, state.Error)
			r.Equal(t, tc.moduleMessage, state.Error.Message)
			r.Equal(t, tc.moduleLine, state.Error.Line)
			r.True(t, state.Error.ActiveSince.IsZero())
		})
	}
}

func TestImport_ModuleReference(t *testing.T) {
	broken := &dynamic.SourceError{Line: 3, Message: "bad file", Err: errors.New("parsing bad file")}

	testcases := []struct {
		name    string
		source  string
		path    string
		content string
		works   bool
	}{
		{name: "syntax error", source: "import x from './mod.js'", path: "/mocks/mod.js", content: "const ="},
		{name: "broken json", source: "import x from './mod.json'", path: "/mocks/mod.json", content: "{"},
		{name: "broken yaml", source: "import x from './mod.yaml'", path: "/mocks/mod.yaml", content: ":"},
		{name: "broken package.json", source: "import x from './mod'", path: "/mocks/mod/package.json", content: "{"},
		{name: "broken url module", source: "import x from 'https://foo.bar/mod.js'", path: "https://foo.bar/mod.js", content: "const ="},
		{name: "yaml", source: "import x from './mod.yaml'", path: "/mocks/mod.yaml", content: "a: 1", works: true},
		{name: "url module", source: "import x from 'https://foo.bar/mod.js'", path: "https://foo.bar/mod.js", content: "export default 1", works: true},
		{name: "broken node module", source: "import x from 'mod'", path: "/mocks/node_modules/mod/index.js", content: "const ="},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.path)
			r.NoError(t, err)
			if u.Scheme == "" {
				u.Scheme = "file"
			}
			mod := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl(u.String())), Raw: []byte(tc.content)}
			mod.PublishContent()
			openErr := map[string]error{}
			if !tc.works && filepath.Ext(tc.path) != ".js" {
				openErr[tc.path] = broken
			}
			script := moduleConfig("/mocks/test.js", tc.source)
			s, err := jstest.New(js.WithFile(script),
				js.WithHost(moduleHost(map[string]*dynamic.Config{tc.path: mod}, openErr)))
			r.NoError(t, err)
			defer s.Close()

			err = s.Run()

			if tc.works {
				r.NoError(t, err)
			} else {
				r.Error(t, err)
				r.NotContains(t, sourceError(t, err).Message, "not found")
				r.Equal(t, 1, sourceError(t, err).Line)
			}
			r.Equal(t, []*dynamic.Config{mod}, script.Refs.List(false))
		})
	}
}

func TestImport_ModuleImportedByTwoScripts(t *testing.T) {
	mod := moduleConfig("/mocks/helper.js", "throw new Error('broken')")
	host := moduleHost(map[string]*dynamic.Config{"/mocks/helper.js": mod}, nil)

	run := func(name string) {
		s, err := jstest.New(jstest.WithPathSource("/mocks/"+name, "import x from './helper.js'"), js.WithHost(host))
		r.NoError(t, err)
		defer s.Close()
		r.Error(t, s.Run())
	}

	run("a.js")
	state := mod.LoadState()
	run("b.js")
	r.Equal(t, state.Error, mod.LoadState().Error)

	// the module is fixed: the watcher publishes its new content and the scripts run again
	mod.Raw = []byte("export default 1")
	mod.PublishContent()
	r.Nil(t, mod.LoadState().Error)
	s, err := jstest.New(jstest.WithPathSource("/mocks/a.js", "import x from './helper.js'"), js.WithHost(host))
	r.NoError(t, err)
	defer s.Close()
	r.NoError(t, s.Run())
}

func TestImport_ModuleImportRemovesErrorOfEarlierImport(t *testing.T) {
	helper := moduleConfig("/mocks/helper.js", "import x from './late.js'")
	files := map[string]*dynamic.Config{"/mocks/helper.js": helper}
	host := moduleHost(files, nil)

	run := func() error {
		s, err := jstest.New(jstest.WithPathSource("/mocks/a.js", "import x from './helper.js'"), js.WithHost(host))
		r.NoError(t, err)
		defer s.Close()
		return s.Run()
	}

	r.Error(t, run())
	r.NotNil(t, helper.LoadState().Error)

	// the missing file appears: the content of helper.js doesn't change
	files["/mocks/late.js"] = moduleConfig("/mocks/late.js", "export default 1")
	r.NoError(t, run())
	r.Nil(t, helper.LoadState().Error)
}

func TestImport_CachedModuleIsReferencedByEveryImporter(t *testing.T) {
	a := moduleConfig("/mocks/a.js", "import c from './c.js'")
	c := moduleConfig("/mocks/c.js", "export default 1")
	host := moduleHost(map[string]*dynamic.Config{"/mocks/a.js": a, "/mocks/c.js": c}, nil)
	s, err := jstest.New(jstest.WithPathSource("/mocks/test.js", "import c from './c.js'\nimport a from './a.js'"), js.WithHost(host))
	r.NoError(t, err)
	defer s.Close()

	r.NoError(t, s.Run())

	r.Equal(t, []*dynamic.Config{c}, a.Refs.List(false))
}
