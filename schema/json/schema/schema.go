package schema

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"

	"gopkg.in/yaml.v3"
)

type Schema struct {
	Id string `yaml:"$id,omitempty" json:"$id,omitempty"`
	dynamic.Reference[*Schema]

	Schema        string `yaml:"$schema,omitempty" json:"$schema,omitempty"`
	Boolean       *bool  `yaml:"-" json:"-"`
	Anchor        string `yaml:"$anchor,omitempty" json:"$anchor,omitempty"`
	DynamicAnchor string `yaml:"$dynamicAnchor,omitempty" json:"$dynamicAnchor,omitempty"`

	Type  Types `yaml:"type,omitempty" json:"type,omitempty"`
	Enum  []any `yaml:"enum,omitempty" json:"enum,omitempty"`
	Const *any  `yaml:"const,omitempty" json:"const,omitempty"`

	// Numbers
	MultipleOf       *float64                  `yaml:"multipleOf,omitempty" json:"multipleOf,omitempty"`
	Maximum          *float64                  `yaml:"maximum,omitempty" json:"maximum,omitempty"`
	ExclusiveMaximum *UnionType[float64, bool] `yaml:"exclusiveMaximum,omitempty" json:"exclusiveMaximum,omitempty"`
	Minimum          *float64                  `yaml:"minimum,omitempty" json:"minimum,omitempty"`
	ExclusiveMinimum *UnionType[float64, bool] `yaml:"exclusiveMinimum,omitempty" json:"ExclusiveMinimum,omitempty"`

	// Strings
	MaxLength *int   `yaml:"maxLength,omitempty" json:"maxLength,omitempty"`
	MinLength *int   `yaml:"minLength,omitempty" json:"minLength,omitempty"`
	Pattern   string `yaml:"pattern,omitempty" json:"pattern,omitempty"`
	Format    string `yaml:"format,omitempty" json:"format,omitempty"`

	// Arrays
	Items            *Schema   `yaml:"items,omitempty" json:"items,omitempty"`
	PrefixItems      []*Schema `yaml:"prefixItems,omitempty" json:"prefixItems,omitempty"`
	UnevaluatedItems *Schema   `yaml:"unevaluatedItems,omitempty" json:"unevaluatedItems,omitempty"`
	Contains         *Schema   `yaml:"contains,omitempty" json:"contains,omitempty"`
	MaxContains      *int      `yaml:"maxContains,omitempty" json:"maxContains,omitempty"`
	MinContains      *int      `yaml:"minContains,omitempty" json:"minContains,omitempty"`
	MaxItems         *int      `yaml:"maxItems,omitempty" json:"maxItems,omitempty"`
	MinItems         *int      `yaml:"minItems,omitempty" json:"minItems,omitempty"`
	UniqueItems      *bool     `yaml:"uniqueItems,omitempty" json:"uniqueItems,omitempty"`
	ShuffleItems     bool      `yaml:"x-shuffleItems,omitempty" json:"x-shuffleItems,omitempty"`

	// Objects
	Properties            *Schemas            `yaml:"properties,omitempty" json:"properties,omitempty"`
	PatternProperties     map[string]*Schema  `yaml:"patternProperties,omitempty" json:"patternProperties,omitempty"`
	MaxProperties         *int                `yaml:"maxProperties,omitempty" json:"maxProperties,omitempty"`
	MinProperties         *int                `yaml:"minProperties,omitempty" json:"minProperties,omitempty"`
	Required              []string            `yaml:"required,omitempty" json:"required,omitempty"`
	DependentRequired     map[string][]string `yaml:"dependentRequired,omitempty" json:"dependentRequired,omitempty"`
	DependentSchemas      map[string]*Schema  `yaml:"dependentSchemas,omitempty" json:"dependentSchemas,omitempty"`
	AdditionalProperties  *Schema             `yaml:"additionalProperties,omitempty" json:"additionalProperties,omitempty"`
	UnevaluatedProperties *Schema             `yaml:"unevaluatedProperties,omitempty" json:"unevaluatedProperties,omitempty"`
	PropertyNames         *Schema             `yaml:"propertyNames,omitempty" json:"propertyNames,omitempty"`

	AllOf []*Schema `yaml:"allOf,omitempty" json:"allOf,omitempty"`
	AnyOf []*Schema `yaml:"anyOf,omitempty" json:"anyOf,omitempty"`
	OneOf []*Schema `yaml:"oneOf,omitempty" json:"oneOf,omitempty"`
	Not   *Schema   `yaml:"not,omitempty" json:"not,omitempty"`

	If   *Schema `yaml:"if,omitempty" json:"if,omitempty"`
	Then *Schema `yaml:"then,omitempty" json:"then,omitempty"`
	Else *Schema `yaml:"else,omitempty" json:"else,omitempty"`

	// Annotations
	Title       string    `yaml:"title,omitempty" json:"title,omitempty"`
	Description string    `yaml:"description,omitempty" json:"description,omitempty"`
	Default     any       `yaml:"default,omitempty" json:"default,omitempty"`
	Deprecated  bool      `yaml:"deprecated,omitempty" json:"deprecated,omitempty"`
	Examples    []Example `yaml:"examples,omitempty" json:"examples,omitempty"`

	// Media
	ContentMediaType string  `yaml:"contentMediaType,omitempty" json:"contentMediaType,omitempty"`
	ContentEncoding  string  `yaml:"contentEncoding,omitempty" json:"contentEncoding,omitempty"`
	ContentSchema    *Schema `yaml:"contentSchema,omitempty" json:"contentSchema,omitempty"`

	// both are valid: https://json-schema.org/draft/2019-09/release-notes#semi-incompatible-changes
	Definitions map[string]*Schema `yaml:"definitions,omitempty" json:"definitions,omitempty"`
	Defs        map[string]*Schema `yaml:"$defs,omitempty" json:"$defs,omitempty"`

	Sub *Schema `yaml:"-" json:"-"`
	m   map[string]bool
	// identity is set for a schema that is not read from a file, see SetIdentity
	identity any
}

