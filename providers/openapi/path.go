package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/parser"
	"mokapi/sortedmap"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

var fixedMethods = map[string]bool{
	"get": true, "post": true, "put": true, "delete": true,
	"patch": true, "head": true, "options": true, "trace": true,
	"query": true,
}

type PathItems struct {
	sortedmap.LinkedHashMap[string, *PathRef]
}

type PathRef struct {
	dynamic.Reference[*PathRef]
	Value *Path
}

type Path struct {
	// An optional, string summary, intended to apply to all operations
	// in this path.
	Summary string `yaml:"summary,omitempty" json:"summary,omitempty"`

	// An optional, string description, intended to apply to all operations
	// in this path. CommonMark syntax MAY be used for rich text representation.
	Description string `yaml:"description,omitempty" json:"description,omitempty"`

	// A definition of a GET operation on this path.
	Get *Operation `yaml:"get,omitempty" json:"get,omitempty"`

	// A definition of a POST operation on this path.
	Post *Operation `yaml:"post,omitempty" json:"post,omitempty"`

	// A definition of a PUT operation on this path.
	Put *Operation `yaml:"put,omitempty" json:"put,omitempty"`

	// A definition of a PATCH operation on this path.
	Patch *Operation `yaml:"patch,omitempty" json:"patch,omitempty"`

	// A definition of a DELETE operation on this path.
	Delete *Operation `yaml:"delete,omitempty" json:"delete,omitempty"`

	// A definition of a HEAD operation on this path.
	Head *Operation `yaml:"head,omitempty" json:"head,omitempty"`

	// A definition of an OPTIONS operation on this path.
	Options *Operation `yaml:"options,omitempty" json:"options,omitempty"`

	// A definition of a TRACE operation on this path.
	Trace *Operation `yaml:"trace,omitempty" json:"trace,omitempty"`

	Query *Operation `yaml:"query,omitempty" json:"query,omitempty"`

	AdditionalOperations map[string]*Operation `yaml:"additionalOperations,omitempty" json:"additionalOperations,omitempty"`

	// A list of parameters that are applicable for all
	// the operations described under this path. These
	// parameters can be overridden at the operation level,
	// but cannot be removed there
	Parameters Parameters `yaml:"parameters,omitempty" json:"parameters,omitempty"`

	Path   string  `yaml:"-" json:"-"`
	Status Status  `yaml:"-" json:"-"`
	Errors []Error `yaml:"-" json:"-"`
	// MethodOrder preserves the order methods appeared in the source document
	MethodOrder []string `yaml:"-" json:"-"`
}

func (r *PathRef) UnmarshalJSON(b []byte) error {
	return r.Reference.UnmarshalJson(b, &r.Value)
}

func (p *Path) UnmarshalJSON(data []byte) error {
	type alias Path
	var a alias

	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}

	dec := json.NewDecoder(bytes.NewReader(data))

	_, _ = dec.Token() // opening '{'

	var order []string
	for dec.More() {
		keyTok, _ := dec.Token()
		key, _ := keyTok.(string)

		if key == "additionalOperations" {
			_, _ = dec.Token() // opening '{'
			var keys []string
			for dec.More() {
				keyTok, _ := dec.Token()
				method, _ := keyTok.(string)
				keys = append(keys, strings.ToUpper(method))

				var raw json.RawMessage
				_ = dec.Decode(&raw)
			}
			_, _ = dec.Token() // closing '}'

			order = append(order, keys...)
			continue
		}

		key = strings.ToLower(key)
		if fixedMethods[key] {
			order = append(order, strings.ToUpper(key))
		}

		// must consume the value regardless of whether we used the key,
		// otherwise the decoder's position desyncs for the next Token() call
		var raw json.RawMessage
		_ = dec.Decode(&raw)
	}

	_, _ = dec.Token() // closing '}'

	a.MethodOrder = order
	*p = Path(a)
	return nil
}

func (r *PathRef) MarshalJSON() ([]byte, error) {
	if r.Value != nil {
		return json.Marshal(r.Value)
	}
	return json.Marshal(r.Reference)
}

