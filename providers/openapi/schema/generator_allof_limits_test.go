package schema_test

import (
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/generator"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// The entries of an allOf all apply, so a mock developer who splits a schema into entries with their own limits gets
// responses that satisfy every entry. The value is checked as a response is checked: Mokapi validates it against the
// schema before it sends it, and answers with 500 if it isn't valid.
func TestGenerator_AllOfEntriesWithLimits(t *testing.T) {
	testcases := []struct {
		name    string
		entries []string
		// check is what the entries say together
		check func(t *testing.T, v any)
		// err is part of the error for entries that no value satisfies
		err string
	}{
		{
			name:    "maxLength",
			entries: []string{"{type: string, maxLength: 3}", "{type: string, minLength: 2, maxLength: 5}"},
			check: func(t *testing.T, v any) {
				require.LessOrEqual(t, utf8.RuneCountInString(v.(string)), 3)
			},
		},
		{
			name:    "maxItems",
			entries: []string{"{type: array, items: {type: integer}, maxItems: 2}", "{type: array, items: {type: integer}, minItems: 1, maxItems: 6}"},
			check: func(t *testing.T, v any) {
				require.LessOrEqual(t, len(v.([]any)), 2)
			},
		},
		{
			name:    "maxProperties",
			entries: []string{"{type: object, maxProperties: 2}", "{type: object, minProperties: 1, maxProperties: 6}"},
			check: func(t *testing.T, v any) {
				require.LessOrEqual(t, len(v.(map[string]any)), 2)
			},
		},
		{
			name:    "enum",
			entries: []string{"{type: string, enum: [a, b, c]}", "{type: string, enum: [b, c, d]}"},
			check: func(t *testing.T, v any) {
				require.Contains(t, []any{"b", "c"}, v)
			},
		},
		{
			name:    "enum without a value in common",
			entries: []string{"{type: string, enum: [a, b]}", "{type: string, enum: [c, d]}"},
			err:     "enum",
		},
		{
			name:    "exclusiveMaximum as boolean (OpenAPI 3.0) and as number",
			entries: []string{"{type: integer, minimum: 0, maximum: 5, exclusiveMaximum: true}", "{type: integer, minimum: 0, exclusiveMaximum: 10}"},
		},
		{
			name:    "exclusiveMinimum as number and as boolean (OpenAPI 3.0)",
			entries: []string{"{type: integer, maximum: 25, exclusiveMinimum: 12}", "{type: integer, maximum: 25, minimum: 18, exclusiveMinimum: true}"},
		},
		{
			name: "prefixItems",
			entries: []string{
				"{type: array, prefixItems: [{type: integer, minimum: 10}], minItems: 2, maxItems: 2}",
				"{type: array, prefixItems: [{type: integer, maximum: 20}, {type: string}], minItems: 2, maxItems: 2}",
			},
			check: func(t *testing.T, v any) {
				require.Len(t, v, 2)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			reversed := slices.Clone(tc.entries)
			slices.Reverse(reversed)
			orders := []struct {
				name    string
				entries []string
			}{{"entries in order", tc.entries}, {"entries reversed", reversed}}
			for _, order := range orders {
				t.Run(order.name, func(t *testing.T) {
					definitions := "    Root: {allOf: [" + strings.Join(order.entries, ", ") + "]}\n"
					s := parseDocument(t, circleDocument(definitions, "Root")).Sub

					for seed := int64(1); seed <= 30; seed++ {
						gofakeit.Seed(seed)
						generator.Seed(seed)

						v, err := schema.CreateValue(s)

						if tc.err != "" {
							require.Error(t, err, "no value is valid, but the generator gave %v", v)
							require.ErrorContains(t, err, tc.err)
							continue
						}
						require.NoError(t, err)
						_, err = s.Marshal(v, media.ParseContentType("application/json"))
						require.NoError(t, err, "seed %v: value %v", seed, v)
						if tc.check != nil {
							tc.check(t, v)
						}
					}
				})
			}
		})
	}
}
