package common

import (
	"mokapi/ldap"
	"slices"
)

// LdapOperation is the kind of LDAP request a handler is registered for.
type LdapOperation string

const (
	LdapBind     LdapOperation = "bind"
	LdapSearch   LdapOperation = "search"
	LdapCompare  LdapOperation = "compare"
	LdapAdd      LdapOperation = "add"
	LdapModify   LdapOperation = "modify"
	LdapDelete   LdapOperation = "delete"
	LdapModifyDn LdapOperation = "modifyDn"
)

// LdapFilter limits a handler to one operation, one LDAP API (by title) and the subtree
// below a DN. An empty Api or Dn matches everything. Dn is expected in normalized form.
type LdapFilter struct {
	Api       string
	Dn        string
	Operation LdapOperation
}

// LdapEvent is a request to an LDAP API. Dn is the DN the request targets: the bind DN, the
// base DN of a search or the entry DN. Request and Response are what the handlers see.
type LdapEvent struct {
	Api       string
	Operation LdapOperation
	Dn        string
	Request   any
	Response  any
}

// The request types below are copies of the LDAP requests as handlers see them. They are
// read-only by convention: the directory ignores changes to them.

type LdapBindRequest struct {
	Api      string `json:"api"`
	Dn       string `json:"dn"`
	Password string `json:"password"`
}

// LdapSearchRequest keeps the fields of the search request and adds the API.
type LdapSearchRequest struct {
	Api string `json:"api"`
	ldap.SearchRequest
}

type LdapCompareRequest struct {
	Api       string `json:"api"`
	Dn        string `json:"dn"`
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
}

type LdapAttribute struct {
	Type   string   `json:"type"`
	Values []string `json:"values"`
}

type LdapAddRequest struct {
	Api        string          `json:"api"`
	Dn         string          `json:"dn"`
	Attributes []LdapAttribute `json:"attributes"`
}

// LdapModifyChange is one change of a modify request. Operation is add, delete or replace.
type LdapModifyChange struct {
	Operation string   `json:"operation"`
	Attribute string   `json:"attribute"`
	Values    []string `json:"values"`
}

type LdapModifyRequest struct {
	Api     string             `json:"api"`
	Dn      string             `json:"dn"`
	Changes []LdapModifyChange `json:"changes"`
}

type LdapDeleteRequest struct {
	Api string `json:"api"`
	Dn  string `json:"dn"`
}

type LdapModifyDnRequest struct {
	Api          string `json:"api"`
	Dn           string `json:"dn"`
	NewRdn       string `json:"newRdn"`
	DeleteOldRdn bool   `json:"deleteOldRdn"`
	NewSuperior  string `json:"newSuperior"`
}

// LdapResponse is the result of all operations except search, which uses ldap.SearchResponse.
// Status is wider than a result code, so that the directory can detect handlers that set a
// value outside 0-255.
type LdapResponse struct {
	Status  int64  `json:"status"`
	Message string `json:"message"`
}

func NewLdapSearchRequest(api string, r *ldap.SearchRequest) *LdapSearchRequest {
	req := &LdapSearchRequest{Api: api, SearchRequest: *r}
	req.Attributes = slices.Clone(r.Attributes)
	req.Controls = slices.Clone(r.Controls)
	return req
}

func NewLdapAddRequest(api string, r *ldap.AddRequest) *LdapAddRequest {
	req := &LdapAddRequest{Api: api, Dn: r.Dn, Attributes: []LdapAttribute{}}
	for _, a := range r.Attributes {
		req.Attributes = append(req.Attributes, LdapAttribute{Type: a.Type, Values: slices.Clone(a.Values)})
	}
	return req
}

func NewLdapModifyRequest(api string, r *ldap.ModifyRequest) *LdapModifyRequest {
	req := &LdapModifyRequest{Api: api, Dn: r.Dn, Changes: []LdapModifyChange{}}
	for _, item := range r.Items {
		req.Changes = append(req.Changes, LdapModifyChange{
			Operation: modifyOperationName(item.Operation),
			Attribute: item.Modification.Type,
			Values:    slices.Clone(item.Modification.Values),
		})
	}
	return req
}

func modifyOperationName(op ldap.Operation) string {
	switch op {
	case ldap.AddOperation:
		return "add"
	case ldap.DeleteOperation:
		return "delete"
	default:
		return "replace"
	}
}
