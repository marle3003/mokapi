package schema_test

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// A template is a schema with a $defs entry that has a $dynamicAnchor and a $dynamicRef somewhere below. A schema
// that refers to the template and has a $defs entry with the same $dynamicAnchor fills in the template. Several
// tests use the schemas of this file:
//
//	Wrap: the template, T is "not: true" until a use gives it a schema
//	Loop: a use whose T is Wrap itself
//	Other: a use whose T is the integer
//	Loop2: a use whose T is Other. Other has its own T, but $dynamicRef takes the outermost one, so Loop2 is Wrap
//	       with Loop2's T, which is Other, which is Wrap with Loop2's T and so on. The integer isn't used.
const dynSchemas = `    Wrap: {$defs: {t: {$dynamicAnchor: T, not: true}}, %v}
    Other: {$id: /other, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, type: integer}}}
    Loop: {$id: /loop, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Wrap'}}}
    Loop2: {$id: /loop2, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Other'}}}
`

func dynRef(name string) string { return "{$ref: '#/not/properties/" + name + "'}" }

// dynTwice is a schema that uses a schema twice, the second use is what the resolver parses again.
func dynTwice(name string) string {
	return "    Twice: {allOf: [" + dynRef(name) + ", " + dynRef(name) + "]}\n"
}

// dynValue is a value to validate. valid tells what a validator has to say.
type dynValue struct {
	json  string
	valid bool
}

func accepts(values ...string) []dynValue {
	var result []dynValue
	for _, v := range values {
		result = append(result, dynValue{json: v, valid: true})
	}
	return result
}

func rejects(values ...string) []dynValue {
	var result []dynValue
	for _, v := range values {
		result = append(result, dynValue{json: v})
	}
	return result
}

func dynValues(lists ...[]dynValue) []dynValue {
	var result []dynValue
	for _, l := range lists {
		result = append(result, l...)
	}
	return result
}

// requireDynValues validates every value against the schema. Each validation has to end.
func requireDynValues(t *testing.T, s *schema.Schema, list []dynValue) {
	t.Helper()
	for _, tc := range list {
		var data any
		require.NoError(t, json.Unmarshal([]byte(tc.json), &data))

		var err error
		dynamictest.RequireEnds(t, func() {
			_, err = (&parser.Parser{}).ParseWith(data, s)
		})

		if tc.valid {
			require.NoError(t, err, "value %v should be valid", tc.json)
		} else {
			require.Error(t, err, "value %v should be invalid", tc.json)
		}
	}
}

// requireDistinctNames makes sure that the child process of RunInChildProcess finds only its own case: it
// selects it by a name that matches the end of the name of a case.
func requireDistinctNames(t *testing.T, names []string) {
	t.Helper()
	for i, name := range names {
		for _, other := range names[i+1:] {
			require.False(t, strings.HasSuffix(name, other) || strings.HasSuffix(other, name),
				"%q and %q: the name of one ends the other, the child process would run both", name, other)
		}
	}
}

func dynName(name string) string { return strings.ReplaceAll(name, " ", "_") }

