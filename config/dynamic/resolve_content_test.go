package dynamic_test

import (
	"encoding/json"
	"errors"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"testing"

	"github.com/stretchr/testify/require"
)

// A file without header has no type of its own. A pointer into it is resolved with the type of the reference,
// decoded from the text of the file.

// withNames is the type of the referring file. It knows the name items, every other name of a file
// that it reads is found in the text of the file.
type withNames struct {
	Nodes  []string
	Leaves []string
	Items  map[string]*node

	nodes  []*node
	leaves []*leaf
}

// leaf is a value without a Parse hook, of another type than node.
type leaf struct {
	Name string
}

func (w *withNames) Parse(c *dynamic.Config, reader dynamic.Reader) error {
	var errs []error
	for _, ref := range w.Nodes {
		r := dynamic.Reference[*node]{Ref: ref}
		v, err := r.Resolve(c, reader)
		w.nodes = append(w.nodes, v)
		errs = append(errs, err)
	}
	for _, ref := range w.Leaves {
		r := dynamic.Reference[*leaf]{Ref: ref}
		v, err := r.Resolve(c, reader)
		w.leaves = append(w.leaves, v)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// headed is a file with a header, it has the type that the header names.
type headed struct {
	Header string `yaml:"x-resolve-test" json:"x-resolve-test"`
	Items  map[string]*node
}

// parsingMain starts the error of the file that refers to the targets
const parsingMain = "parsing file file:///main.json: "

type files map[string]*dynamic.Config

func newFiles(raws map[string]string) files {
	dynamic.Register("x-resolve-test", nil, &headed{})
	f := files{}
	for name, raw := range raws {
		f["/"+name] = &dynamic.Config{
			Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///" + name)),
			Raw:  []byte(raw),
		}
	}
	return f
}

// load is a load of a file that refers to the targets. Files that were published by an earlier load stay.
func (f files) load(t *testing.T, nodes []string, leaves ...string) (*withNames, error) {
	t.Helper()
	raw, err := json.Marshal(&withNames{Nodes: nodes, Leaves: leaves})
	require.NoError(t, err)
	main := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///main.json")), Raw: raw}

	err = dynamic.ParseAs(main, &withNames{}, &testLoad{res: dynamic.NewResolving(), files: f})

	if main.Data() == nil {
		return nil, err
	}
	return main.Data().(*withNames), err
}

func TestResolve_FileWithoutHeader(t *testing.T) {
	t.Run("a name that the type of the referring file doesn't know", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n  name: pet-name\nsubject:\n  name: subject\n"})

		r, err := f.load(t, []string{"file:///p.yaml#/Pet", "file:///p.yaml#/subject"})

		require.NoError(t, err)
		require.Equal(t, "pet-name", r.nodes[0].Name)
		require.Equal(t, "subject", r.nodes[1].Name)
	})

	t.Run("one node as two types", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n  name: two-types\n"})

		r, err := f.load(t, []string{"file:///p.yaml#/Pet"}, "file:///p.yaml#/Pet")

		require.NoError(t, err)
		require.Equal(t, "two-types", r.nodes[0].Name)
		require.Equal(t, "two-types", r.leaves[0].Name)
	})

	t.Run("a node and a node below it", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n  name: outer\n  child:\n    name: inner\n"})

		r, err := f.load(t, []string{"file:///p.yaml#/Pet", "file:///p.yaml#/Pet/child"})

		require.NoError(t, err)
		require.Equal(t, "inner", r.nodes[0].Child.Name)
		require.Equal(t, "inner", r.nodes[1].Name)
		// the value below is an object of its own, nothing is written into the one that is used
		require.NotSame(t, r.nodes[0].Child, r.nodes[1])
	})

	t.Run("the second load gets the value the first one has completed", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n  name: completed-once\n"})
		ref := []string{"file:///p.yaml#/Pet"}

		first, err := f.load(t, ref)
		require.NoError(t, err)
		require.Equal(t, 1, parsed("completed-once"))
		second, err := f.load(t, ref)
		require.NoError(t, err)
		third, err := f.load(t, ref)
		require.NoError(t, err)
		fourth, err := f.load(t, ref)
		require.NoError(t, err)

		// the first load parses it in place, the second completes it for the version, the others read it
		require.Equal(t, 2, parsed("completed-once"))
		require.NotSame(t, first.nodes[0], second.nodes[0])
		require.Same(t, second.nodes[0], third.nodes[0])
		require.Same(t, second.nodes[0], fourth.nodes[0])
	})

	t.Run("a value in a circle of the file", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n  name: circle-pet\n  refs: ['#/Category']\nCategory:\n  name: circle-category\n  refs: ['#/Pet']\n"})

		dynamictest.RequireEnds(t, func() {
			_, err := f.load(t, []string{"file:///p.yaml#/Pet"})
			require.NoError(t, err)
			_, err = f.load(t, []string{"file:///p.yaml#/Pet"})
			require.NoError(t, err)
		})

		require.Equal(t, 2, parsed("circle-pet"))
		require.Equal(t, 2, parsed("circle-category"))
	})

	t.Run("a name that is missing", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n  name: x\n"})

		_, err := f.load(t, []string{"file:///p.yaml#/Cat"})
		require.EqualError(t, err, parsingMain+"resolve reference 'file:///p.yaml#/Cat' failed: path element 'Cat' not found")

		_, err = f.load(t, []string{"file:///p.yaml#/Pet/child"})
		require.EqualError(t, err, parsingMain+"resolve reference 'file:///p.yaml#/Pet/child' failed: path element 'child' not found")
	})

	t.Run("a name that is missing below a name that the type knows", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "items:\n  cat:\n    name: x\n"})

		_, err := f.load(t, []string{"file:///p.yaml#/items/dog"})

		require.EqualError(t, err, parsingMain+"resolve reference 'file:///p.yaml#/items/dog' failed: path element 'dog' not found")
	})

	t.Run("a value of the wrong kind below a name that the type knows keeps its error", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "items:\n  cat:\n    name: wrong-kind\n"})

		_, err := f.load(t, nil, "file:///p.yaml#/items/cat")

		require.ErrorContains(t, err, "failed: expected type *dynamic_test.leaf, got *dynamic_test.node")
	})

	t.Run("a value that is null", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "Pet:\n"})

		_, err := f.load(t, []string{"file:///p.yaml#/Pet"})

		require.EqualError(t, err, parsingMain+"resolve reference 'file:///p.yaml#/Pet' failed: value is null")
	})

	t.Run("a mistake in the value is reported with the line of the file", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "other: 1\nPet:\n  name: [a]\n"})

		_, err := f.load(t, []string{"file:///p.yaml#/Pet"})

		var se *dynamic.SourceError
		require.True(t, errors.As(err, &se), "%v", err)
		require.Equal(t, f["/p.yaml"].Info.Path(), se.Path)
		require.Equal(t, 3, se.Line)
	})

	t.Run("a file with a header is unchanged", func(t *testing.T) {
		f := newFiles(map[string]string{"p.yaml": "x-resolve-test: header\nPet:\n  name: x\n"})

		_, err := f.load(t, []string{"file:///p.yaml#/Pet"})

		require.EqualError(t, err, parsingMain+"resolve reference 'file:///p.yaml#/Pet' failed: path element 'Pet' not found")
	})
}

// $id is the base of the references in the file, whatever type the file was read with first.
func TestResolve_FileWithoutHeader_BaseUrlOfId(t *testing.T) {
	const pets = "$id: https://example.com/a/\nitems:\n  cat:\n    name: id-cat\n    refs: ['other.yaml#/Dog']\nPet:\n  name: id-pet\n  refs: ['other.yaml#/Dog']\n"
	const other = "Dog:\n  name: id-dog\n"
	orders := map[string][]string{
		"a name that the type knows first": {"file:///p.yaml#/items/cat", "file:///p.yaml#/Pet"},
		"another name first":               {"file:///p.yaml#/Pet", "file:///p.yaml#/items/cat"},
	}

	for name, refs := range orders {
		t.Run(name, func(t *testing.T) {
			f := newFiles(map[string]string{"p.yaml": pets, "a/other.yaml": other})

			_, err := f.load(t, refs)

			require.NoError(t, err)
		})
	}
}
