package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"mokapi/api"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	kafka "mokapi/providers/asyncapi3/kafka/store"
	mqtt "mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/providers/directory"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/try"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHandler_Events(t *testing.T) {

	newHttpEvent := func(t *testing.T, r *http.Request, traits events.Traits, sm *events.StoreManager) events.Event {
		ctx, err := openapi.NewLogEventContext(r, false, traits)
		require.NoError(t, err)
		l, _ := openapi.LogEventFromContext(ctx)
		err = sm.Push(l, traits)
		require.NoError(t, err)
		evts := sm.GetEvents(traits)
		// events are LIFO
		return evts[0]
	}

	// pushLog stores an HTTP log; a nil response stands for a failed webhook call
	pushLog := func(t *testing.T, sm *events.StoreManager, traits events.Traits, l *openapi.HttpLog) {
		sm.SetStore(5, traits)
		require.NoError(t, sm.Push(l, traits))
	}
	respondWith := func(method, url, contentType string, open bool) *openapi.HttpLog {
		return &openapi.HttpLog{
			Request:  &openapi.HttpRequestLog{Method: method, Url: url},
			Response: &openapi.HttpResponseLog{StatusCode: 200, Headers: map[string]string{"Content-Type": contentType}},
			Open:     open,
		}
	}
	// streamLogs pushes streams of each kind, a JSON response and a webhook call without response
	streamLogs := func(t *testing.T, sm *events.StoreManager) {
		traits := openapi.NewRequestTraits()
		pushLog(t, sm, traits, respondWith(http.MethodGet, "http://localhost/sse", "text/event-stream", false))
		pushLog(t, sm, traits, respondWith(http.MethodGet, "http://localhost/sse-charset", "text/event-stream; charset=utf-8", false))
		pushLog(t, sm, traits, respondWith(http.MethodGet, "http://localhost/feed", "text/event-stream", true))
		pushLog(t, sm, traits, respondWith(http.MethodPost, "http://localhost/ndjson", "application/x-ndjson", false))
		pushLog(t, sm, traits, respondWith(http.MethodGet, "http://localhost/json", "application/json", false))
		hook := openapi.NewRequestTraits().With("webhook", "a")
		pushLog(t, sm, hook, &openapi.HttpLog{
			Request: &openapi.HttpRequestLog{Method: http.MethodPost, Url: "http://receiver/a"},
			Error:   "connection refused",
		})
	}
	// pushCalls stores one HTTP call per entry, so a test can tell which filter conditions were applied
	pushCalls := func(t *testing.T, sm *events.StoreManager, calls ...*openapi.HttpLog) {
		traits := openapi.NewRequestTraits()
		for _, c := range calls {
			pushLog(t, sm, traits, c)
		}
	}
	call := func(method, url string, status int, clientIP string, headers map[string]string) *openapi.HttpLog {
		return &openapi.HttpLog{
			Request:  &openapi.HttpRequestLog{Method: method, Url: url},
			Response: &openapi.HttpResponseLog{StatusCode: status, Headers: headers},
			ClientIP: clientIP,
		}
	}
	callWithRequestHeaders := func(url string, headers ...openapi.HttpParameter) *openapi.HttpLog {
		return &openapi.HttpLog{
			Request:  &openapi.HttpRequestLog{Method: http.MethodGet, Url: url, Parameters: headers},
			Response: &openapi.HttpResponseLog{StatusCode: 200},
		}
	}
	requestHeader := func(name, value string) openapi.HttpParameter {
		return openapi.HttpParameter{Name: name, Type: "header", Raw: &value}
	}
	assertUrls := func(t *testing.T, h http.Handler, query string, expected ...string) {
		try.Handler(t,
			http.MethodGet,
			"http://foo.api/api/events?traits[namespace]=http&"+query,
			nil,
			"",
			h,
			try.HasStatusCode(200),
			try.AssertBody(func(t *testing.T, body string) {
				var data api.EventPage
				require.NoError(t, json.Unmarshal([]byte(body), &data))
				var urls []string
				for _, item := range data.Items {
					urls = append(urls, item.Data.(map[string]any)["request"].(map[string]any)["url"].(string))
				}
				require.ElementsMatch(t, expected, urls)
				require.Equal(t, len(expected), data.Total)
			}),
		)
	}

	// pushApiCalls stores one HTTP call per API, its URL is http://localhost/<index of the API>
	pushApiCalls := func(t *testing.T, sm *events.StoreManager, apis ...string) {
		for i, api := range apis {
			traits := openapi.NewRequestTraits().WithName(api)
			pushLog(t, sm, traits, call(http.MethodGet, fmt.Sprintf("http://localhost/%v", i), 200, "", nil))
		}
	}

	// pushStatusCalls stores one HTTP call per status code, its URL ends with the status code
	pushStatusCalls := func(t *testing.T, sm *events.StoreManager) {
		for _, status := range []int{200, 201, 404, 500} {
			pushCalls(t, sm, call(http.MethodGet, fmt.Sprintf("http://localhost/%v", status), status, "", nil))
		}
	}
	// pushClientCalls stores one HTTP call per client IP, its URL ends with the address
	pushClientCalls := func(t *testing.T, sm *events.StoreManager) {
		for _, ip := range []string{"10.0.0.1", "10.0.0.2", "192.168.0.1"} {
			pushCalls(t, sm, call(http.MethodGet, "http://localhost/"+ip, 200, ip, nil))
		}
	}

	testcases := []struct {
		name string
		fn   func(t *testing.T, h http.Handler, sm *events.StoreManager)
	}{
		{
			name: "empty http events",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?namespace=http",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"items":[],"page":1,"size":25,"total":0}`))
			},
		},
		{
			name: "paging",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("http"))
				var ids []string
				for i := 1; i <= 5; i++ {
					r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://localhost/foo%v", i), nil)
					evt := newHttpEvent(t, r, openapi.NewRequestTraits(), sm)
					ids = append(ids, evt.Id)
				}

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&page=2&size=2",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Equal(t, 2, data.Page)
						require.Equal(t, 2, data.Size)
						require.Equal(t, 5, data.Total)
						require.Len(t, data.Items, 2)
						// ids are FIFO, events are LIFO
						require.Equal(t, ids[2], data.Items[0].Id)
						require.Equal(t, ids[1], data.Items[1].Id)

						require.Contains(t, data.Items[0].Data, "request")
						require.Contains(t, data.Items[0].Data, "response")

						require.Contains(t, data.Items[1].Data, "request")
						require.Contains(t, data.Items[1].Data, "response")
					}),
				)
			},
		},
		{
			name: "order applies to every query",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("http"))
				var ids []string
				for i := 1; i <= 5; i++ {
					r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://localhost/foo%v", i), nil)
					evt := newHttpEvent(t, r, openapi.NewRequestTraits(), sm)
					ids = append(ids, evt.Id)
				}

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&order=oldest&page=2&size=2",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Equal(t, 5, data.Total)
						require.Len(t, data.Items, 2)
						require.Equal(t, ids[2], data.Items[0].Id)
						require.Equal(t, ids[3], data.Items[1].Id)
					}),
				)
			},
		},
		{
			name: "invalid order",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				for _, order := range []string{"latest", "Oldest"} {
					try.Handler(t,
						http.MethodGet,
						"http://foo.api/api/events?order="+order,
						nil,
						"",
						h,
						try.HasStatusCode(400),
						try.HasBody(`{"message":"invalid query parameter 'order'"}`))
				}
			},
		},
		{
			name: "filter http events",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("http"))
				sm.SetStore(1, events.NewTraits().WithNamespace("kafka"))

				err := sm.Push(&eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("http"))
				require.NoError(t, err)
				err = sm.Push(&eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)

				evt := sm.GetEvents(events.NewTraits().WithNamespace("http"))[0]
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data["items"], 1)
						require.Equal(t, []any{
							map[string]any{
								"id":     evt.Id,
								"traits": map[string]any{"namespace": "http"},
								"time":   evt.Time.Format(time.RFC3339Nano),
								"data": map[string]any{
									"name": "foo",
									"api":  "",
								},
							},
						}, data["items"])
					}),
				)
			},
		},
		{
			name: "filter http method",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r1 := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				r2 := httptest.NewRequest(http.MethodPost, "http://localhost/foo", nil)
				evt1 := newHttpEvent(t, r1, openapi.NewRequestTraits(), sm)
				newHttpEvent(t, r2, openapi.NewRequestTraits(), sm)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[method]=GET",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)

						require.Equal(t, evt1.Id, data.Items[0].Id)
						require.Equal(t, events.Traits{"namespace": "http", "type": "request"}, data.Items[0].Traits)
						try.VerifySubset(t,
							data.Items[0].Data,
							map[string]any{
								"request":  map[string]any{"url": "http://localhost/foo"},
								"response": map[string]any{"statusCode": float64(0)},
								"duration": float64(0),
							},
						)
					}),
				)
			},
		},
		{
			name: "filter http methods",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r1 := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				r2 := httptest.NewRequest(http.MethodPost, "http://localhost/foo", nil)
				evt1 := newHttpEvent(t, r1, openapi.NewRequestTraits(), sm)
				evt2 := newHttpEvent(t, r2, openapi.NewRequestTraits(), sm)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[method]=GET,POST",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 2)

						require.Equal(t, evt2.Id, data.Items[0].Id)
						require.Equal(t, events.Traits{"namespace": "http", "type": "request"}, data.Items[0].Traits)
						try.VerifySubset(t, data.Items[0].Data, map[string]any{
							"request": map[string]any{"method": http.MethodPost},
						})

						require.Equal(t, evt1.Id, data.Items[1].Id)
						require.Equal(t, events.Traits{"namespace": "http", "type": "request"}, data.Items[1].Traits)
						try.VerifySubset(t, data.Items[1].Data, map[string]any{
							"request": map[string]any{"method": http.MethodGet},
						})
					}),
				)
			},
		},
		{
			name: "filter http url",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r1 := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				r2 := httptest.NewRequest(http.MethodPost, "http://localhost/bar", nil)
				newHttpEvent(t, r1, openapi.NewRequestTraits(), sm)
				evt2 := newHttpEvent(t, r2, openapi.NewRequestTraits(), sm)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[url]=bar",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)

						require.Equal(t, evt2.Id, data.Items[0].Id)
						require.Equal(t, events.Traits{"namespace": "http", "type": "request"}, data.Items[0].Traits)
						try.VerifySubset(t, data.Items[0].Data, map[string]any{
							"request": map[string]any{"url": "http://localhost/bar"},
						})
					}),
				)
			},
		},
		{
			name: "filter http request header",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r1 := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				r2 := httptest.NewRequest(http.MethodPost, "http://localhost/bar", nil)
				newHttpEvent(t, r1, openapi.NewRequestTraits(), sm)
				evt2 := newHttpEvent(t, r2, openapi.NewRequestTraits(), sm)
				log := evt2.Data.(*openapi.HttpLog)
				log.Request.Parameters = append(log.Request.Parameters, openapi.HttpParameter{
					Name:  "role",
					Type:  "header",
					Value: "",
					Raw:   new("admin"),
				})

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[requestHeader]=role:admin",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)

						require.Equal(t, evt2.Id, data.Items[0].Id)
						require.Equal(t, events.Traits{"namespace": "http", "type": "request"}, data.Items[0].Traits)
						try.VerifySubset(t, data.Items[0].Data, map[string]any{
							"request": map[string]any{"url": "http://localhost/bar"},
						})
					}),
				)
			},
		},
		{
			name: "filter http request header by name only",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r1 := httptest.NewRequest(http.MethodGet, "http://localhost/without-header", nil)
				r2 := httptest.NewRequest(http.MethodGet, "http://localhost/with-header", nil)
				newHttpEvent(t, r1, openapi.NewRequestTraits(), sm)
				evt2 := newHttpEvent(t, r2, openapi.NewRequestTraits(), sm)
				log := evt2.Data.(*openapi.HttpLog)
				log.Request.Parameters = append(log.Request.Parameters, openapi.HttpParameter{
					Name: "X-Request-Id",
					Type: "header",
					Raw:  new("abc"),
				})

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[requestHeader]=X-Request-Id",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)
						require.Equal(t, evt2.Id, data.Items[0].Id)
					}),
				)
			},
		},
		{
			name: "filter http request header by name only matches parameter without raw value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				evt := newHttpEvent(t, r, openapi.NewRequestTraits(), sm)
				log := evt.Data.(*openapi.HttpLog)
				log.Request.Parameters = append(log.Request.Parameters, openapi.HttpParameter{
					Name: "X-Request-Id",
					Type: "header",
				})

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[requestHeader]=X-Request-Id",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)
						require.Equal(t, evt.Id, data.Items[0].Id)
					}),
				)
			},
		},
		{
			name: "filter http request header by name only combined with name and value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(3, events.NewTraits().WithNamespace("http"))

				newEvent := func(path string, headers ...openapi.HttpParameter) events.Event {
					r := httptest.NewRequest(http.MethodGet, "http://localhost/"+path, nil)
					evt := newHttpEvent(t, r, openapi.NewRequestTraits(), sm)
					log := evt.Data.(*openapi.HttpLog)
					log.Request.Parameters = append(log.Request.Parameters, headers...)
					return evt
				}
				newEvent("only-id", openapi.HttpParameter{Name: "X-Request-Id", Type: "header", Raw: new("abc")})
				newEvent("only-role", openapi.HttpParameter{Name: "role", Type: "header", Raw: new("admin")})
				both := newEvent("both",
					openapi.HttpParameter{Name: "X-Request-Id", Type: "header", Raw: new("abc")},
					openapi.HttpParameter{Name: "role", Type: "header", Raw: new("admin")})

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[requestHeader]=X-Request-Id&http[requestHeader]=role:admin",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)
						require.Equal(t, both.Id, data.Items[0].Id)
					}),
				)
			},
		},
		{
			name: "filter http status code",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				data := []struct {
					url    string
					method string
					status int
				}{
					{
						url:    "http://localhost/foo",
						method: http.MethodGet,
						status: 200,
					},
					{
						url:    "http://localhost/foo",
						method: http.MethodGet,
						status: 201,
					},
					{
						url:    "http://localhost/foo",
						method: http.MethodGet,
						status: 301,
					},
				}

				for _, d := range data {
					r := httptest.NewRequest(d.method, d.url, nil)
					evt := newHttpEvent(t, r, openapi.NewRequestTraits(), sm)
					log := evt.Data.(*openapi.HttpLog)
					log.Response.StatusCode = d.status
				}

				getStatusCode := func(index int, items []any) int {
					if index >= len(items) {
						return -1
					}
					m := items[index].(map[string]any)
					d := m["data"].(map[string]any)
					res := d["response"].(map[string]any)
					return int(res["statusCode"].(float64))
				}

				tests := []struct {
					url   string
					check try.ResponseCondition
				}{
					{
						url: "http://foo.api/api/events?traits[namespace]=http&http[statusCode]=200",
						check: try.AssertBody(func(t *testing.T, body string) {
							var data map[string]any
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							items := data["items"].([]any)
							require.Len(t, items, 1)
							require.Equal(t, 200, getStatusCode(0, items))
						}),
					},
					{
						url: "http://foo.api/api/events?traits[namespace]=http&http[statusCode]=200-201",
						check: try.AssertBody(func(t *testing.T, body string) {
							var data map[string]any
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							items := data["items"].([]any)
							require.Len(t, items, 2)
							require.Equal(t, 201, getStatusCode(0, items))
							require.Equal(t, 200, getStatusCode(1, items))
						}),
					},
					{
						url: "http://foo.api/api/events?traits[namespace]=http&http[statusCode]=2xx",
						check: try.AssertBody(func(t *testing.T, body string) {
							var data map[string]any
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							items := data["items"].([]any)
							require.Len(t, items, 2)
							require.Equal(t, 201, getStatusCode(0, items))
							require.Equal(t, 200, getStatusCode(1, items))
						}),
					},
					{
						url: "http://foo.api/api/events?traits[namespace]=http&http[statusCode]=!200-201",
						check: try.AssertBody(func(t *testing.T, body string) {
							var data map[string]any
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							items := data["items"].([]any)
							require.Len(t, items, 1)
							require.Equal(t, 301, getStatusCode(0, items))
						}),
					},
				}

				for _, d := range tests {
					try.Handler(t,
						http.MethodGet,
						d.url,
						nil,
						"",
						h,
						try.HasStatusCode(200),
						try.HasHeader("Content-Type", "application/json"),
						d.check,
					)
				}

			},
		},
		{
			name: "filter http response header",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				r1 := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				r2 := httptest.NewRequest(http.MethodPost, "http://localhost/bar", nil)
				newHttpEvent(t, r1, openapi.NewRequestTraits(), sm)
				evt2 := newHttpEvent(t, r2, openapi.NewRequestTraits(), sm)
				log := evt2.Data.(*openapi.HttpLog)
				log.Response.Headers = map[string]string{"role": "admin"}

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[responseHeader]=role:admin",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 1)

						require.Equal(t, evt2.Id, data.Items[0].Id)
						require.Equal(t, events.Traits{"namespace": "http", "type": "request"}, data.Items[0].Traits)
						try.VerifySubset(t, data.Items[0].Data, map[string]any{
							"request": map[string]any{"url": "http://localhost/bar"},
						})
					}),
				)
			},
		},
		{
			name: "filter clientIP",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits().WithNamespace("http"))

				data := []struct {
					url      string
					method   string
					clientIP string
				}{
					{
						url:      "http://localhost/foo1",
						method:   http.MethodGet,
						clientIP: "127.0.0.1",
					},
					{
						url:      "http://localhost/foo2",
						method:   http.MethodGet,
						clientIP: "127.0.0.1",
					},
					{
						url:      "http://localhost/foo3",
						method:   http.MethodGet,
						clientIP: "192.0.1.24",
					},
				}

				for _, d := range data {
					r := httptest.NewRequest(d.method, d.url, nil)
					evt := newHttpEvent(t, r, openapi.NewRequestTraits(), sm)
					log := evt.Data.(*openapi.HttpLog)
					log.ClientIP = d.clientIP
				}

				getUrl := func(index int, items []api.EventInfo) string {
					if index >= len(items) {
						return ""
					}
					d := items[index].Data.(map[string]any)
					req := d["request"].(map[string]any)
					return req["url"].(string)
				}

				tests := []struct {
					url   string
					check try.ResponseCondition
				}{
					{
						url: "http://foo.api/api/events?traits[namespace]=http&http[clientIP]=127.0.0.1",
						check: try.AssertBody(func(t *testing.T, body string) {
							var data api.EventPage
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							require.Len(t, data.Items, 2)
							require.Equal(t, "http://localhost/foo2", getUrl(0, data.Items))
							require.Equal(t, "http://localhost/foo1", getUrl(1, data.Items))
						}),
					},
					{
						url: "http://foo.api/api/events?traits[namespace]=http&http[clientIP]=192.0.1.1/24",
						check: try.AssertBody(func(t *testing.T, body string) {
							var data api.EventPage
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							require.Len(t, data.Items, 1)
							require.Equal(t, "http://localhost/foo3", getUrl(0, data.Items))
						}),
					},
				}

				for _, d := range tests {
					try.Handler(t,
						http.MethodGet,
						d.url,
						nil,
						"",
						h,
						try.HasStatusCode(200),
						try.HasHeader("Content-Type", "application/json"),
						d.check,
					)
				}

			},
		},
		{
			name: "filter http without webhook calls",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("http"))
				sm.SetStore(5, events.NewTraits().WithNamespace("http").With("webhook", "newPet"))
				var incomingIds []string
				for i := 1; i <= 3; i++ {
					evt := newHttpEvent(t, httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://localhost/pets%v", i), nil), events.NewTraits().WithNamespace("http").With("path", "/pets"), sm)
					incomingIds = append(incomingIds, evt.Id)
					newHttpEvent(t, httptest.NewRequest(http.MethodPost, "http://receiver/hooks", nil), events.NewTraits().WithNamespace("http").With("webhook", "newPet").With("method", "POST"), sm)
				}

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[webhook]=false&page=2&size=2",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Equal(t, 3, data.Total, "webhook calls are not counted")
						require.Len(t, data.Items, 1)
						require.Equal(t, incomingIds[0], data.Items[0].Id)
					}),
				)
			},
		},
		{
			name: "filter http webhook calls only",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("http"))
				sm.SetStore(5, events.NewTraits().WithNamespace("http").With("webhook", "newPet"))
				newHttpEvent(t, httptest.NewRequest(http.MethodGet, "http://localhost/pets", nil), events.NewTraits().WithNamespace("http").With("path", "/pets"), sm)
				newHttpEvent(t, httptest.NewRequest(http.MethodPost, "http://receiver/a", nil), events.NewTraits().WithNamespace("http").With("webhook", "newPet").With("method", "POST"), sm)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[webhook]=true",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Equal(t, 1, data.Total)
						require.Equal(t, "http://receiver/a", data.Items[0].Data.(map[string]any)["request"].(map[string]any)["url"])
					}),
				)
			},
		},
		{
			name: "webhook calls only by trait",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("http"))
				newHttpEvent(t, httptest.NewRequest(http.MethodGet, "http://localhost/pets", nil), events.NewTraits().WithNamespace("http").With("path", "/pets"), sm)
				newHttpEvent(t, httptest.NewRequest(http.MethodPost, "http://receiver/a", nil), events.NewTraits().WithNamespace("http").With("webhook", "a"), sm)
				newHttpEvent(t, httptest.NewRequest(http.MethodPost, "http://receiver/b", nil), events.NewTraits().WithNamespace("http").With("webhook", "b"), sm)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&traits[webhook]=a",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Equal(t, 1, data.Total)
						require.Equal(t, "http://receiver/a", data.Items[0].Data.(map[string]any)["request"].(map[string]any)["url"])
					}),
				)
			},
		},
		{
			name: "filter http without webhook calls combined with other filters",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("http"))
				newHttpEvent(t, httptest.NewRequest(http.MethodGet, "http://localhost/pets", nil), events.NewTraits().WithNamespace("http").With("path", "/pets"), sm)
				newHttpEvent(t, httptest.NewRequest(http.MethodPost, "http://localhost/pets", nil), events.NewTraits().WithNamespace("http").With("path", "/pets"), sm)
				newHttpEvent(t, httptest.NewRequest(http.MethodPost, "http://receiver/a", nil), events.NewTraits().WithNamespace("http").With("webhook", "a"), sm)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?traits[namespace]=http&http[webhook]=false&http[method]=POST",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Equal(t, 1, data.Total)
						require.Equal(t, "http://localhost/pets", data.Items[0].Data.(map[string]any)["request"].(map[string]any)["url"])
					}),
				)
			},
		},
		{
			name: "filter http streams only",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				streamLogs(t, sm)
				assertUrls(t, h, "http[stream]=true",
					"http://localhost/sse", "http://localhost/sse-charset", "http://localhost/feed", "http://localhost/ndjson")
			},
		},
		{
			name: "filter http without streams",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				streamLogs(t, sm)
				assertUrls(t, h, "http[stream]=false", "http://localhost/json", "http://receiver/a")
			},
		},
		{
			name: "http stream filter absent returns all",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				streamLogs(t, sm)
				assertUrls(t, h, "",
					"http://localhost/sse", "http://localhost/sse-charset", "http://localhost/feed", "http://localhost/ndjson",
					"http://localhost/json", "http://receiver/a")
			},
		},
		{
			name: "filter http streams combined with method",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				streamLogs(t, sm)
				assertUrls(t, h, "http[stream]=true&http[method]=POST", "http://localhost/ndjson")
			},
		},
		{
			name: "filter http streams combined with webhook",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				streamLogs(t, sm)
				assertUrls(t, h, "http[stream]=true&http[webhook]=true")
			},
		},
		{
			// every filter must apply, not only the one the map iteration happens to return
			name: "filter http method combined with status code",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/get-200", 200, "127.0.0.1", nil),
					call(http.MethodPost, "http://localhost/post-200", 200, "127.0.0.1", nil),
					call(http.MethodGet, "http://localhost/get-404", 404, "127.0.0.1", nil),
				)
				assertUrls(t, h, "http[method]=GET&http[statusCode]=200", "http://localhost/get-200")
			},
		},
		{
			name: "filter http status code combined with response header",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/both", 200, "127.0.0.1", map[string]string{"role": "admin"}),
					call(http.MethodGet, "http://localhost/status-only", 200, "127.0.0.1", map[string]string{"role": "user"}),
					call(http.MethodGet, "http://localhost/header-only", 500, "127.0.0.1", map[string]string{"role": "admin"}),
				)
				assertUrls(t, h, "http[statusCode]=200&http[responseHeader]=role:admin", "http://localhost/both")
			},
		},
		{
			name: "filter http client IP combined with method",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/both", 200, "127.0.0.1", nil),
					call(http.MethodPost, "http://localhost/ip-only", 200, "127.0.0.1", nil),
					call(http.MethodGet, "http://localhost/method-only", 200, "192.0.2.1", nil),
				)
				assertUrls(t, h, "http[clientIP]=127.0.0.1&http[method]=GET", "http://localhost/both")
			},
		},
		{
			name: "filter http url combined with response header",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/pets", 200, "127.0.0.1", map[string]string{"role": "admin"}),
					call(http.MethodGet, "http://localhost/orders", 200, "127.0.0.1", map[string]string{"role": "admin"}),
					call(http.MethodGet, "http://localhost/pets/1", 200, "127.0.0.1", map[string]string{"role": "user"}),
				)
				assertUrls(t, h, "http[url]=pets&http[responseHeader]=role:admin", "http://localhost/pets")
			},
		},
		{
			name: "filter http response header by name only",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/with-header", 200, "127.0.0.1", map[string]string{"role": "admin"}),
					call(http.MethodGet, "http://localhost/without-header", 200, "127.0.0.1", map[string]string{"foo": "bar"}),
				)
				assertUrls(t, h, "http[responseHeader]=role", "http://localhost/with-header")
			},
		},
		{
			name: "filter http request header matches the exact value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					callWithRequestHeaders("http://localhost/admin", requestHeader("role", "admin")),
					callWithRequestHeaders("http://localhost/user", requestHeader("role", "user")),
				)
				assertUrls(t, h, "http[requestHeader]=role:admin", "http://localhost/admin")
			},
		},
		{
			name: "filter http request header does not match part of the value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, callWithRequestHeaders("http://localhost/admin", requestHeader("role", "admin")))
				assertUrls(t, h, "http[requestHeader]=role:adm")
			},
		},
		{
			name: "filter http request header treats regex characters literally",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					callWithRequestHeaders("http://localhost/abc", requestHeader("x", "abc")),
					callWithRequestHeaders("http://localhost/dot", requestHeader("x", "a.c")),
				)
				assertUrls(t, h, "http[requestHeader]=x:a.c", "http://localhost/dot")
			},
		},
		{
			name: "filter http request header matches the name in a different case",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, callWithRequestHeaders("http://localhost/foo", requestHeader("Content-Type", "application/json")))
				assertUrls(t, h, "http[requestHeader]=content-type:application/json", "http://localhost/foo")
			},
		},
		{
			name: "filter http request header does not match the value in a different case",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, callWithRequestHeaders("http://localhost/foo", requestHeader("Authorization", "bearer")))
				assertUrls(t, h, "http[requestHeader]=Authorization:Bearer")
			},
		},
		{
			name: "filter http request header matches any repeated header",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					callWithRequestHeaders("http://localhost/repeated", requestHeader("Accept", "text/html"), requestHeader("Accept", "application/json")),
					callWithRequestHeaders("http://localhost/other", requestHeader("Accept", "text/html")),
				)
				assertUrls(t, h, "http[requestHeader]=Accept:application/json", "http://localhost/repeated")
			},
		},
		{
			name: "filter http request header matches a name only with an empty value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					callWithRequestHeaders("http://localhost/empty", requestHeader("X-Empty", "")),
					callWithRequestHeaders("http://localhost/without"),
				)
				assertUrls(t, h, "http[requestHeader]=X-Empty", "http://localhost/empty")
			},
		},
		{
			name: "filter http response header matches the exact value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/admin", 200, "127.0.0.1", map[string]string{"role": "admin"}),
					call(http.MethodGet, "http://localhost/user", 200, "127.0.0.1", map[string]string{"role": "user"}),
				)
				assertUrls(t, h, "http[responseHeader]=role:admin", "http://localhost/admin")
			},
		},
		{
			name: "filter http response header does not match part of the value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, call(http.MethodGet, "http://localhost/admin", 200, "127.0.0.1", map[string]string{"role": "admin"}))
				assertUrls(t, h, "http[responseHeader]=role:adm")
			},
		},
		{
			name: "filter http response header treats regex characters literally",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/abc", 200, "127.0.0.1", map[string]string{"x": "abc"}),
					call(http.MethodGet, "http://localhost/dot", 200, "127.0.0.1", map[string]string{"x": "a.c"}),
				)
				assertUrls(t, h, "http[responseHeader]=x:a.c", "http://localhost/dot")
			},
		},
		{
			name: "filter http response header matches the name in a different case",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, call(http.MethodGet, "http://localhost/foo", 200, "127.0.0.1", map[string]string{"Content-Type": "application/json"}))
				assertUrls(t, h, "http[responseHeader]=content-type:application/json", "http://localhost/foo")
			},
		},
		{
			name: "filter http response header does not match the value in a different case",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, call(http.MethodGet, "http://localhost/foo", 200, "127.0.0.1", map[string]string{"Authorization": "bearer"}))
				assertUrls(t, h, "http[responseHeader]=Authorization:Bearer")
			},
		},
		{
			name: "filter http response header matches a name only with an empty value",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/empty", 200, "127.0.0.1", map[string]string{"X-Empty": ""}),
					call(http.MethodGet, "http://localhost/without", 200, "127.0.0.1", map[string]string{"foo": "bar"}),
				)
				assertUrls(t, h, "http[responseHeader]=X-Empty", "http://localhost/empty")
			},
		},
		{
			name: "filter http response header with a trailing colon does not match a missing header",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, call(http.MethodGet, "http://localhost/without", 200, "127.0.0.1", map[string]string{"foo": "bar"}))
				assertUrls(t, h, "http[responseHeader]=X:")
			},
		},
		{
			name: "filter http client IP prefix skips calls without client IP",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/inside", 200, "10.0.0.5", nil),
					call(http.MethodGet, "http://localhost/outside", 200, "192.0.2.1", nil),
					call(http.MethodGet, "http://localhost/no-ip", 200, "", nil),
				)
				assertUrls(t, h, "http[clientIP]=10.0.0.0/24", "http://localhost/inside")
			},
		},
		{
			name: "filter http client IP negated prefix keeps calls without client IP",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/inside", 200, "10.0.0.5", nil),
					call(http.MethodGet, "http://localhost/outside", 200, "192.0.2.1", nil),
					call(http.MethodGet, "http://localhost/no-ip", 200, "", nil),
				)
				assertUrls(t, h, "http[clientIP]=!10.0.0.0/24", "http://localhost/outside", "http://localhost/no-ip")
			},
		},
		{
			name: "response filters skip webhook calls without response",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				traits := events.NewTraits().WithNamespace("http").With("webhook", "a")
				sm.SetStore(5, traits)
				err := sm.Push(&openapi.HttpLog{
					Request: &openapi.HttpRequestLog{Method: http.MethodPost, Url: "http://receiver/a"},
					Error:   "connection refused",
				}, traits)
				require.NoError(t, err)

				for _, filter := range []string{"http[statusCode]=200", "http[statusCode]=2xx", "http[responseHeader]=Foo:bar"} {
					try.Handler(t,
						http.MethodGet,
						"http://foo.api/api/events?traits[namespace]=http&traits[webhook]=a&"+filter,
						nil,
						"",
						h,
						try.HasStatusCode(200),
						try.AssertBody(func(t *testing.T, body string) {
							var data api.EventPage
							require.NoError(t, json.Unmarshal([]byte(body), &data))
							require.Equal(t, 0, data.Total, filter)
						}),
					)
				}
			},
		},
		{
			name: "filter by several API names returns the events of each of them",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushApiCalls(t, sm, "A", "B", "C")

				assertUrls(t, h, "traits[name]=A&traits[name]=B", "http://localhost/0", "http://localhost/1")
			},
		},
		{
			name: "filter by an API name containing a comma",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushApiCalls(t, sm, "Orders, Returns API", "Orders")

				assertUrls(t, h, "traits[name]=Orders%2C%20Returns%20API", "http://localhost/0")
			},
		},
		{
			name: "filter http url with a regex containing a comma",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					call(http.MethodGet, "http://localhost/items/12", 200, "", nil),
					call(http.MethodGet, "http://localhost/items/1234", 200, "", nil))

				// items/\d{1,3}$
				assertUrls(t, h, "http[url]=items%2F%5Cd%7B1%2C3%7D%24", "http://localhost/items/12")
			},
		},
		{
			name: "filter http request header with a value containing a comma",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm,
					callWithRequestHeaders("http://localhost/both", requestHeader("Accept", "text/html, application/json")),
					callWithRequestHeaders("http://localhost/html", requestHeader("Accept", "text/html")))

				assertUrls(t, h, "http[requestHeader]=Accept%3Atext%2Fhtml%2C%20application%2Fjson", "http://localhost/both")
			},
		},
		{
			name: "empty API name does not filter",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushApiCalls(t, sm, "A")

				assertUrls(t, h, "traits[name]=", "http://localhost/0")
			},
		},
		{
			name: "empty url filter does not filter",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushApiCalls(t, sm, "A")

				assertUrls(t, h, "http[url]=", "http://localhost/0")
			},
		},
		{
			name: "filter status code by a list matches one of the values",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushStatusCalls(t, sm)

				assertUrls(t, h, "http[statusCode]=200,404", "http://localhost/200", "http://localhost/404")
				assertUrls(t, h, "http[statusCode]=201,4xx", "http://localhost/201", "http://localhost/404")
			},
		},
		{
			name: "filter status code by a list with exclusions",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushStatusCalls(t, sm)

				assertUrls(t, h, "http[statusCode]=2xx,!201", "http://localhost/200")
				assertUrls(t, h, "http[statusCode]=!200,!404", "http://localhost/201", "http://localhost/500")
			},
		},
		{
			name: "filter clientIP by a list matches one of the addresses",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushClientCalls(t, sm)

				assertUrls(t, h, "http[clientIP]=10.0.0.1,192.168.0.1", "http://localhost/10.0.0.1", "http://localhost/192.168.0.1")
				assertUrls(t, h, "http[clientIP]=10.0.0.0/24,192.168.0.1", "http://localhost/10.0.0.1", "http://localhost/10.0.0.2", "http://localhost/192.168.0.1")
			},
		},
		{
			name: "filter clientIP by a list with exclusions",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushClientCalls(t, sm)

				assertUrls(t, h, "http[clientIP]=10.0.0.0/24,!10.0.0.2", "http://localhost/10.0.0.1")
				assertUrls(t, h, "http[clientIP]=!10.0.0.1,!192.168.0.1", "http://localhost/10.0.0.2")
			},
		},
		{
			name: "filter by several API names pages the events of all of them",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushApiCalls(t, sm, "A", "B", "C", "A", "B")

				page := func(query string) ([]string, int) {
					var data api.EventPage
					try.Handler(t, http.MethodGet, "http://foo.api/api/events?traits[name]=A&traits[name]=B&"+query, nil, "", h,
						try.HasStatusCode(200),
						try.AssertBody(func(t *testing.T, body string) {
							require.NoError(t, json.Unmarshal([]byte(body), &data))
						}))
					var urls []string
					for _, item := range data.Items {
						urls = append(urls, item.Data.(map[string]any)["request"].(map[string]any)["url"].(string))
					}
					return urls, data.Total
				}

				urls, total := page("size=2&page=2&order=oldest")
				require.Equal(t, []string{"http://localhost/3", "http://localhost/4"}, urls)
				require.Equal(t, 4, total)

				urls, total = page("size=3")
				require.Equal(t, []string{"http://localhost/4", "http://localhost/3", "http://localhost/1"}, urls)
				require.Equal(t, 4, total)
			},
		},
		{
			name: "several API names combined with another trait",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				for _, c := range []struct{ api, path string }{{"A", "/pets"}, {"A", "/users"}, {"B", "/pets"}, {"C", "/pets"}} {
					traits := openapi.NewRequestTraits().WithName(c.api).With("path", c.path)
					pushLog(t, sm, traits, call(http.MethodGet, "http://localhost/"+c.api+c.path, 200, "", nil))
				}

				assertUrls(t, h, "traits[name]=A&traits[name]=B&traits[path]=/pets", "http://localhost/A/pets", "http://localhost/B/pets")
			},
		},
		{
			name: "several API names combined with failed",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				for _, api := range []string{"A", "B", "C"} {
					traits := openapi.NewRequestTraits().WithName(api)
					pushLog(t, sm, traits, call(http.MethodGet, "http://localhost/"+api+"/ok", 200, "", nil))
					require.NoError(t, sm.Push(&openapi.HttpLog{
						Request: &openapi.HttpRequestLog{Method: http.MethodGet, Url: "http://localhost/" + api + "/failed"},
						Error:   "connection refused",
					}, traits))
				}

				assertUrls(t, h, "traits[name]=A&traits[name]=B&failed=true", "http://localhost/A/failed", "http://localhost/B/failed")
			},
		},
		{
			name: "empty method filter does not filter",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushApiCalls(t, sm, "A")

				assertUrls(t, h, "http[method]=", "http://localhost/0")
			},
		},
		{
			name: "empty header filter does not filter",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				pushCalls(t, sm, callWithRequestHeaders("http://localhost/a"))

				assertUrls(t, h, "http[requestHeader]=", "http://localhost/a")
			},
		},
		{
			name: "invalid status code and client IP entries are rejected",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				for query, message := range map[string]string{
					"http[statusCode]=200,!abc": "invalid value in '!abc'",
					"http[statusCode]=a-299":    "invalid min value in 'a-299'",
					"http[statusCode]=200-b":    "invalid max value in '200-b'",
					"http[clientIP]=!10.0.0/8":  "invalid prefix in '!10.0.0/8'",
				} {
					try.Handler(t, http.MethodGet, "http://foo.api/api/events?"+query, nil, "", h,
						try.HasStatusCode(400),
						try.BodyContains(message))
				}
			},
		},
		{
			name: "get specific event",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("http"))
				err := sm.Push(&eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("http"))
				require.NoError(t, err)

				evt := sm.GetEvents(events.NewTraits())[0]
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/"+evt.Id,
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(fmt.Sprintf(`{"id":"%v","traits":{"namespace":"http"},"time":"%v","data":{"name":"foo","api":""}}`,
						evt.Id,
						evt.Time.Format(time.RFC3339Nano))))
			},
		},
		{
			name: "get http event with header parameter as string",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("http"))

				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("foo", "bar")

				params := &openapi.RequestParameters{Header: map[string]openapi.RequestParameterValue{}}
				v := "bar"
				params.Header["Foo"] = openapi.RequestParameterValue{
					Value: "bar",
					Raw:   &v,
				}
				r = r.WithContext(openapi.NewContext(context.Background(), params))

				traits := events.NewTraits().WithNamespace("http")
				ctx, err := openapi.NewLogEventContext(r, false, traits)
				require.NoError(t, err)
				l, _ := openapi.LogEventFromContext(ctx)
				err = sm.Push(l, traits)
				require.NoError(t, err)

				evt := sm.GetEvents(events.NewTraits())[0]
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/"+evt.Id,
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var m map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &m))
						require.Equal(t, map[string]any{
							"actions":    any(nil),
							"api":        "",
							"deprecated": false,
							"duration":   float64(0),
							"path":       "",
							"request": map[string]any{
								"method": "get",
								"parameters": []any{
									map[string]any{
										"name":  "Foo",
										"raw":   "bar",
										"type":  "header",
										"value": "\"bar\"",
									},
								},
								"url": "http://localhost/foo",
							},
							"response": map[string]any{"size": float64(0), "statusCode": float64(0)},
							"clientIP": "192.0.2.1",
						},
							m["data"])
					}))
			},
		},
		{
			name: "get http event with header parameter as object",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("http"))

				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("foo", "role,admin,firstName,Alex")

				params := &openapi.RequestParameters{Header: map[string]openapi.RequestParameterValue{}}
				v := "bar"
				params.Header["Foo"] = openapi.RequestParameterValue{
					Value: map[string]any{"role": "admin", "firstName": "Alex"},
					Raw:   &v,
				}
				r = r.WithContext(openapi.NewContext(context.Background(), params))

				traits := events.NewTraits().WithNamespace("http")
				ctx, err := openapi.NewLogEventContext(r, false, traits)
				require.NoError(t, err)
				l, _ := openapi.LogEventFromContext(ctx)
				err = sm.Push(l, traits)
				require.NoError(t, err)

				evt := sm.GetEvents(events.NewTraits())[0]
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/"+evt.Id,
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var m map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &m))
						require.Equal(t, map[string]any{
							"actions":    any(nil),
							"api":        "",
							"deprecated": false,
							"duration":   float64(0),
							"path":       "",
							"request": map[string]any{
								"method": "get",
								"parameters": []any{
									map[string]any{
										"name":  "Foo",
										"raw":   "bar",
										"type":  "header",
										"value": "{\"firstName\":\"Alex\",\"role\":\"admin\"}",
									},
								},
								"url": "http://localhost/foo",
							},
							"response": map[string]any{"size": float64(0), "statusCode": float64(0)},
							"clientIP": "192.0.2.1",
						},
							m["data"])
					}))
			},
		},
		{
			name: "event not found",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/1234",
					nil,
					"",
					h,
					try.HasStatusCode(404))
			},
		},
		{
			name: "test all events",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(2, events.NewTraits())

				newHttpEvent(t, httptest.NewRequest("get", "http://localhost/foo", nil), openapi.NewRequestTraits(), sm)
				err := sm.Push(&kafka.KafkaMessageLog{
					Topic:   "topic",
					Key:     &kafka.LogValue{Value: "foo"},
					Message: &kafka.LogValue{Value: "bar"},
				}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)
				err = sm.Push(&mqtt.LogMessage{Topic: "topic", Message: &mqtt.LogValue{Value: "foo"}}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)
				err = sm.Push(&websocket.MessageLog{Channel: "channel", Message: &websocket.LogValue{Value: "foo"}}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)
				searchLog := &directory.SearchLog{
					Request:  &directory.SearchRequest{Operation: "Search", BaseDN: "foo", Filter: "bar"},
					Response: &directory.SearchResponse{Status: "ok"},
				}
				searchLog.SetDuration(10)
				err = sm.Push(searchLog, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 5)
						// get the inserted order not LIFO
						slices.Reverse(data.Items)
						try.VerifySubset(t, data.Items[0].Data, map[string]any{
							"request": map[string]any{"url": "http://localhost/foo"},
						})
						try.VerifySubset(t, data.Items[1].Data, map[string]any{
							"topic": "topic", "partition": float64(0),
						})
						try.VerifySubset(t, data.Items[2].Data, map[string]any{
							"topic": "topic", "retain": false,
						})
						try.VerifySubset(t, data.Items[3].Data, map[string]any{
							"channel": "channel",
						})
						try.VerifySubset(t, data.Items[4].Data, map[string]any{
							"request": map[string]any{"operation": "Search"},
						})
					}),
				)
			},
		},
		{
			name: "list shows the cause of an event and leaves it out for a root",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits())
				root, err := sm.PushFrom(events.Begin(""), &eventstest.Event{Name: "root"}, events.NewTraits().WithNamespace("http"))
				require.NoError(t, err)
				_, err = sm.PushFrom(events.Begin(root.Id), &eventstest.Event{Name: "effect"}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var data api.EventPage
						require.NoError(t, json.Unmarshal([]byte(body), &data))
						require.Len(t, data.Items, 2)
						byName := map[string]api.EventInfo{}
						for _, item := range data.Items {
							byName[item.Data.(map[string]any)["name"].(string)] = item
						}
						require.Equal(t, root.Id, byName["effect"].CausedBy)
						require.Empty(t, byName["root"].CausedBy)
						require.NotContains(t, body, `"causedBy":""`)
					}),
				)
			},
		},
		{
			name: "get event with cause",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(5, events.NewTraits().WithNamespace("kafka"))
				evt, err := sm.PushFrom(events.Begin("cause-id"), &eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/"+evt.Id,
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasBody(fmt.Sprintf(`{"id":"%v","traits":{"namespace":"kafka"},"time":"%v","data":{"name":"foo","api":""},"causedBy":"cause-id"}`,
						evt.Id,
						evt.Time.Format(time.RFC3339Nano))))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &static.Config{}
			app := runtime.New(cfg, &dynamictest.Reader{})

			h := api.New(app, static.Api{})
			tc.fn(t, h, app.Events)
		})
	}
}

