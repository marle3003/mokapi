package directory

import (
	"encoding/json"
	"fmt"
	"mokapi/engine/common"
	"mokapi/ldap"
	"mokapi/runtime/events"
	"slices"
	"sync"
)

type LogInfo struct {
	Operation string `json:"operation"`
	Dn        string `json:"dn,omitempty"`
	Criteria  string `json:"criteria,omitempty"`
	Status    string `json:"status,omitempty"`
	Duration  int64  `json:"duration"`
}

// SearchLog is pushed to the event store before the search has finished. The response is
// filled when the search ends, so it is only changed through SetResponse and SetStatus, which
// ask the event store to index the event again.
// The reason and scripted arguments of both tell Failure why the search ended with its status.
type SearchLog struct {
	common.EventLog
	Request  *SearchRequest
	Response *SearchResponse
	// m guards Response
	m  sync.Mutex
	eh events.Handler
}

// SetResponse logs what is sent to the client, including changes made by a JavaScript handler.
func (l *SearchLog) SetResponse(res *ldap.SearchResponse, reason string, scripted bool) {
	var results []SearchResult
	for _, r := range res.Results {
		results = append(results, SearchResult{Dn: r.Dn, Attributes: r.Attributes})
	}

	l.m.Lock()
	l.Response.Status = statusText(res.Status)
	l.Response.Results = results
	l.Response.reason = reason
	l.Response.scripted = scripted
	l.m.Unlock()

	l.eh.Update(l)
}

// SetStatus logs the status of a search that the directory rejected before running handlers.
func (l *SearchLog) SetStatus(status uint8, reason string) {
	l.m.Lock()
	l.Response.Status = statusText(status)
	l.Response.reason = reason
	l.m.Unlock()

	l.eh.Update(l)
}

type SearchRequest struct {
	Operation         string   `json:"operation"`
	BaseDN            string   `json:"baseDN"`
	Scope             string   `json:"scope"`
	DereferencePolicy int64    `json:"dereferencePolicy"`
	SizeLimit         int64    `json:"sizeLimit"`
	TimeLimit         int64    `json:"timeLimit"`
	TypesOnly         bool     `json:"typesOnly"`
	Filter            string   `json:"filter"`
	Attributes        []string `json:"attributes"`
	Controls          []any    `json:"controls"`
}

type SearchResponse struct {
	Status  string         `json:"status"`
	Results []SearchResult `json:"results"`
	reason  string
	// scripted is true if a handler set the status
	scripted bool
}

type SearchResult struct {
	Dn         string              `json:"dn"`
	Attributes map[string][]string `json:"attributes"`
}

func NewSearchLogEvent(origin events.Origin, r *ldap.SearchRequest, eh events.Handler, traits events.Traits) *SearchLog {
	event := &SearchLog{
		Request:  fromRequest(r),
		Response: &SearchResponse{},
		eh:       eh,
	}
	_, _ = eh.PushFrom(origin, event, traits.WithNamespace("ldap").With("operation", "search"))
	return event
}

func fromRequest(r *ldap.SearchRequest) *SearchRequest {
	return &SearchRequest{
		Operation:         "Search",
		BaseDN:            r.BaseDN,
		Scope:             ldap.ScopeText[uint8(r.Scope)],
		DereferencePolicy: r.DereferencePolicy,
		SizeLimit:         r.SizeLimit,
		TimeLimit:         r.TimeLimit,
		TypesOnly:         r.TypesOnly,
		Filter:            r.Filter,
		Attributes:        r.Attributes,
	}
}

type BindLog struct {
	common.EventLog
	Request  *BindRequest
	Response *Response
}

type UnbindLog struct {
	common.EventLog
	Request *UnbindRequest
}

type UnbindRequest struct {
	Operation string `json:"operation"`
}

type BindRequest struct {
	Operation string `json:"operation"`
	Version   int64  `json:"version"`
	Name      string `json:"name"`
	Password  string `json:"password"`
	Auth      string `json:"auth"`
}

type AddLog struct {
	common.EventLog
	Request  *AddRequest
	Response *Response
}

type AddRequest struct {
	Operation  string      `json:"operation"`
	Dn         string      `json:"dn"`
	Attributes []Attribute `json:"attributes"`
}

type Attribute struct {
	Type   string   `json:"type"`
	Values []string `json:"values"`
}