// A template that is used twice by schemas that are inside each other. The $dynamicRef leads to the outermost
// use, which is the template again, so the schema of the $dynamicRef contains itself in the keyword where the
// template has its $dynamicRef. The second use parses that schema again and follows the keyword without end:
// a stack overflow in Schema.Parse that ends Mokapi when it reads the file.
//
// Each keyword of a schema that holds a schema has a case. A stack overflow can't be recovered from, so each
// case runs in a process of its own.
func TestParse_TemplatesInsideEachOther(t *testing.T) {
	testcases := []struct {
		keyword string
		// template is where Wrap has its $dynamicRef
		template string
		// values are what Wrap accepts when its $dynamicRef leads back to Wrap
		values []dynValue
	}{
		{
			keyword:  "allOf",
			template: "allOf: [{type: object, required: [id]}, {$dynamicRef: '#T'}]",
			values:   dynValues(accepts(`{"id":1}`), rejects(`{}`, `"x"`)),
		},
		{
			keyword:  "anyOf",
			template: "anyOf: [{$dynamicRef: '#T'}, {type: string}]",
			values:   dynValues(accepts(`"x"`), rejects(`1`, `true`)),
		},
		{
			keyword:  "oneOf",
			template: "oneOf: [{$dynamicRef: '#T'}, {type: string}]",
			values:   dynValues(accepts(`"x"`), rejects(`1`, `true`)),
		},
		{
			keyword:  "additionalProperties",
			template: "type: object, additionalProperties: {$dynamicRef: '#T'}",
			values: dynValues(
				accepts(`{}`, `{"a":{}}`, `{"a":{"b":{}}}`),
				rejects(`"x"`, `{"a":1}`, `{"a":{"b":1}}`),
			),
		},
		// The keywords below are copied one level deep when a $dynamicRef takes over its target, the schemas below
		// them are shared. The $dynamicRef contains itself two levels down.
		{
			keyword:  "properties below properties",
			template: "type: object, properties: {a: {type: object, properties: {next: {$dynamicRef: '#T'}}}}",
			values: dynValues(
				accepts(`{}`, `{"a":{}}`, `{"a":{"next":{"a":{}}}}`),
				rejects(`"x"`, `{"a":1}`, `{"a":{"next":1}}`),
			),
		},
		{
			keyword:  "items below items",
			template: "type: array, items: {type: array, items: {$dynamicRef: '#T'}}",
			values:   dynValues(accepts(`[]`, `[[]]`, `[[[]]]`, `[[[[]]]]`), rejects(`"x"`, `[1]`, `[[1]]`, `[[[1]]]`)),
		},
		{
			keyword:  "items below properties",
			template: "type: object, properties: {children: {type: array, items: {$dynamicRef: '#T'}}}",
			values: dynValues(
				accepts(`{}`, `{"children":[]}`, `{"children":[{}]}`, `{"children":[{"children":[{}]}]}`),
				rejects(`"x"`, `{"children":1}`, `{"children":[1]}`, `{"children":[{"children":[1]}]}`),
			),
		},
		// These end today, because the schemas of the $dynamicRef are copies of the template
		{
			keyword:  "one level of properties",
			template: "type: object, properties: {id: {type: integer}, next: {$dynamicRef: '#T'}}",
			values: dynValues(
				accepts(`{}`, `{"id":1}`, `{"id":1,"next":{"id":2,"next":{"id":3}}}`),
				rejects(`"x"`, `{"id":"x"}`, `{"id":1,"next":{"id":"x"}}`),
			),
		},
		{
			keyword:  "one level of items",
			template: "type: array, items: {$dynamicRef: '#T'}",
			values:   dynValues(accepts(`[]`, `[[]]`, `[[[]],[]]`), rejects(`"x"`, `[1]`, `[[1]]`)),
		},
	}
	uses := []string{"Loop", "Loop2"}

	var names []string
	for _, tc := range testcases {
		for _, use := range uses {
			names = append(names, dynName(use+" "+tc.keyword))
		}
	}
	requireDistinctNames(t, names)

	for _, tc := range testcases {
		for _, use := range uses {
			t.Run(use+" "+tc.keyword, func(t *testing.T) {
				if !dynamictest.RunInChildProcess(t) {
					return
				}
				s := parse(t, circleDocument(fmt.Sprintf(dynSchemas, tc.template)+dynTwice(use), "Twice")).Sub

				requireDynValues(t, s, tc.values)
			})
		}
	}
}

