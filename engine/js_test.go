package engine_test

import (
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"mokapi/js/require"
	"mokapi/runtime"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

func TestJsScriptEngine(t *testing.T) {
	logrus.SetOutput(io.Discard)

	t.Parallel()
	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("valid.js", "export default function(){}"))
		r.NoError(t, err)
		r.Equal(t, 0, e.Scripts(), "no events and jobs, script should be closed")
	})
	t.Run("blank", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("blank.js", ""))
		r.NoError(t, err)
		r.Equal(t, 0, e.Scripts(), "no events and jobs, script should be closed")
	})
	t.Run("typescript", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("typescript.ts", "const msg: string = 'Hello World';"))
		r.NoError(t, err)
		r.Equal(t, 0, e.Scripts(), "no events and jobs, script should be closed")
	})
	t.Run("async default function", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("async.js", "import { every } from 'mokapi'; export default async function(){ setTimeout(() => { every('1m', function() {}) }, 500)}"))
		r.NoError(t, err)
		r.Equal(t, 1, e.Scripts())
		e.Close()
	})
	t.Run("script from GIT provider", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		cfgEvent := newScript("https://foo.bar?file=test.js&ref=develop", `import { on } from 'mokapi';export default function() { on('http', function() {})}`)
		cfgEvent.Config.Info.Provider = "git"
		err := e.AddScript(cfgEvent)
		r.NoError(t, err)
		r.Equal(t, 1, e.Scripts())
		e.Close()
	})
	t.Run("example from Mokapi as proxy article", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("proxy.ts", `
import { on } from 'mokapi';
import { fetch } from 'mokapi/http';

export default async function () {
    on('http', async (request, response) => {
        const url = getForwardUrl(request)
        if (!url) {
            response.statusCode = 500;
            response.body = 'failed to forward request';
        } else {
            try {
                const res = await fetch(url, {
                    method: request.method,
                    body: request.body,
                    headers: request.header,
                    timeout: '30s'
                });
                response.statusCode = res.statusCode;
                response.headers = res.headers
                switch (res.headers['Content-Type'][0]) {
                    case 'application/json':
                        // mokapi validates the data
                        response.data = res.json();
                    default:
                        // mokapi skips validation
                        response.body = res.body;
                }
            } catch (e) {
                response.statusCode = 500;
                response.body = e.toString();
            }
        }
    });

    function getForwardUrl(request: HttpRequest): string | undefined {
        switch (request.api) {
            case 'backend-1': {
                const url = {host: 'https://backend1.example.com', ...request.url}
                return url.toString();
            }
            case 'backend-2': {
                const url = {host: 'https://backend1.example.com', ...request.url}
                return url.toString();
            }
            default:
                return undefined;
        }
    }
}
`))
		r.NoError(t, err)
		e.Close()
	})
}