// failableEvent is a log that decides itself whether it failed.
type failableEvent struct {
	Name    string `json:"name"`
	failure *events.Failure
}

func (e *failableEvent) Title() string { return e.Name }

func (e *failableEvent) Size() int { return len(e.Name) }

func (e *failableEvent) Failure() *events.Failure { return e.failure }

func TestHandler_Events_Failure(t *testing.T) {
	kafkaTraits := events.NewTraits().WithNamespace("kafka")
	rejected := func(name string) *failableEvent {
		return &failableEvent{Name: name, failure: &events.Failure{Status: "Rejected", Reason: "invalid " + name}}
	}

	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	app.Events.SetStore(10, events.NewTraits())
	push := func(data events.EventData, traits events.Traits) events.Event {
		evt, err := app.Events.PushEvent(data, traits)
		require.NoError(t, err)
		return evt
	}
	push(rejected("first"), kafkaTraits)
	push(&failableEvent{Name: "ok"}, kafkaTraits)
	push(rejected("second"), kafkaTraits)
	push(&eventstest.Event{Name: "no-reporter"}, kafkaTraits)
	push(rejected("third"), kafkaTraits)
	push(rejected("other-protocol"), events.NewTraits().WithNamespace("mqtt"))
	h := api.New(app, static.Api{})

	get := func(t *testing.T, query string) (api.EventPage, []string) {
		var page api.EventPage
		var names []string
		try.Handler(t, http.MethodGet, "http://foo.api/api/events?traits[namespace]=kafka&"+query, nil, "", h,
			try.HasStatusCode(200),
			try.AssertBody(func(t *testing.T, body string) {
				require.NoError(t, json.Unmarshal([]byte(body), &page))
			}))
		for _, item := range page.Items {
			names = append(names, item.Data.(map[string]any)["name"].(string))
		}
		return page, names
	}

	t.Run("a failed event has its failure, any other event has no field", func(t *testing.T) {
		try.Handler(t, http.MethodGet, "http://foo.api/api/events?traits[namespace]=kafka", nil, "", h,
			try.HasStatusCode(200),
			try.AssertBody(func(t *testing.T, body string) {
				var page struct{ Items []map[string]any }
				require.NoError(t, json.Unmarshal([]byte(body), &page))
				require.Len(t, page.Items, 5)
				require.Equal(t, map[string]any{"status": "Rejected", "reason": "invalid third"}, page.Items[0]["failure"])
				require.NotContains(t, page.Items[1], "failure")
				require.NotContains(t, page.Items[3], "failure")
			}))
	})

	t.Run("failed=true returns only failed events", func(t *testing.T) {
		page, names := get(t, "failed=true")
		require.Equal(t, []string{"third", "second", "first"}, names)
		require.Equal(t, 3, page.Total)
	})

	t.Run("failed=false returns only the other events", func(t *testing.T) {
		page, names := get(t, "failed=false")
		require.Equal(t, []string{"no-reporter", "ok"}, names)
		require.Equal(t, 2, page.Total)
	})

	t.Run("failed works with paging and order", func(t *testing.T) {
		page, names := get(t, "failed=true&order=oldest&page=2&size=2")
		require.Equal(t, []string{"third"}, names)
		require.Equal(t, 3, page.Total)
	})

	t.Run("invalid value of failed", func(t *testing.T) {
		for _, value := range []string{"yes", "True", "1"} {
			try.Handler(t, http.MethodGet, "http://foo.api/api/events?failed="+value, nil, "", h,
				try.HasStatusCode(400),
				try.HasBody(`{"message":"invalid query parameter 'failed'"}`))
		}
	})

	t.Run("a single event has every field of the stored event and its failure", func(t *testing.T) {
		evt, err := app.Events.PushFrom(events.Begin("cause-id"), rejected("single"), kafkaTraits)
		require.NoError(t, err)
		b, err := json.Marshal(evt)
		require.NoError(t, err)
		var expected map[string]any
		require.NoError(t, json.Unmarshal(b, &expected))
		expected["failure"] = map[string]any{"status": "Rejected", "reason": "invalid single"}

		try.Handler(t, http.MethodGet, "http://foo.api/api/events/"+evt.Id, nil, "", h,
			try.HasStatusCode(200),
			try.AssertBody(func(t *testing.T, body string) {
				var actual map[string]any
				require.NoError(t, json.Unmarshal([]byte(body), &actual))
				require.Equal(t, expected, actual)
			}))
	})
}

