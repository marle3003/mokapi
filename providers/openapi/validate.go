package openapi

import (
	"fmt"
	"io"
	"maps"
	"mokapi/media"
	"mokapi/schema/json/parser"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const (
	requestBodyLocation  = "request.body"
	responseBodyLocation = "response.body"
)

// ValidationError describes one violation of the contract. Location names the checked part,
// e.g. "request.query.id" or "response.body". Schema is the JSON pointer of a schema error,
// Path and Keyword are those of parser.Violation.
type ValidationError struct {
	Location string  `json:"location"`
	Schema   string  `json:"schema,omitempty"`
	Path     *string `json:"path,omitempty"`
	Keyword  string  `json:"keyword,omitempty"`
	Message  string  `json:"message"`
}

// OperationMatch is the operation a request URL resolved to. It keeps the URL without the base
// path of the matched server, as the mock server hands it to the operation.
type OperationMatch struct {
	Operation *Operation
	url       *url.URL
}

// ResolveOperation finds the operation for method and requestUrl like a mock request would:
// literal paths beat parameterized ones and the base path of a server URL is stripped. It
// returns nil if no operation matches. Without a server context, the base paths of all servers
// are tried, the longest first, and the unstripped path last.
func (c *Config) ResolveOperation(method, requestUrl string) (*OperationMatch, error) {
	u, err := url.Parse(requestUrl)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}

	for _, basePath := range c.basePathsOf(u.Path) {
		stripped := withoutBasePath(u, basePath)
		op, _ := findOperation(method, trimTrailingSlash(stripped.Path), c.Paths)
		if op != nil {
			return &OperationMatch{Operation: op, url: stripped}, nil
		}
	}
	return nil, nil
}

// basePathsOf returns the parts of requestPath that match a server base path, longest first,
// followed by "" for the unstripped path. Server variables are not supported, therefore a
// server URL with a variable never matches.
func (c *Config) basePathsOf(requestPath string) []string {
	var matches []string
	for _, server := range c.Servers {
		if strings.Contains(server.Url, "{") {
			continue
		}
		u, err := url.Parse(server.Url)
		if err != nil {
			continue
		}
		basePath := strings.TrimRight(u.Path, "/")
		if basePath != "" && len(requestPath) >= len(basePath) && strings.EqualFold(requestPath[:len(basePath)], basePath) {
			matches = append(matches, requestPath[:len(basePath)])
		}
	}
	slices.SortFunc(matches, func(a, b string) int { return len(b) - len(a) })
	return append(slices.Compact(matches), "")
}

func withoutBasePath(u *url.URL, basePath string) *url.URL {
	stripped := *u
	stripped.Path = stripBasePath(trimTrailingSlash(u.Path), basePath)
	stripped.RawPath = ""
	if u.RawPath != "" && len(u.RawPath) >= len(basePath) && strings.EqualFold(u.RawPath[:len(basePath)], basePath) {
		stripped.RawPath = stripBasePath(trimTrailingSlash(u.RawPath), u.RawPath[:len(basePath)])
	}
	return &stripped
}

// ValidateRequest checks the request parameters and, if the operation defines a request body,
// the body against the contract. In contrast to a mock request, all errors are collected.
// Security requirements are not checked and extra headers are allowed.
func (m *OperationMatch) ValidateRequest(headers map[string]string, body string) []ValidationError {
	r := &http.Request{
		Method:        m.Operation.Method,
		URL:           m.url,
		Header:        toHttpHeader(headers),
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}

	errs := m.validateParameters(r)
	if m.Operation.RequestBody != nil && m.Operation.RequestBody.Value != nil {
		if _, err := BodyFromRequest(r, m.Operation); err != nil {
			errs = append(errs, NewValidationErrors(requestBodyLocation, err)...)
		}
	}
	return errs
}

func (m *OperationMatch) validateParameters(r *http.Request) []ValidationError {
	var errs []ValidationError
	params := slices.Concat(m.Operation.Path.Parameters, m.Operation.Parameters)
	_, invalid := parseParameters(params, trimTrailingSlash(m.Operation.Path.Path), r)
	for _, e := range invalid {
		errs = append(errs, NewValidationErrors(e.Location, e.Err)...)
	}
	return errs
}

