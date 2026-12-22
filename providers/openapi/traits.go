package openapi

import "mokapi/runtime/events"

// Values of the trait "type" of an HTTP event. Stores and queries use them to keep the messages of
// a stream apart from the request that started the stream.
const (
	TypeRequest       = "request"
	TypeStreamMessage = "stream-message"
	// TypeClient is a request that a script sends, not one that Mokapi receives.
	TypeClient = "client"
)

// NewRequestTraits returns the traits of the event of an HTTP request.
func NewRequestTraits() events.Traits {
	return events.NewTraits().WithNamespace("http").WithType(TypeRequest)
}

// NewClientTraits returns the traits of the event of an HTTP request that the script sends.
func NewClientTraits(script string) events.Traits {
	return events.NewTraits().WithNamespace("http").WithType(TypeClient).WithName(script)
}

// NewStreamMessageTraits returns the traits of the event of a single message of an HTTP stream.
func NewStreamMessageTraits() events.Traits {
	return events.NewTraits().WithNamespace("http").WithType(TypeStreamMessage)
}