func (r *PathRef) MarshalYAML() (any, error) {
	if r.Value != nil {
		return r.Value, nil
	}
	return r.Reference, nil
}

func (r *PathRef) UnmarshalYAML(node *yaml.Node) error {
	return r.Reference.UnmarshalYaml(node, &r.Value)
}

func (p *Path) UnmarshalYAML(node *yaml.Node) error {
	type alias Path
	var a alias

	if err := node.Decode(&a); err != nil {
		return err
	}

	var order []string
	for i := 0; i < len(node.Content); i += 2 {
		key := strings.ToLower(node.Content[i].Value)

		if fixedMethods[key] {
			order = append(order, strings.ToUpper(key))
			continue
		}

		if key == "additionaloperations" {
			valueNode := node.Content[i+1]
			for j := 0; j < len(valueNode.Content); j += 2 {
				opKey := valueNode.Content[j].Value
				order = append(order, strings.ToUpper(opKey)) // also record its position among all methods
			}
		}
	}

	a.MethodOrder = order
	*p = Path(a)
	return nil
}

func (p *Path) Operations() map[string]*Operation {
	m := make(map[string]*Operation)
	for name, op := range p.AdditionalOperations {
		m[name] = op
	}

	if p.Get != nil {
		m[http.MethodGet] = p.Get
	}
	if p.Post != nil {
		m[http.MethodPost] = p.Post
	}
	if p.Put != nil {
		m[http.MethodPut] = p.Put
	}
	if p.Patch != nil {
		m[http.MethodPatch] = p.Patch
	}
	if p.Delete != nil {
		m[http.MethodDelete] = p.Delete
	}
	if p.Head != nil {
		m[http.MethodHead] = p.Head
	}
	if p.Options != nil {
		m[http.MethodOptions] = p.Options
	}
	if p.Trace != nil {
		m[http.MethodTrace] = p.Trace
	}
	if p.Query != nil {
		m["QUERY"] = p.Query
	}
	return m
}

func (p *Path) Operation(method string) *Operation {
	method = strings.ToUpper(method)
	switch method {
	case http.MethodGet:
		return p.Get
	case http.MethodPost:
		return p.Post
	case http.MethodPut:
		return p.Put
	case http.MethodPatch:
		return p.Patch
	case http.MethodDelete:
		return p.Delete
	case http.MethodHead:
		return p.Head
	case http.MethodOptions:
		return p.Options
	case http.MethodTrace:
		return p.Trace
	case "QUERY":
		return p.Query
	default:
		if op, ok := p.AdditionalOperations[method]; ok {
			return op
		}
	}

	return nil
}

func (p *PathItems) Resolve(token string) (interface{}, error) {
	if v, ok := p.Get("/" + token); ok {
		return v, nil
	}
	if v, ok := p.Get(token); ok {
		return v, nil
	}
	return nil, nil
}

func (p *PathItems) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if p == nil {
		return nil
	}

	for it := p.Iter(); it.Next(); {
		k := it.Key()
		pi := it.Value()
		if pi == nil {
			continue
		}
		if err := pi.Parse(config, reader); err != nil {
			return fmt.Errorf("parse path '%v' failed: %w", k, err)
		}
		if pi.Value != nil {
			pi.Value.Path = k
		}
	}
	return nil
}

func (r *PathRef) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}

	if len(r.Ref) > 0 {
		resolved, err := r.Resolve(config, reader)
		if err != nil {
			return err
		}
		r.Value = resolved.Value
		return nil
	}

	return r.Value.Parse(config, reader)
}

func (p *Path) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if p == nil {
		return nil
	}

	for index, param := range p.Parameters {
		if err := param.Parse(config, reader); err != nil {
			return fmt.Errorf("parse parameter '%v' failed: %w", index, err)
		}
	}

	for method, op := range p.Operations() {
		err := op.Parse(config, reader)
		method = strings.ToUpper(method)
		if err != nil {
			op.Status = StatusInvalid
			op.Errors = append(op.Errors, Error{Message: err.Error()})
			log.
				WithField("api", getName(config)).
				WithField("method", method).
				WithField("path", p.Path).
				WithField("namespace", "http").
				Error(err)
		}
		op.Path = p
		op.Method = method
	}

	for method, op := range p.AdditionalOperations {
		method = strings.ToUpper(method)
		if err := op.Parse(config, reader); err != nil {
			op.Status = StatusInvalid

			log.
				WithField("api", getName(config)).
				WithField("method", method).
				WithField("path", p.Path).
				WithField("namespace", "http").
				Error(err)
		} else {
			op.Path = p
			op.Method = method
		}
	}

	return nil
}