func (s *Schema) Validate() error {
	for _, t := range s.Type {
		switch t {
		case "string", "integer", "number", "boolean", "null", "array", "object":
			continue
		default:
			return fmt.Errorf("unsupported type %v", t)
		}
	}

	if s.MultipleOf != nil && *s.MultipleOf <= 0 {
		return fmt.Errorf("multipleOf must be greater than 0: %v", *s.MultipleOf)
	}
	if s.MaxLength != nil && *s.MaxLength < 0 {
		return fmt.Errorf("maxLength must be a non-negative integer: %v", *s.MaxLength)
	}
	if s.MinLength != nil && *s.MinLength < 0 {
		return fmt.Errorf("minLength must be a non-negative integer: %v", *s.MinLength)
	}
	if s.MinLength != nil && s.MaxLength != nil && *s.MinLength > *s.MaxLength {
		return fmt.Errorf("minLength cannot be greater than maxLength: %v, %v", *s.MinLength, *s.MaxLength)
	}
	if s.MaxItems != nil && *s.MaxItems < 0 {
		return fmt.Errorf("maxItems must be a non-negative integer: %v", *s.MaxItems)
	}
	if s.MinItems != nil && *s.MinItems < 0 {
		return fmt.Errorf("minItems must be a non-negative integer: %v", *s.MinItems)
	}
	if s.MinItems != nil && s.MaxItems != nil && *s.MinItems > *s.MaxItems {
		return fmt.Errorf("minItems cannot be greater than maxItems: %v, %v", *s.MinItems, *s.MaxItems)
	}
	if s.MaxContains != nil && *s.MaxContains < 0 {
		return fmt.Errorf("maxContains must be a non-negative integer: %v", *s.MaxContains)
	}
	if s.MinContains != nil && *s.MinContains < 0 {
		return fmt.Errorf("minContains must be a non-negative integer: %v", *s.MinContains)
	}
	if s.MaxProperties != nil && *s.MaxProperties < 0 {
		return fmt.Errorf("maxProperties must be a non-negative integer: %v", *s.MaxProperties)
	}
	if s.MinProperties != nil && *s.MinProperties < 0 {
		return fmt.Errorf("minProperties must be a non-negative integer: %v", *s.MinProperties)
	}
	if s.MinProperties != nil && s.MaxProperties != nil && *s.MinProperties > *s.MaxProperties {
		return fmt.Errorf("minProperties cannot be greater than maxProperties: %v, %v", *s.MinProperties, *s.MaxProperties)
	}
	if s.ExclusiveMinimum != nil && !s.ExclusiveMinimum.IsA() && s.Minimum == nil {
		return fmt.Errorf("exclusiveMinimum is set to true but no minimum value is specified")
	}
	if s.ExclusiveMaximum != nil && !s.ExclusiveMaximum.IsA() && s.Maximum == nil {
		return fmt.Errorf("exclusiveMaximum is set to true but no maximum value is specified")
	}

	return nil
}

