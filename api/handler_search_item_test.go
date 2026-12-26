package api

import (
	"encoding/json"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/runtime"
	"mokapi/runtime/search"
	"testing"

	"github.com/stretchr/testify/require"
)

// The index is updated after the event store, so a result can name an event that the store no
// longer holds. The result stays and has no event.
func TestHandler_SearchResultItem_EventNoLongerInStore(t *testing.T) {
	h := &handler{app: runtime.New(&static.Config{}, &dynamictest.Reader{})}
	item := search.ResultItem{Type: "Event", Title: "GET /pets", Params: map[string]string{"type": "event", "id": "gone"}}

	b, err := json.Marshal(h.searchResultItem(item))

	require.NoError(t, err)
	require.JSONEq(t, `{"type":"Event","title":"GET /pets","params":{"type":"event","id":"gone"}}`, string(b))
}

func TestHandler_SearchResultItem_DefinitionHasNoEvent(t *testing.T) {
	h := &handler{app: runtime.New(&static.Config{}, &dynamictest.Reader{})}
	item := search.ResultItem{Type: "HTTP", Title: "foo", Params: map[string]string{"type": "http", "id": "gone"}}

	require.Nil(t, h.searchResultItem(item).Event)
}
