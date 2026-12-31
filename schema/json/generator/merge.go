package generator

import (
	"encoding/json"
	"fmt"
	"math/big"
	"mokapi/schema/json/schema"
	"slices"
)

// given any schemas, return one schema with all constraints applied. The entries of an allOf in one of the schemas
// are merged as well, at any depth.
func intersectSchemas(schemas ...*schema.Schema) (*schema.Schema, error) {
	return newMerger().mergeInto(&schema.Schema{}, flattenAllOf(schemas))
}

// intersectWithAllOf returns s with the constraints of its allOf applied. Everything else s says is kept.
func intersectWithAllOf(s *schema.Schema) (*schema.Schema, error) {
	own := *s
	own.AllOf = nil
	// it is resolved below s, but it is no circle
	own.Ref = ""
	own.SetIdentity(&own)
	// the first one is s itself
	return newMerger().mergeInto(&own, flattenAllOf([]*schema.Schema{s})[1:])
}

// merger merges schemas. Two schemas that both lead back to themselves come up again as the same pair while they are
// being merged. The pair gets the result that is just being built, so the merged schema has the same circle and the
// resolver finds it.
type merger struct {
	// merged has the result of every pair that is being merged or leads into a circle. Other pairs are merged on their
	// own wherever they come up, because the generator writes the names it makes up into an object without properties.
	merged map[mergePair]*schema.Schema
	// reused is how often a result was taken from merged
	reused int
}

// mergePair is two schemas, not their identities: two uses of a template have the same one, but another $dynamicRef.
type mergePair struct {
	base, other *schema.Schema
}

func newMerger() *merger {
	return &merger{merged: map[mergePair]*schema.Schema{}}
}

func (m *merger) mergeInto(result *schema.Schema, schemas []*schema.Schema) (*schema.Schema, error) {
	for _, s := range schemas {
		merged := &schema.Schema{}
		if err := m.mergeSchema(merged, result, s); err != nil {
			return nil, err
		}
		result = merged
	}
	return result, nil
}

// flattenAllOf returns the schemas and, after each of them, the entries of its allOf, at any depth. A schema
// that is reached again is left out: it adds nothing, and an allOf that leads back to itself would not end.
func flattenAllOf(schemas []*schema.Schema) []*schema.Schema {
	var result []*schema.Schema
	visited := map[*schema.Schema]bool{}
	var add func(s *schema.Schema)
	add = func(s *schema.Schema) {
		if s == nil || visited[s] {
			return
		}
		visited[s] = true
		result = append(result, s)
		for _, entry := range s.AllOf {
			add(entry)
		}
	}
	for _, s := range schemas {
		add(s)
	}
	return result
}

// given two schemas, return one schema with both constraints applied. The result has a copy of what is only in base.
func (m *merger) intersectSchema(base, s *schema.Schema) (*schema.Schema, error) {
	if base == nil {
		return s, nil
	}
	if s == nil {
		return base.Clone(), nil
	}
	if len(base.AllOf)+len(s.AllOf) > 0 {
		// The entries are merged where the composition is resolved, which stops at a circle. Merging them here
		// would follow a circle through the properties without end.
		composed := &schema.Schema{AllOf: []*schema.Schema{base.Clone(), s}}
		composed.SetIdentity(mergeIdentity(base.Identity(), s.Identity()))
		return composed, nil
	}
	pair := mergePair{base, s}
	if known, ok := m.merged[pair]; ok {
		m.reused++
		return known, nil
	}
	reused := m.reused
	result := &schema.Schema{}
	m.merged[pair] = result
	if err := m.mergeSchema(result, base, s); err != nil {
		return nil, err
	}
	if m.reused == reused {
		delete(m.merged, pair)
	}
	return result, nil
}

