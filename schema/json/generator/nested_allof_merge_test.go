package generator_test

import (
	"mokapi/schema/json/generator"
	"mokapi/schema/json/parser"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// Two entries of an allOf can declare the same property, and one of them (or both) can have an allOf for it. The value
// of the property has what both say, whatever else the two schemas have: a type, a description, null or
// additionalProperties.
func TestGenerator_AllOfInAnEntryOfAllOf_SameProperty(t *testing.T) {
	const name = "{type: object, required: [name], properties: {name: {type: string}}}"
	const email = "{type: object, required: [email], properties: {email: {type: string}}}"
	const idEntity = "{$ref: '#/not/properties/Entity'}"

	// owner is declared by both entries of Order
	order := func(first, second string) string {
		return entity + "    Order: {allOf: [{type: object, required: [owner], properties: {owner: " + first + "}}, {type: object, properties: {owner: " + second + "}}]}\n"
	}

	testcases := []struct {
		name        string
		definitions string
		required    []string
		err         string
	}{
		{
			name:        "both have type object",
			definitions: order("{type: object, allOf: ["+idEntity+", "+name+"]}", "{type: object, allOf: ["+idEntity+", "+email+"]}"),
			required:    []string{"owner.id", "owner.name", "owner.email"},
		},
		{
			name:        "both have a description",
			definitions: order("{description: a, allOf: ["+idEntity+", "+name+"]}", "{description: b, allOf: ["+idEntity+", "+email+"]}"),
			required:    []string{"owner.id", "owner.name", "owner.email"},
		},
		{
			name:        "one has an allOf and the other doesn't",
			definitions: order("{allOf: ["+idEntity+", "+name+"]}", email),
			required:    []string{"owner.id", "owner.name", "owner.email"},
		},
		{
			name:        "only the first can be null",
			definitions: order("{type: [object, 'null'], allOf: ["+idEntity+", "+name+"]}", "{type: object, allOf: ["+idEntity+", "+email+"]}"),
			required:    []string{"owner.id", "owner.name", "owner.email"},
		},
		{
			name:        "both can be null",
			definitions: order("{type: [object, 'null'], allOf: ["+idEntity+", "+name+"]}", "{type: [object, 'null'], allOf: ["+idEntity+", "+email+"]}"),
		},
		{
			name:        "types that don't match",
			definitions: order("{type: string, allOf: ["+idEntity+"]}", "{type: object, allOf: ["+idEntity+", "+email+"]}"),
			err:         "no shared types found",
		},
		{
			name: "additionalProperties false declares the properties of the other side",
			definitions: order("{allOf: ["+idEntity+", "+name+"]}",
				"{type: object, additionalProperties: false, properties: {id: {type: integer}, name: {type: string}}}"),
			required: []string{"owner.id", "owner.name"},
		},
		{
			name: "additionalProperties false doesn't declare the properties of the other side",
			definitions: order("{allOf: ["+idEntity+", "+name+"]}",
				"{type: object, additionalProperties: false, properties: {id: {type: integer}}, allOf: ["+email+"]}"),
			err: "validation error",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for seed := int64(1); seed <= 20; seed++ {
				s := parseSchemas(t, tc.definitions, "Order")
				gofakeit.Seed(seed)
				generator.Seed(seed)

				v, err := generator.New(&generator.Request{Schema: s})

				if tc.err != "" {
					require.ErrorContains(t, err, tc.err)
					continue
				}
				require.NoError(t, err)
				// a property that can be null is null now and then
				if owner := v.(map[string]any)["owner"]; owner != nil {
					requirePaths(t, v, tc.required)
				}
				_, err = (&parser.Parser{}).ParseWith(v, s)
				require.NoError(t, err, "value %v is not valid for the schema", v)
			}
		})
	}
}
