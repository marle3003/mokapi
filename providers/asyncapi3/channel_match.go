package asyncapi3

import (
	"maps"
	"slices"
	"strings"
)

// MatchChannel finds the channel that serves path for the protocol: a channel without
// parameters by its address, otherwise a parameterized channel whose address pattern matches.
// Literal channels win over parameterized ones, parameterized ones are tried in the order of
// their address so the result never depends on map iteration.
func (c *Config) MatchChannel(path, protocol string) (*Channel, map[string]string, bool) {
	var parameterized []*Channel
	for _, key := range slices.Sorted(maps.Keys(c.Channels)) {
		ref := c.Channels[key]
		if ref == nil || ref.Value == nil || !ref.Value.IsChannelAvailable(protocol) {
			continue
		}
		if len(ref.Value.Parameters) > 0 {
			parameterized = append(parameterized, ref.Value)
		} else if StaticPath(key, ref.Value) == path {
			return ref.Value, nil, true
		}
	}

	slices.SortStableFunc(parameterized, func(a, b *Channel) int {
		return strings.Compare(a.ResolveAddress(), b.ResolveAddress())
	})
	for _, ch := range parameterized {
		if params, err := ch.ExtractParams(path); err == nil {
			return ch, params, true
		}
	}
	return nil, nil, false
}

// StaticPath returns the path a channel without parameters is served at.
func StaticPath(key string, c *Channel) string {
	if c.Address != "" {
		return c.Address
	}
	return key
}

// MessageCandidate is a message a client or server may send on a channel and the operation
// that allows it. Operation is empty if the channel defines no operation at all.
type MessageCandidate struct {
	Operation string
	Message   *Message
	MessageId string
}

// MessageCandidates returns the messages the operations with the given action ("send" or
// "receive") allow, in the order of sortedOperations. An operation without "messages" covers
// all messages of the channel. A channel without any operation allows all its messages.
func (c *Channel) MessageCandidates(action string) []MessageCandidate {
	names := c.sortedOperationNames()
	if len(names) == 0 {
		return c.candidatesOf("", c.orderedMessages())
	}

	var result []MessageCandidate
	for _, name := range names {
		op := c.Config.Operations[name].Value
		if op.Action != action {
			continue
		}
		result = append(result, c.candidatesOf(name, op.messagesOf(c))...)
	}
	return result
}

func (c *Channel) candidatesOf(operation string, messages []*Message) []MessageCandidate {
	result := make([]MessageCandidate, 0, len(messages))
	for _, msg := range messages {
		result = append(result, MessageCandidate{Operation: operation, Message: msg, MessageId: c.MessageId(msg)})
	}
	return result
}

// messagesOf returns the messages the operation lists, or all messages of the channel if it
// leaves "messages" out.
func (o *Operation) messagesOf(c *Channel) []*Message {
	if o.CoversAllChannelMessages() {
		return c.orderedMessages()
	}
	var result []*Message
	for _, ref := range o.Messages {
		if ref != nil && ref.Value != nil {
			result = append(result, ref.Value)
		}
	}
	return result
}
