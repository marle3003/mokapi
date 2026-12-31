package generator_test

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// allOfCase is a schema A that is an allOf. A value of it has to be valid for the schema as it is written, which means
// valid for every entry, whatever the order of the entries is.
type allOfCase struct {
	name string
	// entries are the entries of the allOf of A
	entries []string
	// definitions are the schemas of the document, used instead of entries when A is more than an allOf
	definitions string
	// values are the JSON of every value the entries share. The generator gives each of them and no other one.
	values []string
	// check is what the entries say together, besides every one of them being valid
	check func(t *testing.T, v any)
	// err is part of the error of the generator, for entries that no value satisfies
	err string
}

// requireAllOfCases generates values for the case with its entries as written and in reversed order.
func requireAllOfCases(t *testing.T, testcases []allOfCase) {
	t.Helper()
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.definitions != "" {
				requireAllOfValues(t, tc, tc.definitions)
				return
			}
			reversed := slices.Clone(tc.entries)
			slices.Reverse(reversed)
			t.Run("entries in order", func(t *testing.T) {
				requireAllOfValues(t, tc, "    A: {allOf: ["+strings.Join(tc.entries, ", ")+"]}\n")
			})
			t.Run("entries reversed", func(t *testing.T) {
				requireAllOfValues(t, tc, "    A: {allOf: ["+strings.Join(reversed, ", ")+"]}\n")
			})
		})
	}
}

func requireAllOfValues(t *testing.T, tc allOfCase, definitions string) {
	t.Helper()
	s := parseSchemas(t, definitions, "A")
	before, err := json.Marshal(s)
	require.NoError(t, err)

	generated := map[string]bool{}
	for seed := int64(1); seed <= 40; seed++ {
		gofakeit.Seed(seed)
		generator.Seed(seed)

		v, err := generator.New(&generator.Request{Schema: s})

		if tc.err != "" {
			require.Error(t, err, "no value is valid, but the generator gave %v", v)
			require.ErrorContains(t, err, tc.err)
			continue
		}
		require.NoError(t, err, "seed %v", seed)
		_, err = (&parser.Parser{}).ParseWith(v, s)
		require.NoError(t, err, "seed %v: value %v is not valid for the schema", seed, v)
		if tc.check != nil {
			tc.check(t, v)
		}
		b, err := json.Marshal(v)
		require.NoError(t, err)
		generated[string(b)] = true
	}

	if tc.values != nil {
		require.ElementsMatch(t, tc.values, keysOf(generated))
	}
	after, err := json.Marshal(s)
	require.NoError(t, err)
	require.JSONEq(t, string(before), string(after), "the schema was changed")
}

func keysOf(m map[string]bool) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func numberOf(t *testing.T, v any) float64 {
	t.Helper()
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	}
	require.Failf(t, "not a number", "%v is a %T", v, v)
	return 0
}

func requireStringLength(t *testing.T, min, max int) func(t *testing.T, v any) {
	return func(t *testing.T, v any) {
		t.Helper()
		s, ok := v.(string)
		require.True(t, ok, "%v is not a string", v)
		length := utf8.RuneCountInString(s)
		require.GreaterOrEqual(t, length, min, "%q is too short", s)
		require.LessOrEqual(t, length, max, "%q is too long", s)
	}
}

func requireItemCount(t *testing.T, min, max int) func(t *testing.T, v any) {
	return func(t *testing.T, v any) {
		t.Helper()
		items, ok := v.([]any)
		require.True(t, ok, "%v is not an array", v)
		require.GreaterOrEqual(t, len(items), min, "%v has too few items", v)
		require.LessOrEqual(t, len(items), max, "%v has too many items", v)
	}
}

func requirePropertyCount(t *testing.T, min, max int) func(t *testing.T, v any) {
	return func(t *testing.T, v any) {
		t.Helper()
		m, ok := v.(map[string]any)
		require.True(t, ok, "%v is not an object", v)
		require.GreaterOrEqual(t, len(m), min, "%v has too few properties", v)
		require.LessOrEqual(t, len(m), max, "%v has too many properties", v)
	}
}

