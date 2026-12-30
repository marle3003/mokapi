package schematest

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	jsonSchema "mokapi/schema/json/schema"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

type SchemaOptions func(s *schema.Schema)

func New(typeName string, opts ...SchemaOptions) *schema.Schema {
	s := &schema.Schema{}
	if typeName != "" {
		s.Type = jsonSchema.Types{typeName}
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func NewTypes(types []string, opts ...SchemaOptions) *schema.Schema {
	s := &schema.Schema{}
	s.Type = types
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func And(typeName string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Type = append(s.Type, typeName)
	}
}

func WithRef(ref string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Ref = ref
	}
}

func WithItems(typeName string, opts ...SchemaOptions) SchemaOptions {
	return func(s *schema.Schema) {
		s.Items = New(typeName, opts...)
	}
}

func WithItemsRef(ref string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Items = &schema.Schema{Reference: dynamic.Reference[*schema.Schema]{Ref: ref}}
	}
}

func WithPrefixItems(items ...*schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		for _, item := range items {
			s.PrefixItems = append(s.PrefixItems, item)
		}
	}
}

func WithUnevaluatedItems(items *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.UnevaluatedItems = items
	}
}

func WithContains(contains *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.Contains = contains
	}
}

func WithMinContains(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MinContains = &n
	}
}

func WithMaxContains(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MaxContains = &n
	}
}

func WithUniqueItems(b bool) SchemaOptions {
	return func(s *schema.Schema) {
		s.UniqueItems = &b
	}
}

func WithShuffleItems() SchemaOptions {
	return func(s *schema.Schema) {
		s.ShuffleItems = new(true)
	}
}

func WithProperty(name string, ps *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		if s.Properties == nil {
			s.Properties = &schema.Schemas{}
		}
		s.Properties.Set(name, ps)
	}
}

func WithPropertyRef(name string, ref string) SchemaOptions {
	return func(s *schema.Schema) {
		if s.Properties == nil {
			s.Properties = &schema.Schemas{}
		}
		s.Properties.Set(name, &schema.Schema{Reference: dynamic.Reference[*schema.Schema]{Ref: ref}})
	}
}

func WithPatternProperty(pattern string, ps *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		if s.PatternProperties == nil {
			s.PatternProperties = map[string]*schema.Schema{}
		}
		s.PatternProperties[pattern] = ps
	}
}

func WithRequired(names ...string) SchemaOptions {
	return func(s *schema.Schema) {
		for _, n := range names {
			s.Required = append(s.Required, n)
		}
	}
}

func WithDependentRequired(prop string, required ...string) SchemaOptions {
	return func(s *schema.Schema) {
		if s.DependentRequired == nil {
			s.DependentRequired = map[string][]string{}
		}
		s.DependentRequired[prop] = required
	}
}

func WithDependentSchemas(prop string, dependentSchema *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		if s.DependentSchemas == nil {
			s.DependentSchemas = map[string]*schema.Schema{}
		}
		s.DependentSchemas[prop] = dependentSchema
	}
}

func WithUnevaluatedProperties(ref *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.UnevaluatedProperties = ref
	}
}

func WithPropertyNames(propSchema *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.PropertyNames = propSchema
	}
}

func Any(schemas ...*schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		for _, a := range schemas {
			s.AnyOf = append(s.AnyOf, a)
		}
	}
}

func NewAny(schemas ...*schema.Schema) *schema.Schema {
	s := &schema.Schema{}
	for _, a := range schemas {
		if a == nil {
			s.AnyOf = append(s.AnyOf, nil)
		} else {
			s.AnyOf = append(s.AnyOf, a)
		}
	}
	return s
}

func OneOf(schemas ...*schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		for _, one := range schemas {
			s.OneOf = append(s.OneOf, one)
		}
	}
}

func NewOneOf(schemas ...*schema.Schema) *schema.Schema {
	s := &schema.Schema{}
	for _, one := range schemas {
		if one == nil {
			s.OneOf = append(s.OneOf, nil)
		} else {
			s.OneOf = append(s.OneOf, one)
		}
	}
	return s
}

func AllOf(schemas ...*schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		for _, all := range schemas {
			s.AllOf = append(s.AllOf, all)
		}
	}
}

