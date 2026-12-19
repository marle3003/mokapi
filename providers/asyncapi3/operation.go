package asyncapi3

import (
	"bytes"
	"encoding/json"
	"mokapi/config/dynamic"

	"gopkg.in/yaml.v3"
)

type OperationRef struct {
	dynamic.Reference[*OperationRef]
	Value *Operation

	// position of the operation in the document (merged configs: after the operations of
	// the files before); maps lose the order, but operations are chosen by it
	order int
}

type Operation struct {
	Action      string               `yaml:"action,omitempty" json:"action,omitempty"`
	Channel     *ChannelRef          `yaml:"channel,omitempty" json:"channel,omitempty"`
	Title       string               `yaml:"title,omitempty" json:"title,omitempty"`
	Summary     string               `yaml:"summary,omitempty" json:"summary,omitempty"`
	Description string               `yaml:"description,omitempty" json:"description,omitempty"`
	Bindings    *OperationBindings   `yaml:"bindings,omitempty" json:"bindings,omitempty"`
	Traits      []*OperationTraitRef `yaml:"traits,omitempty" json:"traits,omitempty"`
	Messages    []*MessageRef        `yaml:"messages,omitempty" json:"messages,omitempty"`

	ExternalDocs []*ExternalDocRef `yaml:"externalDocs,omitempty" json:"externalDocs,omitempty"`
}

type OperationTraitRef struct {
	dynamic.Reference[*OperationTraitRef]
	Value *OperationTrait
}

type OperationTrait struct {
	Channel     *ChannelRef        `yaml:"channel,omitempty" json:"channel,omitempty"`
	Title       string             `yaml:"title,omitempty" json:"title,omitempty"`
	Summary     string             `yaml:"summary,omitempty" json:"summary,omitempty"`
	Description string             `yaml:"description,omitempty" json:"description,omitempty"`
	Bindings    *OperationBindings `yaml:"bindings,omitempty" json:"bindings,omitempty"`

	ExternalDocs []*ExternalDocRef `yaml:"externalDocs,omitempty" json:"externalDocs,omitempty"`
}

func (r *OperationRef) UnmarshalYAML(node *yaml.Node) error {
	return r.Reference.UnmarshalYaml(node, &r.Value)
}

func (r *OperationRef) UnmarshalJSON(b []byte) error {
	return r.Reference.UnmarshalJson(b, &r.Value)
}

func (r *OperationRef) MarshalJSON() ([]byte, error) {
	if r.Value != nil {
		return json.Marshal(r.Value)
	}
	return json.Marshal(r.Reference)
}

func (r *OperationRef) MarshalYAML() (any, error) {
	if r.Value != nil {
		return r.Value, nil
	}
	return r.Reference, nil
}

func (r *OperationTraitRef) UnmarshalYAML(node *yaml.Node) error {
	return r.Reference.UnmarshalYaml(node, &r.Value)
}

func (r *OperationTraitRef) UnmarshalJSON(b []byte) error {
	return r.Reference.UnmarshalJson(b, &r.Value)
}

func (r *OperationTraitRef) MarshalJSON() ([]byte, error) {
	if r.Value != nil {
		return json.Marshal(r.Value)
	}
	return json.Marshal(r.Reference)
}

func (r *OperationTraitRef) MarshalYAML() (any, error) {
	if r.Value != nil {
		return r.Value, nil
	}
	return r.Reference, nil
}

func (r *OperationRef) Parse(config *dynamic.Config, reader dynamic.Reader) error {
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

func (o *Operation) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if o == nil {
		return nil
	}

	if o.Channel != nil && len(o.Channel.Ref) > 0 {
		r := dynamic.Reference[ChannelRef]{Ref: o.Channel.Ref}
		resolved, err := r.Resolve(config, reader)
		if err != nil {
			return err
		}
		o.Channel.Value = resolved.Value
	}

	o.Messages = removeNilElements(o.Messages)
	o.Traits = removeNilElements(o.Traits)
	o.ExternalDocs = removeNilElements(o.ExternalDocs)

	for _, msg := range o.Messages {
		if err := msg.Parse(config, reader); err != nil {
			return err
		}
	}

	for _, trait := range o.Traits {
		if err := trait.Parse(config, reader); err != nil {
			return err
		}
		o.applyTrait(trait.Value)
	}

	return nil
}

