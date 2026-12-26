package runtime

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// fakeIndex keeps the documents like the search index does and records what was deleted and added.
type fakeIndex struct {
	docs    map[string]any
	deleted []string
	added   []string
}

func newFakeIndex() *fakeIndex {
	return &fakeIndex{docs: map[string]any{}}
}

func (f *fakeIndex) Add(id string, data any) {
	f.docs[id] = data
	f.added = append(f.added, id)
}

func (f *fakeIndex) Delete(id string) {
	delete(f.docs, id)
	f.deleted = append(f.deleted, id)
}

func (f *fakeIndex) ids() []string {
	var ids []string
	for id := range f.docs {
		ids = append(ids, id)
	}
	return ids
}

func docs(ids ...string) documents {
	var d documents
	for _, id := range ids {
		d.add(id, "data of "+id)
	}
	return d
}

func TestServiceDocuments_Replace(t *testing.T) {
	t.Run("first call adds all documents in order", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)

		s.replace("svc", docs("c", "a", "b"))

		require.Equal(t, []string{"c", "a", "b"}, idx.added)
		require.Empty(t, idx.deleted)
	})

	t.Run("documents that are gone are deleted", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)
		s.replace("svc", docs("a", "b", "c"))

		s.replace("svc", docs("a", "c"))

		require.Equal(t, []string{"b"}, idx.deleted)
		require.ElementsMatch(t, []string{"a", "c"}, idx.ids())
	})

	t.Run("unchanged ids are not deleted but written again", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)
		s.replace("svc", docs("a", "b"))
		idx.added = nil

		s.replace("svc", documents{{id: "a", data: "changed"}, {id: "b", data: "data of b"}})

		require.Empty(t, idx.deleted)
		require.Equal(t, []string{"a", "b"}, idx.added)
		require.Equal(t, "changed", idx.docs["a"])
	})

	t.Run("new ids are added next to existing ones", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)
		s.replace("svc", docs("a"))

		s.replace("svc", docs("a", "b"))

		require.Empty(t, idx.deleted)
		require.ElementsMatch(t, []string{"a", "b"}, idx.ids())
	})

	t.Run("two services do not affect each other", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)
		s.replace("one", docs("one_a", "one_b"))
		s.replace("two", docs("two_a"))

		s.replace("one", docs("one_a"))
		s.replace("two", nil)

		require.Equal(t, []string{"one_b", "two_a"}, idx.deleted)
		require.Equal(t, []string{"one_a"}, idx.ids())
	})

	t.Run("without documents the service is removed", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)
		s.replace("svc", docs("a", "b"))

		s.replace("svc", nil)

		require.ElementsMatch(t, []string{"a", "b"}, idx.deleted)
		require.Empty(t, idx.ids())
		require.NotContains(t, s.ids, "svc")
	})

	t.Run("removing an unknown service does nothing", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)

		s.replace("svc", nil)

		require.Empty(t, idx.deleted)
		require.Empty(t, idx.added)
	})

	t.Run("adding again after removal deletes nothing", func(t *testing.T) {
		idx := newFakeIndex()
		s := newServiceDocuments(idx)
		s.replace("svc", docs("a", "b"))
		s.replace("svc", nil)
		idx.deleted = nil

		s.replace("svc", docs("b", "c"))

		require.Empty(t, idx.deleted)
		require.ElementsMatch(t, []string{"b", "c"}, idx.ids())

		s.replace("svc", docs("c"))
		require.Equal(t, []string{"b"}, idx.deleted)
	})
}