// The limits of the entries of an allOf all apply, so the narrower one counts. The minimum is the control: the
// larger one has always been used.
func TestGenerator_AllOfLimits(t *testing.T) {
	const ints = "items: {type: integer, minimum: 0}"
	testcases := []allOfCase{
		{
			name:    "maxLength",
			entries: []string{"{type: string, maxLength: 3}", "{type: string, minLength: 2, maxLength: 5}"},
			check:   requireStringLength(t, 2, 3),
		},
		{
			name:    "maxLength of three entries, the narrowest in the middle",
			entries: []string{"{type: string, maxLength: 5}", "{type: string, minLength: 1, maxLength: 3}", "{type: string, maxLength: 9}"},
			check:   requireStringLength(t, 1, 3),
		},
		{
			name:    "multipleOf of integers (control)",
			entries: []string{"{type: integer, multipleOf: 4}", "{type: integer, multipleOf: 6}"},
			check: func(t *testing.T, v any) {
				require.Zero(t, int(numberOf(t, v))%12, "%v is not a multiple of 12", v)
			},
		},
		{
			name:    "minLength (control)",
			entries: []string{"{type: string, minLength: 3, maxLength: 8}", "{type: string, minLength: 5, maxLength: 8}"},
			check:   requireStringLength(t, 5, 8),
		},
		{
			name:    "maxLength of a property that both entries declare",
			entries: []string{"{type: object, required: [s], properties: {s: {type: string, minLength: 1, maxLength: 3}}}", "{type: object, required: [s], properties: {s: {type: string, minLength: 2, maxLength: 9}}}"},
			check: func(t *testing.T, v any) {
				requireStringLength(t, 2, 3)(t, v.(map[string]any)["s"])
			},
		},
		{
			name:    "maxLength of the items that both entries declare",
			entries: []string{"{type: array, minItems: 1, items: {type: string, maxLength: 3}}", "{type: array, items: {type: string, minLength: 2, maxLength: 9}}"},
			check: func(t *testing.T, v any) {
				for _, item := range v.([]any) {
					requireStringLength(t, 2, 3)(t, item)
				}
			},
		},
		{
			name:    "maxItems",
			entries: []string{"{type: array, " + ints + ", maxItems: 2}", "{type: array, " + ints + ", minItems: 1, maxItems: 6}"},
			check:   requireItemCount(t, 1, 2),
		},
		{
			name:    "minItems (control)",
			entries: []string{"{type: array, " + ints + ", minItems: 2, maxItems: 8}", "{type: array, " + ints + ", minItems: 5, maxItems: 8}"},
			check:   requireItemCount(t, 5, 8),
		},
		{
			name:    "maxProperties",
			entries: []string{"{type: object, maxProperties: 2}", "{type: object, minProperties: 1, maxProperties: 6}"},
			check:   requirePropertyCount(t, 1, 2),
		},
		{
			name: "maxProperties of declared properties",
			entries: []string{
				"{type: object, maxProperties: 2, properties: {a: {type: integer}, b: {type: integer}, c: {type: integer}, d: {type: integer}}}",
				"{type: object, minProperties: 1, maxProperties: 6, properties: {a: {type: integer}, b: {type: integer}, c: {type: integer}, d: {type: integer}}}",
			},
			check: requirePropertyCount(t, 1, 2),
		},
		{
			name:    "minProperties (control)",
			entries: []string{"{type: object, minProperties: 1, maxProperties: 8}", "{type: object, minProperties: 5, maxProperties: 8}"},
			check:   requirePropertyCount(t, 5, 8),
		},
		{
			name: "maxContains",
			entries: []string{
				"{type: array, " + ints + ", contains: {type: integer, minimum: 0}, minContains: 1, maxContains: 2, minItems: 1}",
				"{type: array, " + ints + ", contains: {type: integer, minimum: 0}, maxContains: 6, minItems: 1}",
			},
			// every item matches contains
			check: requireItemCount(t, 1, 2),
		},
		{
			name: "minContains (control)",
			entries: []string{
				"{type: array, " + ints + ", contains: {type: integer, minimum: 0}, minContains: 1, minItems: 4, maxItems: 8}",
				"{type: array, " + ints + ", contains: {type: integer, minimum: 0}, minContains: 3, minItems: 4, maxItems: 8}",
			},
			check: requireItemCount(t, 4, 8),
		},
	}

	requireAllOfCases(t, testcases)
}

