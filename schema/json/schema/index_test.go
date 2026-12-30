package schema_test

import (
	"fmt"
	"github.com/stretchr/testify/require"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"
)

func TestNewIndexData(t *testing.T) {
	idx := schema.NewIndexData(nil)
	require.Nil(t, idx)

	s := &schema.Schema{
		Title:       "foo",
		Description: "bar",
	}

	idx = schema.NewIndexData(s)
	require.Equal(t, "foo", idx.Title)
	require.Equal(t, "bar", idx.Description)
	require.Len(t, idx.Children, 0)

	s = schematest.New("", schematest.WithProperty("foo", &schema.Schema{
		Title:       "foo",
		Description: "bar",
	}))
	idx = schema.NewIndexData(s)
	require.Equal(t, "foo", idx.Children["foo"].Title)
	require.Equal(t, "bar", idx.Children["foo"].Description)
	require.Len(t, idx.Children["foo"].Children, 0)
}

func TestNewIndexData_SelfReference(t *testing.T) {
	// a schema that is already on the current path is indexed as a leaf
	node := schematest.New("object", func(s *schema.Schema) { s.Title = "Node" })
	node.Properties = &schema.Schemas{}
	node.Properties.Set("name", &schema.Schema{Title: "name"})
	node.Properties.Set("parent", node)

	idx := schema.NewIndexData(node)

	require.Equal(t, "Node", idx.Title)
	require.Equal(t, "name", idx.Children["name"].Title)
	parent := idx.Children["parent"]
	require.NotNil(t, parent)
	require.Equal(t, "Node", parent.Title)
	require.Len(t, parent.Children, 0, "cycle is cut: schema on the current path has no children")
}

func TestNewIndexData_IndirectCycle(t *testing.T) {
	a := &schema.Schema{Title: "A", Properties: &schema.Schemas{}}
	b := &schema.Schema{Title: "B", Properties: &schema.Schemas{}}
	a.Properties.Set("b", b)
	b.Properties.Set("a", a)

	idx := schema.NewIndexData(a)

	require.Equal(t, "B", idx.Children["b"].Title)
	require.Equal(t, "A", idx.Children["b"].Children["a"].Title)
	require.Len(t, idx.Children["b"].Children["a"].Children, 0)
}

func TestNewIndexData_SharedSchemaInSiblingBranches(t *testing.T) {
	// reuse without a cycle must still be fully indexed
	address := schematest.New("object", schematest.WithProperty("street", &schema.Schema{Title: "street"}))
	person := schematest.New("object",
		schematest.WithProperty("home", address),
		schematest.WithProperty("work", address),
	)

	idx := schema.NewIndexData(person)

	require.Equal(t, "street", idx.Children["home"].Children["street"].Title)
	require.Equal(t, "street", idx.Children["work"].Children["street"].Title)
}

func TestNewIndexData_NilProperty(t *testing.T) {
	s := &schema.Schema{Properties: &schema.Schemas{}}
	s.Properties.Set("foo", nil)

	idx := schema.NewIndexData(s)

	require.Nil(t, idx.Children["foo"])
}

func TestNewIndexData_DeepChainIsNotTruncated(t *testing.T) {
	leaf := &schema.Schema{Title: "leaf"}
	mid := &schema.Schema{Title: "mid", Properties: &schema.Schemas{}}
	mid.Properties.Set("leaf", leaf)
	root := &schema.Schema{Title: "root", Properties: &schema.Schemas{}}
	root.Properties.Set("mid", mid)

	idx := schema.NewIndexData(root)

	require.Equal(t, "leaf", idx.Children["mid"].Children["leaf"].Title)
}

// parseRing returns the first schema of a parsed ring of size schemas, each one has two links to others.
func parseRing(t *testing.T, size int) *schema.Schema {
	t.Helper()
	doc := "not:\n  properties:\n"
	for i := 0; i < size; i++ {
		doc += fmt.Sprintf("    S%[1]d: {type: object, properties: {id: {type: string}, l1: {$ref: '#/not/properties/S%[2]d'}, l2: {$ref: '#/not/properties/S%[3]d'}}}\n", i, (i+1)%size, (i+2)%size)
	}
	return parse(t, doc+"$ref: '#/not/properties/S0'\n").Sub
}

// paths returns the property paths of the index.
func indexPaths(d *schema.IndexData, prefix string, result map[string]bool) map[string]bool {
	for name, c := range d.Children {
		result[prefix+"/"+name] = true
		indexPaths(c, prefix+"/"+name, result)
	}
	return result
}

