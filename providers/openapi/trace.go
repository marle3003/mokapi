package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/engine/common"
	"mokapi/runtime/events"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

const (
	// maxTraceChanges is the number of changes a handler step lists, the rest is only counted.
	maxTraceChanges = 50
	// maxTraceValueLength is the length of an old or new value in a change
	maxTraceValueLength = 100
)

// TraceStepKind is the kind of a step of the trace of a request.
type TraceStepKind string

const (
	TraceOperation   TraceStepKind = "operation"
	TraceRequest     TraceStepKind = "request"
	TraceStatus      TraceStepKind = "status"
	TraceContentType TraceStepKind = "contentType"
	TraceData        TraceStepKind = "data"
	TraceHandler     TraceStepKind = "handler"
	TraceOverride    TraceStepKind = "override"
	TraceResponse    TraceStepKind = "response"
)

// TraceStep is one decision of Mokapi on the way to the response of a request, or one event
// handler that ran. Only the fields of its Kind are set. The JSON uses reason codes, the wording
// belongs to the dashboard.
type TraceStep struct {
	Kind TraceStepKind `json:"kind"`
	// Error is why the step failed. A failing step is always the last one of the trace.
	Error string `json:"error,omitempty"`

	// operation
	Method      string `json:"method,omitempty"`
	Path        string `json:"path,omitempty"`
	OperationId string `json:"operationId,omitempty"`

	// status
	StatusCode int `json:"statusCode,omitempty"`
	// Reason is firstSuccess or default (status), accept, noAccept or wildcard (contentType)
	Reason string `json:"reason,omitempty"`

	// contentType
	ContentType string `json:"contentType,omitempty"`
	Accept      string `json:"accept,omitempty"`
	// Matched is the entry of the specification that matched
	Matched string `json:"matched,omitempty"`

	// data: Source is examples, example, schema or none
	Source   string `json:"source,omitempty"`
	Example  string `json:"example,omitempty"`
	Examples int    `json:"examples,omitempty"`
	Items    int    `json:"items,omitempty"`

	// handler
	Tags map[string]string `json:"tags,omitempty"`
	// Duration is in milliseconds
	Duration           int64         `json:"duration,omitempty"`
	Changes            []TraceChange `json:"changes,omitempty"`
	MoreChanges        int           `json:"moreChanges,omitempty"`
	StartedStream      bool          `json:"startedStream,omitempty"`
	StoppedPropagation bool          `json:"stoppedPropagation,omitempty"`
	// Action is the index into the actions of the event, nil for a handler without action
	Action *int `json:"action,omitempty"`
	// Before is the JSON of the response before the first handler ran (override: before the
	// override), in the shape of the response in the parameters of an action, with body and data
	// cut like there. Only the first handler step has it, the response before a later handler is the
	// one after the previous handler. An override step has it only if it has changes.
	Before string `json:"before,omitempty"`

	// override: StatusCode is the status of the override, 0 for a delay only, and Changes list what
	// it changed of the response of the handlers (or the response Mokapi built, if no handler ran)
	// Delay is in milliseconds
	Delay int64 `json:"delay,omitempty"`
	// Skipped is why the override was not applied, as in HttpOverrideLog
	Skipped string `json:"skipped,omitempty"`
	// After is the JSON of the response after the override, like Before. Only a step with changes
	// has it.
	After string `json:"after,omitempty"`
	// Elapsed is how long the request waited in milliseconds if it ended during the delay. It is a
	// pointer so that 0 is not lost.
	Elapsed *int64 `json:"elapsed,omitempty"`

	// response: Response is the key of the specification (404, 4XX or default)
	Response          string `json:"response,omitempty"`
	ContentTypeSource string `json:"contentTypeSource,omitempty"`
	BodySource        string `json:"bodySource,omitempty"`
}

// size counts the text of the step, the JSON before and after a change, and the changes.
func (s TraceStep) size() int {
	n := len(s.Error) + len(s.Method) + len(s.Path) + len(s.OperationId) + len(s.Reason) + len(s.ContentType) +
		len(s.Accept) + len(s.Matched) + len(s.Source) + len(s.Example) + len(s.Before) + len(s.Skipped) +
		len(s.After) + len(s.Response) + len(s.ContentTypeSource) + len(s.BodySource)
	n += events.SizeOf(s.Tags)
	for _, c := range s.Changes {
		n += len(c.Path) + len(c.Old) + len(c.New)
	}
	return n
}

