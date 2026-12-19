package generator

import (
	"encoding/json"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func jsonString(opts ...schematest.SchemaOptions) *schema.Schema {
	opts = append([]schematest.SchemaOptions{
		schematest.WithContentMediaType("application/json"),
	}, opts...)
	return schematest.New("string", opts...)
}

func idObject() *schema.Schema {
	return schematest.New("object",
		schematest.WithProperty("id", schematest.New("integer")),
		schematest.WithProperty("name", schematest.New("string")),
		schematest.WithRequired("id", "name"),
	)
}

func TestContentSchema(t *testing.T) {
	t.Run("generates JSON of contentSchema in schema property order", func(t *testing.T) {
		Seed(1234567)

		v, err := New(&Request{Schema: jsonString(schematest.WithContentSchema(idObject()))})

		require.NoError(t, err)
		s, ok := v.(string)
		require.True(t, ok, "expected string, got %T", v)
		require.True(t, strings.HasPrefix(s, `{"id":`), s)
		require.Contains(t, s, `,"name":"`)
		require.True(t, json.Valid([]byte(s)), s)
	})

	t.Run("media types", func(t *testing.T) {
		for _, mt := range []string{
			"application/json; charset=utf-8",
			"application/vnd.api+json",
			"text/json",
		} {
			t.Run(mt, func(t *testing.T) {
				v, err := New(&Request{Schema: schematest.New("string",
					schematest.WithContentMediaType(mt),
					schematest.WithContentSchema(idObject()),
				)})

				require.NoError(t, err)
				require.True(t, strings.HasPrefix(v.(string), `{"id":`), v)
			})
		}
	})

	t.Run("contentSchema is not an object", func(t *testing.T) {
		v, err := New(&Request{Schema: jsonString(schematest.WithContentSchema(
			schematest.New("integer", schematest.WithMinimum(5), schematest.WithMaximum(5))))})

		require.NoError(t, err)
		require.Equal(t, "5", v)
	})

	t.Run("wins over property name and format", func(t *testing.T) {
		cases := map[string]*schema.Schema{
			"email": jsonString(schematest.WithContentSchema(idObject())),
			"data":  jsonString(schematest.WithContentSchema(idObject())),
		}
		for name, s := range cases {
			t.Run("property "+name, func(t *testing.T) {
				v, err := New(&Request{Schema: schematest.New("object",
					schematest.WithProperty(name, s),
					schematest.WithRequired(name),
				)})

				require.NoError(t, err)
				require.True(t, strings.HasPrefix(v.(map[string]any)[name].(string), `{"id":`), v)
			})
		}

		t.Run("path email", func(t *testing.T) {
			v, err := New(NewRequest([]string{"email"}, jsonString(schematest.WithContentSchema(idObject())), nil))

			require.NoError(t, err)
			require.True(t, strings.HasPrefix(v.(string), `{"id":`), v)
		})

		t.Run("format that is not asserted", func(t *testing.T) {
			v, err := New(&Request{Schema: jsonString(
				schematest.WithFormat("json-pointer"),
				schematest.WithContentSchema(idObject()),
			)})

			require.NoError(t, err)
			require.True(t, strings.HasPrefix(v.(string), `{"id":`), v)
		})

		t.Run("format email is asserted", func(t *testing.T) {
			s := jsonString(schematest.WithFormat("email"), schematest.WithContentSchema(idObject()))

			_, err := New(&Request{Schema: s})
			require.EqualError(t, err, "generated JSON for contentSchema does not satisfy format email")

			_, err = New(&Request{Schema: schematest.New("object",
				schematest.WithProperty("contact", s),
				schematest.WithRequired("contact"),
			)})
			require.ErrorContains(t, err, "format email")
		})
	})

	t.Run("const, enum and examples win", func(t *testing.T) {
		cs := schematest.WithContentSchema(idObject())

		v, err := New(&Request{Schema: jsonString(schematest.WithConst(`{"id":1}`), cs)})
		require.NoError(t, err)
		require.Equal(t, `{"id":1}`, v)

		v, err = New(&Request{Schema: jsonString(schematest.WithEnumValues(`{"id":2}`), cs)})
		require.NoError(t, err)
		require.Equal(t, `{"id":2}`, v)

		v, err = New(&Request{Schema: jsonString(schematest.WithExamples(`{"id":3}`), cs)})
		require.NoError(t, err)
		require.Equal(t, `{"id":3}`, v)

		v, err = New(NewRequest([]string{"data"}, jsonString(schematest.WithExamples(`{"id":4}`), cs), nil))
		require.NoError(t, err)
		require.Equal(t, `{"id":4}`, v)
	})

	t.Run("unchanged without contentSchema, with another media type or with contentEncoding", func(t *testing.T) {
		cases := map[string]*schema.Schema{
			"no contentSchema": jsonString(),
			"other media type": schematest.New("string",
				schematest.WithContentMediaType("application/xml"),
				schematest.WithContentSchema(idObject())),
			"no media type": schematest.New("string", schematest.WithContentSchema(idObject())),
			"base64": jsonString(
				schematest.WithContentEncoding("base64"),
				schematest.WithContentSchema(idObject())),
		}
		for name, s := range cases {
			t.Run(name, func(t *testing.T) {
				v, err := New(&Request{Schema: s})

				require.NoError(t, err)
				require.IsType(t, "", v)
				require.False(t, strings.HasPrefix(v.(string), `{"id":`), v)
			})
		}
	})

	t.Run("not a string type", func(t *testing.T) {
		v, err := New(&Request{Schema: schematest.New("integer",
			schematest.WithContentMediaType("application/json"),
			schematest.WithContentSchema(idObject()))})

		require.NoError(t, err)
		require.IsType(t, int64(0), v)
	})

	t.Run("same seed gives same output", func(t *testing.T) {
		s := jsonString(schematest.WithContentSchema(idObject()))

		Seed(42)
		v1, err := New(&Request{Schema: s})
		require.NoError(t, err)
		Seed(42)
		v2, err := New(&Request{Schema: s})
		require.NoError(t, err)

		require.Equal(t, v1, v2)
	})

	t.Run("shares the request context like a nested object", func(t *testing.T) {
		person := schematest.New("object",
			schematest.WithProperty("firstName", schematest.New("string")),
			schematest.WithRequired("firstName"),
		)

		v, err := New(NewRequest(nil, schematest.New("object",
			schematest.WithProperty("payload", jsonString(schematest.WithContentSchema(person))),
			schematest.WithRequired("payload"),
		), map[string]any{"firstName": "Gandalf"}))

		require.NoError(t, err)
		require.Equal(t, `{"firstName":"Gandalf"}`, v.(map[string]any)["payload"])
	})

	t.Run("reference back to the parent does not hang", func(t *testing.T) {
		parent := schematest.New("object", schematest.WithRequired("data"))
		parent.Properties = &schema.Schemas{}
		child := jsonString(schematest.WithContentSchema(parent))
		parent.Properties.Set("data", child)

		done := make(chan struct{})
		go func() {
			defer close(done)
			_, err := New(&Request{Schema: parent})
			var guard *RecursionGuard
			require.ErrorAs(t, err, &guard)
		}()
		<-done
	})

	t.Run("Explain shows the source", func(t *testing.T) {
		result, err := Explain(NewRequest(nil, schematest.New("object",
			schematest.WithProperty("data", jsonString(schematest.WithContentSchema(idObject()))),
			schematest.WithRequired("data"),
		), nil))

		require.NoError(t, err)
		require.Len(t, result.Matches, 1)
		m := result.Matches[0]
		require.Equal(t, "data", m.PropertyPath)
		require.Equal(t, SourceContentSchema, m.Source)
		require.Equal(t, NoNode, m.Node)
		require.Equal(t, result.Value.(map[string]any)["data"], m.Value)
	})
}

func TestContentSchema_StringKeywords(t *testing.T) {
	t.Run("maxLength that small JSON can satisfy", func(t *testing.T) {
		// the name varies in length, so some attempts are too long
		content := schematest.New("object",
			schematest.WithProperty("name", schematest.New("string")),
			schematest.WithRequired("name"),
		)
		Seed(1234567)

		v, err := New(&Request{Schema: jsonString(
			schematest.WithMaxLength(20),
			schematest.WithContentSchema(content),
		)})

		require.NoError(t, err)
		require.LessOrEqual(t, len(v.(string)), 20)
	})

	t.Run("pattern applies to the JSON string", func(t *testing.T) {
		v, err := New(&Request{Schema: jsonString(
			schematest.WithPattern(`^\{"id":`),
			schematest.WithContentSchema(idObject()),
		)})

		require.NoError(t, err)
		require.True(t, strings.HasPrefix(v.(string), `{"id":`))
	})

	t.Run("unsatisfiable maxLength names the keyword", func(t *testing.T) {
		v, err := New(&Request{Schema: jsonString(
			schematest.WithMaxLength(5),
			schematest.WithContentSchema(idObject()),
		)})

		require.Nil(t, v)
		require.EqualError(t, err, "generated JSON for contentSchema does not satisfy maxLength 5")
	})

	t.Run("unsatisfiable minLength names the keyword", func(t *testing.T) {
		_, err := New(&Request{Schema: jsonString(
			schematest.WithMinLength(500),
			schematest.WithContentSchema(schematest.New("integer", schematest.WithMinimum(1), schematest.WithMaximum(9))),
		)})

		require.EqualError(t, err, "generated JSON for contentSchema does not satisfy minLength 500")
	})

	t.Run("unsatisfiable pattern names the keyword", func(t *testing.T) {
		_, err := New(&Request{Schema: jsonString(
			schematest.WithPattern(`^x$`),
			schematest.WithContentSchema(idObject()),
		)})

		require.EqualError(t, err, "generated JSON for contentSchema does not satisfy pattern ^x$")
	})
}

func TestContentSchema_EncodingError(t *testing.T) {
	// a const the schema itself rejects, the generated value can't be encoded
	invalid := schematest.New("integer", schematest.WithConst("not a number"))

	v, err := New(&Request{Schema: jsonString(schematest.WithContentSchema(invalid))})

	require.Nil(t, v)
	require.Error(t, err)
	require.EqualError(t, err, "reached attempt limit (10) caused by: Validation error count 2:\n"+
		"\t- #/const: const value does not match schema\n"+
		"\t\t- #/const/type: invalid type, expected integer but got string")
}

func TestContentSchema_UnsatisfiableContent(t *testing.T) {
	// the limit belongs to contentSchema, the outer string has none
	content := schematest.New("string", schematest.WithEnumValues("abcdef"), schematest.WithMaxLength(2))

	v, err := New(&Request{Schema: jsonString(schematest.WithContentSchema(content))})

	require.Nil(t, v)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "generated JSON for contentSchema does not satisfy")
}