// The schema that uses the template is parsed once or twice, whatever comes first. Only the second parse
// follows the keyword that the schema contains itself in.
func TestParse_TemplateInsideItselfIsUsedOnceOrTwice(t *testing.T) {
	const template = "allOf: [{type: object, required: [id]}, {$dynamicRef: '#T'}]"
	idObject := dynValues(accepts(`{"id":1}`), rejects(`{}`, `"x"`))

	testcases := []struct {
		name   string
		roots  string
		root   string
		values []dynValue
	}{
		{name: "used once", root: "Loop", values: idObject},
		{name: "used twice in allOf", roots: dynTwice("Loop"), root: "Twice", values: idObject},
		{
			name:   "used in two properties",
			roots:  "    Twice: {type: object, properties: {a: " + dynRef("Loop") + ", b: " + dynRef("Loop") + "}}\n",
			root:   "Twice",
			values: dynValues(accepts(`{}`, `{"a":{"id":1},"b":{"id":2}}`), rejects(`{"a":{}}`, `{"b":"x"}`)),
		},
		{
			name:   "used in items and in additionalProperties",
			roots:  "    Twice: {type: object, additionalProperties: " + dynRef("Loop") + ", properties: {list: {type: array, items: " + dynRef("Loop") + "}}}\n",
			root:   "Twice",
			values: dynValues(accepts(`{}`, `{"list":[{"id":1}],"other":{"id":2}}`), rejects(`{"list":[{}]}`, `{"other":"x"}`)),
		},
		{
			name:   "used in two schemas that are used",
			roots:  "    A: " + dynRef("Loop") + "\n    B: " + dynRef("Loop") + "\n    Twice: {allOf: [" + dynRef("A") + ", " + dynRef("B") + "]}\n",
			root:   "Twice",
			values: idObject,
		},
	}
	var names []string
	for _, tc := range testcases {
		names = append(names, dynName(tc.name))
	}
	requireDistinctNames(t, names)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parse(t, circleDocument(fmt.Sprintf(dynSchemas, template)+tc.roots, tc.root)).Sub

			requireDynValues(t, s, tc.values)
		})
	}
}

// The order of the definitions in the file doesn't matter, whichever schema the resolver reaches first.
func TestParse_TemplatesInsideEachOtherInAnyOrder(t *testing.T) {
	const template = "allOf: [{type: object, required: [id]}, {$dynamicRef: '#T'}]"
	wrap := "    Wrap: {$defs: {t: {$dynamicAnchor: T, not: true}}, " + template + "}\n"
	loop := "    Loop: {$id: /loop, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Other'}}}\n"
	other := "    Other: {$id: /other, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, type: integer}}}\n"
	twice := dynTwice("Loop")
	values := dynValues(accepts(`{"id":1}`), rejects(`{}`, `"x"`))

	testcases := []struct {
		name        string
		definitions string
	}{
		{"template before the uses", wrap + loop + other + twice},
		{"template after the uses", twice + loop + other + wrap},
		{"loop between", loop + wrap + other + twice},
		{"other use first", other + loop + twice + wrap},
		{"twice first", twice + wrap + other + loop},
	}
	var names []string
	for _, tc := range testcases {
		names = append(names, dynName(tc.name))
	}
	requireDistinctNames(t, names)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parse(t, circleDocument(tc.definitions, "Twice")).Sub

			requireDynValues(t, s, values)
		})
	}
}

// $dynamicRef takes the outermost use at every level. A schema that is used twice in each case, so it is parsed again.
// Loop3 leads to Loop2, which leads to Other. Only Other has the integer. The other two have the outermost use as
// their T, and that is a use of Wrap again, so the integer is not valid for them.
func TestParse_DynamicRefTakesTheOutermostUse(t *testing.T) {
	const template = "anyOf: [{$dynamicRef: '#T'}, {type: string}]"
	loop3 := "    Loop3: {$id: /loop3, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Loop2'}}}\n"

	testcases := []struct {
		use    string
		values []dynValue
	}{
		{use: "Other", values: dynValues(accepts(`1`, `"x"`), rejects(`true`, `[]`))},
		{use: "Loop2", values: dynValues(accepts(`"x"`), rejects(`1`, `true`))},
		{use: "Loop3", values: dynValues(accepts(`"x"`), rejects(`1`, `true`))},
	}
	var names []string
	for _, tc := range testcases {
		names = append(names, tc.use)
	}
	requireDistinctNames(t, names)

	for _, tc := range testcases {
		t.Run(tc.use, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parse(t, circleDocument(fmt.Sprintf(dynSchemas, template)+loop3+dynTwice(tc.use), "Twice")).Sub

			requireDynValues(t, s, tc.values)
		})
	}
}