func NewAllOf(schemas ...*schema.Schema) *schema.Schema {
	s := &schema.Schema{}
	for _, all := range schemas {
		if all == nil {
			s.AllOf = append(s.AllOf, nil)
		} else {
			s.AllOf = append(s.AllOf, all)
		}
	}
	return s
}

func NewAllOfRefs(schemas ...*schema.Schema) *schema.Schema {
	s := &schema.Schema{}
	for _, all := range schemas {
		s.AllOf = append(s.AllOf, all)
	}
	return s
}

func WithNot(not *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.Not = not
	}
}

func WithFormat(format string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Format = format
	}
}

func WithMinItems(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MinItems = &n
	}
}

func WithMaxItems(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MaxItems = &n
	}
}

func WithMinProperties(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MinProperties = &n
	}
}

func WithMaxProperties(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MaxProperties = &n
	}
}

func WithAdditionalProperties(additional *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.AdditionalProperties = additional
	}
}

func WithFreeForm(allowed bool) SchemaOptions {
	return func(s *schema.Schema) {
		s.AdditionalProperties = &schema.Schema{Boolean: &allowed}
	}
}

func WithMinimum(min float64) SchemaOptions {
	return func(s *schema.Schema) {
		s.Minimum = &min
	}
}

func WithMaximum(max float64) SchemaOptions {
	return func(s *schema.Schema) {
		s.Maximum = &max
	}
}

func WithExclusiveMinimum(min float64) SchemaOptions {
	return func(s *schema.Schema) {
		if s.ExclusiveMinimum == nil {
			s.ExclusiveMinimum = jsonSchema.NewUnionTypeA[float64, bool](min)
		} else {
			s.ExclusiveMinimum.A = min
		}
	}
}

func WithExclusiveMinimumBool(b bool) SchemaOptions {
	return func(s *schema.Schema) {
		if s.ExclusiveMinimum == nil {
			s.ExclusiveMinimum = jsonSchema.NewUnionTypeB[float64, bool](b)
		} else {
			s.ExclusiveMinimum.B = b
		}
	}
}

func WithExclusiveMaximum(max float64) SchemaOptions {
	return func(s *schema.Schema) {
		if s.ExclusiveMaximum == nil {
			s.ExclusiveMaximum = jsonSchema.NewUnionTypeA[float64, bool](max)
		} else {
			s.ExclusiveMaximum.A = max
		}
	}
}

func WithXml(xml *schema.Xml) SchemaOptions {
	return func(s *schema.Schema) {
		s.Xml = xml
	}
}

func WithPattern(p string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Pattern = p
	}
}

func WithEnum(e []interface{}) SchemaOptions {
	return func(s *schema.Schema) {
		s.Enum = e
	}
}

func WithEnumValues(e ...interface{}) SchemaOptions {
	return func(s *schema.Schema) {
		s.Enum = e
	}
}

func WithMinLength(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MinLength = &n
	}
}

func WithMaxLength(n int) SchemaOptions {
	return func(s *schema.Schema) {
		s.MaxLength = &n
	}
}

func WithMultipleOf(f float64) SchemaOptions {
	return func(s *schema.Schema) {
		s.MultipleOf = &f
	}
}

func IsNullable(b bool) SchemaOptions {
	return func(s *schema.Schema) {
		s.Nullable = &b
	}
}

func WithDefault(d interface{}) SchemaOptions {
	return func(s *schema.Schema) {
		s.Default = d
	}
}

func WithSchema(value string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Schema = value
	}
}

func WithTitle(title string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Title = title
	}
}

func WithDescription(description string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Description = description
	}
}

func WithConst(c interface{}) SchemaOptions {
	return func(s *schema.Schema) {
		s.Const = &c
	}
}

func WithDeprecated(b bool) SchemaOptions {
	return func(s *schema.Schema) {
		s.Deprecated = &b
	}
}

func WithExample(e interface{}) SchemaOptions {
	return func(s *schema.Schema) {
		s.Example = &jsonSchema.Example{Value: e}
	}
}

func WithExamples(e ...interface{}) SchemaOptions {
	return func(s *schema.Schema) {
		for _, item := range e {
			s.Examples = append(s.Examples, jsonSchema.Example{Value: item})
		}
	}
}

func WithContentMediaType(value string) SchemaOptions {
	return func(s *schema.Schema) {
		s.ContentMediaType = value
	}
}

