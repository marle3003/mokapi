package websocket

import (
	"encoding/json"
	"fmt"
	"maps"
	"mokapi/engine/common"
	"mokapi/runtime/events"
	"slices"
	"strings"
	"sync"
)

type Direction string

const (
	Receive Direction = "receive"
	Send    Direction = "send"
)

// actionLog holds the actions of an event handler. A log is stored in the event store
// before the handler has finished, so the actions are attached later while readers
// (e.g. the dashboard API) may already access the log.
type actionLog struct {
	m       sync.Mutex
	actions []*common.Action
}

func (l *actionLog) SetActions(actions []*common.Action) {
	l.m.Lock()
	defer l.m.Unlock()
	l.actions = actions
}

func (l *actionLog) GetActions() []*common.Action {
	l.m.Lock()
	defer l.m.Unlock()
	return l.actions
}

// actionsSize is the estimate of the bytes of the actions, read under the lock.
func (l *actionLog) actionsSize() int {
	return common.ActionsSize(l.GetActions())
}

type MessageLog struct {
	actionLog
	Channel   string
	Message   *LogValue
	MessageId string
	Direction Direction
	Client    ClientLog
	Api       string
	// [messageId]error
	ValidationErrors map[string]string
	// Script is the file of the script that sent the message, empty for handler messages
	Script string
}

func (l *MessageLog) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Channel          string            `json:"channel"`
		Message          *LogValue         `json:"message"`
		MessageId        string            `json:"messageId"`
		Direction        Direction         `json:"direction"`
		Client           ClientLog         `json:"client"`
		Api              string            `json:"api"`
		Actions          []*common.Action  `json:"actions"`
		ValidationErrors map[string]string `json:"validationErrors,omitempty"`
		Script           string            `json:"script,omitempty"`
	}{l.Channel, l.Message, l.MessageId, l.Direction, l.Client, l.Api, l.GetActions(), l.ValidationErrors, l.Script})
}

// Size is the estimate of the bytes of the message. Channel, message and validation errors are
// final when the log is stored, only the actions are set later.
func (l *MessageLog) Size() int {
	n := len(l.Channel) + l.Message.Size() + len(l.MessageId) + len(l.Direction) + l.Client.size() + len(l.Api) + len(l.Script)
	return n + events.SizeOf(l.ValidationErrors) + l.actionsSize()
}

// IndexFields makes the payload searchable. A message without text is searched by its bytes, like
// in a Kafka record.
func (l *MessageLog) IndexFields() map[string]any {
	if l.Message == nil {
		return map[string]any{"message": ""}
	}
	return map[string]any{"message": events.IndexPayload(l.Message.Value, l.Message.Binary)}
}

// Failure returns why the message is invalid or its handler failed, nil if neither.
func (l *MessageLog) Failure() *events.Failure {
	if len(l.ValidationErrors) == 0 {
		return common.HandlerFailure(l.GetActions())
	}
	// messages of the channel can refuse for the same reason, which is named once
	reasons := make([]string, 0, len(l.ValidationErrors))
	for _, messageId := range slices.Sorted(maps.Keys(l.ValidationErrors)) {
		if reason := l.ValidationErrors[messageId]; !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
	}
	return &events.Failure{Status: "Invalid message", Reason: strings.Join(reasons, "\n")}
}

type MessageLogInfo struct {
	Channel          string            `json:"channel"`
	Message          *LogValue         `json:"message"`
	Direction        Direction         `json:"direction"`
	Client           ClientLog         `json:"client"`
	ValidationErrors map[string]string `json:"validationErrors,omitempty"`
}

type ClientLog struct {
	Id      string         `json:"id"`
	Query   map[string]any `json:"query"`
	Header  map[string]any `json:"header"`
	Address string         `json:"address"`
	Server  string         `json:"server"`
}

// size counts the maps of the connection once for every event, they are shared by all events of
// the connection.
func (c ClientLog) size() int {
	return len(c.Id) + events.SizeOf(c.Query) + events.SizeOf(c.Header) + len(c.Address) + len(c.Server)
}

type LogValue struct {
	Value  string `json:"value"`
	Binary []byte `json:"binary"`
}

// Size is the estimate of the bytes of a value, 0 for nil.
func (v *LogValue) Size() int {
	if v == nil {
		return 0
	}
	return len(v.Value) + len(v.Binary)
}

func (l *MessageLog) Title() string {
	return l.Channel
}

func messageLog(c *Channel, data []byte, messageId string, client *Client, direction Direction) *MessageLog {
	l := &MessageLog{
		Channel: c.Name,
		Message: &LogValue{
			Value:  string(data),
			Binary: data,
		},
		MessageId: messageId,
		Api:       c.api,
		Client:    clientLog(client),
		Direction: direction,
	}
	return l
}

func clientLog(c *Client) ClientLog {
	return ClientLog{
		Id:      c.Id,
		Query:   c.Query,
		Header:  c.Headers,
		Address: c.RemoteAddr,
		Server:  c.ServerAddr,
	}
}

type ConnectLog struct {
	actionLog
	Type    string
	Channel string
	Client  ClientLog
	Api     string
}

func (l *ConnectLog) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type    string           `json:"type"`
		Channel string           `json:"channel"`
		Client  ClientLog        `json:"client"`
		Api     string           `json:"api"`
		Actions []*common.Action `json:"actions"`
	}{l.Type, l.Channel, l.Client, l.Api, l.GetActions()})
}

func connectLog(c *Channel, client *Client) *ConnectLog {
	return &ConnectLog{
		Type:    "connect",
		Channel: c.Name,
		Client:  clientLog(client),
		Api:     c.api,
	}
}

func (l *ConnectLog) Title() string {
	return fmt.Sprintf("Connect to %s", l.Channel)
}

// Size is the estimate of the bytes of the log. The actions are set after the log is stored.
func (l *ConnectLog) Size() int {
	return len(l.Type) + len(l.Channel) + l.Client.size() + len(l.Api) + l.actionsSize()
}

// Failure returns why the connect handler failed, nil if it did not.
func (l *ConnectLog) Failure() *events.Failure {
	return common.HandlerFailure(l.GetActions())
}

type CloseLog struct {
	Type     string           `json:"type"`
	Channel  string           `json:"channel"`
	Reason   string           `json:"reason"`
	ClosedBy string           `json:"closedBy"`
	Client   ClientLog        `json:"client"`
	Api      string           `json:"api"`
	Actions  []*common.Action `json:"actions"`
}

func closeLog(c *Channel, client *Client, reason, closedBy string) *CloseLog {
	return &CloseLog{
		Type:     "close",
		Channel:  c.Name,
		Client:   clientLog(client),
		Api:      c.api,
		Reason:   reason,
		ClosedBy: closedBy,
	}
}

func (l *CloseLog) Title() string {
	return fmt.Sprintf("Close %s", l.Channel)
}

// Size is the estimate of the bytes of the log. It is complete when it is stored.
func (l *CloseLog) Size() int {
	n := len(l.Type) + len(l.Channel) + len(l.Reason) + len(l.ClosedBy) + l.Client.size() + len(l.Api)
	return n + common.ActionsSize(l.Actions)
}

// Failure returns why the close handler failed, nil if it did not. A connection that the server
// closed because of a message is no failure of its own, the message has it.
func (l *CloseLog) Failure() *events.Failure {
	return common.HandlerFailure(l.Actions)
}