func toHttpHeader(headers map[string]string) http.Header {
	h := http.Header{}
	for name, value := range headers {
		h.Set(name, value)
	}
	return h
}

// NewValidationErrors turns a schema error into one entry per violation, the nested reasons of a
// composition following its own entry. Any other error becomes a single entry with its message.
func NewValidationErrors(location string, err error) []ValidationError {
	return flattenViolations(location, parser.ViolationsOf(err))
}

func flattenViolations(location string, violations []parser.Violation) []ValidationError {
	var errs []ValidationError
	for _, v := range violations {
		errs = append(errs, ValidationError{Location: location, Schema: v.Schema, Path: v.Path, Keyword: v.Keyword, Message: v.Message})
		errs = append(errs, flattenViolations(location, v.Errors)...)
	}
	return errs
}

// ValidateResponse checks status, headers and, for operations other than HEAD, the body against
// the response the contract defines for statusCode. A response without content is valid with any
// body and Content-Type, its headers are still checked. A media type without schema accepts any
// body. Only JSON bodies are validated against a schema. With partial set, the body may lack properties, see parser.Parser.PartialObjects.
func (m *OperationMatch) ValidateResponse(statusCode int, headers map[string]string, body string, partial bool) []ValidationError {
	res := m.Operation.getResponse(statusCode)
	if res == nil {
		return []ValidationError{{Location: "response.status", Message: fmt.Sprintf("no response defined for status code %d", statusCode)}}
	}

	h := toHttpHeader(headers)
	errs := validateResponseHeaders(res.Headers, h)
	if m.Operation.Method != http.MethodHead {
		errs = append(errs, validateResponseBody(res, statusCode, h.Get("Content-Type"), body, partial)...)
	}
	return errs
}

func validateResponseHeaders(definitions Headers, h http.Header) []ValidationError {
	var errs []ValidationError
	for _, name := range slices.Sorted(maps.Keys(definitions)) {
		ref := definitions[name]
		// a defined Content-Type header is ignored as required by OpenAPI
		if ref == nil || ref.Value == nil || strings.EqualFold(name, "Content-Type") {
			continue
		}
		param := ref.Value.Parameter
		param.Name = name
		// header values arrive as strings and are converted like request headers
		if _, err := parseHeader(&param, h); err != nil {
			errs = append(errs, NewValidationErrors("response.header."+name, err)...)
		}
	}
	return errs
}

func validateResponseBody(res *Response, statusCode int, contentTypeHeader, body string, partial bool) []ValidationError {
	if len(res.Content) == 0 {
		// the contract specifies no body, so neither body nor Content-Type are checked
		return nil
	}
	data := []byte(body)

	contentType := media.ParseContentType(contentTypeHeader)
	if contentType.IsEmpty() {
		return validateResponseBodyDetectContentType(res, data, partial)
	}

	mt := res.GetContent(contentType)
	if mt == nil {
		return []ValidationError{{Location: responseBodyLocation, Message: fmt.Sprintf("content type '%s' is not defined for status code %d", contentType, statusCode)}}
	}
	if mt.Schema == nil || !contentType.IsJson() {
		return nil
	}
	if _, err := mt.parseData(data, contentType, partial); err != nil {
		return NewValidationErrors(responseBodyLocation, err)
	}
	return nil
}

func validateResponseBodyDetectContentType(res *Response, data []byte, partial bool) []ValidationError {
	if len(data) == 0 {
		if hasMediaTypeWithoutSchema(res.Content) {
			return nil
		}
		return []ValidationError{{Location: responseBodyLocation, Message: "response body is required"}}
	}

	_, err := parseBodyDetectContentType(data, res.Content, partial)
	if err == nil {
		return nil
	}
	// a missing Content-Type must not hide the actual error
	if mt := singleJsonMediaType(res.Content); mt != nil {
		_, err = mt.parseData(data, mt.ContentType, partial)
	}
	return NewValidationErrors(responseBodyLocation, err)
}

func hasMediaTypeWithoutSchema(content Content) bool {
	for _, mt := range content {
		if mt.Schema == nil {
			return true
		}
	}
	return false
}

func singleJsonMediaType(content Content) *MediaType {
	var found *MediaType
	for _, mt := range content {
		if mt.ContentType.IsJson() {
			if found != nil {
				return nil
			}
			found = mt
		}
	}
	return found
}
