package openapi

import (
	"fmt"
	"mokapi/engine/common"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTrace_ResponseChanges(t *testing.T) {
	ch := func(path string, kind TraceChangeKind, old, new string) TraceChange {
		return TraceChange{Path: path, Kind: kind, Old: old, New: new}
	}

	testcases := []struct {
		name   string
		start  common.HttpEventResponse
		modify func(r *common.HttpEventResponse)
		expect []TraceChange
	}{
		{
			name:   "nothing changed",
			start:  common.HttpEventResponse{StatusCode: 200, Data: map[string]any{"id": 1}},
			modify: func(r *common.HttpEventResponse) {},
		},
		{
			name:   "status code",
			start:  common.HttpEventResponse{StatusCode: 200},
			modify: func(r *common.HttpEventResponse) { r.StatusCode = 404 },
			expect: []TraceChange{ch("statusCode", TraceChanged, "200", "404")},
		},
		{
			name:   "header added",
			start:  common.HttpEventResponse{Headers: map[string]any{}},
			modify: func(r *common.HttpEventResponse) { r.Headers["X-Id"] = "abc" },
			expect: []TraceChange{ch("headers.X-Id", TraceAdded, "", `"abc"`)},
		},
		{
			name:   "header removed",
			start:  common.HttpEventResponse{Headers: map[string]any{"X-Id": "abc"}},
			modify: func(r *common.HttpEventResponse) { delete(r.Headers, "X-Id") },
			expect: []TraceChange{ch("headers.X-Id", TraceRemoved, `"abc"`, "")},
		},
		{
			name:   "header changed",
			start:  common.HttpEventResponse{Headers: map[string]any{"X-Id": "abc"}},
			modify: func(r *common.HttpEventResponse) { r.Headers["X-Id"] = "def" },
			expect: []TraceChange{ch("headers.X-Id", TraceChanged, `"abc"`, `"def"`)},
		},
		{
			name:   "body set",
			start:  common.HttpEventResponse{},
			modify: func(r *common.HttpEventResponse) { r.Body = "hello" },
			expect: []TraceChange{ch("body", TraceSet, "", `"hello"`)},
		},
		{
			name:   "body removed",
			start:  common.HttpEventResponse{Body: "hello"},
			modify: func(r *common.HttpEventResponse) { r.Body = "" },
			expect: []TraceChange{ch("body", TraceRemoved, `"hello"`, "")},
		},
		{
			name:   "body changed",
			start:  common.HttpEventResponse{Body: "hello"},
			modify: func(r *common.HttpEventResponse) { r.Body = "world" },
			expect: []TraceChange{ch("body", TraceChanged, `"hello"`, `"world"`)},
		},
		{
			name:   "data field changed",
			start:  common.HttpEventResponse{Data: map[string]any{"name": "Bob", "id": 1}},
			modify: func(r *common.HttpEventResponse) { r.Data.(map[string]any)["name"] = "Alice" },
			expect: []TraceChange{ch("data.name", TraceChanged, `"Bob"`, `"Alice"`)},
		},
		{
			name:   "data field added and removed",
			start:  common.HttpEventResponse{Data: map[string]any{"a": 1, "b": 2}},
			modify: func(r *common.HttpEventResponse) { d := r.Data.(map[string]any); delete(d, "a"); d["c"] = 3 },
			expect: []TraceChange{
				ch("data.a", TraceRemoved, "1", ""),
				ch("data.c", TraceAdded, "", "3"),
			},
		},
		{
			name:  "nested data and array index",
			start: common.HttpEventResponse{Data: map[string]any{"items": []any{map[string]any{"name": "Bob"}}}},
			modify: func(r *common.HttpEventResponse) {
				r.Data.(map[string]any)["items"].([]any)[0].(map[string]any)["name"] = "Alice"
			},
			expect: []TraceChange{ch("data.items[0].name", TraceChanged, `"Bob"`, `"Alice"`)},
		},
		{
			name:   "key that is not an identifier",
			start:  common.HttpEventResponse{Data: map[string]any{"x-y": 1}},
			modify: func(r *common.HttpEventResponse) { r.Data.(map[string]any)["x-y"] = 2 },
			expect: []TraceChange{ch(`data["x-y"]`, TraceChanged, "1", "2")},
		},
		{
			name:   "array gets longer",
			start:  common.HttpEventResponse{Data: []any{1}},
			modify: func(r *common.HttpEventResponse) { r.Data = []any{1, 2, 3} },
			expect: []TraceChange{ch("data[1]", TraceAdded, "", "2"), ch("data[2]", TraceAdded, "", "3")},
		},
		{
			name:   "array gets shorter",
			start:  common.HttpEventResponse{Data: []any{1, 2, 3}},
			modify: func(r *common.HttpEventResponse) { r.Data = []any{1} },
			expect: []TraceChange{ch("data[1]", TraceRemoved, "2", ""), ch("data[2]", TraceRemoved, "3", "")},
		},
		{
			name:   "root type changes",
			start:  common.HttpEventResponse{Data: map[string]any{"a": 1}},
			modify: func(r *common.HttpEventResponse) { r.Data = []any{1} },
			expect: []TraceChange{ch("data", TraceReplaced, "", "")},
		},
		{
			name:   "scalar root becomes object",
			start:  common.HttpEventResponse{Data: "text"},
			modify: func(r *common.HttpEventResponse) { r.Data = map[string]any{"a": 1} },
			expect: []TraceChange{ch("data", TraceReplaced, "", "")},
		},
		{
			name:   "scalar root changed",
			start:  common.HttpEventResponse{Data: "text"},
			modify: func(r *common.HttpEventResponse) { r.Data = "other" },
			expect: []TraceChange{ch("data", TraceChanged, `"text"`, `"other"`)},
		},
		{
			name:   "nil data gets a value",
			start:  common.HttpEventResponse{},
			modify: func(r *common.HttpEventResponse) { r.Data = map[string]any{"a": 1} },
			expect: []TraceChange{ch("data", TraceSet, "", `{"a":1}`)},
		},
		{
			name:   "data removed",
			start:  common.HttpEventResponse{Data: "text"},
			modify: func(r *common.HttpEventResponse) { r.Data = nil },
			expect: []TraceChange{ch("data", TraceRemoved, `"text"`, "")},
		},
		{
			name:   "nested type change is a change of that path",
			start:  common.HttpEventResponse{Data: map[string]any{"a": 1}},
			modify: func(r *common.HttpEventResponse) { r.Data.(map[string]any)["a"] = map[string]any{"b": 1} },
			expect: []TraceChange{ch("data.a", TraceChanged, "1", `{"b":1}`)},
		},
		{
			name:   "long value is cut after 100 characters",
			start:  common.HttpEventResponse{},
			modify: func(r *common.HttpEventResponse) { r.Body = strings.Repeat("a", 200) },
			expect: []TraceChange{ch("body", TraceSet, "", `"`+strings.Repeat("a", 99)+"…")},
		},
		{
			name:   "cut does not split a multi-byte character",
			start:  common.HttpEventResponse{},
			modify: func(r *common.HttpEventResponse) { r.Body = strings.Repeat("ä", 100) },
			expect: []TraceChange{ch("body", TraceSet, "", `"`+strings.Repeat("ä", 49)+"…")},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			res := tc.start
			tracker := newResponseTracker(&res)
			tracker.begin()
			tc.modify(&res)

			changes, more := tracker.changes()

			require.Equal(t, tc.expect, changes)
			require.Equal(t, 0, more)
		})
	}
}