func TestJsEvery(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "job is registered",
			test: func(t *testing.T) {
				registered := false
				scheduler := &enginetest.Scheduler{
					EveryFunc: func(every string, handler func(), opt common.JobOptions) (engine.Job, error) {
						registered = true
						r.Equal(t, "1m", every)
						return nil, nil
					},
				}
				e := enginetest.NewEngine(engine.WithScheduler(scheduler))
				err := e.AddScript(newScript("test.js", `
					import mokapi from 'mokapi'
					export default function() {
						mokapi.every('1m', function() {});
					}
				`))
				r.NoError(t, err)
				r.Equal(t, 1, e.Scripts(), "script length not 1")
				r.True(t, registered)
			},
		},
		{
			name: "job runs immediately",
			test: func(t *testing.T) {
				registered := false
				scheduler := &enginetest.Scheduler{
					EveryFunc: func(every string, handler func(), opt common.JobOptions) (engine.Job, error) {
						registered = true
						r.Equal(t, false, opt.SkipImmediateFirstRun)
						return nil, nil
					},
				}
				e := enginetest.NewEngine(engine.WithScheduler(scheduler))
				err := e.AddScript(newScript("test.js", `
					import mokapi from 'mokapi'
					export default function() {
						mokapi.every('1h', function() {});
					}
				`))
				r.NoError(t, err)
				r.True(t, registered)
			},
		},
		{
			name: "job runs only 2 times",
			test: func(t *testing.T) {
				registered := false
				scheduler := &enginetest.Scheduler{
					EveryFunc: func(every string, handler func(), opt common.JobOptions) (engine.Job, error) {
						registered = true
						r.Equal(t, 2, opt.Times)
						return nil, nil
					},
				}
				e := enginetest.NewEngine(engine.WithScheduler(scheduler))
				err := e.AddScript(newScript("test.js", `
					import mokapi from 'mokapi'
					export default function() {
						mokapi.every('100ms', function() {}, { times: 2 });
					}
				`))
				r.NoError(t, err)
				r.True(t, registered)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

func TestJsOn(t *testing.T) {
	t.Parallel()
	t.Run("noEvent", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {}
		`))
		r.NoError(t, err)
		r.Equal(t, 0, e.Scripts(), "script length not 1")
	})
	t.Run("withoutSummary", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', function() {
					return false
				});
			}
		`))
		r.NoError(t, err)
		r.Equal(t, 1, e.Scripts(), "script length not 1")

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 0, "summary length not 0")
	})
	t.Run("simple", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', function(request, response) {
				}, { track: true });
			}
		`))
		r.NoError(t, err)
		r.Equal(t, 1, e.Scripts(), "script length not 1")

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		summary := summaries[0]
		// tags
		r.Equal(t, "test.js", summary.Tags["name"], "tag name not correct")
		r.Equal(t, "http", summary.Tags["event"], "tag event not correct")
	})
	t.Run("duration", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on, sleep } from 'mokapi'
			export default function() {
				on('http', function() {
					sleep(1000);
				}, { track: true });
			}
		`))
		r.NoError(t, err)

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		summary := summaries[0]
		r.GreaterOrEqual(t, summary.Duration, int64(1000), "sleep")
	})
	t.Run("duration as string", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on, sleep } from 'mokapi'
			export default function() {
				on('http', function() {
					sleep('1s');
				}, { track: true });
			}
		`))
		r.NoError(t, err)

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		summary := summaries[0]
		r.GreaterOrEqual(t, summary.Duration, int64(1000), "sleep")
	})
	t.Run("tag name", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', function() {}, {tags: {'name': 'foobar'}, track: true });
			}
		`))
		r.NoError(t, err)

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		r.Equal(t, "foobar", summaries[0].Tags["name"], "tag name not correct")
	})
	t.Run("custom tag", func(t *testing.T) {
		t.Parallel()
		e := enginetest.NewEngine()
		err := e.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {
				on('http', function() {}, {tags: {'foo': 'bar'}, track: true });
			}
		`))
		r.NoError(t, err)

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		r.Equal(t, "bar", summaries[0].Tags["foo"], "tag name not correct")
	})
	t.Run("parameter", func(t *testing.T) {
		t.Parallel()

		var msg string
		logger := &enginetest.Logger{
			InfoFunc: func(args ...interface{}) {
				msg = fmt.Sprintf("%v", args[0])
			},
		}

		e := enginetest.NewEngine(engine.WithLogger(logger))
		err := e.AddScript(newScript("test.js", `
			import { on } from 'mokapi'
			export default function() {
				on(
					'http', 
					function(p) {
						console.log(p.method);
					}
				);
			}
		`))
		r.NoError(t, err)

		e.EmitHttp("", &common.HttpEventRequest{Method: http.MethodGet}, &common.HttpEventResponse{})

		r.Equal(t, http.MethodGet, msg)
	})
}

func TestJsOpen(t *testing.T) {
	t.Parallel()
	t.Run("fileExists", func(t *testing.T) {
		t.Parallel()
		var msg string
		logger := &enginetest.Logger{
			InfoFunc: func(args ...interface{}) {
				msg = fmt.Sprintf("%v", args[0])
			},
		}

		reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
			return &dynamic.Config{Raw: []byte("foobar")}, nil
		})

		e := enginetest.NewEngine(engine.WithLogger(logger), engine.WithReader(reader))
		err := e.AddScript(newScript("./test.js", `
			let file = open('test.txt');
			console.log(file);
			export default function() {}
		`))
		r.NoError(t, err)
		r.Equal(t, "foobar", msg)
	})
	t.Run("fileNotExists", func(t *testing.T) {
		t.Parallel()

		reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
			return nil, fmt.Errorf("file not found")
		})

		e := enginetest.NewEngine(engine.WithReader(reader))
		err := e.AddScript(newScript("./test.js", `
			let file = open('test.txt');
			export default function() {}
		`))
		r.True(t, strings.HasPrefix(err.Error(), "GoError: file not found"), "file not found")
	})
	t.Run("require nested with change file", func(t *testing.T) {
		t.Parallel()
		foo := `const { bar } = require('bar'); export let foo = bar`
		bar := `export let bar = 'bar'; export let xy = 'xy'`
		var barFile *dynamic.Config

		reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
			cfg := &dynamic.Config{Info: dynamic.ConfigInfo{Url: u}}
			switch s := cfg.Info.Url.String(); {
			case strings.HasSuffix(s, "foo.js"):
				cfg.Raw = []byte(foo)
				return cfg, nil
			case strings.HasSuffix(s, "bar.js"):
				barFile = cfg
				cfg.Raw = []byte(bar)
				return cfg, nil
			}
			return nil, fmt.Errorf("file not found")
		})

		e := enginetest.NewEngine(engine.WithReader(reader), engine.WithScriptLoader(
			engine.ScriptLoaderFunc(func(file *dynamic.Config, host common.Host) (common.Script, error) {
				registry, err := require.NewRegistry(nil)
				r.NoError(t, err)
				js.RegisterNativeModules(registry)

				return jstest.New(js.WithFile(file), js.WithHost(host), js.WithRegistry(registry))
			}),
		))
		s := newScript("./test.js", `
			import { foo } from 'foo'
			import { on } from 'mokapi'
			export default function() {
				on('http', function() { }, { tags: { name: foo }, track: true });
			}
		`)
		s.Config.Listeners.Add("", func(config dynamic.ConfigEvent) {
			err := e.AddScript(config)
			r.NoError(t, err)
		})
		err := e.AddScript(s)
		r.NoError(t, err)

		summaries := e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		summary := summaries[0]
		r.Equal(t, "bar", summary.Tags["name"])

		bar = `export let bar = 'foobar'`
		barFile.Info.Checksum = []byte("foobar")
		barFile.Listeners.Invoke(dynamic.ConfigEvent{Config: barFile})

		summaries = e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

		r.Len(t, summaries, 1, "summary length not 1")
		summary = summaries[0]
		r.Equal(t, "foobar", summary.Tags["name"])
	})
}

func newScript(path, src string) dynamic.ConfigEvent {
	return dynamic.ConfigEvent{Config: dynamictest.NewConfig(src, dynamictest.WithInfo(dynamic.ConfigInfo{Url: mustParse(path)}), dynamictest.WithRaw([]byte(src)))}
}

func mustParse(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// A script that opens a file with an error references it, the fix of the file runs the script again.
func TestJsScriptEngine_OpenFileWithError(t *testing.T) {
	broken := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///broken.yaml"))}
	e := enginetest.NewEngine(engine.WithReader(dynamictest.ReaderFunc(func(*url.URL, any) (*dynamic.Config, error) {
		return broken, fmt.Errorf("TEST ERROR")
	})))
	script := newScript("script.js", "export default function() { try { open('broken.yaml') } catch {} }")

	r.NoError(t, e.AddScript(script))

	r.Equal(t, []*dynamic.Config{broken}, script.Config.Refs.List(false))
}

// A run ends after the event of its file, the engine tells the App what the run found out.
func TestJsScriptEngine_ReportsRunToApp(t *testing.T) {
	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%v", parallel), func(t *testing.T) {
			app := runtime.New(&static.Config{}, &dynamictest.Reader{})
			opts := []engine.Options{engine.WithApp(app)}
			if parallel {
				opts = append(opts, engine.WithParallel())
			}
			e := enginetest.NewEngine(opts...)
			defer e.Close()
			script := newScript("test.js", "export default function() {}")
			script.Config.PublishContent()

			r.NoError(t, e.AddScript(script))

			// a script without handlers is closed by its run, which Close must not overlap
			r.Eventually(t, func() bool { return len(app.Configs()) == 1 && e.Scripts() == 0 }, 2*time.Second, time.Millisecond)
		})
	}
}