type TraceChangeKind string

const (
	TraceAdded    TraceChangeKind = "added"
	TraceRemoved  TraceChangeKind = "removed"
	TraceChanged  TraceChangeKind = "changed"
	TraceReplaced TraceChangeKind = "replaced"
	TraceSet      TraceChangeKind = "set"
)

// TraceChange is one field of the response that a handler changed. Old and New are JSON encoded
// and cut to maxTraceValueLength characters.
type TraceChange struct {
	Path string          `json:"path"`
	Kind TraceChangeKind `json:"kind"`
	Old  string          `json:"old,omitempty"`
	New  string          `json:"new,omitempty"`
}

func operationStep(r *http.Request, op *Operation) TraceStep {
	return TraceStep{Kind: TraceOperation, Method: strings.ToUpper(r.Method), Path: op.Path.Path, OperationId: op.OperationId}
}

// handlerTracer adds a step to the trace of the log for each event handler that is called. It is
// the observer of EmitHttp.
type handlerTracer struct {
	log      *HttpLog
	response *common.HttpEventResponse
	changes  *responseTracker
	// actions is the number of recorded handlers so far, the index of the next action
	actions   int
	started   bool
	streaming bool
	// before is the response before the first handler, until the step of that handler has it
	before string
}

func newHandlerTracer(log *HttpLog, response *common.HttpEventResponse) *handlerTracer {
	return &handlerTracer{log: log, response: response, changes: newResponseTracker(response)}
}

func (t *handlerTracer) BeforeHandler() {
	if !t.started {
		t.started = true
		t.before = string(t.changes.begin())
	}
	t.streaming = t.response.Streaming
}

func (t *handlerTracer) AfterHandler(call common.HandlerCall) {
	changes, more := t.changes.changes()
	step := TraceStep{
		Kind:               TraceHandler,
		Tags:               call.Tags,
		Duration:           call.Duration,
		Changes:            changes,
		MoreChanges:        more,
		StartedStream:      !t.streaming && t.response.Streaming,
		StoppedPropagation: call.StoppedPropagation,
		Before:             t.before,
	}
	t.before = ""
	if call.Action != nil {
		index := t.actions
		step.Action = &index
		t.actions++
	}
	t.log.addTrace(step)
}

// beginOverride makes the response Mokapi built the baseline of the override step if no handler ran.
func (t *handlerTracer) beginOverride() {
	if !t.started {
		t.changes.begin()
	}
}

// recordOverrideChanges adds to the step what the override changed since the previous call, with
// the snapshots of the response before and after. A step without changes has no snapshots.
func (t *handlerTracer) recordOverrideChanges(step *TraceStep) {
	before := t.changes.state
	step.Changes, step.MoreChanges = t.changes.changes()
	if len(step.Changes) > 0 || step.MoreChanges > 0 {
		step.Before, step.After = string(before), string(t.changes.state)
	}
}

// responseTracker lists what event handlers change in a response. Each call of changes compares
// the response with its state at the previous call.
type responseTracker struct {
	response *common.HttpEventResponse
	// state is the JSON of the response at the previous call, parsed is its parsed form, nil
	// until a change makes it necessary
	state  []byte
	parsed *responseState
}

type responseState struct {
	StatusCode int            `json:"statusCode"`
	Headers    map[string]any `json:"headers"`
	Body       string         `json:"body"`
	Data       any            `json:"data"`
}

func newResponseTracker(response *common.HttpEventResponse) *responseTracker {
	return &responseTracker{response: response}
}

// begin remembers the response before the first handler and returns its JSON.
func (t *responseTracker) begin() []byte {
	t.state = t.marshal()
	return t.state
}

// changes returns the changes since the previous call, at most maxTraceChanges, and how many more
// there are.
func (t *responseTracker) changes() ([]TraceChange, int) {
	current := t.marshal()
	if current == nil || bytes.Equal(t.state, current) {
		return nil, 0
	}

	before := t.parsed
	if before == nil {
		before = parseResponseState(t.state)
	}
	after := parseResponseState(current)
	t.state, t.parsed = current, after
	if before == nil || after == nil {
		return nil, 0
	}

	d := &changeCollector{}
	d.diffResponse(before, after)
	return d.changes, d.more
}

func (t *responseTracker) marshal() []byte {
	b, err := json.Marshal(t.response.Snapshot())
	if err != nil {
		return nil
	}
	return b
}