func TestTrace_ChangeLimit(t *testing.T) {
	res := &common.HttpEventResponse{Data: map[string]any{}}
	tracker := newResponseTracker(res)
	tracker.begin()
	data := res.Data.(map[string]any)
	for i := 0; i < 120; i++ {
		data[fmt.Sprintf("k%03d", i)] = i
	}

	changes, more := tracker.changes()

	require.Len(t, changes, 50)
	require.Equal(t, 70, more)
	require.Equal(t, "data.k000", changes[0].Path)
}

func TestTrace_EachHandlerIsComparedWithThePreviousOne(t *testing.T) {
	res := &common.HttpEventResponse{StatusCode: 200, Data: map[string]any{"a": 1}}
	tracker := newResponseTracker(res)
	tracker.begin()

	res.StatusCode = 404
	changes, _ := tracker.changes()
	require.Len(t, changes, 1)

	changes, _ = tracker.changes()
	require.Empty(t, changes)

	res.Data.(map[string]any)["a"] = 2
	changes, _ = tracker.changes()
	require.Equal(t, []TraceChange{{Path: "data.a", Kind: TraceChanged, Old: "1", New: "2"}}, changes)
}

func TestTrace_ResponseThatCanNotBeEncodedHasNoChanges(t *testing.T) {
	res := &common.HttpEventResponse{}
	tracker := newResponseTracker(res)
	tracker.begin()

	res.Data = make(chan int)

	changes, more := tracker.changes()
	require.Empty(t, changes)
	require.Equal(t, 0, more)
}