type Response struct {
	Status    string `json:"status"`
	MatchedDn string `json:"matchedDn,omitempty"`
	Message   string `json:"message"`
	// scripted is true if a handler set the status
	scripted bool
}

func NewBindLogEvent(origin events.Origin, req *ldap.BindRequest, res *ldap.BindResponse, scripted bool, eh events.Handler, traits events.Traits) *BindLog {
	l := &BindLog{
		Request: &BindRequest{
			Operation: "Bind",
			Version:   req.Version,
			Name:      req.Name,
			Password:  req.Password,
			Auth:      "Simple",
		},
		Response: &Response{
			Status:   statusText(res.Result),
			Message:  res.Message,
			scripted: scripted,
		},
	}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "bind"))
	return l
}

func NewUnbindEvent(origin events.Origin, eh events.Handler, traits events.Traits) *UnbindLog {
	l := &UnbindLog{Request: &UnbindRequest{Operation: "Unbind"}}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "unbind"))
	return l
}

func NewAddLogEvent(origin events.Origin, req *ldap.AddRequest, res *ldap.AddResponse, scripted bool, eh events.Handler, traits events.Traits) *AddLog {
	var attr []Attribute
	for _, v := range req.Attributes {
		attr = append(attr, Attribute{
			Type:   v.Type,
			Values: v.Values,
		})
	}

	l := &AddLog{
		Request: &AddRequest{
			Operation:  "Add",
			Dn:         req.Dn,
			Attributes: attr,
		},
		Response: &Response{
			Status:    statusText(res.ResultCode),
			MatchedDn: res.MatchedDn,
			Message:   res.Message,
			scripted:  scripted,
		},
	}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "add"))

	return l
}

type ModifyLog struct {
	common.EventLog
	Request  *ModifyRequest
	Response *Response
}

type ModifyRequest struct {
	Operation string   `json:"operation"`
	Dn        string   `json:"dn"`
	Items     []Modify `json:"items"`
}

type Modify struct {
	Modification string     `json:"modification"`
	Attribute    *Attribute `json:"attribute"`
}

func NewModifyLogEvent(origin events.Origin, req *ldap.ModifyRequest, res *ldap.ModifyResponse, scripted bool, eh events.Handler, traits events.Traits) *ModifyLog {
	var items []Modify
	for _, v := range req.Items {
		items = append(items, Modify{
			Modification: ldap.ModifyOperationText[v.Operation],
			Attribute: &Attribute{
				Type:   v.Modification.Type,
				Values: v.Modification.Values,
			},
		})
	}

	l := &ModifyLog{
		Request: &ModifyRequest{
			Operation: "Modify",
			Dn:        req.Dn,
			Items:     items,
		},
		Response: &Response{
			Status:    statusText(res.ResultCode),
			MatchedDn: res.MatchedDn,
			Message:   res.Message,
			scripted:  scripted,
		},
	}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "modify"))

	return l
}

type DeleteLog struct {
	common.EventLog
	Request  *DeleteRequest
	Response *Response
}

type DeleteRequest struct {
	Operation string `json:"operation"`
	Dn        string `json:"dn"`
}

func NewDeleteLogEvent(origin events.Origin, req *ldap.DeleteRequest, res *ldap.DeleteResponse, scripted bool, eh events.Handler, traits events.Traits) *DeleteLog {
	l := &DeleteLog{
		Request: &DeleteRequest{
			Operation: "Delete",
			Dn:        req.Dn,
		},
		Response: &Response{
			Status:    statusText(res.ResultCode),
			MatchedDn: res.MatchedDn,
			Message:   res.Message,
			scripted:  scripted,
		},
	}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "delete"))

	return l
}

type ModifyDNLog struct {
	common.EventLog
	Request  *ModifyDNRequest
	Response *Response
}

type ModifyDNRequest struct {
	Operation     string `json:"operation"`
	Dn            string `json:"dn"`
	NewRdn        string `json:"newRdn"`
	DeleteOldDn   bool   `json:"deleteOldDn"`
	NewSuperiorDn string `json:"newSuperiorDn"`
}