// The enums of the entries of an allOf all apply: a value has to be in every one of them. An entry without an enum
// doesn't narrow the others.
func TestGenerator_AllOfEnum(t *testing.T) {
	testcases := []allOfCase{
		{
			name:    "values that both entries share",
			entries: []string{"{type: string, enum: [a, b, c]}", "{type: string, enum: [b, c, d]}"},
			values:  []string{`"b"`, `"c"`},
		},
		{
			name:    "values that three entries share",
			entries: []string{"{type: string, enum: [a, b, c]}", "{type: string, enum: [b, c, d]}", "{type: string, enum: [c, d, e]}"},
			values:  []string{`"c"`},
		},
		{
			name:    "entries without a type",
			entries: []string{"{enum: [a, b, c]}", "{enum: [b, c, d]}"},
			values:  []string{`"b"`, `"c"`},
		},
		{
			name:    "only one entry has an enum",
			entries: []string{"{type: string, enum: [a, b]}", "{type: string, minLength: 1}"},
			values:  []string{`"a"`, `"b"`},
		},
		{
			name:    "only one entry has an enum and the other has no type",
			entries: []string{"{enum: [a, b]}", "{minLength: 1}"},
			values:  []string{`"a"`, `"b"`},
		},
		{
			name:    "the same number as an integer and as a float",
			entries: []string{"{type: number, enum: [1, 2]}", "{type: number, enum: [1.0, 3]}"},
			values:  []string{`1`},
		},
		{
			name:    "the same number as an integer and as a float, without a type",
			entries: []string{"{enum: [1, 2]}", "{enum: [1.0, 3]}"},
			values:  []string{`1`},
		},
		{
			name:    "objects",
			entries: []string{"{enum: [{a: 1}, {b: 2}]}", "{enum: [{a: 1}, {c: 3}]}"},
			values:  []string{`{"a":1}`},
		},
		{
			name:    "arrays",
			entries: []string{"{enum: [[1, 2], [3]]}", "{enum: [[1, 2], [4]]}"},
			values:  []string{`[1,2]`},
		},
		{
			name:    "null",
			entries: []string{"{enum: [null, a]}", "{enum: [null, b]}"},
			values:  []string{`null`},
		},
		{
			name:    "objects, arrays, null and scalars together",
			entries: []string{"{enum: [{a: 1}, [1, 2], null, x, 3]}", "{enum: [{a: 1}, [1, 2], null, y]}"},
			values:  []string{`{"a":1}`, `[1,2]`, `null`},
		},
		{
			name:    "duplicates in an enum",
			entries: []string{"{type: string, enum: [a, a, b]}", "{type: string, enum: [a, b, b]}"},
			values:  []string{`"a"`, `"b"`},
		},
		{
			name: "a property that both entries declare",
			entries: []string{
				"{type: object, required: [s], properties: {s: {type: string, enum: [a, b, c]}}}",
				"{type: object, required: [s], properties: {s: {type: string, enum: [b, c, d]}}}",
			},
			check: func(t *testing.T, v any) {
				require.Contains(t, []any{"b", "c"}, v.(map[string]any)["s"])
			},
		},
		{
			name: "an optional property that both entries declare",
			entries: []string{
				"{type: object, properties: {s: {type: string, enum: [a, b, c]}}}",
				"{type: object, properties: {s: {type: string, enum: [b, c, d]}}}",
			},
			check: func(t *testing.T, v any) {
				if s, ok := v.(map[string]any)["s"]; ok {
					require.Contains(t, []any{"b", "c"}, s)
				}
			},
		},
		{
			name: "the items that both entries declare",
			entries: []string{
				"{type: array, minItems: 1, items: {type: string, enum: [a, b, c]}}",
				"{type: array, items: {type: string, enum: [b, c, d]}}",
			},
			check: func(t *testing.T, v any) {
				for _, item := range v.([]any) {
					require.Contains(t, []any{"b", "c"}, item)
				}
			},
		},
		{
			name:    "no value in common",
			entries: []string{"{type: string, enum: [a, b]}", "{type: string, enum: [c, d]}"},
			err:     "enum",
		},
		{
			name:    "no value in common, without a type",
			entries: []string{"{enum: [a, b]}", "{enum: [c, d]}"},
			err:     "enum",
		},
		{
			name:    "a number and a string with the same text have nothing in common",
			entries: []string{"{enum: [1]}", `{enum: ["1"]}`},
			err:     "enum",
		},
		{
			name:    "no value in common for the third entry",
			entries: []string{"{type: string, enum: [a, b]}", "{type: string, enum: [b, c]}", "{type: string, enum: [c, d]}"},
			err:     "enum",
		},
	}

	requireAllOfCases(t, testcases)
}