// mergeSchema makes result a copy of base with the keywords of s applied. It doesn't look into an allOf of either.
// What both have is merged from base and s themselves. The schemas in the copy are new on every level of a circle, so
// a pair with one of them would never come up again.
func (m *merger) mergeSchema(result, base, s *schema.Schema) error {
	*result = *base.Clone()
	// the clone is not base anymore
	result.SetIdentity(mergeIdentity(base.Identity(), s.Identity()))
	// additionalProperties only recognizes properties declared in the same subschema as itself,
	// so we reset this
	result.AdditionalProperties = nil

	var err error

	if len(base.Type) > 0 && len(s.Type) > 0 {
		result.Type = nil
		for _, t := range s.Type {
			if slices.Contains(base.Type, t) {
				result.Type = append(result.Type, t)
			}
		}
		if len(result.Type) == 0 {
			return fmt.Errorf("no shared types found: %s and %s", base.Type, s.Type)
		}
	} else if len(s.Type) > 0 {
		result.Type = s.Type
	}

	if result.Enum, err = intersectEnums(result.Enum, s.Enum); err != nil {
		return err
	}
	if s.Const != nil {
		if result.Const != nil && !sameValue(*result.Const, *s.Const) {
			return fmt.Errorf("no common const found: %v and %v", *result.Const, *s.Const)
		}
		result.Const = s.Const
	}
	// An enum and a const of different entries have to agree. An entry with both isn't checked against itself.
	if s.Const != nil && len(base.Enum) > 0 || len(s.Enum) > 0 && base.Const != nil {
		if !containsValue(result.Enum, *result.Const) {
			return fmt.Errorf("const %v is not in enum %v", *result.Const, result.Enum)
		}
		// the faker picks from the enum first, the const is the one value left
		result.Enum = nil
	}
	if s.MultipleOf != nil {
		if result.MultipleOf != nil {
			a := big.Rat{}
			a.SetFloat64(*result.MultipleOf)
			b := big.Rat{}
			b.SetFloat64(*s.MultipleOf)
			n := lcmMultipleOf(&a, &b)
			f, _ := n.Float64()
			result.MultipleOf = &f
		} else {
			result.MultipleOf = s.MultipleOf
		}
	}
	upperEnd.merge(result, base, s)
	lowerEnd.merge(result, base, s)

	result.MaxLength = mergeMax(result.MaxLength, s.MaxLength)
	result.MinLength = mergeMin(result.MinLength, s.MinLength)

	if s.Pattern != "" && result.Pattern == "" {
		result.Pattern = s.Pattern
	}
	if s.Format != "" && result.Format == "" {
		result.Format = s.Format
	}
	if s.Items != nil {
		if result.Items == nil || s.Items.IsFalse() {
			result.Items = s.Items
		} else if !result.Items.IsFalse() {
			result.Items, err = m.intersectItems(base.Items, s.Items)
			if err != nil {
				return err
			}
		}
	}
	if s.PrefixItems != nil || (base.PrefixItems != nil && s.Items != nil) {
		var closed bool
		result.PrefixItems, closed, err = m.mergePrefixItems(base, s)
		if err != nil {
			return err
		}
		if closed {
			noMoreItems := false
			result.Items = &schema.Schema{Boolean: &noMoreItems}
		}
	}
	if s.UnevaluatedItems != nil {
		if result.UnevaluatedItems == nil {
			result.UnevaluatedItems = s.UnevaluatedItems
		} else {
			result.UnevaluatedItems, err = m.intersectSchema(base.UnevaluatedItems, s.UnevaluatedItems)
			if err != nil {
				return err
			}
		}
	}
	if s.Contains != nil {
		if result.Contains == nil {
			result.Contains = s.Contains
		} else {
			result.Contains, err = m.intersectSchema(base.Contains, s.Contains)
			if err != nil {
				return err
			}
		}
	}

	result.MaxContains = mergeMax(result.MaxContains, s.MaxContains)
	result.MinContains = mergeMin(result.MinContains, s.MinContains)

	result.MaxItems = mergeMax(result.MaxItems, s.MaxItems)
	result.MinItems = mergeMin(result.MinItems, s.MinItems)

	if s.UniqueItems != nil && *s.UniqueItems {
		result.UniqueItems = s.UniqueItems
	}

	if s.ShuffleItems {
		result.ShuffleItems = s.ShuffleItems
	}

	if s.Properties != nil {
		if result.Properties == nil {
			result.Properties = s.Properties
		} else {
			for it := s.Properties.Iter(); it.Next(); {
				merged, err := m.intersectSchema(base.Properties.Get(it.Key()), it.Value())
				if err != nil {
					return err
				}
				result.Properties.Set(it.Key(), merged)
			}
		}
	}

	if s.PatternProperties != nil {
		if result.PatternProperties == nil {
			result.PatternProperties = s.PatternProperties
		} else {
			for k, v := range s.PatternProperties {
				result.PatternProperties[k], err = m.intersectSchema(base.PatternProperties[k], v)
				if err != nil {
					return err
				}
			}
		}
	}

	result.MaxProperties = mergeMax(result.MaxProperties, s.MaxProperties)
	result.MinProperties = mergeMin(result.MinProperties, s.MinProperties)

	for _, req := range s.Required {
		if !slices.Contains(result.Required, req) {
			result.Required = append(result.Required, req)
		}
	}
	return nil
}