func NewModifyDNLogEvent(origin events.Origin, req *ldap.ModifyDNRequest, res *ldap.ModifyDNResponse, scripted bool, eh events.Handler, traits events.Traits) *ModifyDNLog {
	l := &ModifyDNLog{
		Request: &ModifyDNRequest{
			Operation:     "ModifyDN",
			Dn:            req.Dn,
			NewRdn:        req.NewRdn,
			DeleteOldDn:   req.DeleteOldDn,
			NewSuperiorDn: req.NewSuperiorDn,
		},
		Response: &Response{
			Status:    statusText(res.ResultCode),
			MatchedDn: res.MatchedDn,
			Message:   res.Message,
			scripted:  scripted,
		},
	}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "modifydn"))

	return l
}

type CompareLog struct {
	common.EventLog
	Request  *CompareRequest
	Response *Response
}

type CompareRequest struct {
	Operation string `json:"operation"`
	Dn        string `json:"dn"`
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
}

func NewCompareLogEvent(origin events.Origin, req *ldap.CompareRequest, res *ldap.CompareResponse, scripted bool, eh events.Handler, traits events.Traits) *CompareLog {
	l := &CompareLog{
		Request: &CompareRequest{
			Operation: "Compare",
			Dn:        req.Dn,
			Attribute: req.Attribute,
			Value:     req.Value,
		},
		Response: &Response{
			Status:   statusText(res.ResultCode),
			Message:  res.Message,
			scripted: scripted,
		},
	}
	_, _ = eh.PushFrom(origin, l, traits.WithNamespace("ldap").With("operation", "compare"))

	return l

}

// statusText is the name of a result code, with its number if it has none.
func statusText(code uint8) string {
	if text, ok := ldap.StatusText[code]; ok {
		return text
	}
	return fmt.Sprintf("Status %d", code)
}

// isRegularAnswer reports whether a status is a normal answer of a directory. It is empty while
// a search is still running.
func isRegularAnswer(status string) bool {
	switch status {
	case "", statusText(ldap.Success), statusText(ldap.CompareFalse), statusText(ldap.CompareTrue), statusText(ldap.NoSuchObject):
		return true
	}
	return false
}

// failureOf returns why an operation failed, nil if it did not. A status that a script set is
// returned on purpose.
func failureOf(e *common.EventLog, status, reason string, scripted bool) *events.Failure {
	if !scripted && !isRegularAnswer(status) {
		return &events.Failure{Status: status, Reason: reason}
	}
	return common.HandlerFailure(e.GetActions())
}

func (l *SearchLog) Failure() *events.Failure {
	l.m.Lock()
	defer l.m.Unlock()
	return failureOf(&l.EventLog, l.Response.Status, l.Response.reason, l.Response.scripted)
}

func (l *BindLog) Failure() *events.Failure {
	return failureOf(&l.EventLog, l.Response.Status, l.Response.Message, l.Response.scripted)
}

func (l *AddLog) Failure() *events.Failure {
	return failureOf(&l.EventLog, l.Response.Status, l.Response.Message, l.Response.scripted)
}

func (l *ModifyLog) Failure() *events.Failure {
	return failureOf(&l.EventLog, l.Response.Status, l.Response.Message, l.Response.scripted)
}

func (l *DeleteLog) Failure() *events.Failure {
	return failureOf(&l.EventLog, l.Response.Status, l.Response.Message, l.Response.scripted)
}

func (l *ModifyDNLog) Failure() *events.Failure {
	return failureOf(&l.EventLog, l.Response.Status, l.Response.Message, l.Response.scripted)
}

func (l *CompareLog) Failure() *events.Failure {
	return failureOf(&l.EventLog, l.Response.Status, l.Response.Message, l.Response.scripted)
}

func (l *BindLog) Title() string {
	return fmt.Sprintf("%s %s %s", l.Request.Auth, l.Request.Name, l.Request.Password)
}

func (l *UnbindLog) Title() string {
	return ""
}

func (l *SearchLog) Title() string {
	return l.Request.Filter
}

// IndexFields returns a copy of the response, because the index reads it after the
// lock is released while SetResponse may still replace it.
func (l *SearchLog) IndexFields() map[string]any {
	l.m.Lock()
	defer l.m.Unlock()
	response := &SearchResponse{Status: l.Response.Status, Results: slices.Clone(l.Response.Results)}
	m := map[string]any{
		"operation":       l.Request.Operation,
		"request":         l.Request,
		"response":        response,
		"metadata.baseDN": l.Request.BaseDN,
	}
	return m
}

