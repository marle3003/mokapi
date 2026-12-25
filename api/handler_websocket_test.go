package api_test

import (
	"fmt"
	"io"
	"mokapi/api"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/runtime"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	"mokapi/schema/json/schema/schematest"
	"mokapi/try"
	"net/http"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestHandler_Websocket(t *testing.T) {
	logrus.SetOutput(io.Discard)

	mustTime := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}

	testcases := []struct {
		name         string
		app          func() *runtime.App
		requestUrl   string
		responseBody string
	}{
		{
			name: "get services",
			app: func() *runtime.App {
				return runtimetest.NewApp(
					runtimetest.WithWebsocket(
						asyncapi3test.NewConfig(
							asyncapi3test.WithInfo("foo", "bar", "1.0"),
						),
					),
				)
			},
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","description":"bar","version":"1.0","type":"websocket","metrics":{"messages_total":0,"messages_error_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get Websocket services",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				_, _ = app.Websocket.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "websocket", "1.0"),
					asyncapi3test.WithContact("mokapi", "https://mokapi.io", "info@mokapi.io"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("websocket.yaml")})), enginetest.NewEngine())
				_, _ = app.Kafka.Add(dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "kafka", "1.0"),
					asyncapi3test.WithContact("mokapi", "https://mokapi.io", "info@mokapi.io"),
				), dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("kafka.yaml")})), enginetest.NewEngine())
				return app
			},
			requestUrl:   "http://foo.api/api/services/websocket",
			responseBody: `[{"name":"foo","description":"websocket","contact":{"name":"mokapi","url":"https://mokapi.io","email":"info@mokapi.io"},"version":"1.0","type":"websocket","metrics":{"messages_total":0,"messages_error_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "get specific",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")

				_, _ = app.Websocket.Add(cfg, enginetest.NewEngine())
				return app
			},
			requestUrl:   "http://foo.api/api/services/websocket/foo",
			responseBody: `{"name":"foo","description":"bar","version":"1.0","servers":[{"name":"mokapi","host":":80","protocol":"ws","title":"Mokapi Default Server","summary":"Automatically added server because no servers are defined in the AsyncAPI spec","description":""}],"configs":[{"id":"64613435-3062-6462-3033-316532633233","url":"file://foo.yml","provider":"test","time":"2023-12-27T13:01:30Z"}]}`,
		},
		{
			name: "channels with metrics",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})

				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("bar", "mqtt", "foo.bar"),
					asyncapi3test.WithChannel("channel1"),
					asyncapi3test.WithChannel("channel2"),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")

				app.Monitor.Websocket.Messages.WithLabel("foo", "channel1").Add(1)
				app.Monitor.Websocket.Messages.WithLabel("foo", "channel2").Add(2)
				app.Monitor.Websocket.MessagesError.WithLabel("foo", "channel1").Add(1)
				app.Monitor.Websocket.MessagesError.WithLabel("foo", "channel2").Add(2)
				app.Monitor.Websocket.LastMessage.WithLabel("foo", "channel1").Set(1234)
				app.Monitor.Websocket.LastMessage.WithLabel("foo", "channel2").Set(7890)

				_, err := app.Websocket.Add(cfg, enginetest.NewEngine())
				require.NoError(t, err)

				return app
			},
			requestUrl:   "http://foo.api/api/services/websocket/foo/channels",
			responseBody: `[{"name":"channel1","metrics":{"messages_total":1,"messages_error_total":1,"message_timestamp":1234}},{"name":"channel2","metrics":{"messages_total":2,"messages_error_total":2,"message_timestamp":7890}}]`,
		},
		{
			name: "channels with assigned server",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				addr := fmt.Sprintf(":%v", try.GetFreePort())
				ws := asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "ws", addr),
					asyncapi3test.WithServer("bar", "mqtt", "foo.bar"),
					asyncapi3test.WithChannel("channel1",
						asyncapi3test.AssignToServer("#/servers/foo"),
					),
					asyncapi3test.WithChannel("channel2",
						asyncapi3test.AssignToServer("#/servers/bar"),
					),
				)
				cfg := dynamictest.NewConfig(ws, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")
				err := ws.Parse(cfg, &dynamictest.Reader{})
				require.NoError(t, err)

				_, err = app.Websocket.Add(cfg, enginetest.NewEngine())
				require.NoError(t, err)

				return app
			},
			requestUrl:   "http://foo.api/api/services/websocket/foo/channels",
			responseBody: `[{"name":"channel1","metrics":{"messages_total":0,"messages_error_total":0,"message_timestamp":0}}]`,
		},
		{
			name: "channel with parameter",
			app: func() *runtime.App {
				app := runtime.New(&static.Config{}, &dynamictest.Reader{})
				addr := fmt.Sprintf(":%v", try.GetFreePort())
				cfg := dynamictest.NewConfig(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("foo", "bar", "1.0"),
					asyncapi3test.WithServer("foo", "ws", addr),
					asyncapi3test.WithChannel("chats/{chatId}",
						asyncapi3test.WithParameter("chatId", &asyncapi3.Parameter{}),
					),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo()))
				cfg.Info.Time = mustTime("2023-12-27T13:01:30+00:00")

				mi, err := app.Websocket.Add(cfg, enginetest.NewEngine())
				require.NoError(t, err)
				_, ok := mi.Store.Channel("chats/1234z")
				require.True(t, ok)

				app.Monitor.Websocket.Messages.WithLabel("foo", "chats/{chatId}", "chats/1234z").Add(1)
				app.Monitor.Websocket.MessagesError.WithLabel("foo", "chats/{chatId}", "chats/1234z").Add(1)
				app.Monitor.Websocket.LastMessage.WithLabel("foo", "chats/{chatId}", "chats/1234z").Set(1234)

				return app
			},
			requestUrl:   "http://foo.api/api/services/websocket/foo/channels",
			responseBody: `[{"name":"chats/{chatId}","parameters":["chatId"],"instances":[{"name":"chats/1234z","parameters":{"chatId":"1234z"},"metrics":{"messages_total":1,"messages_error_total":1,"message_timestamp":1234}}],"metrics":{"messages_total":1,"messages_error_total":1,"message_timestamp":1234}}]`,
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := api.New(tc.app(), static.Api{})

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(tc.responseBody))
		})
	}
}

func TestHandler_Websocket_Metrics(t *testing.T) {
	testcases := []struct {
		name         string
		app          *runtime.App
		requestUrl   string
		responseBody string
		addMetrics   func(monitor *monitor.Monitor)
	}{
		{
			name:         "service list with metric",
			app:          runtimetest.NewApp(runtimetest.WithWebsocket(asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo")))),
			requestUrl:   "http://foo.api/api/services",
			responseBody: `[{"name":"foo","version":"1.0","type":"websocket","metrics":{"messages_total":1,"messages_error_total":3,"message_timestamp":12345678}}]`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Websocket.Messages.WithLabel("foo", "channel-1").Add(1)
				monitor.Websocket.MessagesError.WithLabel("foo", "channel-1").Add(3)
				monitor.Websocket.LastMessage.WithLabel("foo", "channel-1").Set(12345678)
			},
		},
		{
			name: "cluster with metric",
			app: runtimetest.NewApp(
				runtimetest.WithWebsocketInfo("foo", getWebsocketInfo(
					asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"),
						asyncapi3test.WithChannel("channel-1"),
					),
				))),
			requestUrl:   "http://foo.api/api/services/websocket/foo",
			responseBody: `{"name":"foo","version":"1.0","channels":[{"name":"channel-1","metrics":{"messages_total":1,"messages_error_total":3,"message_timestamp":12345678}}]}`,
			addMetrics: func(monitor *monitor.Monitor) {
				monitor.Websocket.Messages.WithLabel("foo", "channel-1").Add(1)
				monitor.Websocket.MessagesError.WithLabel("foo", "channel-1").Add(3)
				monitor.Websocket.LastMessage.WithLabel("foo", "channel-1").Set(12345678)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := api.New(tc.app, static.Api{})
			tc.addMetrics(tc.app.Monitor)

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(tc.responseBody))
		})
	}
}

func getWebsocketInfo(config *asyncapi3.Config) *runtime.WebsocketInfo {
	return runtime.NewWebsocketInfo(config, websocket.New(config, enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewWebsocket()))
}

func TestHandler_Websocket_ServiceItems(t *testing.T) {
	parsed := func(cfg *asyncapi3.Config) *asyncapi3.Config {
		require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())), &dynamictest.Reader{}))
		return cfg
	}

	testcases := []struct {
		name   string
		config *asyncapi3.Config
		items  string
	}{
		{
			name: "channels with tags sorted by name",
			config: asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithChannel("/ticker"),
				asyncapi3test.WithChannel("/chat",
					asyncapi3test.WithChannelTag("chat", "Chat messages"),
					asyncapi3test.WithChannelTag("public", ""),
				),
			),
			items: `[{"name":"/chat","tags":["chat","public"]},{"name":"/ticker"}]`,
		},
		{
			name: "parameterized address is resolved",
			config: asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithChannel("channel1",
					asyncapi3test.WithChannelAddress("/rooms/{roomId}"),
					asyncapi3test.WithParameter("roomId", &asyncapi3.Parameter{}),
				),
			),
			items: `[{"name":"/rooms/{roomId}"}]`,
		},
		{
			name: "channel of another protocol is excluded",
			config: parsed(asyncapi3test.NewConfig(
				asyncapi3test.WithTitle("foo"),
				asyncapi3test.WithServer("socket", "ws", "foo.bar"),
				asyncapi3test.WithServer("broker", "kafka", "foo.bar"),
				asyncapi3test.WithChannel("/chat", asyncapi3test.AssignToServer("#/servers/socket")),
				asyncapi3test.WithChannel("orders", asyncapi3test.AssignToServer("#/servers/broker")),
			)),
			items: `[{"name":"/chat"}]`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := api.New(runtimetest.NewApp(runtimetest.WithWebsocket(tc.config)), static.Api{})

			try.Handler(t,
				http.MethodGet,
				"http://foo.api/api/services",
				nil,
				"",
				h,
				try.HasStatusCode(200),
				try.HasBody(`[{"name":"foo","version":"1.0","type":"websocket","metrics":{"messages_total":0,"messages_error_total":0,"message_timestamp":0},"items":`+tc.items+`}]`))
		})
	}
}

func TestHandler_Websocket_InfoWithoutConfig(t *testing.T) {
	// a reload can remove the last file between Get and reading the config
	newHandler := func() http.Handler {
		app := runtimetest.NewApp()
		app.Websocket.Set("foo", &runtime.WebsocketInfo{})
		return api.New(app, static.Api{})
	}

	t.Run("is skipped in the service list", func(t *testing.T) {
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket", nil, "", newHandler(),
			try.HasStatusCode(200),
			try.HasBody(`[]`))
	})

	t.Run("is not found", func(t *testing.T) {
		for _, path := range []string{"/foo", "/foo/channels"} {
			try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket"+path, nil, "", newHandler(),
				try.HasStatusCode(404))
		}
	})
}

func TestHandler_Websocket_ExportAsyncApi(t *testing.T) {
	newHandler := func(opts ...runtimetest.Options) http.Handler {
		return api.New(runtimetest.NewApp(opts...), static.Api{})
	}
	websocketSpec := func() *asyncapi3.Config {
		return asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "websocket service", "1.0"))
	}
	kafkaSpec := func() *asyncapi3.Config {
		return asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "kafka service", "1.0"))
	}

	t.Run("export as yaml returns the websocket spec", func(t *testing.T) {
		h := newHandler(runtimetest.WithWebsocket(websocketSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/foo/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains("description: websocket service"))
	})

	t.Run("export as json returns the websocket spec", func(t *testing.T) {
		h := newHandler(runtimetest.WithWebsocket(websocketSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/foo/asyncapi.json", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains("\"description\":\"websocket service\""))
	})

	t.Run("kafka service with the same name does not shadow the websocket service", func(t *testing.T) {
		h := newHandler(runtimetest.WithKafka(kafkaSpec()), runtimetest.WithWebsocket(websocketSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/foo/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains("description: websocket service"))
	})

	t.Run("kafka service is not exported as websocket service", func(t *testing.T) {
		h := newHandler(runtimetest.WithKafka(kafkaSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/foo/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusNotFound))
	})

	t.Run("unknown service is not found", func(t *testing.T) {
		h := newHandler(runtimetest.WithWebsocket(websocketSpec()))
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/unknown/asyncapi.yaml", nil, "", h,
			try.HasStatusCode(http.StatusNotFound))
	})
}

func TestHandler_Websocket_ExportBruno(t *testing.T) {
	newApp := func() *runtime.App {
		return runtimetest.NewApp(runtimetest.WithWebsocket(asyncapi3test.NewConfig(
			asyncapi3test.WithTitle("Chat API"),
			asyncapi3test.WithServer("local", "ws", "localhost:8000", asyncapi3test.WithServerDescription("Local")),
			asyncapi3test.WithServer("default", "ws", ":80", asyncapi3test.WithServerDescription("Default")),
			asyncapi3test.WithChannel("chat",
				asyncapi3test.WithChannelAddress("/chat"),
				asyncapi3test.WithMessage("hello",
					asyncapi3test.WithPayload(schematest.New("string", schematest.WithEnum([]any{"hi"}))),
				),
			),
		)))
	}

	const expectedChannel = `items:
  - info:
      name: chat
      type: websocket
      seq: 1
    websocket:
      url: '{{baseUrl}}/chat'
      message:
        - title: hello
          selected: true
          message:
            type: json
            data: '"hi"'