// mergedIdentity is the identity of a schema that is merged from others. It is made of theirs, so the same schemas
// merged again further down are found as a circle.
type mergedIdentity struct {
	others any
	last   any
}

// mergeIdentity must give the same for every level of a circle that merges on every level. Therefore it adds a schema
// only once, and leaves out one that has only its pointer as identity (it has no keywords), copies change that.
func mergeIdentity(a, b any) any {
	if _, ok := b.(*schema.Schema); ok {
		return a
	}
	if m, ok := b.(mergedIdentity); ok {
		return mergeIdentity(mergeIdentity(a, m.others), m.last)
	}
	if includesIdentity(a, b) {
		return a
	}
	return mergedIdentity{others: a, last: b}
}

func includesIdentity(a, id any) bool {
	if m, ok := a.(mergedIdentity); ok {
		return m.last == id || includesIdentity(m.others, id)
	}
	return a == id
}

func mergeMin(a, b *int) *int {
	if b != nil {
		if a == nil || *b > *a {
			return b
		}
	}
	return a
}

func mergeMax(a, b *int) *int {
	if b != nil {
		if a == nil || *b < *a {
			return b
		}
	}
	return a
}

// gcd computes greatest common divisor of a and b
func gcd(a, b *big.Int) *big.Int {
	return new(big.Int).GCD(nil, nil, a, b)
}

// lcm computes least common multiple of a and b
func lcm(a, b *big.Int) *big.Int {
	if a.Sign() == 0 || b.Sign() == 0 {
		return big.NewInt(0)
	}
	g := gcd(a, b)
	return new(big.Int).Div(new(big.Int).Mul(a, b), g)
}

// lcmMultipleOf returns the combined multipleOf constraint of two values
func lcmMultipleOf(a, b *big.Rat) *big.Rat {
	// a = an/ad, b = bn/bd
	an, ad := a.Num(), a.Denom()
	bn, bd := b.Num(), b.Denom()

	// bring to common denominator
	// a = an/ad, b = bn/bd
	// combined denominator = lcm(ad, bd)
	den := lcm(ad, bd)

	// scale numerators
	scaleA := new(big.Int).Div(den, ad)
	scaleB := new(big.Int).Div(den, bd)
	anScaled := new(big.Int).Mul(an, scaleA)
	bnScaled := new(big.Int).Mul(bn, scaleB)

	// take lcm of numerators
	num := lcm(anScaled, bnScaled)

	// result = num/den
	return new(big.Rat).SetFrac(num, den)
}

// intersectEnums returns the values of a that b has too, so the order and the weights of a stay. A list that is
// empty doesn't narrow the other.
func intersectEnums(a, b []any) ([]any, error) {
	if len(b) == 0 {
		return a, nil
	}
	if len(a) == 0 {
		return slices.Clone(b), nil
	}
	common := slices.DeleteFunc(slices.Clone(a), func(v any) bool { return !containsValue(b, v) })
	if len(common) == 0 {
		return nil, fmt.Errorf("no common value found in enum: %v and %v", a, b)
	}
	return common, nil
}

func containsValue(values []any, v any) bool {
	return slices.ContainsFunc(values, func(o any) bool { return sameValue(v, o) })
}

