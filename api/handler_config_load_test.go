package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mokapi/api"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/runtime"
	"mokapi/safe"
	"mokapi/server"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

const (
	spec = `openapi: 3.0.0
info:
  title: Pets
paths:
  /pets:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '%v'
`
	specWithoutRef = "openapi: 3.0.0\ninfo:\n  title: Pets\n"
	// part only has parts of a specification, so it doesn't validate
	part      = "openapi: 3.0.0\ncomponents:\n  schemas:\n    Pet:\n      type: object\n"
	partRef   = "./part.yaml#/components/schemas/Pet"
	data      = `{"type": "object"}`
	broken    = `{"type": nope}`
	openData  = "import { on } from 'mokapi'\nexport default function() { open('./data.json') }"
	readData  = "import data from './data.json'\nimport { on } from 'mokapi'\nexport default function() {}"
	openSpec  = "import { on } from 'mokapi'\nexport default function() { open('./spec.yaml') }"
	noTitle   = "an openapi title is required"
	dataRefer = "./data.json"
)

// mocks is Mokapi with the files that the test writes, seen through the configs of the dashboard API.
type mocks struct {
	t      *testing.T
	events chan<- dynamic.ConfigEvent
	app    *runtime.App
	m      sync.Mutex
	files  map[string]string
}

type listedConfig struct {
	Url   string    `json:"url"`
	Time  time.Time `json:"time"`
	Error *struct {
		Message     string     `json:"message"`
		ActiveSince *time.Time `json:"activeSince"`
	} `json:"error"`
}

func newMocks(t *testing.T) *mocks {
	logrus.SetOutput(io.Discard)
	dynamic.Register("openapi", dynamic.AnyVersion, &openapi.Config{})

	m := &mocks{t: t, files: map[string]string{}}
	watcher := server.NewConfigWatcher(&static.Config{})
	watcher.AddProvider("file", m)
	m.app = runtime.New(&static.Config{}, watcher)
	watcher.AddProvider(dynamic.PlaygroundProvider, m.app.Playground)
	scripts := enginetest.NewEngine(engine.WithApp(m.app), engine.WithReader(watcher))
	watcher.AddListener(func(e dynamic.ConfigEvent) {
		_ = scripts.AddScript(e)
		m.app.UpdateConfig(e)
	})
	watcher.AddLoadErrorListener(m.app.UpdateConfig)

	pool := safe.NewPool(context.Background())
	require.NoError(t, watcher.Start(pool))
	// the engine isn't closed: Close reads the scripts without the lock, and none has a job
	t.Cleanup(pool.Stop)
	return m
}

func (m *mocks) Start(events chan dynamic.ConfigEvent, _ *safe.Pool) error {
	m.events = events
	return nil
}

func (m *mocks) Read(u *url.URL) (*dynamic.Config, error) {
	m.m.Lock()
	defer m.m.Unlock()

	name := path.Base(u.Path + u.Opaque)
	content, ok := m.files[name]
	if !ok {
		return nil, fmt.Errorf("not found %v", u)
	}
	return newConfig(name, content), nil
}

func newConfig(name, content string) *dynamic.Config {
	checksum := sha256.Sum256([]byte(content))
	return &dynamic.Config{
		Info: dynamic.ConfigInfo{Provider: "file", Url: &url.URL{Scheme: "file", Path: "/mocks/" + name}, Checksum: checksum[:], Time: time.Now()},
		Raw:  []byte(content),
	}
}

// put adds a file that is only read once another one references it.
func (m *mocks) put(name, content string) {
	m.m.Lock()
	defer m.m.Unlock()

	m.files[name] = content
}

// write is what a provider does after a file was saved.
func (m *mocks) write(name, content string) {
	m.put(name, content)
	c := newConfig(name, content)
	m.events <- dynamic.ConfigEvent{Name: c.Info.Path(), Event: dynamic.Update, Config: c}
}

func (m *mocks) find(name string) *listedConfig {
	res := httptest.NewRecorder()
	api.New(m.app, static.Api{}).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/configs", nil))
	require.Equal(m.t, http.StatusOK, res.Code)
	var list []listedConfig
	require.NoError(m.t, json.Unmarshal(res.Body.Bytes(), &list))
	for _, c := range list {
		if strings.HasSuffix(c.Url, "/"+name) {
			return &c
		}
	}
	return nil
}

func (m *mocks) waitFor(name string, ready func(c *listedConfig) bool) *listedConfig {
	m.t.Helper()
	var c *listedConfig
	require.Eventually(m.t, func() bool {
		c = m.find(name)
		return c != nil && ready(c)
	}, 10*time.Second, 5*time.Millisecond, name)
	return c
}

func hasError(c *listedConfig) bool   { return c.Error != nil }
func hasNoError(c *listedConfig) bool { return c.Error == nil }
func isListed(*listedConfig) bool     { return true }