// A const in two entries has to be the same value, and an enum in another entry has to contain it.
func TestGenerator_AllOfConst(t *testing.T) {
	testcases := []allOfCase{
		{
			name:    "the same const twice (control)",
			entries: []string{"{const: a}", "{const: a}"},
			values:  []string{`"a"`},
		},
		{
			name:    "the same object twice (control)",
			entries: []string{"{const: {a: 1}}", "{const: {a: 1}}"},
			values:  []string{`{"a":1}`},
		},
		{
			name:    "a const and an entry that only has a type (control)",
			entries: []string{"{const: a}", "{type: string}"},
			values:  []string{`"a"`},
		},
		{
			name:    "different consts",
			entries: []string{"{const: a}", "{const: b}"},
			err:     "const",
		},
		{
			name:    "a const that the enum contains",
			entries: []string{"{const: a}", "{enum: [a, b]}"},
			values:  []string{`"a"`},
		},
		{
			name:    "an object that the enum contains",
			entries: []string{"{const: {a: 1}}", "{enum: [{a: 1}, {b: 1}]}"},
			values:  []string{`{"a":1}`},
		},
		{
			name:    "a const that the enum doesn't contain",
			entries: []string{"{const: a}", "{enum: [b, c]}"},
			err:     "const",
		},
		{
			name:    "a const of a property that both entries declare",
			entries: []string{"{type: object, required: [s], properties: {s: {const: a}}}", "{type: object, required: [s], properties: {s: {const: b}}}"},
			err:     "const",
		},
	}

	requireAllOfCases(t, testcases)
}

