package schema_test

import (
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/parser"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// dynSchemas are schemas of an OpenAPI file: Wrap is a template, T is "not: true" until a use gives it a schema.
// Loop is a use whose T is Wrap itself. $dynamicRef takes the outermost use, so the schema of the $dynamicRef in Wrap
// is the Wrap again and contains itself in the keyword where Wrap has its $dynamicRef.
const dynSchemas = `    Wrap: {$defs: {t: {$dynamicAnchor: T, not: true}}, %v}
    Loop: {$id: /loop, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Wrap'}}}
    Twice: {allOf: [{$ref: '#/not/properties/Loop'}, {$ref: '#/not/properties/Loop'}]}
`

// dynCase is a schema with a valid and an invalid value. The generator has to end for every one, but it picks a
// value that is valid only where generatesValid says so: for a schema that lists itself in anyOf or oneOf it can
// pick the entry that leads back, also without a $dynamicRef.
type dynCase struct {
	valid, invalid map[string]any
	generatesValid bool
}

// requireDynValue checks a valid and an invalid value in a request (the whole body and partial) and in a response,
// and that the generator ends.
func requireDynValue(t *testing.T, s *schema.Schema, tc dynCase) {
	t.Helper()
	for _, partial := range []bool{false, true} {
		p := &parser.Parser{Schema: schema.ConvertToJsonSchema(s), ValidateAdditionalProperties: true, PartialObjects: partial}
		dynamictest.RequireEnds(t, func() {
			_, err := p.Parse(tc.valid)
			require.NoError(t, err, "request, partial %v", partial)
			_, err = p.Parse(tc.invalid)
			require.Error(t, err, "request, partial %v", partial)
		})
	}

	dynamictest.RequireEnds(t, func() {
		b, err := s.Marshal(tc.valid, media.ParseContentType("application/json"))
		require.NoError(t, err, "response")
		require.NotEmpty(t, b)
		_, err = s.Marshal(tc.invalid, media.ParseContentType("application/json"))
		require.Error(t, err, "response")
	})

	gofakeit.Seed(1234567)
	var generated any
	var err error
	dynamictest.RequireEnds(t, func() {
		generated, err = schema.CreateValue(s)
	})
	require.NoError(t, err, "generated value")
	if tc.generatesValid {
		_, err = (&parser.Parser{Schema: schema.ConvertToJsonSchema(s), ValidateAdditionalProperties: true}).Parse(generated)
		require.NoError(t, err, "the generated value %v is valid", generated)
	}
}

// A file whose templates are inside each other must load, and the schema must work in a request, in a response and for
// the generator. Without the fix, the stack overflows in Schema.Parse when the file is loaded.
//
// Each case runs in a process of its own, because a stack overflow ends the whole test binary. The names of the
// cases aren't the end of one another, the child process finds its case by it.
func TestRequestAndResponse_TemplatesInsideEachOther(t *testing.T) {
	testcases := []struct {
		name string
		// template is where Wrap has its $dynamicRef
		template string
		dynCase
	}{
		{
			name:     "in allOf",
			template: "type: object, allOf: [{required: [id], properties: {id: {type: integer}}}, {$dynamicRef: '#T'}]",
			dynCase:  dynCase{valid: map[string]any{"id": 1}, invalid: map[string]any{"id": "x"}, generatesValid: true},
		},
		{
			name:     "in anyOf",
			template: "type: object, anyOf: [{$dynamicRef: '#T'}, {required: [id], properties: {id: {type: integer}}}]",
			dynCase:  dynCase{valid: map[string]any{"id": 1}, invalid: map[string]any{"id": "x"}},
		},
		{
			name:     "in oneOf",
			template: "type: object, oneOf: [{$dynamicRef: '#T'}, {required: [id], properties: {id: {type: integer}}}]",
			dynCase:  dynCase{valid: map[string]any{"id": 1}, invalid: map[string]any{"id": "x"}},
		},
		{
			name:     "in additionalProperties",
			template: "type: object, additionalProperties: {$dynamicRef: '#T'}",
			dynCase:  dynCase{valid: map[string]any{"a": map[string]any{"b": map[string]any{}}}, invalid: map[string]any{"a": "x"}},
		},
		{
			name:     "in items below properties",
			template: "type: object, properties: {children: {type: array, items: {$dynamicRef: '#T'}}}",
			dynCase:  dynCase{valid: map[string]any{"children": []any{map[string]any{"children": []any{}}}}, invalid: map[string]any{"children": []any{"x"}}, generatesValid: true},
		},
	}

	names := map[string]bool{}
	for _, tc := range testcases {
		name := strings.ReplaceAll(tc.name, " ", "_")
		for other := range names {
			require.False(t, strings.HasSuffix(other, name) || strings.HasSuffix(name, other),
				"%q and %q: the name of one ends the other, the child process would run both", tc.name, other)
		}
		names[name] = true
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument(fmt.Sprintf(dynSchemas, tc.template), "Twice")).Sub

			requireDynValue(t, s, tc.dynCase)
		})
	}
}

// A recursive tree with a $dynamicRef in its children contains itself after it is parsed. A file that parses it a
// second time, like the root that refers to a tree of its own $defs, must load and validate the tree at every depth.
func TestRequestAndResponse_RecursiveTreeThatIsParsedAgain(t *testing.T) {
	const tree = `$defs:
  Tree:
    $id: http://example.com/tree
    $dynamicAnchor: node
    type: object
    properties:
      data: {type: integer}
      children: {type: array, items: {$dynamicRef: '#node'}}
`
	const strictTree = tree + `  StrictTree:
    $id: http://example.com/strict-tree
    $dynamicAnchor: node
    $ref: '#/$defs/Tree'
    unevaluatedProperties: false
`
	nested := func(leaf any) map[string]any {
		return map[string]any{"data": 1, "children": []any{map[string]any{"data": 2, "children": []any{leaf}}}}
	}

	testcases := []struct {
		name string
		doc  string
		dynCase
	}{
		{
			name:    "tree in defs",
			doc:     tree + "$ref: '#/$defs/Tree'\n",
			dynCase: dynCase{valid: nested(map[string]any{"data": 3}), invalid: nested(map[string]any{"data": "x"}), generatesValid: true},
		},
		{
			name:    "strict tree in defs",
			doc:     strictTree + "$ref: '#/$defs/StrictTree'\n",
			dynCase: dynCase{valid: nested(map[string]any{"data": 3}), invalid: nested(map[string]any{"other": 3}), generatesValid: true},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, tc.doc).Sub

			requireDynValue(t, s, tc.dynCase)
		})
	}
}

// A $dynamicRef can have keywords of its own. A $ref in them is resolved, also if the schema is parsed a second time.
func TestRequestAndResponse_KeywordsNextToADynamicRef(t *testing.T) {
	const leaf = "    Leaf: {type: integer}\n"
	testcases := []struct {
		name     string
		template string
		value    dynCase
	}{
		{
			name:     "properties",
			template: "type: object, allOf: [{$dynamicRef: '#T', properties: {c: {$ref: '#/not/properties/Leaf'}}}]",
			value:    dynCase{valid: map[string]any{"c": 1}, invalid: map[string]any{"c": "x"}},
		},
		{
			name:     "items",
			template: "properties: {list: {allOf: [{$dynamicRef: '#T', items: {$ref: '#/not/properties/Leaf'}}]}}",
			value:    dynCase{valid: map[string]any{"list": []any{1}}, invalid: map[string]any{"list": []any{"x"}}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument(leaf+fmt.Sprintf(dynSchemas, tc.template), "Twice")).Sub

			requireDynValue(t, s, tc.value)
		})
	}
}