func TestHandler_KafkaEvents(t *testing.T) {
	testcases := []struct {
		name string
		fn   func(t *testing.T, h http.Handler, sm *events.StoreManager)
	}{
		{
			name: "empty kafka events",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?namespace=kafka",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"items":[],"page":1,"size":25,"total":0}`))
			},
		},
		{
			name: "with kafka events",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("kafka"))
				err := sm.Push(&eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("kafka"))
				event := sm.GetEvents(events.NewTraits())[0]
				require.NoError(t, err)
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events?namespace=kafka",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(fmt.Sprintf(`{"items":[{"id":"%v","traits":{"namespace":"kafka"},"time":"%v","data":{"name":"foo","api":""}}],"page":1,"size":25,"total":1}`,
						event.Id,
						event.Time.Format(time.RFC3339Nano))))
			},
		},
		{
			name: "get specific event",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("kafka"))
				err := sm.Push(&eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)

				event := sm.GetEvents(events.NewTraits())[0]
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/"+event.Id,
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(fmt.Sprintf(`{"id":"%v","traits":{"namespace":"kafka"},"time":"%v","data":{"name":"foo","api":""}}`,
						event.Id,
						event.Time.Format(time.RFC3339Nano))))
			},
		},
		{
			name: "get kafka with producerId",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("kafka"))

				err := sm.Push(&kafka.KafkaMessageLog{
					Topic:          "foo",
					Offset:         123,
					Key:            &kafka.LogValue{},
					Message:        &kafka.LogValue{},
					MessageId:      "foo-1",
					Partition:      1,
					ProducerId:     3,
					ProducerEpoch:  1,
					SequenceNumber: 2,
					ClientId:       "foo",
					ScriptFile:     "123-123",
				}, events.NewTraits().WithNamespace("kafka"))
				require.NoError(t, err)

				event := sm.GetEvents(events.NewTraits())[0]
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/events/"+event.Id,
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.AssertBody(func(t *testing.T, body string) {
						var m map[string]any
						require.NoError(t, json.Unmarshal([]byte(body), &m))
						require.Equal(t, map[string]any{
							"topic":   "foo",
							"api":     "",
							"deleted": false,
							"headers": any(nil),
							"key": map[string]any{
								"binary": any(nil),
								"value":  "",
							},
							"message": map[string]any{
								"binary": any(nil),
								"value":  "",
							},
							"messageId":      "foo-1",
							"offset":         float64(123),
							"partition":      float64(1),
							"producerEpoch":  float64(1),
							"producerId":     float64(3),
							"schemaId":       float64(0),
							"sequenceNumber": float64(2),
							"clientId":       "foo",
							"script":         "123-123",
							"actions":        nil,
						},
							m["data"])
					}))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &static.Config{}
			app := runtime.New(cfg, &dynamictest.Reader{})

			h := api.New(app, static.Api{})
			tc.fn(t, h, app.Events)
		})
	}
}