// The $dynamicRef of a use is the schema of the outermost use, also one level further down: the title tells which one it
// is. Outer doesn't get to Middle's own T, and Middle not to Inner's.
func TestParse_DynamicRefOfTemplateInsideItselfIsTheOutermostUseBelowIt(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	// the $dynamicRef is a property, so every use has its own copy of it
	s := parse(t, circleDocument(`    Wrap: {$defs: {t: {$dynamicAnchor: T, title: wrap, not: true}}, type: object, properties: {next: {$dynamicRef: '#T'}}}
    Inner: {$id: /inner, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, title: inner, type: object}}}
    Middle: {$id: /middle, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, title: middle, $ref: '#/not/properties/Inner'}}}
    Outer: {$id: /outer, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, title: outer, $ref: '#/not/properties/Middle'}}}
    Uses: {type: object, properties: {inner: {$ref: '#/not/properties/Inner'}, middle: {$ref: '#/not/properties/Middle'}, outer: {$ref: '#/not/properties/Outer'}, outerAgain: {$ref: '#/not/properties/Outer'}, middleAgain: {$ref: '#/not/properties/Middle'}}}
`, "Uses")).Sub

	testcases := []struct {
		use   string
		title string
		// levels is how deep the schema is complete: the T of Inner has no properties, and below the second level
		// a copy of a schema that wasn't complete yet is as empty as it was (a limit that is there since)
		levels int
	}{
		{"inner", "inner", 1},
		{"middle", "middle", 2},
		{"middleAgain", "middle", 2},
		{"outer", "outer", 2},
		{"outerAgain", "outer", 2},
	}
	for _, tc := range testcases {
		level := s.Properties.Get(tc.use)
		for depth := 1; depth <= tc.levels; depth++ {
			require.NotNil(t, level.Properties, "%v at level %v", tc.use, depth)
			level = level.Properties.Get("next")
			require.NotNil(t, level, "%v at level %v", tc.use, depth)
			require.Equal(t, tc.title, level.Title, "%v at level %v", tc.use, depth)
		}
	}
}

// A $dynamicRef can have keywords of its own. Their schemas are parsed, so a $ref in them is resolved, also in a
// schema that is parsed a second time.
func TestParse_DynamicRefWithKeywordsOfItsOwn(t *testing.T) {
	const leaf = "    Leaf: {type: integer}\n"

	testcases := []struct {
		name     string
		template string
		values   []dynValue
	}{
		{
			name:     "properties",
			template: "allOf: [{$dynamicRef: '#T', properties: {c: " + "{$ref: '#/not/properties/Leaf'}" + "}}]",
			values:   dynValues(accepts(`{}`, `{"c":1}`), rejects(`{"c":"x"}`)),
		},
		{
			name:     "items",
			template: "allOf: [{$dynamicRef: '#T', items: {$ref: '#/not/properties/Leaf'}}]",
			values:   dynValues(accepts(`[]`, `[1]`), rejects(`["x"]`)),
		},
		{
			name:     "allOf",
			template: "allOf: [{$dynamicRef: '#T', allOf: [{$ref: '#/not/properties/Leaf'}]}]",
			values:   dynValues(accepts(`1`), rejects(`"x"`)),
		},
		{
			name:     "anyOf",
			template: "allOf: [{$dynamicRef: '#T', anyOf: [{$ref: '#/not/properties/Leaf'}, {type: string}]}]",
			values:   dynValues(accepts(`1`, `"x"`), rejects(`true`)),
		},
		{
			name:     "additionalProperties",
			template: "allOf: [{$dynamicRef: '#T', additionalProperties: {$ref: '#/not/properties/Leaf'}}]",
			values:   dynValues(accepts(`{}`, `{"a":1}`), rejects(`{"a":"x"}`)),
		},
	}
	var names []string
	for _, tc := range testcases {
		names = append(names, tc.name)
	}
	requireDistinctNames(t, names)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parse(t, circleDocument(leaf+fmt.Sprintf(dynSchemas, tc.template)+dynTwice("Loop"), "Twice")).Sub

			requireDynValues(t, s, tc.values)
		})
	}
}

