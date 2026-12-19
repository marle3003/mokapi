package asyncapi3

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type ChannelRef struct {
	dynamic.Reference[*ChannelRef]
	Value *Channel
}

type Channel struct {
	// the map key name
	Name        string                   `yaml:"-" json:"-"`
	Title       string                   `yaml:"title,omitempty" json:"title,omitempty"`
	Address     string                   `yaml:"address,omitempty" json:"address,omitempty"`
	Summary     string                   `yaml:"summary,omitempty" json:"summary,omitempty"`
	Description string                   `yaml:"description,omitempty" json:"description,omitempty"`
	Servers     []*ServerRef             `yaml:"servers,omitempty" json:"servers,omitempty"`
	Messages    map[string]*MessageRef   `yaml:"messages,omitempty" json:"messages,omitempty"`
	Parameters  map[string]*ParameterRef `yaml:"parameters,omitempty" json:"parameters,omitempty"`
	Bindings    *ChannelBindings         `yaml:"bindings,omitempty" json:"bindings,omitempty"`

	Tags         []*TagRef         `yaml:"tags,omitempty" json:"tags,omitempty"`
	ExternalDocs []*ExternalDocRef `yaml:"externalDocs,omitempty" json:"externalDocs,omitempty"`
	Config       *Config           `yaml:"-" json:"-"`
}

func (r *ChannelRef) UnmarshalYAML(node *yaml.Node) error {
	return r.Reference.UnmarshalYaml(node, &r.Value)
}

func (r *ChannelRef) UnmarshalJSON(b []byte) error {
	return r.Reference.UnmarshalJson(b, &r.Value)
}

func (r *ChannelRef) MarshalJSON() ([]byte, error) {
	if r.Value != nil {
		return json.Marshal(r.Value)
	}
	return json.Marshal(r.Reference)
}

func (r *ChannelRef) MarshalYAML() (any, error) {
	if r.Value != nil {
		return r.Value, nil
	}
	return r.Reference, nil
}

func (r *ChannelRef) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}
	if len(r.Ref) > 0 {
		resolved, err := r.Resolve(config, reader)
		if err != nil {
			return err
		}
		r.Value = resolved.Value
		return nil
	}
	return r.Value.Parse(config, reader)
}

func (c *Channel) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if c == nil {
		return nil
	}

	c.Servers = removeNilElements(c.Servers)
	removeNilEntries(c.Messages)
	removeNilEntries(c.Parameters)
	c.Tags = removeNilElements(c.Tags)
	c.ExternalDocs = removeNilElements(c.ExternalDocs)

	for _, s := range c.Servers {
		if err := s.Parse(config, reader); err != nil {
			return err
		}
	}

	for _, msg := range c.Messages {
		if err := msg.Parse(config, reader); err != nil {
			return err
		}
	}

	for _, p := range c.Parameters {
		if err := p.Parse(config, reader); err != nil {
			return err
		}
	}

	return nil
}

func (c *Channel) GetName() string {
	if c.Address != "" {
		return c.Address
	}
	if c.Name != "" {
		return c.Name
	}
	return c.Title
}

func (c *Channel) IsChannelAvailable(protocol string) bool {
	if len(c.Servers) == 0 {
		return true
	}

	for _, v := range c.Servers {
		if v.Value == nil {
			continue
		}
		if protocol == v.Value.Protocol {
			return true
		}
	}
	return false
}

func (c *Channel) ResolveAddress() string {
	if c.Address != "" {
		return c.Address
	}
	return c.Name
}

// IsNameValid use if channel contains parameters
func (c *Channel) IsNameValid(topic string) error {
	address := c.ResolveAddress()

	// Find all {param} names
	re := regexp.MustCompile(`\{([^}]+)\}`)

	// Replace {param} with regex group
	pattern := "^" + re.ReplaceAllString(address, `([^/]+)`) + "$"
	re = regexp.MustCompile(pattern)

	match := re.FindStringSubmatch(topic)
	if match == nil {
		return fmt.Errorf("does not match channel address expression '%s'", address)
	}
	return nil
}

var paramRe = regexp.MustCompile(`\{([^}]+)\}`)

func (c *Channel) ExtractParams(topicName string) (map[string]string, error) {
	address := c.ResolveAddress()

	var b strings.Builder
	var names []string
	b.WriteString("^")
	last := 0
	for _, m := range paramRe.FindAllStringSubmatchIndex(address, -1) {
		// m[0]:m[1] = "{name}", m[2]:m[3] = "name"
		b.WriteString(regexp.QuoteMeta(address[last:m[0]]))
		b.WriteString(`([^/]+?)`)
		names = append(names, address[m[2]:m[3]])
		last = m[1]
	}
	b.WriteString(regexp.QuoteMeta(address[last:]))
	b.WriteString("$")

	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}

	match := re.FindStringSubmatch(topicName)
	if match == nil {
		// path parameters are always required
		return nil, fmt.Errorf("channel name does not match channel address expression")
	}

	// Build result map
	params := map[string]string{}
	for i, name := range names {
		params[name] = match[i+1]
	}

	return params, nil
}

