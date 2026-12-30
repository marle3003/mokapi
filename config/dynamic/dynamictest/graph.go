package dynamictest

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The links of a Graph that are not part of RingLinks.
const (
	LinkAnyOf RingLink = "anyOf"
	LinkOneOf RingLink = "oneOf"
)

var graphWrappers = []RingLink{LinkItems, LinkAllOf, LinkAnyOf, LinkOneOf, LinkAdditionalProperties}

// Graph is a set of schemas that refer to each other, as a mock developer writes them: up to three references in
// a schema, wrapped in items, allOf, anyOf, oneOf or additionalProperties, with keywords of their own next to
// the $ref, and names for other schemas. It knows what a parsed schema has to look like, see Expected.
type Graph struct {
	Defs []GraphDef
	// Start is the schema that the document refers to
	Start int
	// Order is the order of the schemas in the document
	Order []int
}

// GraphDef is a schema of a Graph. It is either an object with references, or a name for another schema.
type GraphDef struct {
	// Alias is the schema that this one is a name for, -1 if it is none
	Alias int
	// Own is the description next to the $ref of an alias
	Own  string
	Refs []GraphRef
}

// GraphRef is a property of a schema that leads to another schema.
type GraphRef struct {
	Target int
	// Wrappers are what the $ref is wrapped in, the outermost one first
	Wrappers []RingLink
	// Own is the description next to the $ref
	Own string
}

// NewGraph returns the graph of a seed: the same seed always gives the same graph.
func NewGraph(seed int64) *Graph {
	rnd := rand.New(rand.NewSource(seed))
	n := 1 + rnd.Intn(5)
	g := &Graph{Defs: make([]GraphDef, n), Start: rnd.Intn(n), Order: rnd.Perm(n)}
	// an alias leads to a schema before it, so a chain of aliases ends at a schema that isn't one
	for j := range g.Defs {
		g.Defs[j].Alias = -1
		if j > 0 && rnd.Intn(4) == 0 {
			g.Defs[j].Alias = rnd.Intn(j)
			if rnd.Intn(2) == 0 {
				g.Defs[j].Own = fmt.Sprintf("alias%d", j)
			}
		}
	}
	for j := range g.Defs {
		if g.Defs[j].Alias >= 0 {
			continue
		}
		for k := rnd.Intn(4); k > 0; k-- {
			ref := GraphRef{Target: rnd.Intn(n)}
			if rnd.Intn(3) > 0 {
				for w := 1 + rnd.Intn(2); w > 0; w-- {
					ref.Wrappers = append(ref.Wrappers, graphWrappers[rnd.Intn(len(graphWrappers))])
				}
			}
			if rnd.Intn(4) == 0 {
				ref.Own = fmt.Sprintf("own%d_%d", j, len(g.Defs[j].Refs))
			}
			g.Defs[j].Refs = append(g.Defs[j].Refs, ref)
		}
	}
	return g
}

func (g *Graph) String() string {
	var sb strings.Builder
	for j, d := range g.Defs {
		if d.Alias >= 0 {
			fmt.Fprintf(&sb, "S%d=alias(S%d,%q) ", j, d.Alias, d.Own)
			continue
		}
		fmt.Fprintf(&sb, "S%d=%v ", j, d.Refs)
	}
	return fmt.Sprintf("start=S%d order=%v %v", g.Start, g.Order, sb.String())
}

// Def returns the text of schema j as YAML in flow style. ref returns what a $ref to the schema t is.
func (g *Graph) Def(j int, ref func(t int) string) string {
	d := g.Defs[j]
	if d.Alias >= 0 {
		return refText(ref(d.Alias), d.Own)
	}
	props := []string{"id: {type: string}"}
	for k, r := range d.Refs {
		props = append(props, fmt.Sprintf("p%d: %v", k, g.refTextWrapped(r, ref)))
	}
	return fmt.Sprintf("{type: object, title: S%[1]d, description: d%[1]d, maxProperties: 99, required: [id], properties: {%v}}", j, strings.Join(props, ", "))
}

func refText(ref, own string) string {
	if own == "" {
		return fmt.Sprintf("{$ref: '%v'}", ref)
	}
	return fmt.Sprintf("{$ref: '%v', description: '%v'}", ref, own)
}