// Schemas that use a template don't change when another use of it is parsed. These cases end today and have to
// do so.
func TestParse_TemplatesThatAreNotInsideEachOther(t *testing.T) {
	t.Run("two uses of a template side by side", func(t *testing.T) {
		s := parse(t, circleDocument(`    Page: {$defs: {t: {$dynamicAnchor: T, not: true}}, type: object, properties: {first: {$dynamicRef: '#T'}}}
    StringPage: {$id: /strings, $ref: '#/not/properties/Page', $defs: {t: {$dynamicAnchor: T, type: string}}}
    NumberPage: {$id: /numbers, $ref: '#/not/properties/Page', $defs: {t: {$dynamicAnchor: T, type: number}}}
    Both: {type: object, properties: {strings: {$ref: '#/not/properties/StringPage'}, numbers: {$ref: '#/not/properties/NumberPage'}, again: {$ref: '#/not/properties/StringPage'}}}
`, "Both")).Sub

		require.Equal(t, "string", s.Properties.Get("strings").Properties.Get("first").Type.String())
		require.Equal(t, "number", s.Properties.Get("numbers").Properties.Get("first").Type.String())
		require.Equal(t, "string", s.Properties.Get("again").Properties.Get("first").Type.String())
		requireDynValues(t, s, dynValues(
			accepts(`{"strings":{"first":"x"},"numbers":{"first":1.5},"again":{"first":"y"}}`),
			rejects(`{"strings":{"first":1}}`, `{"numbers":{"first":"x"}}`, `{"again":{"first":1}}`),
		))
	})

	t.Run("tree that is the whole file", func(t *testing.T) {
		s := parse(t, `$dynamicAnchor: node
type: object
properties:
  data: true
  children: {type: array, items: {$dynamicRef: '#node'}}
`)

		requireDynValues(t, s, dynValues(
			accepts(`{"other":1}`, `{"children":[{"other":1},{"children":[{"other":2}]}]}`),
			rejects(`{"children":1}`, `{"children":[1]}`, `{"children":[{"children":[1]}]}`),
		))
	})

	// The strict tree of the JSON Schema specification (2020-12, 8.2.3.2) with the two schemas next to each other
	// and parsed once each. Only the outermost schema is checked: below it, a $dynamicRef that leads back to
	// a schema that is still being parsed is only as complete as before, the children of the strict tree are not
	// validated as strict (see TestParse_RecursiveTreeThatIsParsedAgain for the file that is complete).
	t.Run("strict tree", func(t *testing.T) {
		s := parse(t, circleDocument(`    Tree: {$id: 'http://example.com/tree', $dynamicAnchor: node, type: object, properties: {data: true, children: {type: array, items: {$dynamicRef: '#node'}}}}
    StrictTree: {$id: 'http://example.com/strict-tree', $dynamicAnchor: node, $ref: '#/not/properties/Tree', unevaluatedProperties: false}
`, "StrictTree")).Sub

		requireDynValues(t, s, dynValues(accepts(`{"data":1}`, `{"children":[]}`), rejects(`{"other":1}`, `"x"`)))
	})
}

