package dynamic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"gopkg.in/yaml.v3"
)

// ErrTypeUnknown is the error of a reference that accepts several types and leads to a value whose file doesn't
// say which one it has.
var ErrTypeUnknown = errors.New("the type of the value is unknown")

// untyped is the data of a file without a header that is only known by the names in it, e.g. a file
// that holds schemas. What a reference leads to is decoded from the content of the file.
type untyped struct{}

func (u *untyped) UnmarshalYAML(n *yaml.Node) error {
	// decoding the names finds the one that is defined twice
	return n.Decode(&map[string]yaml.Node{})
}

func (u *untyped) UnmarshalJSON(b []byte) error {
	return UnmarshalJSON(b, &map[string]json.RawMessage{})
}

// content is the text of one version of a file without a header. The type of its data depends on who
// has read the file first, so a reference that needs another type, or a name that the type doesn't
// know, is decoded from the content. Its nodes are built when they are needed first.
type content struct {
	path string
	// isTemplate tells that the text is rendered, so its lines aren't the ones of the file
	isTemplate bool
	root       func() (contentNode, error)
}

// contentNode is a value of the content.
type contentNode interface {
	member(name string) (contentNode, bool)
	decode(target any) error
}

func newContent(path string, text []byte, isTemplate, isJson bool) *content {
	return &content{path: path, isTemplate: isTemplate, root: sync.OnceValues(func() (contentNode, error) {
		if isJson {
			return newJsonNode(text, 0, len(text)), nil
		}
		doc := &yaml.Node{}
		if err := yaml.Unmarshal(text, doc); err != nil {
			return nil, yamlError(err)
		}
		if len(doc.Content) == 0 {
			// an empty file
			return &yamlNode{&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}}, nil
		}
		return &yamlNode{doc.Content[0]}, nil
	})}
}

// at returns the value that a JSON pointer leads to, an empty pointer is the whole file.
func (c *content) at(pointer string) (contentNode, error) {
	node, err := c.root()
	if err != nil {
		return nil, err
	}
	for _, name := range pointerTokens(pointer) {
		member, ok := node.member(name)
		if !ok {
			return nil, fmt.Errorf("path element '%v' not found", name)
		}
		node = member
	}
	return node, nil
}

// id returns the $id at the top level of the file, empty if there is none.
func (c *content) id() string {
	var id string
	if node, err := c.at("/$id"); err == nil && node.decode(&id) == nil {
		return id
	}
	return ""
}

// decodeNode decodes node into the type a reference needs. A position of an error is the one in the file.
func decodeNode[T any](c *content, node contentNode) (T, error) {
	var result T
	if reflect.TypeFor[T]().Kind() == reflect.Interface {
		return result, ErrTypeUnknown
	}
	if err := node.decode(&result); err != nil {
		return *new(T), locate(err, c.path, c.isTemplate)
	}
	if v := reflect.ValueOf(result); v.Kind() == reflect.Pointer && v.IsNil() {
		return result, errors.New("value is null")
	}
	return result, nil
}

type yamlNode struct{ *yaml.Node }

func (n *yamlNode) decode(target any) error {
	if err := n.Decode(target); err != nil {
		return yamlError(err)
	}
	return nil
}

func (n *yamlNode) member(name string) (contentNode, bool) {
	if m := yamlMember(n.Node, name); m != nil {
		return &yamlNode{m}, true
	}
	return nil, false
}

// yamlMember returns the value of name in a mapping, also if an alias stands for the mapping or a merge key adds the name.
func yamlMember(n *yaml.Node, name string) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	var merged *yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		switch {
		case key.Tag == "!!merge":
			merged = value
		case key.Value == name:
			return value
		}
	}
	if merged == nil {
		return nil
	}
	sources := []*yaml.Node{merged}
	if merged.Kind == yaml.SequenceNode {
		sources = merged.Content
	}
	for _, source := range sources {
		if m := yamlMember(source, name); m != nil {
			return m
		}
	}
	return nil
}

// jsonNode is the value between start and end of the text.
type jsonNode struct {
	text       []byte
	start, end int
	members    func() map[string]*jsonNode
}

func newJsonNode(text []byte, start, end int) *jsonNode {
	n := &jsonNode{text: text, start: start, end: end}
	n.members = sync.OnceValue(n.readMembers)
	return n
}

func (n *jsonNode) decode(target any) error {
	value := n.text[n.start:n.end]
	err := UnmarshalJSON(value, target)
	if err != nil {
		// the position of an error is the one in the file, so what is before the value is blank
		input := make([]byte, n.start, n.end)
		for i, c := range n.text[:n.start] {
			input[i] = ' '
			if c == '\n' {
				input[i] = c
			}
		}
		return jsonError(append(input, value...), target, err)
	}
	return nil
}

func (n *jsonNode) member(name string) (contentNode, bool) {
	m, ok := n.members()[name]
	if !ok {
		// a nil *jsonNode must not become a non-nil contentNode
		return nil, false
	}
	return m, true
}

func (n *jsonNode) readMembers() map[string]*jsonNode {
	members := map[string]*jsonNode{}
	d := json.NewDecoder(bytes.NewReader(n.text[n.start:n.end]))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return members
	}
	for d.More() {
		key, _ := d.Token()
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return members
		}
		end := n.start + int(d.InputOffset())
		members[key.(string)] = newJsonNode(n.text, end-len(raw), end)
	}
	return members
}
