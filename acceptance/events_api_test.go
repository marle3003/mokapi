package acceptance

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// timelineEvent is an event of the dashboard REST API as the timeline reads it.
type timelineEvent struct {
	Id       string            `json:"id"`
	Traits   map[string]string `json:"traits"`
	Time     time.Time         `json:"time"`
	CausedBy string            `json:"causedBy"`
	Data     map[string]any    `json:"data"`
	// Failure is nil for an event that did not fail
	Failure *struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	} `json:"failure"`
}

// fetchEvents returns the events of the dashboard REST API for the traits, as the dashboard reads them.
// params are further query parameters, such as "failed".
func fetchEvents(t *testing.T, apiPort int, traits map[string]string, params ...url.Values) []timelineEvent {
	t.Helper()
	q := url.Values{"size": {"1000"}}
	for _, p := range params {
		maps.Copy(q, p)
	}
	for k, v := range traits {
		q.Set(fmt.Sprintf("traits[%s]", k), v)
	}
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/events?%s", apiPort, q.Encode()))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var page struct {
		Items []timelineEvent `json:"items"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&page))
	return page.Items
}