// Which bound is the tightest of the entries doesn't depend on how an entry writes it: as maximum, as a number in
// exclusiveMaximum or, in OpenAPI 3.0, as maximum with exclusiveMaximum true or false.
func TestGenerator_AllOfExclusiveMaximum(t *testing.T) {
	type bound struct {
		name  string
		write func(limit int) string
	}
	bounds := []bound{
		{"maximum", func(n int) string { return fmt.Sprintf("maximum: %d", n) }},
		{"exclusiveMaximum as number", func(n int) string { return fmt.Sprintf("exclusiveMaximum: %d", n) }},
		{"exclusiveMaximum true", func(n int) string { return fmt.Sprintf("maximum: %d, exclusiveMaximum: true", n) }},
		{"exclusiveMaximum false", func(n int) string { return fmt.Sprintf("maximum: %d, exclusiveMaximum: false", n) }},
	}

	var testcases []allOfCase
	for i, first := range bounds {
		for _, second := range bounds[i:] {
			for _, limits := range [][2]int{{3, 9}, {9, 3}, {5, 5}} {
				testcases = append(testcases, allOfCase{
					name: fmt.Sprintf("%s %d and %s %d", first.name, limits[0], second.name, limits[1]),
					entries: []string{
						"{type: integer, minimum: 0, " + first.write(limits[0]) + "}",
						"{type: integer, minimum: 0, " + second.write(limits[1]) + "}",
					},
				})
			}
		}
	}
	testcases = append(testcases,
		allOfCase{
			name:    "exclusiveMaximum as number and maximum, of type number",
			entries: []string{"{type: number, minimum: 0, exclusiveMaximum: 5}", "{type: number, minimum: 0, maximum: 3}"},
		},
		allOfCase{
			name:    "exclusiveMaximum true and an entry without a bound",
			entries: []string{"{type: integer, minimum: 0, maximum: 3, exclusiveMaximum: true}", "{type: integer, minimum: 0}"},
		},
	)

	requireAllOfCases(t, testcases)
}

// Like exclusiveMaximum, for the lower bound.
func TestGenerator_AllOfExclusiveMinimum(t *testing.T) {
	type bound struct {
		name  string
		write func(limit int) string
	}
	bounds := []bound{
		{"minimum", func(n int) string { return fmt.Sprintf("minimum: %d", n) }},
		{"exclusiveMinimum as number", func(n int) string { return fmt.Sprintf("exclusiveMinimum: %d", n) }},
		{"exclusiveMinimum true", func(n int) string { return fmt.Sprintf("minimum: %d, exclusiveMinimum: true", n) }},
		{"exclusiveMinimum false", func(n int) string { return fmt.Sprintf("minimum: %d, exclusiveMinimum: false", n) }},
	}

	var testcases []allOfCase
	for i, first := range bounds {
		for _, second := range bounds[i:] {
			for _, limits := range [][2]int{{12, 18}, {18, 12}, {15, 15}} {
				testcases = append(testcases, allOfCase{
					name: fmt.Sprintf("%s %d and %s %d", first.name, limits[0], second.name, limits[1]),
					entries: []string{
						"{type: integer, maximum: 25, " + first.write(limits[0]) + "}",
						"{type: integer, maximum: 25, " + second.write(limits[1]) + "}",
					},
				})
			}
		}
	}
	testcases = append(testcases,
		allOfCase{
			name:    "exclusiveMinimum as number and minimum, of type number",
			entries: []string{"{type: number, maximum: 25, exclusiveMinimum: 15}", "{type: number, maximum: 25, minimum: 17}"},
		},
		allOfCase{
			name:    "exclusiveMinimum true and an entry without a bound",
			entries: []string{"{type: integer, maximum: 25, minimum: 20, exclusiveMinimum: true}", "{type: integer, maximum: 25}"},
		},
	)

	requireAllOfCases(t, testcases)
}

