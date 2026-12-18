package generator

import (
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	generalStates = []string{"active", "inactive", "pending"}
	orderStates   = []string{"pending", "paid", "shipped", "delivered", "cancelled"}
)

// statusOf generates an object with the given properties (all strings, except where given in
// the schema) and returns the generated status.
func statusOf(t *testing.T, s *schema.Schema) any {
	t.Helper()
	v, err := New(NewRequest(nil, s, nil))
	require.NoError(t, err)
	return v.(map[string]any)["status"]
}

func objectWith(names ...string) *schema.Schema {
	s := schematest.New("object")
	for _, name := range names {
		schematest.WithProperty(name, schematest.New("string"))(s)
	}
	schematest.WithRequired(names...)(s)
	return s
}

func TestStatus(t *testing.T) {
	t.Run("plain status", func(t *testing.T) {
		seen := map[any]struct{}{}
		for seed := int64(1); seed <= 100; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"status"}, schematest.New("string"), nil))
			require.NoError(t, err)
			require.Contains(t, generalStates, v)
			seen[v] = struct{}{}
		}
		require.Len(t, seen, len(generalStates))
	})

	t.Run("status without schema", func(t *testing.T) {
		v, err := New(NewRequest([]string{"status"}, nil, nil))
		require.NoError(t, err)
		require.Contains(t, generalStates, v)
	})

	t.Run("id and status is general", func(t *testing.T) {
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			require.Contains(t, generalStates, statusOf(t, objectWith("id", "status")))
		}
	})

	t.Run("person stays person with a general status", func(t *testing.T) {
		s := objectWith("firstName", "status")
		require.Equal(t, "person", detectDomain(s, g.root))
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			require.Contains(t, generalStates, statusOf(t, s))
		}
	})

	t.Run("enum wins", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("orderId", schematest.New("string")),
			schematest.WithProperty("status", schematest.New("string", schematest.WithEnum([]any{"open", "closed"}))),
			schematest.WithRequired("orderId", "status"),
		)
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			require.Contains(t, []any{"open", "closed"}, statusOf(t, s))
		}
	})

	t.Run("value from the context wins", func(t *testing.T) {
		v, err := New(NewRequest([]string{"status"}, schematest.New("string"), map[string]any{"status": "archived"}))
		require.NoError(t, err)
		require.Equal(t, "archived", v)
	})

	t.Run("integer status is not a state word", func(t *testing.T) {
		v, err := New(NewRequest([]string{"status"}, schematest.New("integer"), nil))
		require.NoError(t, err)
		require.IsType(t, int64(0), v)
	})

	t.Run("maxLength filters candidates", func(t *testing.T) {
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"status"}, schematest.New("string", schematest.WithMaxLength(6)), nil))
			require.NoError(t, err)
			require.Contains(t, []string{"active", "pending"}, v)
		}
	})

	t.Run("pattern filters candidates", func(t *testing.T) {
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"status"}, schematest.New("string", schematest.WithPattern("^in")), nil))
			require.NoError(t, err)
			require.Equal(t, "inactive", v)
		}
	})

	t.Run("no candidate fits falls back to a string that fits", func(t *testing.T) {
		v, err := New(NewRequest([]string{"status"}, schematest.New("string", schematest.WithMaxLength(2)), nil))
		require.NoError(t, err)
		require.LessOrEqual(t, len(v.(string)), 2)
	})
}

func TestStatus_Order(t *testing.T) {
	t.Run("detected from properties", func(t *testing.T) {
		tests := map[string][]string{
			"orderId":     {"orderId", "status"},
			"order_id":    {"order_id", "status"},
			"items+total": {"items", "total", "status"},
		}
		for name, props := range tests {
			t.Run(name, func(t *testing.T) {
				s := objectWith(props...)
				for seed := int64(1); seed <= 30; seed++ {
					Seed(seed)
					require.Contains(t, orderStates, statusOf(t, s))
				}
			})
		}
	})

	t.Run("detected from the path", func(t *testing.T) {
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"orders", "status"}, schematest.New("string"), nil))
			require.NoError(t, err)
			require.Contains(t, orderStates, v)
		}
	})

	t.Run("orderStatus property", func(t *testing.T) {
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"orderStatus"}, schematest.New("string"), nil))
			require.NoError(t, err)
			require.Contains(t, orderStates, v)
		}
	})

	t.Run("all order states are drawn", func(t *testing.T) {
		s := objectWith("orderId", "status")
		seen := map[any]struct{}{}
		for seed := int64(1); seed <= 200; seed++ {
			Seed(seed)
			seen[statusOf(t, s)] = struct{}{}
		}
		require.Len(t, seen, len(orderStates))
	})

	t.Run("a property named order is not captured", func(t *testing.T) {
		v, err := New(NewRequest([]string{"order"}, schematest.New("integer"), nil))
		require.NoError(t, err)
		require.IsType(t, int64(0), v)
	})

	t.Run("orderId and items fall through to id and array handling", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("orderId", schematest.New("integer")),
			schematest.WithProperty("items", schematest.New("array", schematest.WithItems("string"))),
			schematest.WithProperty("status", schematest.New("string")),
			schematest.WithRequired("orderId", "items", "status"),
		)
		Seed(1)
		v, err := New(NewRequest(nil, s, nil))
		require.NoError(t, err)
		m := v.(map[string]any)
		require.IsType(t, int64(0), m["orderId"])
		require.IsType(t, []any{}, m["items"])
	})

	t.Run("enum wins", func(t *testing.T) {
		v, err := New(NewRequest([]string{"orders", "status"}, schematest.New("string", schematest.WithEnum([]any{"open"})), nil))
		require.NoError(t, err)
		require.Equal(t, "open", v)
	})

	t.Run("maxLength filters order states", func(t *testing.T) {
		for seed := int64(1); seed <= 50; seed++ {
			Seed(seed)
			v, err := New(NewRequest([]string{"orders", "status"}, schematest.New("string", schematest.WithMaxLength(5)), nil))
			require.NoError(t, err)
			require.Contains(t, []string{"paid"}, v)
		}
	})
}

func TestDetectDomain_Order(t *testing.T) {
	tests := []struct {
		name  string
		props []string
		want  string
	}{
		{"orderId and status", []string{"orderId", "status"}, "order"},
		{"items, total and status", []string{"items", "total", "status"}, "order"},
		{"items and total", []string{"items", "total"}, "order"},
		{"total alone", []string{"total"}, "order"},
		{"status and total", []string{"status", "total"}, "order"},
		{"status alone", []string{"status"}, ""},
		{"id and status", []string{"id", "status"}, ""},
		{"person with status", []string{"firstName", "lastName", "status"}, "person"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, detectDomain(objectWith(tc.props...), g.root))
		})
	}
}
