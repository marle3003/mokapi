package api

import (
	"fmt"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/openapi"
	"mokapi/schema/json/parser"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

type websocketValidateRequest struct {
	Api string `json:"api"`
	// Url is the path and query of the WebSocket connection. Only the path selects the channel.
	Url string `json:"url"`
	// Direction is the AsyncAPI action seen from the server: "send" is a message from the
	// server to the client, "receive" one from the client to the server.
	Direction string `json:"direction"`
	Data      string `json:"data"`
}

type websocketValidateResult struct {
	Valid     bool                        `json:"valid"`
	Operation *websocketValidateOperation `json:"operation,omitempty"`
	Errors    []openapi.ValidationError   `json:"errors"`
}

type websocketValidateOperation struct {
	Api       string `json:"api"`
	Channel   string `json:"channel"`
	Operation string `json:"operation"`
	Message   string `json:"message"`
}

type websocketChannelMatch struct {
	api     string
	channel *asyncapi3.Channel
}

// validateWebsocketMessage checks one WebSocket message against the AsyncAPI contracts without
// serving it: no event, no metric, no script and no channel instance.
func (h *handler) validateWebsocketMessage(w http.ResponseWriter, r *http.Request) {
	if !requirePost(w, r) {
		return
	}

	payload, err := parseWebsocketValidateRequest(r)
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}

	u, err := url.Parse(payload.Url)
	if err != nil {
		writeError(w, fmt.Errorf("invalid url: %w", err), http.StatusBadRequest)
		return
	}

	apis, err := h.selectWebsocketApis(payload.Api)
	if err != nil {
		writeError(w, err, http.StatusNotFound)
		return
	}

	result := websocketValidateResult{Errors: []openapi.ValidationError{}}
	matches := findChannels(apis, u.Path)
	switch len(matches) {
	case 0:
		result.Errors = append(result.Errors, notInContract("no channel found for %s", payload.Url))
	case 1:
		result = validateWebsocketData(matches[0], payload.Direction, payload.Data)
	default:
		result.Errors = append(result.Errors, notInContract(
			"ambiguous channel: %s matches the APIs %s. Set 'api' to select one.", payload.Url, quotedWebsocketNames(matches)))
	}

	write(w, result)
}

func parseWebsocketValidateRequest(r *http.Request) (*websocketValidateRequest, error) {
	var payload websocketValidateRequest
	if err := decodeValidateRequest(r, &payload); err != nil {
		return nil, err
	}

	switch {
	case payload.Url == "":
		return nil, fmt.Errorf("url is required")
	case payload.Direction == "":
		return nil, fmt.Errorf("direction is required")
	case payload.Direction != "send" && payload.Direction != "receive":
		return nil, fmt.Errorf("direction must be 'send' or 'receive'")
	}
	return &payload, nil
}

// selectWebsocketApis returns the config snapshots of the API named by name or, if name is empty,
// of all WebSocket APIs sorted by name.
func (h *handler) selectWebsocketApis(name string) ([]*asyncapi3.Config, error) {
	if name == "" {
		var apis []*asyncapi3.Config
		for _, info := range h.app.Websocket.List() {
			if cfg := info.Config(); cfg != nil {
				apis = append(apis, cfg)
			}
		}
		slices.SortFunc(apis, func(a, b *asyncapi3.Config) int { return strings.Compare(a.Info.Name, b.Info.Name) })
		return apis, nil
	}

	info := h.app.Websocket.Get(name)
	if info == nil {
		return nil, fmt.Errorf("api '%s' not found", name)
	}
	cfg := info.Config()
	if cfg == nil {
		return nil, fmt.Errorf("api '%s' not found", name)
	}
	return []*asyncapi3.Config{cfg}, nil
}

func findChannels(apis []*asyncapi3.Config, path string) []websocketChannelMatch {
	var matches []websocketChannelMatch
	for _, api := range apis {
		if ch, _, ok := api.MatchChannel(path, "ws"); ok {
			matches = append(matches, websocketChannelMatch{api: api.Info.Name, channel: ch})
		}
	}
	return matches
}

// validateWebsocketData validates data against the messages the operations of the direction
// allow. The first message that accepts it makes the result valid, otherwise the result names
// the message with the fewest violations, the first one if several are equally close. Nested
// reasons don't count.
func validateWebsocketData(m websocketChannelMatch, direction, data string) websocketValidateResult {
	address := m.channel.ResolveAddress()
	candidates := m.channel.MessageCandidates(direction)
	if len(candidates) == 0 {
		return websocketValidateResult{Errors: []openapi.ValidationError{
			notInContract("no %s operation for channel %s", direction, address)}}
	}

	var closest *asyncapi3.MessageCandidate
	var closestErrors []openapi.ValidationError
	var closestCount int
	for i, c := range candidates {
		var errs []openapi.ValidationError
		var count int
		if err := c.Message.ValidatePayload([]byte(data)); err != nil {
			errs = openapi.NewValidationErrors("message.payload", err)
			count = len(parser.ViolationsOf(err))
		}
		if closest == nil || count < closestCount {
			closest, closestErrors, closestCount = &candidates[i], errs, count
		}
		if count == 0 {
			break
		}
	}

	return websocketValidateResult{
		Valid: len(closestErrors) == 0,
		Operation: &websocketValidateOperation{
			Api:       m.api,
			Channel:   address,
			Operation: closest.Operation,
			Message:   closest.MessageId,
		},
		Errors: append([]openapi.ValidationError{}, closestErrors...),
	}
}

func notInContract(format string, args ...any) openapi.ValidationError {
	return openapi.ValidationError{Location: "operation", Message: fmt.Sprintf(format, args...)}
}

func quotedWebsocketNames(matches []websocketChannelMatch) string {
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, fmt.Sprintf("'%s'", m.api))
	}
	return strings.Join(names, ", ")
}
