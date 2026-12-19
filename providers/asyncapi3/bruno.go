package asyncapi3

import (
	"fmt"
	"maps"
	"mokapi/export/bruno"
	"mokapi/media"
	"mokapi/schema/encoding"
	"mokapi/schema/json/generator"
	jsonSchema "mokapi/schema/json/schema"
	"mokapi/version"
	"net/url"
	"regexp"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

type BrunoExportOptions struct {
	BaseUrl string
}

var channelParameter = regexp.MustCompile(`\{([^}]+)}`)

// ExportBruno creates a Bruno collection with one WebSocket request per channel.
// Channels, operations and messages are Go maps, so they are sorted by key to get a stable result.
func (c *Config) ExportBruno(opt BrunoExportOptions) (bruno.Collection, error) {
	e := bruno.Collection{
		Version: new(version.New("1.0.0")),
		Info: bruno.Info{
			Name:    c.Info.Name,
			Summary: c.Info.Description,
			Version: c.Info.Version,
		},
		Bundled: true,
	}
	if c.Info.Contact != nil {
		e.Info.Authors = append(e.Info.Authors, bruno.Author{
			Name:  c.Info.Contact.Name,
			Email: c.Info.Contact.Email,
			Url:   c.Info.Contact.Url,
		})
	}

	e.SetServers(c.brunoServers(opt.BaseUrl))

	seq := 1
	for _, key := range slices.Sorted(maps.Keys(c.Channels)) {
		ch := c.Channels[key].Value
		if ch == nil || ch.Address == "" || !ch.IsChannelAvailable("ws") {
			continue
		}
		e.Items = append(e.Items, c.brunoItem(key, ch, seq))
		seq++
	}

	return e, nil
}

func (c *Config) brunoServers(baseUrl string) []bruno.Server {
	if c.Servers == nil {
		return nil
	}

	var servers []bruno.Server
	for it := c.Servers.Iter(); it.Next(); {
		ref := it.Value()
		if ref == nil || ref.Value == nil {
			continue
		}
		s := ref.Value
		protocol := strings.ToLower(s.Protocol)
		if protocol != "ws" && protocol != "wss" {
			continue
		}

		raw := protocol + "://" + s.Host + s.Pathname
		u, err := bruno.ResolveURL(raw, baseUrl, "ws")
		if err != nil {
			log.Debugf("failed to parse url %s: %s", raw, err)
			continue
		}

		name := s.Title
		if name == "" {
			name = s.Description
		}
		servers = append(servers, bruno.Server{PreferredName: name, Description: s.Description, BaseUrl: u})
	}
	return servers
}

func (c *Config) brunoItem(key string, ch *Channel, seq int) bruno.WebSocketItem {
	name := ch.Title
	if name == "" {
		name = key
	}

	return bruno.WebSocketItem{
		Info: &bruno.WebSocketInfo{
			Name:     name,
			Type:     "websocket",
			Sequence: seq,
		},
		WebSocket: &bruno.WebSocketDetail{
			Url:     "{{baseUrl}}" + brunoAddress(ch) + brunoQuery(ch),
			Headers: brunoHeaders(ch),
			Message: c.brunoMessages(ch),
		},
	}
}

func brunoAddress(ch *Channel) string {
	return channelParameter.ReplaceAllStringFunc(ch.Address, func(placeholder string) string {
		name := channelParameter.FindStringSubmatch(placeholder)[1]
		ref := ch.Parameters[name]
		if ref == nil || ref.Value == nil {
			return placeholder
		}
		p := ref.Value
		switch {
		case len(p.Examples) > 0:
			return p.Examples[0]
		case p.Default != "":
			return p.Default
		case len(p.Enum) > 0:
			return p.Enum[0]
		default:
			return placeholder
		}
	})
}

// brunoQuery appends the query values to the URL, because Bruno's WebSocket request has no query field.
func brunoQuery(ch *Channel) string {
	if ch.Bindings == nil || ch.Bindings.Websocket.Query == nil || ch.Bindings.Websocket.Query.Properties == nil {
		return ""
	}

	var params []string
	for it := ch.Bindings.Websocket.Query.Properties.Iter(); it.Next(); {
		value := brunoGenerateValue(it.Key(), it.Value())
		params = append(params, url.QueryEscape(it.Key())+"="+url.QueryEscape(value))
	}
	if len(params) == 0 {
		return ""
	}
	return "?" + strings.Join(params, "&")
}

func brunoHeaders(ch *Channel) []bruno.HttpRequestHeader {
	if ch.Bindings == nil || ch.Bindings.Websocket.Headers == nil || ch.Bindings.Websocket.Headers.Properties == nil {
		return nil
	}

	var headers []bruno.HttpRequestHeader
	for it := ch.Bindings.Websocket.Headers.Properties.Iter(); it.Next(); {
		headers = append(headers, bruno.HttpRequestHeader{
			Name:  it.Key(),
			Value: brunoGenerateValue(it.Key(), it.Value()),
		})
	}
	return headers
}

// brunoGenerateValue creates a query or header value. Arrays are joined with a comma,
// the way the WebSocket store reads them.
func brunoGenerateValue(name string, s *jsonSchema.Schema) string {
	v, err := generator.New(&generator.Request{Schema: s})
	if err != nil {
		log.Debugf("failed to create random data for %s: %v", name, err)
		return ""
	}
	if list, ok := v.([]any); ok {
		values := make([]string, len(list))
		for i, item := range list {
			values[i] = fmt.Sprintf("%v", item)
		}
		return strings.Join(values, ",")
	}
	return fmt.Sprintf("%v", v)
}

func (c *Config) brunoMessages(ch *Channel) []bruno.WebSocketMessageVariant {
	var variants []bruno.WebSocketMessageVariant
	seen := map[*Message]bool{}
	for _, ref := range c.clientMessages(ch) {
		if ref.Value == nil || seen[ref.Value] {
			continue
		}
		seen[ref.Value] = true

		variant, ok := c.brunoMessage(ch, ref)
		if !ok {
			continue
		}
		variants = append(variants, variant)
	}
	if len(variants) > 0 {
		variants[0].Selected = true
	}
	return variants
}

// clientMessages returns the messages a client can send to the channel: the messages of its
// receive operations (Mokapi receives), or all channel messages if no operation is defined for it.
func (c *Config) clientMessages(ch *Channel) []*MessageRef {
	var messages []*MessageRef
	hasOperation := false
	for _, key := range slices.Sorted(maps.Keys(c.Operations)) {
		op := c.Operations[key].Value
		if op == nil || op.Channel == nil || op.Channel.Value != ch {
			continue
		}
		hasOperation = true
		if op.Action != "receive" {
			continue
		}
		if op.CoversAllChannelMessages() {
			messages = append(messages, channelMessages(ch)...)
		} else {
			messages = append(messages, op.Messages...)
		}
	}

	if !hasOperation {
		return channelMessages(ch)
	}
	return messages
}

func channelMessages(ch *Channel) []*MessageRef {
	var messages []*MessageRef
	for _, key := range slices.Sorted(maps.Keys(ch.Messages)) {
		messages = append(messages, ch.Messages[key])
	}
	return messages
}

func (c *Config) brunoMessage(ch *Channel, ref *MessageRef) (bruno.WebSocketMessageVariant, bool) {
	msg := ref.Value

	contentType := msg.ContentType
	if contentType == "" {
		contentType = c.DefaultContentType
	}
	if contentType == "" {
		contentType = DefaultContentType
	}
	ct := media.ParseContentType(contentType)
	if bruno.MessageType(contentType) == "text" && ct.Type != "text" {
		log.Debugf("skip message %s: content type %s is not supported by Bruno", messageKey(ch, ref), contentType)
		return bruno.WebSocketMessageVariant{}, false
	}

	data, err := brunoPayload(msg, ct)
	if err != nil {
		log.Debugf("skip message %s: failed to create payload: %v", messageKey(ch, ref), err)
		return bruno.WebSocketMessageVariant{}, false
	}

	title := msg.Title
	if title == "" {
		title = msg.Name
	}
	if title == "" {
		title = messageKey(ch, ref)
	}

	return bruno.WebSocketMessageVariant{
		Title: title,
		Message: bruno.WebSocketMessage{
			Type: bruno.MessageType(contentType),
			Data: string(data),
		},
	}, true
}

// messageKey returns the key of the message in the channel, or the name of the component it refers to.
func messageKey(ch *Channel, ref *MessageRef) string {
	for key, m := range ch.Messages {
		if m.Value == ref.Value {
			return key
		}
	}
	return ref.Ref[strings.LastIndex(ref.Ref, "/")+1:]
}

// brunoPayload uses the first example of the message, otherwise generates data from the payload schema.
// The text is encoded with the JSON schema, also for Avro, because Bruno sends text and Mokapi
// reads it with the content type of the message.
func brunoPayload(msg *Message, ct media.ContentType) ([]byte, error) {
	s, err := msg.Payload.JsonSchema()
	if err != nil {
		return nil, err
	}

	v, ok := examplePayload(msg)
	if ok {
		if text, isString := v.(string); isString {
			return []byte(text), nil
		}
	} else if v, err = generator.New(&generator.Request{Schema: s}); err != nil {
		return nil, err
	}
	return encoding.NewEncoder(s).Write(v, ct)
}

func examplePayload(msg *Message) (any, bool) {
	if len(msg.Examples) == 0 {
		return nil, false
	}
	example, ok := msg.Examples[0].(map[string]any)
	if !ok {
		return nil, false
	}
	payload, ok := example["payload"]
	return payload, ok
}