func (l *CompareLog) Title() string {
	return fmt.Sprintf("%s %s", l.Request.Operation, l.Request.Value)
}

func (l *ModifyLog) Title() string {
	return fmt.Sprintf("%s %s", l.Request.Operation, l.Request.Dn)
}

type ModifyInfo struct {
	Operation string   `json:"operation"`
	Dn        string   `json:"dn,omitempty"`
	Criteria  []string `json:"criteria,omitempty"`
	Status    string   `json:"status,omitempty"`
	Duration  int64    `json:"duration"`
}

func (l *ModifyDNLog) Title() string {
	return fmt.Sprintf("%s %s", l.Request.Operation, l.Request.Dn)
}

func (l *DeleteLog) Title() string {
	return fmt.Sprintf("%s %s", l.Request.Operation, l.Request.Dn)
}

func (l *AddLog) Title() string {
	return fmt.Sprintf("%s %s", l.Request.Operation, l.Request.Dn)
}

func (l *SearchLog) MarshalJSON() ([]byte, error) {
	l.m.Lock()
	defer l.m.Unlock()
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

func (l *BindLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

func (l *UnbindLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, nil)
}

func (l *AddLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

func (l *ModifyLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

func (l *DeleteLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

func (l *ModifyDNLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

func (l *CompareLog) MarshalJSON() ([]byte, error) {
	return marshalLog(&l.EventLog, l.Request, l.Response)
}

// marshalLog is the JSON shape of all LDAP logs. The response is left out when it is nil
// (unbind has none).
func marshalLog(e *common.EventLog, request, response any) ([]byte, error) {
	return json.Marshal(struct {
		Request  any              `json:"request"`
		Response any              `json:"response,omitempty"`
		Duration int64            `json:"duration"`
		Actions  []*common.Action `json:"actions"`
	}{request, response, e.GetDuration(), e.GetActions()})
}

// The Size methods below count what the client and the handlers wrote: names, values and
// messages. Operation names, status texts and the controls of a search are left out, they are
// constants or not kept. Bind, add, modify, delete and compare logs are complete when they are
// stored, except for the actions that EventLog guards.

func (l *BindLog) Size() int {
	return len(l.Request.Name) + len(l.Request.Password) + l.Response.size() + common.ActionsSize(l.GetActions())
}

func (l *UnbindLog) Size() int {
	return common.ActionsSize(l.GetActions())
}

func (l *AddLog) Size() int {
	return len(l.Request.Dn) + attributesSize(l.Request.Attributes) + l.Response.size() + common.ActionsSize(l.GetActions())
}

func (l *ModifyLog) Size() int {
	n := len(l.Request.Dn)
	for _, item := range l.Request.Items {
		n += item.Attribute.size()
	}
	return n + l.Response.size() + common.ActionsSize(l.GetActions())
}

func (l *ModifyDNLog) Size() int {
	r := l.Request
	return len(r.Dn) + len(r.NewRdn) + len(r.NewSuperiorDn) + l.Response.size() + common.ActionsSize(l.GetActions())
}

func (l *DeleteLog) Size() int {
	return len(l.Request.Dn) + l.Response.size() + common.ActionsSize(l.GetActions())
}

func (l *CompareLog) Size() int {
	r := l.Request
	return len(r.Dn) + len(r.Attribute) + len(r.Value) + l.Response.size() + common.ActionsSize(l.GetActions())
}

// Size reads the response under the lock only to take its status and results. SetResponse
// replaces the results and never changes them, so they are counted without the lock.
func (l *SearchLog) Size() int {
	r := l.Request
	n := len(r.BaseDN) + len(r.Filter) + events.SizeOf(r.Attributes)

	l.m.Lock()
	reason, results := l.Response.reason, l.Response.Results
	l.m.Unlock()

	n += len(reason)
	for _, result := range results {
		n += len(result.Dn) + events.SizeOf(result.Attributes)
	}
	return n + common.ActionsSize(l.GetActions())
}

func (r *Response) size() int {
	return len(r.MatchedDn) + len(r.Message)
}

func (a *Attribute) size() int {
	if a == nil {
		return 0
	}
	return len(a.Type) + events.SizeOf(a.Values)
}

func attributesSize(attributes []Attribute) int {
	n := 0
	for i := range attributes {
		n += attributes[i].size()
	}
	return n
}