// A feed writes to its HTTP log after the log was published, the handler reads a snapshot.
func TestHandler_Events_ReadWhileFeedWrites(t *testing.T) {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	feed := openapitest.OpenFeed(t, app.Events)
	h := api.New(app, static.Api{})

	// the feed keeps writing until the reader is done
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				feed.Send("item")
			}
		}
	}()

	get := func(url string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, url, nil))
		return rr
	}
	for i := 0; i < 30; i++ {
		rr := get("http://foo.api/api/events?namespace=http&statusCode=200&method=GET")
		require.Equal(t, 200, rr.Code)
		var list struct{ Items []struct{ Id string } }
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &list))
		require.Len(t, list.Items, 1)
		require.Equal(t, 200, get("http://foo.api/api/events/"+list.Items[0].Id).Code)
	}
	close(stop)
	wg.Wait()
}

// The messages of a stream are their own events. They are reachable through their stream id and
// show up in no other query.
func TestHandler_Events_StreamMessages(t *testing.T) {
	type messageEvent struct {
		Id     string        `json:"id"`
		Traits events.Traits `json:"traits"`
		Data   struct {
			Index int    `json:"index"`
			Data  string `json:"data"`
		} `json:"data"`
	}
	type messagePage struct {
		Items []messageEvent `json:"items"`
		Page  int            `json:"page"`
		Size  int            `json:"size"`
		Total int            `json:"total"`
	}

	newApp := func(t *testing.T) (*runtime.App, http.Handler, string) {
		app := runtime.New(&static.Config{}, &dynamictest.Reader{})
		app.Http.Add(dynamictest.NewConfig(openapitest.NewConfig("3.2",
			openapitest.WithInfo("Chat API", "", ""),
			openapitest.WithPath("/chat"),
		), dynamictest.WithInfo(dynamictest.NewConfigInfo())))

		request := openapi.NewRequestTraits().WithName("Chat API").With("path", "/chat").With("method", "GET")
		l := &openapi.HttpLog{
			Request:  &openapi.HttpRequestLog{Method: http.MethodGet, Url: "http://localhost/chat"},
			Response: &openapi.HttpResponseLog{StatusCode: 200, Headers: map[string]string{"Content-Type": "text/event-stream"}, EventCount: 5},
		}
		evt, err := app.Events.PushEvent(l, request)
		require.NoError(t, err)

		message := maps.Clone(request).WithType(openapi.TypeStreamMessage).WithStreamId(evt.Id)
		for i := 1; i <= 5; i++ {
			require.NoError(t, app.Events.Push(&openapi.HttpStreamEvent{Index: i, Data: fmt.Sprintf("item %d", i)}, message))
		}
		return app, api.New(app, static.Api{}), evt.Id
	}
	get := func(t *testing.T, h http.Handler, query string, page any) {
		t.Helper()
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "http://foo.api/api/events?"+query, nil))
		require.Equal(t, http.StatusOK, rr.Code)
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), page))
	}
	indexes := func(page messagePage) []int {
		var result []int
		for _, e := range page.Items {
			result = append(result, e.Data.Index)
		}
		return result
	}

	t.Run("a stream id returns its messages newest first", func(t *testing.T) {
		_, h, id := newApp(t)

		var page messagePage
		get(t, h, "traits[namespace]=http&traits[type]=stream-message&traits[streamId]="+id, &page)

		require.Equal(t, 5, page.Total)
		require.Equal(t, []int{5, 4, 3, 2, 1}, indexes(page))
		require.Equal(t, "item 5", page.Items[0].Data.Data)
		require.Equal(t, id, page.Items[0].Traits.Get("streamId"))
	})

	t.Run("messages are paged", func(t *testing.T) {
		_, h, id := newApp(t)

		var first, second messagePage
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&size=2&page=1", &first)
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&size=2&page=2", &second)

		require.Equal(t, 5, first.Total)
		require.Equal(t, []int{5, 4}, indexes(first))
		require.Equal(t, 5, second.Total)
		require.Equal(t, []int{3, 2}, indexes(second))
	})

	t.Run("oldest first", func(t *testing.T) {
		_, h, id := newApp(t)

		var page messagePage
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&order=oldest", &page)

		require.Equal(t, 5, page.Total)
		require.Equal(t, []int{1, 2, 3, 4, 5}, indexes(page))
	})

	t.Run("oldest first pages from the start", func(t *testing.T) {
		_, h, id := newApp(t)

		var first, second messagePage
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&order=oldest&size=2&page=1", &first)
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&order=oldest&size=2&page=2", &second)

		require.Equal(t, 5, first.Total)
		require.Equal(t, []int{1, 2}, indexes(first))
		require.Equal(t, 5, second.Total)
		require.Equal(t, []int{3, 4}, indexes(second))
	})

	t.Run("newest is the default", func(t *testing.T) {
		_, h, id := newApp(t)

		var implicit, empty, newest messagePage
		get(t, h, "traits[namespace]=http&traits[streamId]="+id, &implicit)
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&order=", &empty)
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&order=newest", &newest)

		require.Equal(t, []int{5, 4, 3, 2, 1}, indexes(implicit))
		require.Equal(t, indexes(implicit), indexes(empty))
		require.Equal(t, indexes(implicit), indexes(newest))
	})

	t.Run("another stream id returns no messages", func(t *testing.T) {
		_, h, _ := newApp(t)

		var page messagePage
		get(t, h, "traits[namespace]=http&traits[streamId]=unknown", &page)

		require.Equal(t, 0, page.Total)
	})

	t.Run("request queries never return messages", func(t *testing.T) {
		queries := map[string]string{
			"namespace":       "traits[namespace]=http",
			"api":             "traits[namespace]=http&traits[name]=Chat%20API",
			"path":            "traits[namespace]=http&traits[path]=/chat",
			"type request":    "traits[namespace]=http&traits[type]=request",
			"stream filter":   "traits[namespace]=http&http[stream]=true",
			"method filter":   "traits[namespace]=http&http[method]=GET",
			"without type":    "http[stream]=true",
			"no trait filter": "",
		}
		for name, query := range queries {
			t.Run(name, func(t *testing.T) {
				_, h, id := newApp(t)

				var page struct {
					Items []struct {
						Id     string        `json:"id"`
						Traits events.Traits `json:"traits"`
					} `json:"items"`
				}
				get(t, h, query, &page)

				for _, e := range page.Items {
					require.NotEqual(t, openapi.TypeStreamMessage, e.Traits.Get("type"), "event %s of stream %s", e.Id, id)
				}
			})
		}
	})

	t.Run("the request event is found by traits and has the event count", func(t *testing.T) {
		_, h, id := newApp(t)

		var page struct {
			Items []struct {
				Id   string `json:"id"`
				Data struct {
					Response struct {
						EventCount int `json:"eventCount"`
					} `json:"response"`
				} `json:"data"`
			} `json:"items"`
			Total int `json:"total"`
		}
		get(t, h, "traits[namespace]=http&traits[type]=request&traits[path]=/chat", &page)

		require.Equal(t, 1, page.Total)
		require.Equal(t, id, page.Items[0].Id)
		require.Equal(t, 5, page.Items[0].Data.Response.EventCount)
	})

	t.Run("a message is found by its id", func(t *testing.T) {
		_, h, id := newApp(t)
		var page messagePage
		get(t, h, "traits[namespace]=http&traits[streamId]="+id+"&size=1", &page)

		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "http://foo.api/api/events/"+page.Items[0].Id, nil))

		require.Equal(t, http.StatusOK, rr.Code)
		var evt messageEvent
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &evt))
		require.Equal(t, 5, evt.Data.Index)
		require.Equal(t, "item 5", evt.Data.Data)
	})
}