func WithContentEncoding(value string) SchemaOptions {
	return func(s *schema.Schema) {
		s.ContentEncoding = value
	}
}

func WithContentSchema(contentSchema *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.ContentSchema = contentSchema
	}
}

func WithIf(condition *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.If = condition
	}
}

func WithThen(condition *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.Then = condition
	}
}

func WithElse(condition *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		s.Else = condition
	}
}

func WithId(id string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Id = id
	}
}

func WithAnchor(anchor string) SchemaOptions {
	return func(s *schema.Schema) {
		s.Anchor = anchor
	}
}

func WithDef(name string, def *schema.Schema) SchemaOptions {
	return func(s *schema.Schema) {
		if s.Defs == nil {
			s.Defs = map[string]*schema.Schema{}
		}
		s.Defs[name] = def
	}
}

// NewRing returns the first of size object schemas that refer to each other in a circle, parsed like a file
// is. Each one has the properties "id" and "next", which leads to the next schema by the link.
func NewRing(link dynamictest.RingLink, size int) *schema.Schema {
	var root *schema.Schema
	if err := yaml.Unmarshal([]byte(dynamictest.RingInNot.Document(link, size)), &root); err != nil {
		panic(err)
	}
	if err := root.Parse(dynamictest.NewConfig(root), &dynamictest.Reader{}); err != nil {
		panic(err)
	}
	return root.Sub
}

// RingDepth is how many schemas of a ring a test follows. Each one has to be as complete as the first one.
const RingDepth = 6

// Follow returns the schema that the steps lead to, nil if there is none. A step is the name of a property,
// "[]" for the items of an array, "allOf" for the first schema of allOf or "additionalProperties".
func Follow(s *schema.Schema, steps ...string) *schema.Schema {
	for _, step := range steps {
		if s == nil {
			return nil
		}
		switch step {
		case "[]":
			s = s.Items
		case "allOf":
			if len(s.AllOf) == 0 {
				return nil
			}
			s = s.AllOf[0]
		case "additionalProperties":
			s = s.AdditionalProperties
		default:
			s = s.Properties.Get(step)
		}
	}
	return s
}

// RequireRing fails the test if the schema, or one of the schemas that it leads to by the link RingDepth
// times, doesn't have the properties of a schema of a ring.
func RequireRing(t *testing.T, s *schema.Schema, link dynamictest.RingLink) {
	t.Helper()
	for depth := 0; depth <= RingDepth; depth++ {
		if s == nil {
			t.Fatalf("no schema at depth %d", depth)
		}
		if s.Properties.Get("id") == nil || s.Properties.Get("next") == nil {
			t.Fatalf("the schema at depth %d has no properties id and next: %v", depth, s)
		}
		s = Follow(s, link.Hop()...)
	}
}

// ShapeOf returns the keywords of the schema that a test compares, and the schemas below it down to depth.
func ShapeOf(s *schema.Schema, depth int) *dynamictest.Shape {
	if s == nil {
		return nil
	}
	if depth == 0 {
		return &dynamictest.Shape{Cut: true}
	}
	shape := &dynamictest.Shape{
		Title: s.Title, Description: s.Description, MaxProperties: -1,
		Items:                ShapeOf(s.Items, depth-1),
		AdditionalProperties: ShapeOf(s.AdditionalProperties, depth-1),
	}
	if len(s.Type) > 0 {
		shape.Type = slices.Clone(s.Type)
	}
	if len(s.Required) > 0 {
		shape.Required = slices.Clone(s.Required)
	}
	if s.MaxProperties != nil {
		shape.MaxProperties = *s.MaxProperties
	}
	if s.Properties != nil && s.Properties.Len() > 0 {
		shape.Properties = map[string]*dynamictest.Shape{}
		for it := s.Properties.Iter(); it.Next(); {
			shape.Properties[it.Key()] = ShapeOf(it.Value(), depth-1)
		}
	}
	for _, list := range []struct {
		from []*schema.Schema
		to   *[]*dynamictest.Shape
	}{{s.AllOf, &shape.AllOf}, {s.AnyOf, &shape.AnyOf}, {s.OneOf, &shape.OneOf}} {
		for _, item := range list.from {
			*list.to = append(*list.to, ShapeOf(item, depth-1))
		}
	}
	return shape
}