func (p *PathItems) patch(patch *PathItems) {
	if patch == nil {
		return
	}
	for it := patch.Iter(); it.Next(); {
		path := it.Key()
		if r, ok := p.Get(path); ok && r != nil {
			r.patch(it.Value())
		} else {
			p.Set(path, it.Value().clone())
		}
	}
}

func (p *PathItems) clone() *PathItems {
	if p == nil {
		return nil
	}
	return &PathItems{LinkedHashMap: p.CloneWith((*PathRef).clone)}
}

func (r *PathRef) clone() *PathRef {
	if r == nil {
		return nil
	}
	return &PathRef{Reference: r.Reference, Value: r.Value.clone()}
}

func (p *Path) clone() *Path {
	if p == nil {
		return nil
	}
	c := *p
	c.Errors = slices.Clone(p.Errors)
	c.Get = p.Get.clone()
	c.Post = p.Post.clone()
	c.Put = p.Put.clone()
	c.Patch = p.Patch.clone()
	c.Delete = p.Delete.clone()
	c.Head = p.Head.clone()
	c.Options = p.Options.clone()
	c.Trace = p.Trace.clone()
	c.Query = p.Query.clone()
	c.AdditionalOperations = cloneMap(p.AdditionalOperations, (*Operation).clone)
	c.Parameters = p.Parameters.clone()
	c.MethodOrder = slices.Clone(p.MethodOrder)
	c.bindOperations()
	return &c
}

// patchOperation merges patch into o. A missing o becomes a copy of patch.
func patchOperation(o, patch *Operation) *Operation {
	if o == nil {
		return patch.clone()
	}
	o.patch(patch)
	return o
}

// bindOperations points the operations back at this path, as Parse does.
// Operations copied from another path would otherwise still point at it.
func (p *Path) bindOperations() {
	for method, op := range p.Operations() {
		op.Path = p
		op.Method = strings.ToUpper(method)
	}
}

func (r *PathRef) patch(patch *PathRef) {
	if patch == nil || patch.Value == nil {
		return
	}

	if r.Value == nil {
		r.Value = patch.Value.clone()
		return
	} else {
		r.Value.patch(patch.Value)
	}
}

func (p *Path) patch(patch *Path) {
	if p == nil || patch == nil {
		return
	}

	if len(patch.Summary) > 0 {
		p.Summary = patch.Summary
	}

	if len(patch.Description) > 0 {
		p.Description = patch.Description
	}

	p.Get = patchOperation(p.Get, patch.Get)
	p.Post = patchOperation(p.Post, patch.Post)
	p.Put = patchOperation(p.Put, patch.Put)
	p.Patch = patchOperation(p.Patch, patch.Patch)
	p.Delete = patchOperation(p.Delete, patch.Delete)
	p.Head = patchOperation(p.Head, patch.Head)
	p.Options = patchOperation(p.Options, patch.Options)
	p.Trace = patchOperation(p.Trace, patch.Trace)

	p.Query = patchOperation(p.Query, patch.Query)

	if p.AdditionalOperations == nil {
		p.AdditionalOperations = cloneMap(patch.AdditionalOperations, (*Operation).clone)
	} else {
		for method, op := range patch.AdditionalOperations {
			p.AdditionalOperations[method] = patchOperation(p.AdditionalOperations[method], op)
		}
	}

	p.Parameters.Patch(patch.Parameters)

	if len(p.MethodOrder) == 0 {
		p.MethodOrder = slices.Clone(patch.MethodOrder)
	} else {
		for _, method := range patch.MethodOrder {
			if !slices.Contains(p.MethodOrder, method) {
				p.MethodOrder = append(p.MethodOrder, method)
			}
		}
	}

	p.bindOperations()
}