// The prefixItems of two entries apply by position: item 0 has to satisfy the schema at 0 of every entry, and so on.
// An entry with a longer list adds the positions the other entry doesn't know.
func TestGenerator_AllOfPrefixItems(t *testing.T) {
	const two = "minItems: 2, maxItems: 2"
	testcases := []allOfCase{
		{
			name: "the same position in both entries",
			entries: []string{
				"{type: array, prefixItems: [{type: integer, minimum: 10}], " + two + "}",
				"{type: array, prefixItems: [{type: integer, maximum: 20}, {type: string}], " + two + "}",
			},
			check: func(t *testing.T, v any) {
				requireItemCount(t, 2, 2)(t, v)
				require.GreaterOrEqual(t, numberOf(t, v.([]any)[0]), 10.0)
			},
		},
		{
			name: "every position",
			entries: []string{
				"{type: array, prefixItems: [{type: integer, minimum: 10}, {type: string}], " + two + "}",
				"{type: array, prefixItems: [{type: integer, maximum: 20}, {type: string, maxLength: 3}], " + two + "}",
			},
			check: func(t *testing.T, v any) {
				requireItemCount(t, 2, 2)(t, v)
				requireStringLength(t, 0, 3)(t, v.([]any)[1])
			},
		},
		{
			name: "the second entry has more positions",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}], minItems: 1}",
				"{type: array, prefixItems: [{type: integer, minimum: 3}, {type: string}], " + two + "}",
			},
			check: requireItemCount(t, 2, 2),
		},
		{
			name: "the same list in both entries",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}, {type: string}], " + two + "}",
				"{type: array, prefixItems: [{type: integer}, {type: string}], " + two + "}",
			},
			// the list is not twice as long
			check: requireItemCount(t, 2, 2),
		},
		{
			name: "only one entry has prefixItems (control)",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}, {type: string}], " + two + "}",
				"{type: array, minItems: 1}",
			},
			check: requireItemCount(t, 2, 2),
		},
		{
			name: "items of the other entry applies to the positions too",
			entries: []string{
				"{type: array, items: {type: integer, maximum: 10}}",
				"{type: array, prefixItems: [{type: integer, minimum: 5}], minItems: 1, maxItems: 3}",
			},
			check: func(t *testing.T, v any) {
				first := numberOf(t, v.([]any)[0])
				require.GreaterOrEqual(t, first, 5.0)
				require.LessOrEqual(t, first, 10.0)
			},
		},
		{
			name: "items of the other entry has another type",
			entries: []string{
				"{type: array, items: {type: integer}}",
				"{type: array, prefixItems: [{type: string}], minItems: 1}",
			},
			err: "no shared types found",
		},
		{
			name: "a closed tuple of one next to a list of two",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}], items: false}",
				"{type: array, prefixItems: [{type: integer, minimum: 3}, {type: string}]}",
			},
			// there is no second position
			check: func(t *testing.T, v any) {
				requireItemCount(t, 1, 1)(t, v)
				require.GreaterOrEqual(t, numberOf(t, v.([]any)[0]), 3.0)
			},
		},
		{
			name: "two closed tuples",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}, {type: string}], items: false}",
				"{type: array, prefixItems: [{type: integer, minimum: 3}], items: false}",
			},
			check: requireItemCount(t, 1, 1),
		},
		{
			name: "a closed list and a tuple",
			entries: []string{
				"{type: array, items: false}",
				"{type: array, prefixItems: [{type: integer}]}",
			},
			check: requireItemCount(t, 0, 0),
		},
		{
			name: "a closed tuple and items",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}], items: false}",
				"{type: array, items: {type: integer, maximum: 9}}",
			},
			check: func(t *testing.T, v any) {
				requireItemCount(t, 0, 1)(t, v)
			},
		},
		{
			name: "a position that is false",
			entries: []string{
				"{type: array, prefixItems: [{type: integer}, false]}",
				"{type: array, prefixItems: [{type: integer}, {type: string}], items: {type: integer}}",
			},
			check: requireItemCount(t, 0, 1),
		},
		{
			name: "a closed tuple in a base that two entries share",
			definitions: "    Base: {type: array, prefixItems: [{type: integer}], items: false}\n" +
				"    One: {allOf: [{$ref: '#/not/properties/Base'}, {type: array, prefixItems: [{type: integer, minimum: 3}]}]}\n" +
				"    Two: {allOf: [{$ref: '#/not/properties/Base'}, {type: array, prefixItems: [{type: integer, maximum: 9}, {type: string}]}]}\n" +
				"    A: {allOf: [{$ref: '#/not/properties/One'}, {$ref: '#/not/properties/Two'}]}\n",
			check: func(t *testing.T, v any) {
				requireItemCount(t, 1, 1)(t, v)
				first := numberOf(t, v.([]any)[0])
				require.GreaterOrEqual(t, first, 3.0)
				require.LessOrEqual(t, first, 9.0)
			},
		},
		{
			name: "a base that two entries share",
			definitions: "    Base: {type: array, prefixItems: [{type: integer, minimum: 0}, {type: string}], minItems: 2, maxItems: 2}\n" +
				"    One: {allOf: [{$ref: '#/not/properties/Base'}, {type: array, prefixItems: [{type: integer, maximum: 9}]}]}\n" +
				"    Two: {allOf: [{$ref: '#/not/properties/Base'}, {type: array, prefixItems: [{type: integer, maximum: 5}, {type: string, maxLength: 3}]}]}\n" +
				"    A: {allOf: [{$ref: '#/not/properties/One'}, {$ref: '#/not/properties/Two'}]}\n",
			check: func(t *testing.T, v any) {
				requireItemCount(t, 2, 2)(t, v)
				require.LessOrEqual(t, numberOf(t, v.([]any)[0]), 5.0)
				requireStringLength(t, 0, 3)(t, v.([]any)[1])
			},
		},
	}

	requireAllOfCases(t, testcases)
}

