package websocket_test

import (
	"encoding/json"
	"errors"
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/runtime/events"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMessageLog_Actions(t *testing.T) {
	l := &websocket.MessageLog{}
	require.Empty(t, l.GetActions())

	actions := []*common.Action{{Duration: 1}}
	l.SetActions(actions)
	require.Equal(t, actions, l.GetActions())
}

func TestConnectLog_Actions(t *testing.T) {
	l := &websocket.ConnectLog{}
	require.Empty(t, l.GetActions())

	actions := []*common.Action{{Duration: 1}}
	l.SetActions(actions)
	require.Equal(t, actions, l.GetActions())
}

func TestMessageLog_MarshalJSON(t *testing.T) {
	testcases := []struct {
		name string
		log  func() *websocket.MessageLog
		json string
	}{
		{
			name: "without actions",
			log: func() *websocket.MessageLog {
				return &websocket.MessageLog{Channel: "chat", MessageId: "msg", Direction: websocket.Send, Api: "foo"}
			},
			json: `{"channel":"chat","message":null,"messageId":"msg","direction":"send","client":{"id":"","query":null,"header":null,"address":"","server":""},"api":"foo","actions":null}`,
		},
		{
			name: "with actions and validation errors",
			log: func() *websocket.MessageLog {
				l := &websocket.MessageLog{
					Channel: "chat",
					Message: &websocket.LogValue{Value: "hi"},
				}
				websocket.SetValidationErrors(l, map[string]error{"m": errors.New("err")})
				l.ValidationErrorCount = map[string]int{"m": 21}
				l.SetActions([]*common.Action{{Duration: 2}})
				return l
			},
			json: `{"channel":"chat","message":{"value":"hi","binary":null},"messageId":"","direction":"","client":{"id":"","query":null,"header":null,"address":"","server":""},"api":"","actions":[{"duration":2,"tags":null,"parameters":null,"logs":null,"error":null}],"validationErrors":{"m":[{"message":"err"}]},"validationErrorCount":{"m":21}}`,
		},
		{
			name: "with script",
			log: func() *websocket.MessageLog {
				return &websocket.MessageLog{Channel: "chat", Script: "file:///sender.ts"}
			},
			json: `{"channel":"chat","message":null,"messageId":"","direction":"","client":{"id":"","query":null,"header":null,"address":"","server":""},"api":"","actions":null,"script":"file:///sender.ts"}`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.log())
			require.NoError(t, err)
			require.Equal(t, tc.json, string(b))
		})
	}
}

func TestConnectLog_MarshalJSON(t *testing.T) {
	l := &websocket.ConnectLog{Type: "connect", Channel: "chat", Api: "foo"}
	l.SetActions([]*common.Action{{Duration: 2}})

	b, err := json.Marshal(l)
	require.NoError(t, err)
	require.Equal(t, `{"type":"connect","channel":"chat","client":{"id":"","query":null,"header":null,"address":"","server":""},"api":"foo","actions":[{"duration":2,"tags":null,"parameters":null,"logs":null,"error":null}]}`, string(b))
}

func TestLog_ConcurrentSetActionsAndMarshalJSON(t *testing.T) {
	message := &websocket.MessageLog{}
	connect := &websocket.ConnectLog{}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			message.SetActions([]*common.Action{{Duration: 1}})
			connect.SetActions([]*common.Action{{Duration: 1}})
		}()
		go func() {
			defer wg.Done()
			_, _ = json.Marshal(message)
			_, _ = json.Marshal(connect)
		}()
	}
	wg.Wait()

	require.Len(t, message.GetActions(), 1)
	require.Len(t, connect.GetActions(), 1)
}

func TestLog_Failure(t *testing.T) {
	failedHandler := []*common.Action{{}, {Error: &common.Error{Message: "boom"}}}
	scriptError := &events.Failure{Status: "Script error", Reason: "boom"}
	message := func(reasons map[string]string, actions []*common.Action) *websocket.MessageLog {
		l := &websocket.MessageLog{}
		errs := map[string]error{}
		for id, reason := range reasons {
			errs[id] = errors.New(reason)
		}
		websocket.SetValidationErrors(l, errs)
		l.SetActions(actions)
		return l
	}
	connect := &websocket.ConnectLog{}
	connect.SetActions(failedHandler)

	testcases := []struct {
		name    string
		log     events.FailureReporter
		failure *events.Failure
	}{
		{name: "valid message", log: message(nil, nil)},
		{
			// the map has no order, the reason has to be the same on every read
			name:    "message that matches none of the channel's messages",
			log:     message(map[string]string{"c": "third", "a": "first", "b": "second"}, failedHandler),
			failure: &events.Failure{Status: "Invalid message", Reason: "first\nsecond\nthird"},
		},
		{
			name:    "the same error for several messages is named once",
			log:     message(map[string]string{"a": "missing text", "b": "other", "c": "missing text"}, nil),
			failure: &events.Failure{Status: "Invalid message", Reason: "missing text\nother"},
		},
		{name: "failed message handler", log: message(nil, failedHandler), failure: scriptError},
		{name: "connect", log: &websocket.ConnectLog{}},
		{name: "failed connect handler", log: connect, failure: scriptError},
		{name: "close", log: &websocket.CloseLog{Reason: "invalid message", ClosedBy: "server"}},
		{name: "failed close handler", log: &websocket.CloseLog{Actions: failedHandler}, failure: scriptError},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for range 10 {
				require.Equal(t, tc.failure, tc.log.Failure())
			}
		})
	}
}

func TestMessageLog_Title(t *testing.T) {
	l := &websocket.MessageLog{Channel: "/chats/general"}

	require.Equal(t, "/chats/general", l.Title())
}

func TestConnectionLog_Title(t *testing.T) {
	// the search shows both events of a connection, they must be told apart
	require.Equal(t, "Connect to /chats/general", (&websocket.ConnectLog{Channel: "/chats/general"}).Title())
	require.Equal(t, "Close /chats/general", (&websocket.CloseLog{Channel: "/chats/general"}).Title())
}