// RunWebhook sends the webhook request and validates the response against the operation. The
// returned log describes what was sent and received. It is nil as long as nothing was sent,
// otherwise it is also returned together with an error, so a failed call can be logged.
func (p *Path) RunWebhook(client common.HttpClient, urlString string, args common.WebhookArgs) (*common.WebhookResponse, *HttpLog, error) {
	method := args.Method
	ops := p.Operations()

	if len(ops) == 0 {
		return nil, nil, fmt.Errorf("no operations specified")
	}

	if method == "" {
		methods := slices.Collect(maps.Keys(ops))
		switch len(methods) {
		case 1:
			method = methods[0]
		default:
			return nil, nil, fmt.Errorf("multiple operations specified: use args.method to refine")
		}
	}

	o, ok := ops[strings.ToUpper(method)]
	if !ok {
		return nil, nil, fmt.Errorf("method %s not found", method)
	}

	u, err := url.Parse(urlString)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse url '%v': %w", urlString, err)
	}

	r := &http.Request{Method: method, URL: u}

	params, err := parseRequestParameters(args, o)
	if err != nil {
		return nil, nil, err
	}
	r.Header = params.header
	params.addTo(r)

	body, contentType, err := parseRequestBody(args, o)
	if err != nil {
		return nil, nil, err
	}
	if body != nil {
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}

	l := &HttpLog{
		Request: &HttpRequestLog{
			Method:      r.Method,
			Url:         u.String(),
			Parameters:  params.logged,
			ContentType: contentType,
			Body:        string(body),
		},
		Deprecated: o.IsDeprecated(),
	}

	result, err := sendWebhook(client, r, o, l)
	return result, l, err
}

