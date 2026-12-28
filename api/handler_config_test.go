package api

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/providers/openapi"
	"mokapi/runtime"
	"mokapi/try"
	"net/http"
	"net/url"
	"testing"
	"time"
)

// newAppWith returns an App that lists the given files. Files without a load are loaded and used.
func newAppWith(files ...*dynamic.Config) *runtime.App {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	for _, f := range files {
		if f.LoadState() == nil {
			f.PublishContent()
			f.MarkUsed()
		}
		for _, ref := range f.Refs.List(false) {
			ref.PublishContent()
		}
		app.UpdateConfig(dynamic.ConfigEvent{Event: dynamic.Create, Config: f})
	}
	return app
}

func TestHandler_Config(t *testing.T) {
	mustTime := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}
	mustUrl := func(s string) *url.URL {
		u, err := url.Parse(s)
		if err != nil {
			panic(err)
		}
		return u
	}
	newFile := func(u, raw string) *dynamic.Config {
		checksum := sha256.Sum256([]byte(raw))
		return &dynamic.Config{
			Info: dynamic.ConfigInfo{Url: mustUrl(u), Time: mustTime("2023-12-27T13:01:30+00:00"), Provider: "file", Checksum: checksum[:]},
			Raw:  []byte(raw),
		}
	}
	newUsedFile := func(u, raw string) *dynamic.Config {
		c := newFile(u, raw)
		c.PublishContent()
		c.MarkUsed()
		return c
	}
	newFailedFile := func(u, raw, message string, line int) *dynamic.Config {
		c := newFile(u, raw)
		c.MarkUsed()
		c.BeginLoad().Failed(message, line)
		return c
	}
	h := sha256.New()
	data := []byte(`{"foo": "bar"}`)
	_, err := io.Copy(h, bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	checksum := h.Sum(nil)
	etag := fmt.Sprintf(`"%x"`, checksum)

	testcases := []struct {
		name       string
		app        func() *runtime.App
		requestUrl string
		headers    map[string]string
		test       []try.ResponseCondition
	}{
		{
			name: "get all configs",
			app: func() *runtime.App {
				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:  mustUrl("https://foo.bar/foo.yaml"),
						Time: mustTime("2023-12-27T13:01:30+00:00"),
					},
					Raw: nil,
				})
			},
			requestUrl: "http://foo.api/api/configs",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasBody(`[{"id":"37636430-3165-3037-3435-376637313065","url":"https://foo.bar/foo.yaml","provider":"","time":"2023-12-27T13:01:30Z"}]`),
			},
		},
		{
			name: "request meta info: not found",
			app: func() *runtime.App {
				return newAppWith()
			},
			requestUrl: "http://foo.api/api/configs/foo",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusNotFound),
			},
		},
		{
			name: "request meta info: found",
			app: func() *runtime.App {
				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/foo.yaml"),
						Time:     mustTime("2023-12-27T13:01:30+00:00"),
						Provider: "file",
					},
					Raw: nil,
				})
			},
			requestUrl: "http://foo.api/api/configs/37636430-3165-3037-3435-376637313065",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasBody(`{"id":"37636430-3165-3037-3435-376637313065","url":"https://foo.bar/foo.yaml","provider":"file","time":"2023-12-27T13:01:30Z"}`),
			},
		},
		{
			name: "request meta info: found with reference",
			app: func() *runtime.App {
				foo := &dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/foo.yaml"),
						Time:     mustTime("2023-12-27T13:01:30+00:00"),
						Provider: "file",
					},
				}
				dynamic.AddRef(foo, &dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/bar.yaml"),
						Time:     mustTime("2023-12-27T14:01:30+00:00"),
						Provider: "file",
					},
				})

				return newAppWith(foo)
			},
			requestUrl: "http://foo.api/api/configs/37636430-3165-3037-3435-376637313065",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasBody(`{"id":"37636430-3165-3037-3435-376637313065","url":"https://foo.bar/foo.yaml","provider":"file","time":"2023-12-27T13:01:30Z","refs":[{"id":"66643630-6636-6536-6634-303165316161","url":"https://foo.bar/bar.yaml","provider":"file","time":"2023-12-27T14:01:30Z"}]}`),
			},
		},
		{
			name: "config data: not found",
			app: func() *runtime.App {
				return newAppWith()
			},
			requestUrl: "http://foo.api/api/configs/foo",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusNotFound),
			},
		},
		{
			name: "config data: yaml file empty",
			app: func() *runtime.App {
				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:  mustUrl("https://foo.bar/foo.yaml"),
						Time: mustTime("2023-12-27T13:01:30+00:00"),
					},
					Raw: nil,
				})
			},
			requestUrl: "http://foo.api/api/configs/37636430-3165-3037-3435-376637313065/data",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Content-Disposition", "inline; filename=\"foo.yaml\""),
				try.HasHeader("Last-Modified", "Wed, 27 Dec 2023 13:01:30 GMT"),
				try.HasHeaderXor("Content-Type", "text/plain", "application/yaml"),
				try.HasHeader("Cache-Control", "no-cache"),
				try.HasBody(""),
			},
		},
		{
			name: "config data: json file with content",
			app: func() *runtime.App {

				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/foo.json"),
						Time:     mustTime("2023-12-22T13:01:30+00:00"),
						Checksum: checksum,
					},
					Raw: data,
				})
			},
			requestUrl: "http://foo.api/api/configs/66336362-6262-3166-3961-373733323634/data",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Content-Disposition", "inline; filename=\"foo.json\""),
				try.HasHeader("Last-Modified", "Fri, 22 Dec 2023 13:01:30 GMT"),
				try.HasHeader("Content-Type", "application/json"),
				try.HasHeader("Etag", etag),
				try.HasHeader("Cache-Control", "no-cache"),
				try.HasBody(`{"foo": "bar"}`),
			},
		},
		{
			name: "config data: no extension but ContentType in Info is set",
			app: func() *runtime.App {

				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:         mustUrl("https://foo.bar/foo"),
						Time:        mustTime("2023-12-22T13:01:30+00:00"),
						Checksum:    checksum,
						ContentType: "application/json",
					},
					Raw: data,
				})
			},
			requestUrl: "http://foo.api/api/configs/38343038-3564-3463-3731-313937646236/data",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Content-Disposition", "inline; filename=\"foo.json\""),
				try.HasHeader("Last-Modified", "Fri, 22 Dec 2023 13:01:30 GMT"),
				try.HasHeader("Content-Type", "application/json"),
				try.HasHeader("Etag", etag),
				try.HasHeader("Cache-Control", "no-cache"),
				try.HasBody(`{"foo": "bar"}`),
			},
		},
		{
			name: "config data: not changed should return 304",
			app: func() *runtime.App {
				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/foo.json"),
						Time:     mustTime("2023-12-22T13:01:30+00:00"),
						Checksum: checksum,
					},
					Raw: data,
				})
			},
			requestUrl: "http://foo.api/api/configs/66336362-6262-3166-3961-373733323634/data",
			headers:    map[string]string{"If-None-Match": etag},
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusNotModified),
				try.HasBody(""),
			},
		},
		{
			name: "config data: hash not match",
			app: func() *runtime.App {
				return newAppWith(&dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/foo.json"),
						Time:     mustTime("2023-12-22T13:01:30+00:00"),
						Checksum: checksum,
					},
					Raw: data,
				})
			},
			requestUrl: "http://foo.api/api/configs/66336362-6262-3166-3961-373733323634/data",
			headers:    map[string]string{"If-None-Match": "foo"},
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Last-Modified", "Fri, 22 Dec 2023 13:01:30 GMT"),
				try.HasHeader("Content-Type", "application/json"),
				try.HasHeader("Etag", etag),
				try.HasBody(`{"foo": "bar"}`),
			},
		},
		{
			name: "nested config meta info",
			app: func() *runtime.App {
				foo := &dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:  mustUrl("file:///foo/foo.json"),
						Time: mustTime("2023-12-27T13:01:30+00:00"),
					},
					Raw: []byte(`{"foo": "bar"}`),
				}
				dynamic.Wrap(dynamic.ConfigInfo{
					Url:      mustUrl("https://git.bar?file=/foo/foo.json&ref=main"),
					Time:     mustTime("2023-12-27T13:01:30+00:00"),
					Provider: "git",
				}, foo)
				return newAppWith(foo)
			},
			requestUrl: "http://foo.api/api/configs/61373430-3061-3131-6663-326332386638",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"id":"61373430-3061-3131-6663-326332386638","url":"https://git.bar?file=/foo/foo.json&ref=main","provider":"git","time":"2023-12-27T13:01:30Z"}`),
			},
		},
		{
			name: "nested config data",
			app: func() *runtime.App {
				foo := &dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:  mustUrl("file:///foo/foo.json"),
						Time: mustTime("2023-12-27T13:01:30+00:00"),
					},
					Raw: []byte(`{"foo": "bar"}`),
				}
				dynamic.Wrap(dynamic.ConfigInfo{
					Url:      mustUrl("https://git.bar?file=/foo/foo.json&ref=main"),
					Time:     mustTime("2023-12-27T13:01:30+00:00"),
					Provider: "git",
				}, foo)
				return newAppWith(foo)
			},
			requestUrl: "http://foo.api/api/configs/61373430-3061-3131-6663-326332386638/data",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"foo": "bar"}`),
			},
		},
		{
			name: "request ref file",
			app: func() *runtime.App {
				bar := &dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/bar.yaml"),
						Time:     mustTime("2023-12-27T13:01:30+00:00"),
						Provider: "file",
					},
					Raw: nil,
				}

				foo := &dynamic.Config{
					Info: dynamic.ConfigInfo{
						Url:      mustUrl("https://foo.bar/foo.yaml"),
						Time:     mustTime("2023-12-27T13:01:30+00:00"),
						Provider: "file",
					},
					Raw: nil,
				}
				dynamic.AddRef(foo, bar)

				return newAppWith(foo)
			},
			requestUrl: "http://foo.api/api/configs/66643630-6636-6536-6634-303165316161",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasBody(`{"id":"66643630-6636-6536-6634-303165316161","url":"https://foo.bar/bar.yaml","provider":"file","time":"2023-12-27T13:01:30Z"}`),
			},
		},
		{
			name: "file with an error in the list",
			app: func() *runtime.App {
				c := newUsedFile("https://foo.bar/foo.yaml", "old")
				// a specification keeps the data of its last good version
				c.SetData(&openapi.Config{})
				load := c.BeginLoad()
				load.Failed("could not find expected ':'", 17)
				return newAppWith(c)
			},
			requestUrl: "http://foo.api/api/configs",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasBody(`[{"id":"37636430-3165-3037-3435-376637313065","url":"https://foo.bar/foo.yaml","provider":"file","time":"2023-12-27T13:01:30Z","error":{"message":"could not find expected ':'","line":17,"activeSince":"2023-12-27T13:01:30Z"}}]`),
			},
		},
		{
			name: "file that was never loaded has no activeSince and an unknown line is omitted",
			app: func() *runtime.App {
				c := newFailedFile("https://foo.bar/foo.yaml", "openapi: [", "TEST ERROR", 0)
				return newAppWith(c)
			},
			requestUrl: "http://foo.api/api/configs/37636430-3165-3037-3435-376637313065",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasBody(`{"id":"37636430-3165-3037-3435-376637313065","url":"https://foo.bar/foo.yaml","provider":"file","time":"2023-12-27T13:01:30Z","error":{"message":"TEST ERROR"}}`),
			},
		},
		{
			name: "failed script has no activeSince",
			app: func() *runtime.App {
				c := newUsedFile("https://foo.bar/foo.js", "throw")
				c.BeginLoad().ScriptFailed("Error: boom", 1)
				return newAppWith(c)
			},
			requestUrl: "http://foo.api/api/configs/31303837-3366-3639-6134-613931336464",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.BodyContains(`"error":{"message":"Error: boom","line":1}}`),
			},
		},
		{
			name: "data of a file with an error",
			app: func() *runtime.App {
				c := newFailedFile("https://foo.bar/foo.json", `{"foo": "bar"}`, "TEST ERROR", 1)
				return newAppWith(c)
			},
			requestUrl: "http://foo.api/api/configs/66336362-6262-3166-3961-373733323634/data",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Etag", etag),
				try.HasHeader("Last-Modified", "Wed, 27 Dec 2023 13:01:30 GMT"),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"foo": "bar"}`),
			},
		},
		{
			name: "data is the content of the newest load that has ended",
			app: func() *runtime.App {
				c := newUsedFile("https://foo.bar/foo.json", `{"foo": "bar"}`)
				app := newAppWith(c)
				// the watcher writes the next version before it is loaded
				c.Raw = []byte("next")
				c.Info.Update([]byte("next"))
				return app
			},
			requestUrl: "http://foo.api/api/configs/66336362-6262-3166-3961-373733323634/data",
			test: []try.ResponseCondition{
				try.HasHeader("Etag", etag),
				try.HasHeader("Last-Modified", "Wed, 27 Dec 2023 13:01:30 GMT"),
				try.HasBody(`{"foo": "bar"}`),
			},
		},
		{
			name: "file that isn't used is not listed",
			app: func() *runtime.App {
				c := newUsedFile("https://foo.bar/foo.yaml", "")
				unused := &dynamic.Config{Info: dynamic.ConfigInfo{Url: mustUrl("https://foo.bar/README.md")}}
				unused.PublishContent()
				return newAppWith(c, unused)
			},
			requestUrl: "http://foo.api/api/configs/63306331-3863-3238-6138-633138353866",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusNotFound),
			},
		},
		{
			name: "data of a file that isn't used",
			app: func() *runtime.App {
				unused := &dynamic.Config{Info: dynamic.ConfigInfo{Url: mustUrl("https://foo.bar/README.md")}}
				unused.PublishContent()
				return newAppWith(unused)
			},
			requestUrl: "http://foo.api/api/configs/63306331-3863-3238-6138-633138353866/data",
			test: []try.ResponseCondition{
				try.HasStatusCode(http.StatusNotFound),
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(tc.app(), static.Api{})

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				tc.headers,
				"",
				h,
				tc.test...)
		})
	}
}
