package runtime_test

import (
	"context"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/providers/openapi"
	"mokapi/runtime"
	"mokapi/safe"
	"mokapi/server"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fileProvider serves files by their path and delivers them like the directory walk of the file provider.
type fileProvider struct {
	files map[string]string
	ch    chan dynamic.ConfigEvent
}

func (p *fileProvider) Read(u *url.URL) (*dynamic.Config, error) {
	raw, ok := p.files[u.Path]
	if !ok {
		return nil, fmt.Errorf("not found: %v", u.Path)
	}
	return &dynamic.Config{Info: dynamic.ConfigInfo{Url: &url.URL{Scheme: "foo", Path: u.Path}, Checksum: []byte(raw)}, Raw: []byte(raw)}, nil
}

func (p *fileProvider) Start(ch chan dynamic.ConfigEvent, _ *safe.Pool) error {
	p.ch = ch
	return nil
}

func (p *fileProvider) send(t *testing.T, path string) {
	c, err := p.Read(&url.URL{Path: path})
	require.NoError(t, err)
	p.ch <- dynamic.ConfigEvent{Event: dynamic.Create, Config: c, Name: c.Info.Url.String()}
}

// A file that holds only names, like schemas, is a referenced file of the API: it is listed and it has no
// error about a missing title, which a specification needs.
func TestApp_Configs_FileWithOnlyNamesThatAnApiReferences(t *testing.T) {
	dynamic.Register("openapi", dynamic.AnyVersion, &openapi.Config{})
	provider := &fileProvider{files: map[string]string{
		"/api.yml": `
openapi: 3.0.1
info:
  title: pets
paths:
  /pets:
    get:
      responses:
        200:
          description: ok
          content:
            application/json:
              schema:
                $ref: 'schemas.yaml#/Pet'`,
		"/schemas.yaml": "Pet:\n  type: object\n  properties:\n    category:\n      $ref: '#/Category'\nCategory:\n  type: string\n",
	}}
	app := runtime.New(&static.Config{}, nil)
	w := server.NewConfigWatcher(&static.Config{})
	w.AddProvider("foo", provider)
	w.AddListener(app.UpdateConfig)
	w.AddLoadErrorListener(app.UpdateConfig)
	pool := safe.NewPool(context.Background())
	require.NoError(t, w.Start(pool))
	t.Cleanup(func() { go pool.Stop() })

	provider.send(t, "/api.yml")
	provider.send(t, "/schemas.yaml")

	var schemas *dynamic.Config
	require.Eventually(t, func() bool {
		for _, c := range app.Configs() {
			if c.Info.Path() == "foo:///schemas.yaml" {
				schemas = c
			}
		}
		return schemas != nil
	}, 3*time.Second, 10*time.Millisecond, "schemas.yaml is listed")
	require.Len(t, app.Configs(), 2)
	require.Nil(t, schemas.LoadState().Error)
	require.Nil(t, app.LoadErrors()(schemas, schemas.LoadState()))
}
