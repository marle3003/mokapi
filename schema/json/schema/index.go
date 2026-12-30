package schema

type IndexData struct {
	Title       string                `json:"name"`
	Description string                `json:"description"`
	Children    map[string]*IndexData `json:"children"`
}

func NewIndexData(s *Schema) *IndexData {
	return newIndexData(s, map[any]bool{})
}

// newIndexData indexes s and its properties. path holds the schemas
// currently being indexed; a schema already on it is a cycle and becomes a leaf.
// A schema counts as the one it is a copy of, see identity.
func newIndexData(s *Schema, path map[any]bool) *IndexData {
	if s == nil {
		return nil
	}

	d := &IndexData{
		Title:       s.Title,
		Description: s.Description,
		Children:    make(map[string]*IndexData),
	}

	key := s.Identity()
	if path[key] || s.Properties == nil {
		return d
	}
	path[key] = true
	defer delete(path, key)

	for it := s.Properties.Iter(); it.Next(); {
		d.Children[it.Key()] = newIndexData(it.Value(), path)
	}

	return d
}
