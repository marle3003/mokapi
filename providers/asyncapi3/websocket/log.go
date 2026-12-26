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

type LogValue struct {
	Value  string `json:"value"`
	Binary []byte `json:"binary"`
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

// Failure returns why the close handler failed, nil if it did not. A connection that the server
// closed because of a message is no failure of its own, the message has it.
func (l *CloseLog) Failure() *events.Failure {
	return common.HandlerFailure(l.Actions)
}
