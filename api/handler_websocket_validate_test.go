package api_test

import (
	"mokapi/api"
	"mokapi/config/static"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/runtimetest"
	jsonSchema "mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"mokapi/try"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

const websocketValidateUrl = "http://foo.api/api/services/websocket/validate"

// chatMessage is a JSON message that requires the given properties, all of type string.
func chatMessage(required ...string) *asyncapi3.Message {
	opts := []schematest.SchemaOptions{schematest.WithRequired(required...)}
	for _, name := range required {
		opts = append(opts, schematest.WithProperty(name, schematest.New("string")))
	}
	return asyncapi3test.NewMessage(
		asyncapi3test.WithContentType("application/json"),
		asyncapi3test.WithPayload(schematest.New("object", opts...)),
	)
}

// chatApi has the channel /rooms/{room} with the message welcome (server to client) and say
// (client to server).
func chatApi(title string) *asyncapi3.Config {
	welcome := chatMessage("type", "text")
	say := chatMessage("text")
	ch := asyncapi3test.NewChannel(
		asyncapi3test.WithChannelAddress("/rooms/{room}"),
		asyncapi3test.WithParameter("room", &asyncapi3.Parameter{}),
		asyncapi3test.UseMessage("welcome", &asyncapi3.MessageRef{Value: welcome}),
		asyncapi3test.UseMessage("say", &asyncapi3.MessageRef{Value: say}),
	)
	return asyncapi3test.NewConfig(
		asyncapi3test.WithTitle(title),
		asyncapi3test.WithServer("ws", "ws", "localhost:8080"),
		asyncapi3test.AddChannel("room", ch),
		asyncapi3test.WithOperation("sendWelcome",
			asyncapi3test.WithOperationAction("send"),
			asyncapi3test.WithOperationChannel(ch),
			asyncapi3test.UseOperationMessage(welcome)),
		asyncapi3test.WithOperation("receiveSay",
			asyncapi3test.WithOperationAction("receive"),
			asyncapi3test.WithOperationChannel(ch),
			asyncapi3test.UseOperationMessage(say)),
	)
}

// candidatesApi has one literal channel /pick whose "send" operation lists the messages a
// (requires a) and b (requires b) in this order.
func candidatesApi() *asyncapi3.Config {
	a := chatMessage("a", "d")
	b := chatMessage("b", "c")
	ch := asyncapi3test.NewChannel(
		asyncapi3test.UseMessage("a", &asyncapi3.MessageRef{Value: a}),
		asyncapi3test.UseMessage("b", &asyncapi3.MessageRef{Value: b}),
	)
	return asyncapi3test.NewConfig(
		asyncapi3test.WithTitle("Pick API"),
		asyncapi3test.AddChannel("/pick", ch),
		asyncapi3test.WithOperation("sendPick",
			asyncapi3test.WithOperationAction("send"),
			asyncapi3test.WithOperationChannel(ch),
			asyncapi3test.UseOperationMessage(a),
			asyncapi3test.UseOperationMessage(b)),
	)
}

// compositionApi has the channel /compose whose "send" operation lists a message with two wrong
// properties for {"b":1,"c":2} and then one with a single failed anyOf that has two reasons.
func compositionApi() *asyncapi3.Config {
	twoViolations := chatMessage("b", "c")
	oneReason := asyncapi3test.NewMessage(
		asyncapi3test.WithContentType("application/json"),
		asyncapi3test.WithPayload(&jsonSchema.Schema{AnyOf: []*jsonSchema.Schema{
			schematest.New("object", schematest.WithRequired("x")),
			schematest.New("object", schematest.WithRequired("y")),
		}}),
	)
	ch := asyncapi3test.NewChannel(
		asyncapi3test.UseMessage("twoViolations", &asyncapi3.MessageRef{Value: twoViolations}),
		asyncapi3test.UseMessage("oneReason", &asyncapi3.MessageRef{Value: oneReason}),
	)
	return asyncapi3test.NewConfig(
		asyncapi3test.WithTitle("Compose API"),
		asyncapi3test.AddChannel("/compose", ch),
		asyncapi3test.WithOperation("sendCompose",
			asyncapi3test.WithOperationAction("send"),
			asyncapi3test.WithOperationChannel(ch),
			asyncapi3test.UseOperationMessage(twoViolations),
			asyncapi3test.UseOperationMessage(oneReason)),
	)
}

func TestHandler_Websocket_Validate(t *testing.T) {
	jsonHeader := map[string]string{"Content-Type": "application/json"}

	chatOperation := func(operation, message string) string {
		return `{"api":"Chat API","channel":"/rooms/{room}","operation":"` + operation + `","message":"` + message + `"}`
	}

	testcases := []struct {
		name   string
		app    func() *runtime.App
		method string
		body   string
		status int
		result string
	}{
		{
			name:   "valid server message",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"/rooms/room1","direction":"send","data":"{\"type\":\"welcome\",\"text\":\"Hi\"}"}`,
			status: 200,
			result: `{"valid":true,"operation":` + chatOperation("sendWelcome", "welcome") + `,"errors":[]}`,
		},
		{
			name:   "valid client message",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"/rooms/room1","direction":"receive","data":"{\"text\":\"Hi\"}"}`,
			status: 200,
			result: `{"valid":true,"operation":` + chatOperation("receiveSay", "say") + `,"errors":[]}`,
		},
		{
			name:   "invalid payload",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"/rooms/room1?user=jane","direction":"receive","data":"{\"text\":42}"}`,
			status: 200,
			result: `{"valid":false,"operation":` + chatOperation("receiveSay", "say") + `,"errors":[
				{"location":"message.payload","schema":"#/text/type","path":"/text","keyword":"type","message":"invalid type, expected string but got number"}
			]}`,
		},
		{
			name:   "non-JSON payload",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"/rooms/room1","direction":"receive","data":"hello"}`,
			status: 200,
			result: `{"valid":false,"operation":` + chatOperation("receiveSay", "say") + `,"errors":[
				{"location":"message.payload","message":"invalid json format: invalid character 'h' looking for beginning of value"}
			]}`,
		},
		{
			name:   "empty data is an empty frame",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"/rooms/room1","direction":"receive"}`,
			status: 200,
			result: `{"valid":false,"operation":` + chatOperation("receiveSay", "say") + `,"errors":[
				{"location":"message.payload","message":"invalid json format: unexpected end of JSON input"}
			]}`,
		},
		{
			name:   "no channel",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"/lobby","direction":"send","data":"{}"}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"no channel found for /lobby"}]}`,
		},
		{
			name: "no operation for the direction",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(candidatesApi()))
			},
			body:   `{"url":"/pick","direction":"receive","data":"{}"}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"no receive operation for channel /pick"}]}`,
		},
		{
			name: "channel without operations accepts all its messages in both directions",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(asyncapi3test.NewConfig(
					asyncapi3test.WithTitle("Free API"),
					asyncapi3test.WithChannel("/free",
						asyncapi3test.WithMessage("note",
							asyncapi3test.WithContentType("application/json"),
							asyncapi3test.WithPayload(schematest.New("object", schematest.WithProperty("n", schematest.New("integer")))))))))
			},
			body:   `{"url":"/free","direction":"receive","data":"{\"n\":1}"}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Free API","channel":"/free","operation":"","message":"note"},"errors":[]}`,
		},
		{
			name: "the first candidate that validates wins",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(candidatesApi()))
			},
			body:   `{"url":"/pick","direction":"send","data":"{\"b\":\"1\",\"c\":\"2\"}"}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Pick API","channel":"/pick","operation":"sendPick","message":"b"},"errors":[]}`,
		},
		{
			name: "invalid reports the closest candidate",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(candidatesApi()))
			},
			body:   `{"url":"/pick","direction":"send","data":"{\"a\":1,\"d\":2}"}`,
			status: 200,
			result: `{"valid":false,"operation":{"api":"Pick API","channel":"/pick","operation":"sendPick","message":"b"},"errors":[
				{"location":"message.payload","schema":"#/required","path":"","keyword":"required","message":"required properties are missing: b, c"}
			]}`,
		},
		{
			name: "ties go to the first candidate",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(candidatesApi()))
			},
			body:   `{"url":"/pick","direction":"send","data":"{}"}`,
			status: 200,
			result: `{"valid":false,"operation":{"api":"Pick API","channel":"/pick","operation":"sendPick","message":"a"},"errors":[
				{"location":"message.payload","schema":"#/required","path":"","keyword":"required","message":"required properties are missing: a, d"}
			]}`,
		},
		{
			name: "the closest candidate has the fewest violations, nested reasons don't count",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(compositionApi()))
			},
			body:   `{"url":"/compose","direction":"send","data":"{\"b\":1,\"c\":2}"}`,
			status: 200,
			result: `{"valid":false,"operation":{"api":"Compose API","channel":"/compose","operation":"sendCompose","message":"oneReason"},"errors":[
				{"location":"message.payload","schema":"#/anyOf","path":"","keyword":"anyOf","message":"does not match any schemas"},
				{"location":"message.payload","schema":"#/anyOf/0/required","path":"","keyword":"required","message":"required properties are missing: x"},
				{"location":"message.payload","schema":"#/anyOf/1/required","path":"","keyword":"required","message":"required properties are missing: y"}
			]}`,
		},
		{
			name: "ambiguous without api",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API v2"), chatApi("Chat API")))
			},
			body:   `{"url":"/rooms/room1","direction":"send","data":"{}"}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"ambiguous channel: /rooms/room1 matches the APIs 'Chat API', 'Chat API v2'. Set 'api' to select one."}]}`,
		},
		{
			name: "api selects one of two matching apis",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API v2"), chatApi("Chat API")))
			},
			body:   `{"api":"Chat API v2","url":"/rooms/room1","direction":"receive","data":"{\"text\":\"Hi\"}"}`,
			status: 200,
			result: `{"valid":true,"operation":{"api":"Chat API v2","channel":"/rooms/{room}","operation":"receiveSay","message":"say"},"errors":[]}`,
		},
		{
			name: "api does not contain the channel",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"), candidatesApi()))
			},
			body:   `{"api":"Pick API","url":"/rooms/room1","direction":"send","data":"{}"}`,
			status: 200,
			result: `{"valid":false,"errors":[{"location":"operation","message":"no channel found for /rooms/room1"}]}`,
		},
		{
			name: "unknown api",
			app: func() *runtime.App {
				return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API")))
			},
			body:   `{"api":"foo","url":"/rooms/room1","direction":"send","data":"{}"}`,
			status: 404,
			result: `{"message":"api 'foo' not found"}`,
		},
		{
			name: "api without config snapshot",
			app: func() *runtime.App {
				return runtimetest.NewApp(func(app *runtime.App) { app.Websocket.Set("foo", runtime.NewWebsocketInfo(nil, nil)) })
			},
			body:   `{"api":"foo","url":"/rooms/room1","direction":"send","data":"{}"}`,
			status: 404,
			result: `{"message":"api 'foo' not found"}`,
		},
		{
			name: "api without config snapshot is skipped without api name",
			app: func() *runtime.App {
				return runtimetest.NewApp(
					runtimetest.WithWebsocket(chatApi("Chat API")),
					func(app *runtime.App) { app.Websocket.Set("foo", runtime.NewWebsocketInfo(nil, nil)) },
				)
			},
			body:   `{"url":"/rooms/room1","direction":"receive","data":"{\"text\":\"Hi\"}"}`,
			status: 200,
			result: `{"valid":true,"operation":` + chatOperation("receiveSay", "say") + `,"errors":[]}`,
		},
		{
			name:   "invalid JSON",
			app:    func() *runtime.App { return runtimetest.NewApp() },
			body:   `{`,
			status: 400,
			result: `{"message":"invalid JSON: unexpected EOF"}`,
		},
		{
			name:   "missing url",
			app:    func() *runtime.App { return runtimetest.NewApp() },
			body:   `{"direction":"send"}`,
			status: 400,
			result: `{"message":"url is required"}`,
		},
		{
			name:   "missing direction",
			app:    func() *runtime.App { return runtimetest.NewApp() },
			body:   `{"url":"/rooms/room1"}`,
			status: 400,
			result: `{"message":"direction is required"}`,
		},
		{
			name:   "unknown direction",
			app:    func() *runtime.App { return runtimetest.NewApp() },
			body:   `{"url":"/rooms/room1","direction":"up"}`,
			status: 400,
			result: `{"message":"direction must be 'send' or 'receive'"}`,
		},
		{
			name:   "invalid url",
			app:    func() *runtime.App { return runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API"))) },
			body:   `{"url":"http://[::1","direction":"send"}`,
			status: 400,
			result: `{"message":"invalid url: parse \"http://[::1\": missing ']' in host"}`,
		},
		{
			name:   "GET is not allowed",
			app:    func() *runtime.App { return runtimetest.NewApp() },
			method: http.MethodGet,
			status: 405,
			result: `{"message":"method GET is not allowed"}`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			method := tc.method
			if method == "" {
				method = http.MethodPost
			}
			h := api.New(tc.app(), static.Api{})
			try.Handler(t, method, websocketValidateUrl, jsonHeader, tc.body, h,
				try.HasStatusCode(tc.status),
				try.HasHeader("Content-Type", "application/json"),
				try.AssertBody(func(t *testing.T, body string) {
					require.JSONEq(t, tc.result, body)
				}))
		})
	}
}

func TestHandler_Websocket_Validate_HasNoSideEffects(t *testing.T) {
	app := runtimetest.NewApp(runtimetest.WithWebsocket(chatApi("Chat API")))
	h := api.New(app, static.Api{})

	try.Handler(t, http.MethodPost, websocketValidateUrl, nil,
		`{"url":"/rooms/room1","direction":"send","data":"{}"}`, h,
		try.HasStatusCode(200))

	require.Empty(t, app.Events.GetEvents(events.NewTraits()))
	require.Equal(t, 0.0, app.Monitor.Websocket.Messages.Sum(metrics.NewQuery()))
	require.Equal(t, 0.0, app.Monitor.Websocket.MessagesError.Sum(metrics.NewQuery()))
	require.Empty(t, app.Websocket.Get("Chat API").Channels())
}