// Generating a value doesn't change the entries of the allOf, however often it is done with the same schema.
func TestGenerator_AllOfLimitsDoNotChangeTheSchema(t *testing.T) {
	testcases := []struct {
		name    string
		entries []string
	}{
		{name: "enum", entries: []string{"{type: string, enum: [a, b, c]}", "{type: string, enum: [b, c, d]}"}},
		{name: "const", entries: []string{"{const: a}", "{enum: [a, b]}"}},
		{name: "limits", entries: []string{"{type: string, maxLength: 3}", "{type: string, minLength: 2, maxLength: 5}"}},
		{name: "exclusive bounds", entries: []string{"{type: integer, minimum: 0, exclusiveMaximum: 9}", "{type: integer, minimum: 0, maximum: 5, exclusiveMaximum: true}"}},
		{name: "prefixItems", entries: []string{"{type: array, prefixItems: [{type: integer}], minItems: 2}", "{type: array, prefixItems: [{type: integer, minimum: 3}, {type: string}], maxItems: 2}"}},
		{name: "properties", entries: []string{"{type: object, properties: {s: {type: string, enum: [a, b]}}}", "{type: object, properties: {s: {type: string, enum: [b, c]}}}"}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parseSchemas(t, "    A: {allOf: ["+strings.Join(tc.entries, ", ")+"]}\n", "A")
			before, err := json.Marshal(s)
			require.NoError(t, err)

			for seed := int64(1); seed <= 20; seed++ {
				gofakeit.Seed(seed)
				generator.Seed(seed)
				_, err = generator.New(&generator.Request{Schema: s})
				require.NoError(t, err)
			}

			after, err := json.Marshal(s)
			require.NoError(t, err)
			require.JSONEq(t, string(before), string(after))
		})
	}
}

// A boolean exclusiveMaximum (OpenAPI 3.0) belongs to the maximum of its own schema. Without one it has no effect, and
// it must not make the maximum of the other entry exclusive. A parsed schema can't be like this, so it is built here.
func TestGenerator_AllOfBooleanExclusiveWithoutItsLimit(t *testing.T) {
	five := 5.0
	zero := 0.0
	flag := schema.NewUnionTypeB[float64, bool](true)
	t.Run("maximum", func(t *testing.T) {
		withFlag := &schema.Schema{Type: schema.Types{"integer"}, Minimum: &zero, ExclusiveMaximum: flag}
		withMaximum := &schema.Schema{Type: schema.Types{"integer"}, Minimum: &zero, Maximum: &five}
		requireReaches(t, 5, withFlag, withMaximum)
	})
	t.Run("minimum", func(t *testing.T) {
		five := 5.0
		ten := 10.0
		withFlag := &schema.Schema{Type: schema.Types{"integer"}, Maximum: &ten, ExclusiveMinimum: flag}
		withMinimum := &schema.Schema{Type: schema.Types{"integer"}, Maximum: &ten, Minimum: &five}
		requireReaches(t, 5, withFlag, withMinimum)
	})
}