// sameValue compares as JSON does: 1 and 1.0 are the same number, the order of the keys of an object doesn't matter.
// A number is compared by what it prints, so 9007199254740993 is not 9007199254740992.
func sameValue(a, b any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ja) == string(jb)
}

// bound is one end of a range. exclusive says the limit itself isn't allowed.
type bound struct {
	limit     float64
	exclusive bool
}

// rangeEnd says where a schema keeps one end of its range: the limit (maximum or minimum), the exclusive limit (a number
// in JSON Schema, a flag of the limit in OpenAPI 3.0) and which of two limits is the tighter one.
type rangeEnd struct {
	limit     func(*schema.Schema) **float64
	exclusive func(*schema.Schema) **schema.UnionType[float64, bool]
	tighter   func(a, b float64) bool
}

var (
	upperEnd = rangeEnd{
		limit:     func(s *schema.Schema) **float64 { return &s.Maximum },
		exclusive: func(s *schema.Schema) **schema.UnionType[float64, bool] { return &s.ExclusiveMaximum },
		tighter:   func(a, b float64) bool { return a < b },
	}
	lowerEnd = rangeEnd{
		limit:     func(s *schema.Schema) **float64 { return &s.Minimum },
		exclusive: func(s *schema.Schema) **schema.UnionType[float64, bool] { return &s.ExclusiveMinimum },
		tighter:   func(a, b float64) bool { return a > b },
	}
)

// boundOf is the end of the range s sets. A boolean exclusive limit belongs to the limit of its own schema, without
// one it has no effect.
func (e rangeEnd) boundOf(s *schema.Schema) *bound {
	var b *bound
	limit, exclusive := *e.limit(s), *e.exclusive(s)
	if limit != nil {
		b = &bound{limit: *limit, exclusive: exclusive != nil && !exclusive.IsA() && exclusive.B}
	}
	if exclusive != nil && exclusive.IsA() && (b == nil || !e.tighter(b.limit, exclusive.A)) {
		b = &bound{limit: exclusive.A, exclusive: true}
	}
	return b
}

// merge gives result the end of the range of base and s that allows less, written as one keyword. A schema that is
// alone with its end keeps what it wrote.
func (e rangeEnd) merge(result, base, s *schema.Schema) {
	own, other := e.boundOf(base), e.boundOf(s)
	switch {
	case other == nil:
		return
	case own == nil:
		*e.limit(result), *e.exclusive(result) = *e.limit(s), *e.exclusive(s)
		return
	}
	tight := own
	if e.tighter(other.limit, own.limit) || other.limit == own.limit && other.exclusive {
		tight = other
	}
	*e.limit(result), *e.exclusive(result) = nil, nil
	if tight.exclusive {
		*e.exclusive(result) = schema.NewUnionTypeA[float64, bool](tight.limit)
	} else {
		*e.limit(result) = &tight.limit
	}
}

// intersectItems is intersectSchema for the items of an array. The same schema twice is itself.
func (m *merger) intersectItems(a, b *schema.Schema) (*schema.Schema, error) {
	if a != nil && b != nil && a.Identity() == b.Identity() {
		return a.Clone(), nil
	}
	return m.intersectSchema(a, b)
}

// mergePrefixItems applies the prefixItems by position. A position that only one side lists is still ruled by the
// items of the other side, because items applies to every item after the prefixItems of its own schema. A position
// that either side doesn't allow ends the list, closed is true then and no item follows.
func (m *merger) mergePrefixItems(base, s *schema.Schema) (merged []*schema.Schema, closed bool, err error) {
	at := func(x *schema.Schema, i int) *schema.Schema {
		if i < len(x.PrefixItems) {
			return x.PrefixItems[i]
		}
		return x.Items
	}
	for i := 0; i < max(len(base.PrefixItems), len(s.PrefixItems)); i++ {
		first, second := at(base, i), at(s, i)
		if first.IsFalse() || second.IsFalse() {
			return merged, true, nil
		}
		item, err := m.intersectItems(first, second)
		if err != nil {
			return nil, false, err
		}
		merged = append(merged, item)
	}
	return merged, false, nil
}
