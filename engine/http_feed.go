package engine

import (
	"fmt"
	"mokapi/providers/openapi"
	"mokapi/runtime"
)

type HttpFeedClient struct {
	app *runtime.App
}

func NewHttpFeedClient(app *runtime.App) *HttpFeedClient {
	return &HttpFeedClient{app: app}
}

func (c *HttpFeedClient) Send(api, path string, item any) (int, error) {
	info, err := c.resolve(api, path)
	if err != nil {
		return 0, err
	}
	return info.SendToFeeds(path, item)
}

// resolve returns the API the path is sent to. Without a given API, exactly one API must have a
// route for path. A scoped API reports an unknown route when it sends.
func (c *HttpFeedClient) resolve(api, path string) (*runtime.HttpInfo, error) {
	if api != "" {
		info := c.app.Http.Get(api)
		if info == nil || info.Config() == nil {
			return nil, fmt.Errorf("HTTP API '%v' not found", api)
		}
		return info, nil
	}

	var found *runtime.HttpInfo
	for _, info := range c.app.Http.List() {
		cfg := info.Config()
		if cfg == nil || !openapi.HasRoute(cfg, path) {
			continue
		}
		if found != nil {
			return nil, newAmbiguousError("ambiguous HTTP route '%v': specify the API", path)
		}
		found = info
	}
	if found == nil {
		return nil, fmt.Errorf("no HTTP route matches %v", path)
	}
	return found, nil
}
