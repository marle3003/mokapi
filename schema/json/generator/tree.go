package generator

import (
	"errors"
	"fmt"
	"mokapi/schema/json/parser"
	"strings"

	"github.com/jinzhu/inflection"
)

var NoMatchFound = errors.New("no match found")
var NotSupported = errors.New("not supported")

const RootName = "root"

type fakeFunc func() (any, error)

type Node struct {
	Name        string                        `json:"name"`
	Attributes  []string                      `json:"attributes,omitempty"`
	Weight      float64                       `json:"weight,omitempty"`
	DependsOn   []string                      `json:"dependsOn,omitempty"`
	Children    []*Node                       `json:"children,omitempty"`
	Custom      bool                          `json:"custom,omitempty"`
	Fake        func(r *Request) (any, error) `json:"-"`
	defaultNode *Node
}

func NewNode(name string) *Node {
	return &Node{Name: name}
}

func FindByName(name string) *Node {
	if name == "root" {
		return g.root
	}
	return g.root.findByName(name)
}

// FindByPath returns the node at the absolute path, e.g. /person/email. In contrast to
// FindByName every segment must be a direct child, so nodes with the same name in different
// branches can be told apart. "/" is the root node.
func FindByPath(path string) *Node {
	if !strings.HasPrefix(path, "/") {
		return nil
	}
	n := g.root
	if path == "/" {
		return n
	}
	for _, name := range strings.Split(path[1:], "/") {
		n = n.child(name)
		if n == nil {
			return nil
		}
	}
	return n
}

// NodePath returns the absolute path of n in the tree, e.g. /person/email, or an empty
// string if n is not part of the tree.
func NodePath(n *Node) string {
	if n == g.root {
		return "/"
	}
	return g.root.pathTo(n, "")
}

func (n *Node) pathTo(target *Node, parentPath string) string {
	for _, child := range n.Children {
		if child == nil {
			continue
		}
		path := parentPath + "/" + child.Name
		if child == target {
			return path
		}
		if found := child.pathTo(target, path); found != "" {
			return found
		}
	}
	return ""
}

func (n *Node) child(name string) *Node {
	for _, child := range n.Children {
		if child != nil && child.Name == name {
			return child
		}
	}
	return nil
}

func (n *Node) findByName(name string) *Node {
	v := strings.Split(name, "/")
	if len(v) > 1 {
		if v[0] == "" {
			for _, child := range n.Children {
				if child.Name == v[1] {
					if len(v) > 2 {
						return child.findByName(strings.Join(v[2:], "/"))
					}
					return child
				}
			}
		} else {
			found := FindByName(v[0])
			if found == nil {
				return nil
			}
			return found.findByName(strings.Join(v[1:], "/"))
		}

		return nil
	}

	for _, child := range n.Children {
		if child.Name == name {
			return child
		}
		if found := child.findByName(name); found != nil {
			return found
		}
	}
	return nil
}

func (n *Node) Append(child *Node) {
	n.Children = append(n.Children, child)
}

func (n *Node) Prepend(child *Node) {
	n.Children = append([]*Node{child}, n.Children...)
}

func (n *Node) RemoveAt(index int) error {
	if index < 0 {
		return fmt.Errorf("index must be positive: %v", index)
	}
	if index >= len(n.Children) {
		return fmt.Errorf("index outside of array: %v", index)
	}
	n.Children = append(n.Children[:index], n.Children[index+1:]...)
	return nil
}

func (n *Node) Remove(name string) error {
	index := -1
	for i, n := range n.Children {
		if n.Name == name {
			index = i
			break
		}
	}
	if index == -1 {
		return fmt.Errorf("name %v not found", name)
	}
	return n.RemoveAt(index)
}

func (n *Node) isRootOrDefault() bool {
	return n.Name == "root" || n.Name == "fakeBySchema"
}

func isPlural(word string) bool {
	return word == inflection.Plural(word) && word != inflection.Singular(word)
}

func validate(v any, r *Request) (any, error) {
	if r.Schema == nil {
		return v, nil
	}
	p := parser.Parser{Schema: r.Schema, ConvertStringToNumber: true, ConvertStringToBoolean: true}
	return p.Parse(v)
}

func buildTree() *Node {
	r := NewNode("root")
	r.defaultNode = fakeBySchemaNode()

	r.Children = []*Node{
		newNameNode(),
		newIdNode(),
		newKeyNode(),
		newEmailNode(),
		newUrlNode(),
	}

	r.Children = append(r.Children, numbers()...)
	r.Children = append(r.Children, dates()...)
	r.Children = append(r.Children, ictNodes()...)
	r.Children = append(r.Children, textNodes()...)
	r.Children = append(r.Children, personal...)
	// shared with the person domain, so a property called firstName is a first name without a domain
	r.Children = append(r.Children, personal[0].child("firstname"), personal[0].child("lastname"))
	r.Children = append(r.Children, addresses()...)
	r.Children = append(r.Children, locations()...)
	r.Children = append(r.Children, financials()...)
	r.Children = append(r.Children, colors()...)
	r.Children = append(r.Children, languages()...)
	r.Children = append(r.Children, pets()...)
	r.Children = append(r.Children, metadata()...)
	r.Children = append(r.Children, products()...)
	r.Children = append(r.Children, files()...)
	r.Children = append(r.Children, companyNodes()...)
	r.Children = append(r.Children, statuses()...)

	return r
}