request:
  variables:
    - name: baseUrl
      value: ws://localhost:8000
bundled: true
`

	testcases := []struct {
		name        string
		requestUrl  string
		contentType string
		body        string
	}{
		{
			name:       "baseUrl parameter completes the server without hostname",
			requestUrl: "http://foo.api/api/services/websocket/Chat%20API/bruno.yaml?baseUrl=foo.bar",
			body: `opencollection: 1.0.0
info:
  name: Chat API
  version: "1.0"
config:
  environments:
    - name: local
      description: Local
      variables:
        - name: baseUrl
          value: ws://localhost:8000
    - name: default
      description: Default
      variables:
        - name: baseUrl
          value: ws://foo.bar:80
` + expectedChannel,
		},
		{
			name:       "host of the request is used without baseUrl parameter",
			requestUrl: "http://foo.api/api/services/websocket/Chat%20API/bruno.yaml",
			body:       "value: ws://foo.api:80\n",
		},
		{
			name:       "baseUrl parameter is unescaped",
			requestUrl: "http://foo.api/api/services/websocket/Chat%20API/bruno.yaml?baseUrl=foo.bar%3A3000",
			body:       "value: ws://foo.bar:80\n",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			try.Handler(t, http.MethodGet, tc.requestUrl, nil, "", api.New(newApp(), static.Api{}),
				try.HasStatusCode(http.StatusOK),
				try.HasHeader("Content-Type", "application/yaml"),
				try.HasHeader("Content-Disposition", `attachment; filename="Chat API.yaml"`),
				try.BodyContains(tc.body))
		})
	}
}

func TestHandler_Websocket_ExportBruno_NotFound(t *testing.T) {
	t.Run("unknown service", func(t *testing.T) {
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/unknown/bruno.yaml", nil, "",
			api.New(runtimetest.NewApp(), static.Api{}),
			try.HasStatusCode(http.StatusNotFound))
	})

	t.Run("service without config", func(t *testing.T) {
		app := runtimetest.NewApp()
		app.Websocket.Set("foo", &runtime.WebsocketInfo{})
		try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/foo/bruno.yaml", nil, "",
			api.New(app, static.Api{}),
			try.HasStatusCode(http.StatusNotFound))
	})
}

func TestHandler_Websocket_ExportBruno_InvalidBaseUrl(t *testing.T) {
	app := runtimetest.NewApp(runtimetest.WithWebsocket(asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"))))
	try.Handler(t, http.MethodGet, "http://foo.api/api/services/websocket/foo/bruno.yaml?baseUrl=%25zz", nil, "",
		api.New(app, static.Api{}),
		try.HasStatusCode(http.StatusBadRequest))
}