func (g *Graph) refTextWrapped(r GraphRef, ref func(t int) string) string {
	text := refText(ref(r.Target), r.Own)
	for i := len(r.Wrappers) - 1; i >= 0; i-- {
		switch r.Wrappers[i] {
		case LinkItems:
			text = fmt.Sprintf("{type: array, items: %v}", text)
		case LinkAdditionalProperties:
			text = fmt.Sprintf("{type: object, additionalProperties: %v}", text)
		default:
			text = fmt.Sprintf("{%v: [%v]}", r.Wrappers[i], text)
		}
	}
	return text
}

// Document returns a schema file with the schemas of the graph in the container, and a root that refers to the
// start.
func (g *Graph) Document(c RingContainer) string {
	doc := c.header
	for _, j := range g.Order {
		doc += fmt.Sprintf("%vS%d: %v\n", c.indent, j, g.Def(j, func(t int) string { return fmt.Sprintf("%vS%d", c.pointer, t) }))
	}
	return doc + fmt.Sprintf("$ref: '%vS%d'\n", c.pointer, g.Start)
}

// Shape is the keywords of a schema that a test compares, and the schemas below it down to a depth.
type Shape struct {
	// Cut is set for a schema that is below the depth, nothing else is known of it
	Cut         bool
	Type        []string
	Required    []string
	Title       string
	Description string
	// MaxProperties is -1 if it isn't set
	MaxProperties        int
	Properties           map[string]*Shape
	Items                *Shape
	AllOf, AnyOf, OneOf  []*Shape
	AdditionalProperties *Shape
}

// Expected returns what the schema that the document refers to looks like, down to depth schemas.
func (g *Graph) Expected(depth int) *Shape {
	return g.expectedRef(g.Start, "", depth)
}

func (g *Graph) expectedRef(target int, own string, depth int) *Shape {
	if depth == 0 {
		return &Shape{Cut: true}
	}
	description := own
	for g.Defs[target].Alias >= 0 {
		if description == "" {
			description = g.Defs[target].Own
		}
		target = g.Defs[target].Alias
	}
	if description == "" {
		description = fmt.Sprintf("d%d", target)
	}
	s := &Shape{
		Type: []string{"object"}, Required: []string{"id"}, Title: fmt.Sprintf("S%d", target), Description: description,
		MaxProperties: 99, Properties: map[string]*Shape{},
	}
	if depth == 1 {
		s.Properties["id"] = &Shape{Cut: true}
	} else {
		s.Properties["id"] = &Shape{Type: []string{"string"}, MaxProperties: -1}
	}
	for k, r := range g.Defs[target].Refs {
		s.Properties[fmt.Sprintf("p%d", k)] = g.expectedWrapped(r, r.Wrappers, depth-1)
	}
	return s
}

func (g *Graph) expectedWrapped(r GraphRef, wrappers []RingLink, depth int) *Shape {
	if depth == 0 {
		return &Shape{Cut: true}
	}
	if len(wrappers) == 0 {
		return g.expectedRef(r.Target, r.Own, depth)
	}
	inner := g.expectedWrapped(r, wrappers[1:], depth-1)
	s := &Shape{MaxProperties: -1}
	switch wrappers[0] {
	case LinkItems:
		s.Type, s.Items = []string{"array"}, inner
	case LinkAdditionalProperties:
		s.Type, s.AdditionalProperties = []string{"object"}, inner
	case LinkAllOf:
		s.AllOf = []*Shape{inner}
	case LinkAnyOf:
		s.AnyOf = []*Shape{inner}
	case LinkOneOf:
		s.OneOf = []*Shape{inner}
	}
	return s
}