func parseResponseState(b []byte) *responseState {
	var s responseState
	dec := json.NewDecoder(bytes.NewReader(b))
	// keeps numbers as they were written, so values are shown as the script set them
	dec.UseNumber()
	if err := dec.Decode(&s); err != nil {
		return nil
	}
	return &s
}

type changeCollector struct {
	changes []TraceChange
	more    int
}

func (c *changeCollector) add(path string, kind TraceChangeKind, old, new any) {
	if len(c.changes) >= maxTraceChanges {
		c.more++
		return
	}
	change := TraceChange{Path: path, Kind: kind}
	switch kind {
	case TraceAdded, TraceSet:
		change.New = encodeTraceValue(new)
	case TraceRemoved:
		change.Old = encodeTraceValue(old)
	case TraceChanged:
		change.Old, change.New = encodeTraceValue(old), encodeTraceValue(new)
	}
	c.changes = append(c.changes, change)
}

func (c *changeCollector) diffResponse(before, after *responseState) {
	if before.StatusCode != after.StatusCode {
		c.add("statusCode", TraceChanged, before.StatusCode, after.StatusCode)
	}
	c.diffHeaders(before.Headers, after.Headers)
	c.diffBody(before.Body, after.Body)
	c.diffData("data", before.Data, after.Data, true)
}

func (c *changeCollector) diffHeaders(before, after map[string]any) {
	for _, name := range changedKeys(before, after) {
		c.diffValue("headers."+name, before, after, name)
	}
}

func (c *changeCollector) diffBody(before, after string) {
	switch {
	case before == after:
	case before == "":
		c.add("body", TraceSet, nil, after)
	case after == "":
		c.add("body", TraceRemoved, before, nil)
	default:
		c.add("body", TraceChanged, before, after)
	}
}

// diffValue compares the entry of a map by its key.
func (c *changeCollector) diffValue(path string, before, after map[string]any, key string) {
	old, hadOld := before[key]
	new, hasNew := after[key]
	switch {
	case !hadOld:
		c.add(path, TraceAdded, nil, new)
	case !hasNew:
		c.add(path, TraceRemoved, old, nil)
	default:
		c.diffData(path, old, new, false)
	}
}

// diffData compares data per JSON path. A different type is only a replacement at the root, below
// it is a change of that path.
func (c *changeCollector) diffData(path string, before, after any, root bool) {
	switch b := before.(type) {
	case map[string]any:
		if a, ok := after.(map[string]any); ok {
			for _, key := range changedKeys(b, a) {
				c.diffValue(path+objectKey(key), b, a, key)
			}
			return
		}
	case []any:
		if a, ok := after.([]any); ok {
			c.diffArray(path, b, a)
			return
		}
	}

	switch {
	case isEqual(before, after):
	case before == nil:
		c.add(path, TraceSet, nil, after)
	case after == nil:
		c.add(path, TraceRemoved, before, nil)
	case root && (isContainer(before) || isContainer(after)):
		c.add(path, TraceReplaced, nil, nil)
	default:
		c.add(path, TraceChanged, before, after)
	}
}

func (c *changeCollector) diffArray(path string, before, after []any) {
	for i := 0; i < len(before) || i < len(after); i++ {
		p := fmt.Sprintf("%s[%d]", path, i)
		switch {
		case i >= len(before):
			c.add(p, TraceAdded, nil, after[i])
		case i >= len(after):
			c.add(p, TraceRemoved, before[i], nil)
		default:
			c.diffData(p, before[i], after[i], false)
		}
	}
}

func isContainer(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

func isEqual(a, b any) bool {
	if isContainer(a) || isContainer(b) {
		return false
	}
	return a == b
}

var identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// objectKey is how a key is appended to a path: .name or ["x-y"] if it is not an identifier.
func objectKey(key string) string {
	if identifier.MatchString(key) {
		return "." + key
	}
	b, _ := json.Marshal(key)
	return "[" + string(b) + "]"
}

// changedKeys returns the sorted keys of both maps.
func changedKeys(a, b map[string]any) []string {
	set := map[string]struct{}{}
	for k := range a {
		set[k] = struct{}{}
	}
	for k := range b {
		set[k] = struct{}{}
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// encodeTraceValue encodes a value as JSON and cuts it to maxTraceValueLength characters.
func encodeTraceValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	s := string(b)
	if len(s) <= maxTraceValueLength {
		return s
	}
	return truncate(s, maxTraceValueLength) + "…"
}