func TestConfigs_PartOfSpecification(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, m *mocks)
	}{
		{
			name: "without a reference the missing title is an error",
			test: func(t *testing.T, m *mocks) {
				m.write("part.yaml", part)

				c := m.waitFor("part.yaml", hasError)

				require.Contains(t, c.Error.Message, noTitle)
				require.Nil(t, c.Error.ActiveSince)
			},
		},
		{
			name: "referenced after it failed",
			test: func(t *testing.T, m *mocks) {
				m.write("part.yaml", part)
				m.waitFor("part.yaml", hasError)

				m.write("spec.yaml", fmt.Sprintf(spec, partRef))

				m.waitFor("spec.yaml", hasNoError)
				m.waitFor("part.yaml", hasNoError)
			},
		},
		{
			name: "referenced before it failed",
			test: func(t *testing.T, m *mocks) {
				m.put("part.yaml", part)
				m.write("spec.yaml", fmt.Sprintf(spec, partRef))
				m.waitFor("part.yaml", hasNoError)

				m.write("part.yaml", part)

				require.Never(t, func() bool { return hasError(m.find("part.yaml")) }, 200*time.Millisecond, 10*time.Millisecond)
			},
		},
		{
			name: "referenced before it failed, without the reference the error has no version in use",
			test: func(t *testing.T, m *mocks) {
				m.put("part.yaml", part)
				m.write("spec.yaml", fmt.Sprintf(spec, partRef))
				m.waitFor("part.yaml", hasNoError)
				m.write("part.yaml", part)

				m.write("spec.yaml", specWithoutRef)

				c := m.waitFor("part.yaml", hasError)
				require.Contains(t, c.Error.Message, noTitle)
				require.Nil(t, c.Error.ActiveSince)
			},
		},
		{
			name: "a file that can't be parsed keeps its error",
			test: func(t *testing.T, m *mocks) {
				m.put("part.yaml", "openapi: 3.0.0\ncomponents: [")
				m.write("spec.yaml", fmt.Sprintf(spec, partRef))
				m.waitFor("spec.yaml", isListed)

				m.write("part.yaml", "openapi: 3.0.0\ncomponents: [")

				m.waitFor("part.yaml", hasError)
			},
		},
		{
			name: "a specification that loses its title keeps its error",
			test: func(t *testing.T, m *mocks) {
				complete := part + "info:\n  title: Parts\n"
				m.write("part.yaml", complete)
				m.write("spec.yaml", fmt.Sprintf(spec, partRef))
				m.waitFor("spec.yaml", hasNoError)
				m.waitFor("part.yaml", hasNoError)

				m.write("part.yaml", part)

				c := m.waitFor("part.yaml", hasError)
				require.NotNil(t, c.Error.ActiveSince)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t, newMocks(t)) })
	}
}

func TestConfigs_ActiveSinceOfBrokenFile(t *testing.T) {
	testcases := []struct {
		name    string
		users   map[string]string
		file    string
		content string
		broken  string
		inUse   bool
	}{
		{name: "data file that a script opens", users: map[string]string{"script.js": openData}, file: "data.json", content: data, broken: broken},
		{name: "data file that a script imports", users: map[string]string{"script.js": readData}, file: "data.json", content: data, broken: broken},
		{name: "data file of a specification", users: map[string]string{"spec.yaml": fmt.Sprintf(spec, dataRefer)}, file: "data.json", content: data, broken: broken, inUse: true},
		{name: "data file of a specification and a script", users: map[string]string{"spec.yaml": fmt.Sprintf(spec, dataRefer), "script.js": readData}, file: "data.json", content: data, broken: broken, inUse: true},
		{name: "specification that a script opens", users: map[string]string{"script.js": openSpec}, file: "spec.yaml", content: specWithoutRef, broken: "openapi: 3.0.0\ninfo: [", inUse: true},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMocks(t)
			m.write(tc.file, tc.content)
			for name, content := range tc.users {
				m.write(name, content)
				m.waitFor(name, hasNoError)
			}
			loaded := m.waitFor(tc.file, hasNoError)

			m.write(tc.file, tc.broken)

			m.waitFor(tc.file, hasError)
			// the users of the file are loaded again
			if content, ok := tc.users["script.js"]; ok && content != openSpec {
				m.waitFor("script.js", hasError)
			}
			c := m.waitFor(tc.file, hasError)
			if tc.inUse {
				require.NotNil(t, c.Error.ActiveSince)
				require.Equal(t, loaded.Time, *c.Error.ActiveSince)
			} else {
				require.Nil(t, c.Error.ActiveSince)
			}
		})
	}
}

func TestConfigs_PlaygroundScriptIsListed(t *testing.T) {
	m := newMocks(t)

	_, err := m.app.Playground.Run("hello.js", "console.log('hello')")
	require.NoError(t, err)

	m.waitFor("hello.js", hasNoError)
}