// GetMessage returns the message registered under the given key in channels.<channel>.messages.
func (c *Channel) GetMessage(id string) (*Message, error) {
	if ref, ok := c.Messages[id]; ok && ref != nil && ref.Value != nil {
		return ref.Value, nil
	}
	return nil, fmt.Errorf("message '%v' not found in channel '%v'", id, c.GetName())
}

// MessageId returns the key of the message in channels.<channel>.messages, empty if the
// channel doesn't have the message.
func (c *Channel) MessageId(msg *Message) string {
	if msg == nil {
		return ""
	}
	for _, id := range c.messageIds() {
		if ref := c.Messages[id]; ref != nil && ref.Value == msg {
			return id
		}
	}
	return ""
}

// GetMessageByPayload returns the first message the value is valid for. Messages are tried
// in this order: operations with action send before receive, then the order of the
// operations in the document, then the order of their messages. A channel without
// operations tries its own messages in document order. A message without payload schema
// accepts every value.
func (c *Channel) GetMessageByPayload(value any) (*Message, error) {
	var validationErr error
	for _, msg := range c.candidateMessages() {
		if validationErr = msg.ValidatePayload(value); validationErr == nil {
			return msg, nil
		}
	}

	if validationErr != nil {
		return nil, fmt.Errorf("message validation failed:\n\n%w", validationErr)
	}
	if value != nil {
		return nil, nil
	}
	return nil, fmt.Errorf("channel defines no message schema; define a message payload in the channel or provide an explicit message")
}

func (c *Channel) candidateMessages() []*Message {
	var result []*Message
	for _, op := range c.sortedOperations() {
		result = append(result, op.messagesOf(c)...)
	}
	if len(result) == 0 {
		return c.orderedMessages()
	}
	return result
}

// sortedOperations returns the send and receive operations of the channel, send first,
// then in document order. Operations created without a document have no order, the name
// decides then so the result never depends on map iteration.
func (c *Channel) sortedOperations() []*Operation {
	names := c.sortedOperationNames()
	result := make([]*Operation, len(names))
	for i, name := range names {
		result[i] = c.Config.Operations[name].Value
	}
	return result
}

// sortedOperationNames returns the keys of sortedOperations.
func (c *Channel) sortedOperationNames() []string {
	if c.Config == nil {
		return nil
	}

	names := make([]string, 0, len(c.Config.Operations))
	for name, ref := range c.Config.Operations {
		if ref != nil && ref.Value != nil && ref.Value.refersTo(c) &&
			(ref.Value.Action == "send" || ref.Value.Action == "receive") {
			names = append(names, name)
		}
	}
	ops := c.Config.Operations
	sort.Slice(names, func(i, j int) bool {
		a, b := ops[names[i]], ops[names[j]]
		switch {
		case a.precedes(b):
			return true
		case b.precedes(a):
			return false
		}
		return names[i] < names[j]
	})
	return names
}

func (c *Channel) orderedMessages() []*Message {
	var result []*Message
	for _, id := range c.messageIds() {
		if ref := c.Messages[id]; ref != nil && ref.Value != nil {
			result = append(result, ref.Value)
		}
	}
	return result
}

// messageIds returns the keys of the messages in document order, the key decides if
// messages have no order.
func (c *Channel) messageIds() []string {
	ids := make([]string, 0, len(c.Messages))
	for id := range c.Messages {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := c.Messages[ids[i]], c.Messages[ids[j]]
		if a != nil && b != nil && a.order != b.order {
			return a.order < b.order
		}
		return ids[i] < ids[j]
	})
	return ids
}

// setMessageOrder numbers the messages in the order of their keys.
func (c *Channel) setMessageOrder(keys []string) {
	for i, key := range keys {
		if ref := c.Messages[key]; ref != nil {
			ref.order = i
		}
	}
}

func (c *Channel) lastMessageOrder() int {
	last := -1
	for _, ref := range c.Messages {
		if ref != nil && ref.order > last {
			last = ref.order
		}
	}
	return last
}

func (c *Channel) UnmarshalYAML(node *yaml.Node) error {
	type alias Channel
	a := alias(*c)
	if err := node.Decode(&a); err != nil {
		return err
	}
	*c = Channel(a)
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "messages" {
			c.setMessageOrder(yamlKeys(node.Content[i+1]))
		}
	}
	return nil
}

func (c *Channel) UnmarshalJSON(b []byte) error {
	type alias Channel
	a := alias(*c)
	if err := dynamic.UnmarshalJSON(b, &a); err != nil {
		return err
	}
	*c = Channel(a)

	var doc struct {
		Messages json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(b, &doc); err == nil {
		c.setMessageOrder(jsonKeys(doc.Messages))
	}
	return nil
}