// A recursive schema with a $dynamicRef contains itself after it is parsed, because the $dynamicRef leads to the
// schema and takes over its keywords. Parsing it a second time follows its own properties without end. That is the
// shape of the tree of the JSON Schema specification, no template of another use is needed: the file parses the tree
// in $defs and again through the $ref of the root, or two schemas use it.
func TestParse_RecursiveTreeThatIsParsedAgain(t *testing.T) {
	const tree = `$defs:
  Tree:
    $id: http://example.com/tree
    $dynamicAnchor: node
    type: object
    properties:
      data: true
      children: {type: array, items: {$dynamicRef: '#node'}}
`
	const strictTree = tree + `  StrictTree:
    $id: http://example.com/strict-tree
    $dynamicAnchor: node
    $ref: '#/$defs/Tree'
    unevaluatedProperties: false
`
	looseTree := dynValues(
		accepts(`{"other":1}`, `{"children":[{"other":1},{"children":[{"other":2}]}]}`),
		rejects(`{"children":1}`, `{"children":[1]}`, `{"children":[{"children":[1]}]}`),
	)

	testcases := []struct {
		name   string
		doc    string
		values []dynValue
	}{
		{
			name:   "tree in defs and the ref of the root",
			doc:    tree + "$ref: '#/$defs/Tree'\n",
			values: looseTree,
		},
		{
			name: "tree used twice",
			doc: circleDocument(`    Tree: {$dynamicAnchor: node, type: object, properties: {data: true, children: {type: array, items: {$dynamicRef: '#node'}}}}
    Twice: {allOf: [`+dynRef("Tree")+`, `+dynRef("Tree")+`]}
`, "Twice"),
			values: looseTree,
		},
		{
			name: "strict tree in defs",
			doc:  strictTree + "$ref: '#/$defs/StrictTree'\n",
			values: dynValues(
				accepts(`{"data":1}`, `{"children":[{"data":1},{"children":[{"data":2}]}]}`),
				rejects(`{"other":1}`, `{"children":[{"other":1}]}`, `{"children":[{"children":[{"other":1}]}]}`),
			),
		},
	}
	var names []string
	for _, tc := range testcases {
		names = append(names, dynName(tc.name))
	}
	requireDistinctNames(t, names)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parse(t, tc.doc)
			if s.Sub != nil {
				s = s.Sub
			}

			requireDynValues(t, s, tc.values)
		})
	}
}

// Mid has a $dynamicRef to an anchor of its own, and Use takes over Mid's properties. When Use is parsed again, they are
// parsed with Mid only: at the place of Use the anchor doesn't exist, and the file was refused with "name 'U' not found".
func TestParse_AnchorThatOnlyTheTargetOfADynamicRefKnows(t *testing.T) {
	const definitions = `    Wrap: {$defs: {t: {$dynamicAnchor: T, not: true}}, allOf: [{$dynamicRef: '#T'}]}
    Mid: {$id: /mid, $defs: {u: {$dynamicAnchor: U, type: integer}}, type: object, properties: {v: {allOf: [{$dynamicRef: '#U'}]}}}
    Use: {$id: /use, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Mid'}}}
    Uses: {type: object, properties: {a: {$ref: '#/not/properties/Use'}, b: {$ref: '#/not/properties/Use'}}}
`
	s := parse(t, circleDocument(definitions, "Uses")).Sub

	requireDynValues(t, s, dynValues(
		accepts(`{"a":{"v":1},"b":{"v":1}}`),
		rejects(`{"a":{"v":"x"}}`, `{"b":{"v":"x"}}`),
	))
}

// An anchor that nothing defines is still an error.
func TestParse_DynamicRefToAMissingAnchor(t *testing.T) {
	var s *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte(circleDocument("    A: {allOf: [{$dynamicRef: '#Missing'}]}\n", "A")), &s))

	err := s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})

	require.ErrorContains(t, err, "name 'Missing' not found")
}
