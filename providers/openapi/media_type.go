package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/encoding"
	"mokapi/schema/json/parser"
	"slices"

	"gopkg.in/yaml.v3"
)

type MediaType struct {
	Schema *schema.Schema `yaml:"schema,omitempty" json:"schema,omitempty"`
	// ItemSchema describes one item of a sequential media type such as text/event-stream (OpenAPI 3.2).
	ItemSchema *schema.Schema `yaml:"itemSchema,omitempty" json:"itemSchema,omitempty"`
	Example    *ExampleValue  `yaml:"example,omitempty" json:"example,omitempty"`
	Examples   Examples       `yaml:"examples,omitempty" json:"examples,omitempty"`
	// ExamplesOrder preserves the order examples appeared in the source document
	ExamplesOrder []string `yaml:"-" json:"-"`

	ContentType media.ContentType    `yaml:"-" json:"-"`
	Encoding    map[string]*Encoding `yaml:"encoding,omitempty" json:"encoding,omitempty"`
}

// recordExamplesOrderJSON stores the order of the examples of the media type object in data.
func (m *MediaType) recordExamplesOrderJSON(data []byte) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return
	}
	dec := json.NewDecoder(bytes.NewReader(fields["examples"]))
	if t, _ := dec.Token(); t != json.Delim('{') {
		return
	}
	for dec.More() {
		keyTok, _ := dec.Token()
		key, _ := keyTok.(string)
		m.ExamplesOrder = append(m.ExamplesOrder, key)

		// consume the value, otherwise the decoder's position desyncs
		var raw json.RawMessage
		_ = dec.Decode(&raw)
	}
}

// recordExamplesOrderYAML stores the order of the examples of the media type object node.
func (m *MediaType) recordExamplesOrderYAML(node *yaml.Node) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != "examples" {
			continue
		}
		examples := node.Content[i+1]
		for j := 0; j < len(examples.Content); j += 2 {
			m.ExamplesOrder = append(m.ExamplesOrder, examples.Content[j].Value)
		}
	}
}

func (m *MediaType) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if m == nil {
		return nil
	}

	scope := m.ContentType.String()
	config.OpenScope(scope)
	defer config.CloseScope()

	if err := m.Schema.Parse(config, reader); err != nil {
		return fmt.Errorf("parse schema failed: %s", err)
	}

	if err := m.ItemSchema.Parse(config, reader); err != nil {
		return fmt.Errorf("parse itemSchema failed: %s", err)
	}

	if err := m.Examples.parse(config, reader); err != nil {
		return err
	}

	return nil
}

func (m *MediaType) patch(patch *MediaType) {
	if m.ContentType.IsEmpty() {
		m.ContentType = cloneContentType(patch.ContentType)
	}
	if m.Encoding == nil {
		m.Encoding = cloneMap(patch.Encoding, (*Encoding).clone)
	} else {
		for name, e := range patch.Encoding {
			if existing, ok := m.Encoding[name]; ok {
				existing.patch(e)
			} else {
				m.Encoding[name] = e.clone()
			}
		}
	}

	if m.Schema == nil {
		m.Schema = patch.Schema.Clone()
	} else {
		m.Schema.Patch(patch.Schema)
	}

	if m.ItemSchema == nil {
		m.ItemSchema = patch.ItemSchema.Clone()
	} else {
		m.ItemSchema.Patch(patch.ItemSchema)
	}

	if patch.Example != nil && patch.Example.Value != nil {
		m.Example = clonePointer(patch.Example)
		if len(m.Examples) > 0 {
			m.Examples = nil
			m.ExamplesOrder = nil
		}
	}

	if m.Examples == nil && patch.Examples != nil {
		m.Examples = patch.Examples.clone()
		m.ExamplesOrder = slices.Clone(patch.ExamplesOrder)
		m.Example = nil
	} else if m.Examples != nil {
		m.Examples.patch(patch.Examples)
		// new examples are added after the existing ones
		for _, name := range patch.ExamplesOrder {
			if !slices.Contains(m.ExamplesOrder, name) {
				m.ExamplesOrder = append(m.ExamplesOrder, name)
			}
		}
		m.Example = nil
	}
}

func (m *MediaType) clone() *MediaType {
	if m == nil {
		return nil
	}
	c := *m
	c.Schema = m.Schema.Clone()
	c.ItemSchema = m.ItemSchema.Clone()
	c.Example = clonePointer(m.Example)
	c.Examples = m.Examples.clone()
	c.ExamplesOrder = slices.Clone(m.ExamplesOrder)
	c.ContentType = cloneContentType(m.ContentType)
	c.Encoding = cloneMap(m.Encoding, (*Encoding).clone)
	return &c
}

// StreamItemSchema returns the schema of one item of a streaming media type: itemSchema,
// otherwise schema, which in OpenAPI 3.0 and 3.1 documents describes one item as well.
func (m *MediaType) StreamItemSchema() *schema.Schema {
	if m.ItemSchema != nil {
		return m.ItemSchema
	}
	return m.Schema
}

// ExampleNames returns the names of the examples in the order of the source document. Examples
// without a recorded position (e.g. built in Go) follow in order of their names.
func (m *MediaType) ExampleNames() []string {
	var names []string
	for _, name := range m.ExamplesOrder {
		if _, ok := m.Examples[name]; ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Examples)) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func cloneContentType(c media.ContentType) media.ContentType {
	c.Parameters = maps.Clone(c.Parameters)
	return c
}

func (m *MediaType) ParseData(b []byte, contentType media.ContentType) (interface{}, error) {
	return m.parseData(b, contentType, false)
}

// parseData is ParseData with partial set: objects may lack properties, see parser.Parser.PartialObjects.
func (m *MediaType) parseData(b []byte, contentType media.ContentType, partial bool) (interface{}, error) {
	if !isDefaultContentType(m.ContentType) {
		if !contentType.IsDerivedFrom(m.ContentType) {
			return nil, fmt.Errorf("content type '%v' does not match: %v", m.ContentType, contentType)
		}
	}

	if contentType.IsXml() {
		return schema.UnmarshalXML(bytes.NewReader(b), m.Schema)
	}

	p := &parser.Parser{Schema: schema.ConvertToJsonSchema(m.Schema), ValidateAdditionalProperties: true, PartialObjects: partial}
	opts := []encoding.DecodeOptions{
		encoding.WithContentType(contentType),
		encoding.WithParser(p),
	}

	if contentType.Type == "text" {
		p.ConvertStringToNumber = true
	}
	if contentType.String() == "application/x-www-form-urlencoded" {
		p.ConvertStringToNumber = true
		opts = append(opts, encoding.WithDecodeFormUrlParam(urlValueDecoder{mt: m}.decode))
	}
	if contentType.Key() == "multipart/form-data" {
		opts = append(opts, encoding.WithDecodePart(multipartForm{mt: m}.decode))
	}

	return encoding.Decode(b, opts...)
}