// DiffShape returns where the two shapes differ, empty if they don't.
func DiffShape(expected, actual *Shape, path string) string {
	switch {
	case expected == nil && actual == nil:
		return ""
	case expected == nil || actual == nil:
		return fmt.Sprintf("%v: expected %v, actual %v", path, expected != nil, actual != nil)
	case expected.Cut || actual.Cut:
		if expected.Cut != actual.Cut {
			return fmt.Sprintf("%v: expected cut %v, actual cut %v", path, expected.Cut, actual.Cut)
		}
		return ""
	}
	if !slices.Equal(expected.Type, actual.Type) {
		return fmt.Sprintf("%v: type %v, actual %v", path, expected.Type, actual.Type)
	}
	if !slices.Equal(expected.Required, actual.Required) {
		return fmt.Sprintf("%v: required %v, actual %v", path, expected.Required, actual.Required)
	}
	if expected.Title != actual.Title || expected.Description != actual.Description || expected.MaxProperties != actual.MaxProperties {
		return fmt.Sprintf("%v: title %q description %q maxProperties %v, actual %q %q %v", path, expected.Title, expected.Description,
			expected.MaxProperties, actual.Title, actual.Description, actual.MaxProperties)
	}
	if len(expected.Properties) != len(actual.Properties) {
		return fmt.Sprintf("%v: properties %v, actual %v", path, keysOf(expected.Properties), keysOf(actual.Properties))
	}
	for _, name := range keysOf(expected.Properties) {
		if d := DiffShape(expected.Properties[name], actual.Properties[name], path+"/"+name); d != "" {
			return d
		}
	}
	if d := DiffShape(expected.Items, actual.Items, path+"/items"); d != "" {
		return d
	}
	if d := DiffShape(expected.AdditionalProperties, actual.AdditionalProperties, path+"/additionalProperties"); d != "" {
		return d
	}
	for keyword, lists := range map[string][2][]*Shape{
		"allOf": {expected.AllOf, actual.AllOf}, "anyOf": {expected.AnyOf, actual.AnyOf}, "oneOf": {expected.OneOf, actual.OneOf},
	} {
		if len(lists[0]) != len(lists[1]) {
			return fmt.Sprintf("%v/%v: %d schemas, actual %d", path, keyword, len(lists[0]), len(lists[1]))
		}
		for i := range lists[0] {
			if d := DiffShape(lists[0][i], lists[1][i], fmt.Sprintf("%v/%v/%d", path, keyword, i)); d != "" {
				return d
			}
		}
	}
	return ""
}

func keysOf(m map[string]*Shape) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Value returns a value that is valid for the schema of the shape, as deep as the shape goes, and the object
// that is the deepest. A value that is not valid has a wrong id there.
func (s *Shape) Value() (value any, deepest map[string]any) {
	value, _, deepest = s.value()
	return value, deepest
}

func (s *Shape) value() (value any, ok bool, deepest map[string]any) {
	switch {
	case s.Cut:
		return nil, false, nil
	case s.Items != nil:
		v, ok, d := s.Items.value()
		if !ok {
			return []any{}, true, nil
		}
		return []any{v}, true, d
	case s.AdditionalProperties != nil:
		v, ok, d := s.AdditionalProperties.value()
		if !ok {
			return map[string]any{}, true, nil
		}
		return map[string]any{"key": v}, true, d
	}
	for _, list := range [][]*Shape{s.AllOf, s.AnyOf, s.OneOf} {
		if len(list) > 0 {
			return list[0].value()
		}
	}
	obj := map[string]any{"id": "x"}
	deepest = obj
	for _, name := range keysOf(s.Properties) {
		if name == "id" {
			continue
		}
		if v, ok, d := s.Properties[name].value(); ok {
			obj[name] = v
			if d != nil {
				deepest = d
			}
			break
		}
	}
	return obj, true, deepest
}

// GraphSeeds returns the seeds of the graphs that a test runs. There are 150 of them, MOKAPI_GRAPH_SEEDS
// sets how many, e.g. for a run of several thousand on a developer's machine.
func GraphSeeds() []int64 {
	n := 150
	if v, err := strconv.Atoi(os.Getenv("MOKAPI_GRAPH_SEEDS")); err == nil && v > 0 {
		n = v
	}
	seeds := make([]int64, n)
	for i := range seeds {
		seeds[i] = int64(i)
	}
	return seeds
}

// GraphDepth is how many schemas deep a test compares a parsed graph with what it has to be.
const GraphDepth = 8

// MaxRefs returns the largest number of references in a schema of the graph. What goes through every path of the
// schemas takes the time of all paths, which grows with it.
func (g *Graph) MaxRefs() int {
	most := 0
	for _, d := range g.Defs {
		most = max(most, len(d.Refs))
	}
	return most
}