// sendWebhook sends the request and records the response, the duration and a failure in the log.
func sendWebhook(client common.HttpClient, r *http.Request, o *Operation, l *HttpLog) (result *common.WebhookResponse, err error) {
	defer func() {
		if err != nil {
			l.Error = err.Error()
		}
	}()

	start := time.Now()
	res, err := client.Do(r)
	if err != nil {
		l.Duration = time.Since(start).Milliseconds()
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()

	// the client wraps an empty body when a timeout is set, so http.NoBody can't be compared
	b, err := io.ReadAll(res.Body)
	l.Duration = time.Since(start).Milliseconds()
	l.Response = newWebhookResponseLog(res, b)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	return parseWebhookResponse(o, res, b)
}

// NewClientLog returns the log of a request that a script sent. res is nil if the request
// failed, then err tells why. The bodies are passed on, because reading them consumes them.
func NewClientLog(r *http.Request, requestBody []byte, res *http.Response, responseBody []byte, duration time.Duration, err error) *HttpLog {
	l := &HttpLog{
		Request: &HttpRequestLog{
			Method:      r.Method,
			Url:         r.URL.String(),
			ContentType: r.Header.Get("Content-Type"),
			Body:        string(requestBody),
		},
		Duration: duration.Milliseconds(),
	}
	for _, name := range slices.Sorted(maps.Keys(r.Header)) {
		raw := strings.Join(r.Header[name], ",")
		l.Request.Parameters = append(l.Request.Parameters, HttpParameter{Name: name, Type: string(ParameterHeader), Raw: &raw})
	}
	if res != nil {
		l.Response = newWebhookResponseLog(res, responseBody)
	}
	if err != nil {
		l.Error = err.Error()
	}
	return l
}

func newWebhookResponseLog(res *http.Response, body []byte) *HttpResponseLog {
	headers := make(map[string]string, len(res.Header))
	for k, v := range res.Header {
		headers[k] = strings.Join(v, ",")
	}
	return &HttpResponseLog{
		StatusCode: res.StatusCode,
		Headers:    headers,
		Body:       string(body),
		Size:       len(body),
	}
}

// parseWebhookResponse validates the response of the receiver against the responses of the
// operation and returns what the script gets.
func parseWebhookResponse(o *Operation, res *http.Response, b []byte) (*common.WebhookResponse, error) {
	resp := o.getResponse(res.StatusCode)
	if resp == nil {
		return nil, fmt.Errorf("no response for '%v' specified", res.StatusCode)
	}

	result := &common.WebhookResponse{
		StatusCode: res.StatusCode,
		Data:       nil,
		Headers:    map[string]any{},
	}

	if len(b) > 0 {
		ct := media.ParseContentType(res.Header.Get("Content-Type"))
		result.Headers["Content-Type"] = ct.String()

		mt := resp.GetContent(ct)
		if mt == nil {
			return nil, fmt.Errorf("content type '%s' for '%v' not specified", ct, res.StatusCode)
		}

		body, err := parseBody(b, ct, mt, false)
		if err != nil {
			return nil, fmt.Errorf("failed to parse response body: %w", err)
		}
		if body != nil {
			result.Data = body.Value
		}
	}

	for name, ref := range resp.Headers {
		if ref.Value == nil {
			continue
		}
		v, err := parseHeader(new(ref.Value.Parameter), res.Header)
		if err != nil {
			return nil, fmt.Errorf("failed to parse header '%v': %w", name, err)
		}
		if v != nil {
			result.Headers[name] = v.Value
		} else {
			result.Headers[name] = nil
		}
	}

	return result, nil
}

// requestParameters are the validated and serialized parameters of a webhook request.
type requestParameters struct {
	header  http.Header
	query   []url.Values
	cookies []string
	// logged are the parameters as the request log shows them
	logged []HttpParameter
}

// parseRequestParameters validates the query, cookies and headers of the webhook arguments
// against the parameters of the operation and its path item and serializes them.
func parseRequestParameters(args common.WebhookArgs, o *Operation) (*requestParameters, error) {
	result := &requestParameters{header: http.Header{}}
	params := operationParameters(o)

	for _, param := range params {
		values, ok := webhookArguments(args, param.Type)
		if !ok {
			log.Warnf("webhook parameter '%s' in %s is not supported and is ignored", param.Name, param.Type)
			continue
		}

		arg, ok := values[param.Name]
		if !ok {
			if param.IsRequired() {
				return nil, fmt.Errorf("required %s parameter %s not found", param.Type, param.Name)
			}
			continue
		}

		ps := parser.Parser{Schema: schema.ConvertToJsonSchema(param.Schema)}
		v, err := ps.Parse(arg)
		if err != nil {
			return nil, fmt.Errorf("failed to parse %s parameter %s: %w", param.Type, param.Name, err)
		}

		if err = result.add(param, v); err != nil {
			return nil, fmt.Errorf("failed to encode %s parameter %s: %w", param.Type, param.Name, err)
		}
	}

	warnUndeclaredArguments(args, params)
	return result, nil
}

func (rp *requestParameters) add(param *Parameter, value any) error {
	var raw string
	switch param.Type {
	case ParameterQuery:
		q, err := encodeQuery(param, value)
		if err != nil {
			return err
		}
		rp.query = append(rp.query, q)
		raw = q.Encode()
	case ParameterCookie:
		c, err := encodeCookie(param, value)
		if err != nil {
			return err
		}
		rp.cookies = append(rp.cookies, (&http.Cookie{Name: param.Name, Value: c}).String())
		raw = c
	case ParameterHeader:
		raw = fmt.Sprintf("%v", value)
		rp.header.Set(param.Name, raw)
	}
	encoded, _ := json.Marshal(value)
	rp.logged = append(rp.logged, HttpParameter{Name: param.Name, Type: string(param.Type), Value: string(encoded), Raw: &raw})
	return nil
}

// addTo puts query and cookies into the request. A query value replaces the values with the
// same name already in the URL, all other values of the URL are kept in their order.
func (rp *requestParameters) addTo(r *http.Request) {
	replaced := map[string]bool{}
	for _, values := range rp.query {
		for name := range values {
			replaced[name] = true
		}
	}

	var parts []string
	for _, pair := range strings.Split(r.URL.RawQuery, "&") {
		name, _, _ := strings.Cut(pair, "=")
		if unescaped, err := url.QueryUnescape(name); pair == "" || (err == nil && replaced[unescaped]) {
			continue
		}
		parts = append(parts, pair)
	}
	for _, values := range rp.query {
		if encoded := values.Encode(); encoded != "" {
			parts = append(parts, encoded)
		}
	}
	r.URL.RawQuery = strings.Join(parts, "&")

	if len(rp.cookies) > 0 {
		r.Header.Set("Cookie", strings.Join(rp.cookies, "; "))
	}
}

// operationParameters returns the parameters of the path item and the operation in declaration
// order, the path item first. The operation wins on the same location and name.
func operationParameters(o *Operation) []*Parameter {
	var pathParams Parameters
	if o.Path != nil {
		pathParams = o.Path.Parameters
	}

	var result []*Parameter
	position := map[string]int{}
	for _, ref := range slices.Concat(pathParams, o.Parameters) {
		param := ref.Value
		if param == nil {
			continue
		}
		// header names are case-insensitive
		key := fmt.Sprintf("%s:%s", param.Type, strings.ToLower(param.Name))
		if i, ok := position[key]; ok {
			result[i] = param
			continue
		}
		position[key] = len(result)
		result = append(result, param)
	}
	return result
}

// webhookArguments returns the script arguments that carry the values of parameters in the
// given location. The location is not supported for webhooks if ok is false.
func webhookArguments(args common.WebhookArgs, in Location) (values map[string]any, ok bool) {
	switch in {
	case ParameterQuery:
		return args.Query, true
	case ParameterCookie:
		return args.Cookies, true
	case ParameterHeader:
		return args.Headers, true
	}
	return nil, false
}

// warnUndeclaredArguments logs every key of query, cookies and headers that no parameter
// declares, because it is not sent. Content-Type is handled by the request body.
func warnUndeclaredArguments(args common.WebhookArgs, params []*Parameter) {
	for _, in := range []Location{ParameterQuery, ParameterCookie, ParameterHeader} {
		values, _ := webhookArguments(args, in)
		for _, name := range slices.Sorted(maps.Keys(values)) {
			if in == ParameterHeader && strings.EqualFold(name, "Content-Type") {
				continue
			}
			declared := slices.ContainsFunc(params, func(p *Parameter) bool {
				return p.Type == in && p.Name == name
			})
			if !declared {
				log.Warnf("webhook %s parameter '%s' is not defined in the spec and is not sent", in, name)
			}
		}
	}
}

// parseRequestBody returns the request body and the content type it is sent with. Without
// data and body an optional request body is not sent, so there is no content type either.
func parseRequestBody(args common.WebhookArgs, o *Operation) ([]byte, string, error) {
	if o.RequestBody == nil || o.RequestBody.Value == nil {
		return nil, "", nil
	}
	rb := o.RequestBody.Value
	if args.Body == "" && args.Data == nil {
		if rb.IsRequired() {
			return nil, "", fmt.Errorf("request body is required")
		}
		return nil, "", nil
	}

	ct, err := requestContentType(args, rb)
	if err != nil {
		return nil, "", err
	}

	if args.Body != "" {
		return []byte(args.Body), ct, nil
	}

	contentType := media.ParseContentType(ct)
	c := rb.GetMedia(contentType)
	if c == nil {
		return nil, "", fmt.Errorf("request body not specified for content type %s", contentType)
	}
	b, err := c.Schema.Marshal(args.Data, contentType)
	if err != nil {
		return nil, "", err
	}
	return b, ct, nil
}

// requestContentType returns the Content-Type of the arguments or, if there is none, the only
// content of the request body.
func requestContentType(args common.WebhookArgs, rb *RequestBody) (string, error) {
	ct, err := getContentType(args.Headers)
	if err != nil || ct != "" {
		return ct, err
	}

	values := slices.Collect(maps.Keys(rb.Content))
	switch len(values) {
	case 0:
		return "", fmt.Errorf("request body content is not specified")
	case 1:
		return values[0], nil
	default:
		return "", fmt.Errorf("multiple request body contents specified: use args.headers to refine")
	}
}