// requireReaches generates values for the entries in both orders and expects the value, a limit of one entry, among them.
func requireReaches(t *testing.T, limit int64, first, second *schema.Schema) {
	t.Helper()
	for _, entries := range [][]*schema.Schema{{first, second}, {second, first}} {
		reached := false
		for seed := int64(1); seed <= 200; seed++ {
			gofakeit.Seed(seed)
			generator.Seed(seed)
			v, err := generator.New(&generator.Request{Schema: &schema.Schema{AllOf: entries}})
			require.NoError(t, err)
			reached = reached || numberOf(t, v) == float64(limit)
		}
		require.True(t, reached, "%v is never generated", limit)
	}
}

// The items of one entry apply to the positions of the other. If the items or a position lead back to the schema itself,
// merging them ends. Each case runs in a process of its own, a schema that runs away takes memory fast.
func TestGenerator_AllOfPrefixItems_Circle(t *testing.T) {
	const node = "{$ref: '#/not/properties/Node'}"
	testcases := []struct {
		name        string
		definitions string
	}{
		{
			name: "the items lead back to the schema",
			definitions: "    Node: {type: array, items: " + node + ", prefixItems: [{type: integer}]}\n" +
				"    A: {allOf: [" + node + ", {type: array, prefixItems: [{type: integer, minimum: 1}, {description: x}]}]}\n",
		},
		{
			name: "a position leads back to the schema",
			definitions: "    Node: {type: array, prefixItems: [" + node + "], items: {type: integer}}\n" +
				"    A: {allOf: [" + node + ", {type: array, items: " + node + "}]}\n",
		},
		{
			name: "the items of both entries lead back to the schema",
			definitions: "    Node: {type: array, items: " + node + "}\n" +
				"    A: {allOf: [" + node + ", {type: array, items: " + node + ", prefixItems: [{type: integer}]}]}\n",
		},
		{
			name: "positions of both entries lead back to the schema",
			definitions: "    Node: {type: array, prefixItems: [" + node + ", " + node + "]}\n" +
				"    A: {allOf: [" + node + ", {type: array, prefixItems: [" + node + "]}]}\n",
		},
		{
			name: "a closed tuple with a position that leads back",
			definitions: "    Node: {type: array, prefixItems: [" + node + "], items: false}\n" +
				"    A: {allOf: [" + node + ", {type: array, prefixItems: [" + node + ", {type: integer}]}]}\n",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseSchemas(t, tc.definitions, "A")
			gofakeit.Seed(1234567)
			generator.Seed(1234567)

			// a value or an error, both end
			dynamictest.RequireEnds(t, func() {
				_, _ = generator.New(&generator.Request{Schema: s})
			})
		})
	}
}

// A number that is only close isn't taken for the same.
func TestGenerator_AllOfNumbersAtTheEdge(t *testing.T) {
	large := []allOfCase{
		{
			name:    "an integer above 2^53 is not the float next to it",
			entries: []string{"{enum: [9007199254740993]}", "{enum: [9007199254740992, 9007199254740993]}"},
			values:  []string{`9007199254740993`},
		},
		{
			name:    "an integer above 2^53 and a float that rounds to its neighbor",
			entries: []string{"{enum: [9007199254740993]}", "{enum: [9007199254740992.0]}"},
			err:     "enum",
		},
		{
			name:    "1e16 and the integer written out",
			entries: []string{"{enum: [1e16]}", "{enum: [10000000000000000]}"},
			values:  []string{`10000000000000000`},
		},
		{
			name:    "const 1e16 and the integer in the enum",
			entries: []string{"{const: 1e16}", "{enum: [10000000000000000, 1]}"},
			values:  []string{`10000000000000000`},
		},
		{
			name:    "const above 2^53 and the float next to it",
			entries: []string{"{const: 9007199254740993}", "{enum: [9007199254740992.0]}"},
			err:     "const",
		},
	}
	requireAllOfCases(t, large)
}