func (s *Schema) UnmarshalJSON(b []byte) error {
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(b, &m)
	if s.m == nil {
		s.m = map[string]bool{}
	}
	for k := range m {
		s.m[k] = true
	}

	var boolVal bool
	if err := json.Unmarshal(b, &boolVal); err == nil {
		s.Boolean = &boolVal
		return nil
	}

	r := dynamic.Reference[*Schema]{}
	err := dynamic.UnmarshalJSON(b, &r)
	if err != nil {
		return err
	}

	type alias Schema
	a := alias{}
	err = dynamic.UnmarshalJSON(b, &a)
	if err != nil {
		return err
	}
	a.m = s.m
	a.Reference = r
	*s = Schema(a)
	return nil
}

func (s *Schema) UnmarshalYAML(node *yaml.Node) error {
	m := map[string]yaml.Node{}
	_ = node.Decode(&m)
	if s.m == nil {
		s.m = map[string]bool{}
	}
	for k := range m {
		s.m[k] = true
	}

	var boolVal bool
	if err := node.Decode(&boolVal); err == nil {
		s.Boolean = &boolVal
		return nil
	}

	r := dynamic.Reference[*Schema]{}
	err := node.Decode(&r)
	if err != nil {
		return err
	}

	type alias Schema
	a := alias{}
	err = node.Decode(&a)
	if err != nil {
		return err
	}
	a.m = s.m
	a.Reference = r
	*s = Schema(a)
	return nil
}

func (s *Schema) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if s == nil {
		return nil
	}

	if s.Id != "" {
		config.OpenScope(s.Id)
		defer config.CloseScope()
	} else {
		config.Scope().OpenIfNeeded(config.Info.Path())
	}

	for _, d := range s.Definitions {
		if err := d.Parse(config, reader); err != nil {
			return err
		}
	}

	for _, d := range s.Defs {
		if err := d.Parse(config, reader); err != nil {
			return err
		}
	}

	if s.Anchor != "" {
		if err := config.Scope().SetLexical(s.Anchor, s); err != nil {
			return err
		}
	}

	if s.DynamicAnchor != "" {
		if err := config.Scope().SetDynamic(s.DynamicAnchor, s); err != nil {
			return err
		}
	}

	if err := s.Validate(); err != nil {
		return err
	}

	if !s.skipParse("items") {
		if err := s.Items.Parse(config, reader); err != nil {
			return err
		}
	}

	if !s.skipParse("properties") {
		if err := s.Properties.parse(config, reader); err != nil {
			return err
		}
	}

	if !s.skipParse("additionalProperties") {
		if err := s.AdditionalProperties.Parse(config, reader); err != nil {
			return err
		}
	}

	if !s.skipParse("anyOf") {
		for _, r := range s.AnyOf {
			if err := r.Parse(config, reader); err != nil {
				return err
			}
		}
	}

	if !s.skipParse("allOf") {
		for _, r := range s.AllOf {
			if err := r.Parse(config, reader); err != nil {
				return err
			}
		}
	}

	if !s.skipParse("oneOf") {
		for _, r := range s.OneOf {
			if err := r.Parse(config, reader); err != nil {
				return err
			}
		}
	}

	if !s.skipParse("contentSchema") {
		if err := s.ContentSchema.Parse(config, reader); err != nil {
			return err
		}
	}

	if s.Reference.HasRef() {
		var err error
		// Apply the resolved schema as an overlay onto the current schema.
		// The referenced schema is cloned to preserve the immutability of
		// the parsed schema graph. Dynamic references may resolve differently
		// depending on the evaluation context, so shared schema nodes must
		// never be mutated.
		s.Sub, err = s.Reference.ResolveAndApply(config, reader, s.apply)
		if err != nil {
			return err
		}
	}

	return nil
}

// skipParse reports whether the keyword is not of the schema itself but taken over from the target of its reference.
// It was parsed with the target, and if the target contains the schema, parsing it again would not end.
func (s *Schema) skipParse(name string) bool {
	if s.HasRef() {
		_, ok := s.m[name]
		return !ok
	}
	return false
}
