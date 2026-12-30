package dynamictest

import (
	"fmt"
	"math/rand"
	"strings"
)

// Layers are schemas that lead to each other in one direction, without a circle: a schema for each level, and a
// base that all of them extend through allOf, anyOf or oneOf. The same base is used again and again on the way
// down, which is no circle. A level can also lead to the one after the next, so a schema is reached in more than one
// way.
type Layers struct {
	// Kinds tells how a level is written: plain, allOf, anyOf or oneOf
	Kinds       []string
	Required    []bool
	InlineFirst []bool
	// Skip tells that the level also leads to the one after the next
	Skip []bool
}

// NewLayers returns the layers of a seed, one to six levels.
func NewLayers(seed int64) *Layers {
	rnd := rand.New(rand.NewSource(seed))
	n := 1 + rnd.Intn(6)
	l := &Layers{}
	for i := 0; i < n; i++ {
		l.Kinds = append(l.Kinds, []string{"plain", "allOf", "allOf", "anyOf", "oneOf"}[rnd.Intn(5)])
		l.Required = append(l.Required, rnd.Intn(4) > 0)
		l.InlineFirst = append(l.InlineFirst, rnd.Intn(2) == 0)
		l.Skip = append(l.Skip, rnd.Intn(3) == 0)
	}
	return l
}

func (l *Layers) String() string {
	return fmt.Sprintf("kinds=%v required=%v inlineFirst=%v skip=%v", l.Kinds, l.Required, l.InlineFirst, l.Skip)
}

func (l *Layers) property(i int) string { return fmt.Sprintf("p%d", i) }

// Document returns a schema file with the schemas of the levels in the container, and a root that refers to the first.
func (l *Layers) Document(c RingContainer) string {
	ref := func(name string) string { return fmt.Sprintf("{$ref: '%v%v'}", c.pointer, name) }
	doc := c.header + fmt.Sprintf("%vBase: {type: object, required: [key], properties: {key: {type: integer}}}\n", c.indent)
	n := len(l.Kinds)
	for i := 0; i < n; i++ {
		var props, required []string
		if i+1 < n {
			props = append(props, l.property(i)+": "+ref(fmt.Sprintf("L%d", i+1)))
		} else {
			props = append(props, "code: {type: integer}")
		}
		if l.Required[i] {
			required = append(required, strings.SplitN(props[0], ":", 2)[0])
		}
		if l.Skip[i] && i+2 < n {
			props = append(props, fmt.Sprintf("q%d: %v", i, ref(fmt.Sprintf("L%d", i+2))))
		}
		own := fmt.Sprintf("type: object, required: [%v], properties: {%v}", strings.Join(required, ", "), strings.Join(props, ", "))
		var text string
		if l.Kinds[i] == "plain" {
			text = fmt.Sprintf("{%v, allOf: [%v]}", own, ref("Base"))
		} else if l.InlineFirst[i] {
			text = fmt.Sprintf("{%v: [{%v}, %v]}", l.Kinds[i], own, ref("Base"))
		} else {
			text = fmt.Sprintf("{%v: [%v, {%v}]}", l.Kinds[i], ref("Base"), own)
		}
		doc += fmt.Sprintf("%vL%d: %v\n", c.indent, i, text)
	}
	return doc + fmt.Sprintf("$ref: '%vL0'\n", c.pointer)
}

// MissingRequired returns what a generated value lacks that the schemas require, empty if nothing. It looks as far
// as the levels are written with allOf or without a composition: a value for an anyOf or oneOf has one of the parts.
func (l *Layers) MissingRequired(value any) string {
	v := value
	for i := range l.Kinds {
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Sprintf("level %d is %v", i, v)
		}
		if l.Kinds[i] == "anyOf" || l.Kinds[i] == "oneOf" {
			return ""
		}
		if _, ok = m["key"]; !ok {
			return fmt.Sprintf("level %d has no key", i)
		}
		if !l.Required[i] {
			return ""
		}
		if i+1 == len(l.Kinds) {
			if _, ok = m["code"]; !ok {
				return "the last level has no code"
			}
			return ""
		}
		if v, ok = m[l.property(i)]; !ok {
			return fmt.Sprintf("level %d has no %v", i, l.property(i))
		}
	}
	return ""
}

// IndexPaths returns the paths of the properties that the first schema has: the properties of a level that is
// written without a composition, and of the levels it leads to.
func (l *Layers) IndexPaths() []string {
	var paths []string
	var walk func(level int, prefix string)
	walk = func(level int, prefix string) {
		if l.Kinds[level] != "plain" {
			return
		}
		if level+1 == len(l.Kinds) {
			paths = append(paths, prefix+"/code")
			return
		}
		paths = append(paths, prefix+"/"+l.property(level))
		walk(level+1, prefix+"/"+l.property(level))
		if l.Skip[level] && level+2 < len(l.Kinds) {
			paths = append(paths, fmt.Sprintf("%v/q%d", prefix, level))
			walk(level+2, fmt.Sprintf("%v/q%d", prefix, level))
		}
	}
	walk(0, "")
	return paths
}