func (r *OperationTraitRef) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if len(r.Ref) > 0 {
		resolved, err := r.Resolve(config, reader)
		if err != nil {
			return err
		}
		r.Value = resolved.Value
		return nil
	}
	if r.Value != nil {
		r.Value.ExternalDocs = removeNilElements(r.Value.ExternalDocs)
	}
	return nil
}

func (o *Operation) applyTrait(trait *OperationTrait) {
	if trait == nil {
		return
	}

	if len(o.Title) == 0 {
		o.Title = trait.Title
	}
	if len(o.Summary) == 0 {
		o.Summary = trait.Summary
	}
	if len(o.Description) == 0 {
		o.Description = trait.Description
	}

	o.ExternalDocs = append(o.ExternalDocs, trait.ExternalDocs...)

	if o.Bindings == nil {
		o.Bindings = trait.Bindings
	} else if trait.Bindings != nil {
		o.Bindings.Mqtt.applyTrait(trait.Bindings.Mqtt)
		if o.Bindings.Kafka.ClientId == nil {
			o.Bindings.Kafka.ClientId = trait.Bindings.Kafka.ClientId
		}
		if o.Bindings.Kafka.GroupId == nil {
			o.Bindings.Kafka.GroupId = trait.Bindings.Kafka.GroupId
		}
	}
}

// setOperationOrder numbers the operations in the order of their names.
func (c *Config) setOperationOrder(names []string) {
	for i, name := range names {
		if op := c.Operations[name]; op != nil {
			op.order = i
		}
	}
}

func yamlOperationNames(node *yaml.Node) []string {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "operations" {
			return yamlKeys(node.Content[i+1])
		}
	}
	return nil
}

func jsonOperationNames(b []byte) []string {
	var doc struct {
		Operations json.RawMessage `json:"operations"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil
	}
	return jsonKeys(doc.Operations)
}

// yamlKeys returns the keys of a mapping in document order.
func yamlKeys(node *yaml.Node) []string {
	var keys []string
	for i := 0; i+1 < len(node.Content); i += 2 {
		keys = append(keys, node.Content[i].Value)
	}
	return keys
}

// jsonKeys returns the keys of an object in document order.
func jsonKeys(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}

	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var keys []string
	for d.More() {
		key, err := d.Token()
		if err != nil {
			break
		}
		keys = append(keys, key.(string))
		var skip json.RawMessage
		if err = d.Decode(&skip); err != nil {
			break
		}
	}
	return keys
}

func (c *Config) lastOperationOrder() int {
	last := -1
	for _, op := range c.Operations {
		if op != nil && op.order > last {
			last = op.order
		}
	}
	return last
}

// OperationFor returns the operation that describes how messages of this channel are
// handled, or nil if the channel has no operation. Operations that don't list the message
// don't count; an operation without messages covers all messages of the channel. A nil
// message matches every operation of the channel. Operations with action send win over
// receive, then the order in the document decides.
func (c *Channel) OperationFor(msg *Message) *Operation {
	if c.Config == nil {
		return nil
	}

	var candidates []*OperationRef
	for _, ref := range c.Config.Operations {
		if ref != nil && ref.Value != nil && ref.Value.refersTo(c) && ref.Value.includes(msg) {
			candidates = append(candidates, ref)
		}
	}
	if len(candidates) == 0 {
		return nil
	}

	best := candidates[0]
	for _, ref := range candidates[1:] {
		if ref.precedes(best) {
			best = ref
		}
	}
	return best.Value
}

func (o *Operation) refersTo(c *Channel) bool {
	return o.Channel != nil && o.Channel.Value == c
}

// CoversAllChannelMessages reports whether the operation leaves out "messages" and so
// applies to every message of its channel. AsyncAPI 3.1.0: an explicit empty list
// (messages: []) means the operation has no messages.
func (o *Operation) CoversAllChannelMessages() bool {
	return o.Messages == nil
}

func (o *Operation) includes(msg *Message) bool {
	if msg == nil || o.CoversAllChannelMessages() {
		return true
	}
	for _, m := range o.Messages {
		if m != nil && m.Value == msg {
			return true
		}
	}
	return false
}

// precedes is true if r is preferred to other: send before receive, then document order.
func (r *OperationRef) precedes(other *OperationRef) bool {
	if r.Value.Action != other.Value.Action {
		return r.Value.Action == "send"
	}
	return r.order < other.order
}