func TestNewIndexData_ParsedRingEnds(t *testing.T) {
	dynamictest.RequireEnds(t, func() {
		idx := schema.NewIndexData(parseRing(t, 26))

		require.Contains(t, idx.Children, "l1")
		require.Contains(t, idx.Children["l1"].Children, "l2")
	})
}

func TestNewIndexData_ParsedPetAndOwner(t *testing.T) {
	pet := parse(t, `
not:
  properties:
    Pet: {type: object, properties: {name: {type: string}, owner: {$ref: '#/not/properties/Owner'}}}
    Owner: {type: object, properties: {name: {type: string}, pet: {$ref: '#/not/properties/Pet'}}}
$ref: '#/not/properties/Pet'
`)

	paths := indexPaths(schema.NewIndexData(pet.Sub), "", map[string]bool{})

	// each schema at most once on a path: the pet, its owner, and the pet of the owner is cut
	for _, p := range []string{"/name", "/owner", "/owner/name", "/owner/pet"} {
		require.True(t, paths[p], p)
	}
	require.False(t, paths["/owner/pet/name"], "the pet is on the path already")
}

func TestNewIndexData_ParsedSharedSchemaInTwoProperties(t *testing.T) {
	s := parse(t, `
not:
  properties:
    Address: {type: object, properties: {street: {type: string}}}
$defs:
  address: {type: object, properties: {street: {type: string}}}
type: object
properties:
  home: {$ref: '#/$defs/address'}
  work: {$ref: '#/$defs/address'}
`)

	paths := indexPaths(schema.NewIndexData(s), "", map[string]bool{})

	require.True(t, paths["/home/street"])
	require.True(t, paths["/work/street"])
}

func TestNewIndexData_ParsedAliasOfAnAlias(t *testing.T) {
	s := parse(t, `
not:
  properties:
    Node: {type: object, properties: {id: {type: string}, child: {$ref: '#/not/properties/Alias2'}}}
    Alias1: {$ref: '#/not/properties/Node'}
    Alias2: {$ref: '#/not/properties/Alias1'}
type: object
properties:
  first: {$ref: '#/not/properties/Alias2'}
`)

	dynamictest.RequireEnds(t, func() {
		paths := indexPaths(schema.NewIndexData(s), "", map[string]bool{})

		require.True(t, paths["/first/id"])
		require.True(t, paths["/first/child"])
		require.False(t, paths["/first/child/id"], "the node is on the path already, whichever alias leads to it")
	})
}

func TestNewIndexData_ParsedSchemaWithRefAndOwnProperties(t *testing.T) {
	s := parse(t, `
not:
  properties:
    Base: {type: object, properties: {id: {type: string}}}
$ref: '#/not/properties/Base'
properties:
  extra: {type: string}
`)

	paths := indexPaths(schema.NewIndexData(s), "", map[string]bool{})

	require.True(t, paths["/extra"])
}

func TestNewIndexData_ParsedSchemaThatExtendsItsTarget(t *testing.T) {
	s := parse(t, `
not:
  properties:
    Person: {type: object, properties: {name: {type: string}}}
    Employee: {$ref: '#/not/properties/Person', properties: {manager: {$ref: '#/not/properties/Person'}}}
$ref: '#/not/properties/Employee'
`)

	paths := indexPaths(schema.NewIndexData(s), "", map[string]bool{})

	require.True(t, paths["/manager"])
	require.True(t, paths["/manager/name"], "the manager is a person, not the employee that is on the path")
}

// Schemas with properties of their own next to the $ref are connected as well, and are indexed in a short time.
func TestNewIndexData_ParsedRingOfSchemasThatExtendTheirTarget(t *testing.T) {
	doc := "not:\n  properties:\n    Base: {type: object, properties: {id: {type: string}}}\n"
	const size = 20
	for i := 0; i < size; i++ {
		doc += fmt.Sprintf("    S%[1]d: {$ref: '#/not/properties/Base', properties: {id: {type: string}, l1: {$ref: '#/not/properties/S%[2]d'}, l2: {$ref: '#/not/properties/S%[3]d'}}}\n", i, (i+1)%size, (i+2)%size)
	}
	s := parse(t, doc+"$ref: '#/not/properties/S0'\n")

	dynamictest.RequireEnds(t, func() {
		idx := schema.NewIndexData(s)

		require.Contains(t, idx.Children["l1"].Children, "l2")
	})
}
