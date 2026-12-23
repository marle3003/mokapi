package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/export/bruno"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/schema"
	"mokapi/runtime"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/mux"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

type httpInfo struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Version     string        `json:"version,omitempty"`
	Contact     *contact      `json:"contact,omitempty"`
	Servers     []server      `json:"servers,omitempty"`
	Paths       []pathItem    `json:"paths,omitempty"`
	Webhooks    []webhookItem `json:"webhooks,omitempty"`
	Tags        []tag         `json:"tags,omitempty"`
	Configs     []config      `json:"configs,omitempty"`
}

type webhookItem struct {
	Name        string                 `json:"name"`
	Summary     string                 `json:"summary,omitempty"`
	Description string                 `json:"description,omitempty"`
	Operations  []webhookOperationInfo `json:"operations,omitempty"`
}

type webhookOperationInfo struct {
	Method      string   `json:"method"`
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	OperationId string   `json:"operationId,omitempty"`
	Deprecated  bool     `json:"deprecated"`
	Tags        []string `json:"tags,omitempty"`
}

type pathItem struct {
	Path        string          `json:"path"`
	Summary     string          `json:"summary,omitempty"`
	Description string          `json:"description,omitempty"`
	Status      string          `json:"status"`
	Errors      []errorData     `json:"errors,omitempty"`
	Operations  []operationInfo `json:"operations,omitempty"`
}

type operationInfo struct {
	Method      string   `json:"method"`
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	OperationId string   `json:"operationId,omitempty"`
	Deprecated  bool     `json:"deprecated"`
	Tags        []string `json:"tags,omitempty"`
	// Streaming is true if a response is sent as a sequence of items, e.g. server-sent events
	Streaming bool          `json:"streaming,omitempty"`
	Status    string        `json:"status"`
	Errors    []errorData   `json:"errors,omitempty"`
	Metrics   httpMetrics   `json:"metrics"`
	Override  *overrideInfo `json:"override,omitempty"`
}

type operation struct {
	Method      string                `json:"method"`
	Path        string                `json:"path,omitempty"`
	Summary     string                `json:"summary,omitempty"`
	Description string                `json:"description,omitempty"`
	OperationId string                `json:"operationId,omitempty"`
	Deprecated  bool                  `json:"deprecated"`
	RequestBody *requestBody          `json:"requestBody,omitempty"`
	Parameters  []param               `json:"parameters,omitempty"`
	Responses   []response            `json:"responses,omitempty"`
	Security    []securityRequirement `json:"security,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	Status      string                `json:"status"`
	Errors      []errorData           `json:"errors,omitempty"`
	Metrics     *httpMetrics          `json:"metrics,omitempty"`
	Override    *overrideInfo         `json:"override,omitempty"`
}

// overrideInfo is the override of an operation, Delay is in milliseconds.
type overrideInfo struct {
	StatusCode int       `json:"statusCode,omitempty"`
	Delay      int64     `json:"delay,omitempty"`
	Since      time.Time `json:"since"`
}

// overrideResult is an override together with the operation it belongs to.
type overrideResult struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	overrideInfo
}

// overrideRequest is the body of PUT .../override, Delay is in milliseconds.
type overrideRequest struct {
	StatusCode int   `json:"statusCode"`
	Delay      int64 `json:"delay"`
}

type errorData struct {
	Message string `json:"message"`
}

type param struct {
	Name          string         `json:"name"`
	Type          string         `json:"type"`
	Description   string         `json:"description,omitempty"`
	Required      bool           `json:"required"`
	Deprecated    bool           `json:"deprecated"`
	Style         string         `json:"style,omitempty"`
	Explode       bool           `json:"explode"`
	AllowReserved bool           `json:"allowReserved"`
	Schema        *openapiSchema `json:"schema"`
}

type response struct {
	StatusCode  string      `json:"statusCode"`
	Description string      `json:"description"`
	Contents    []mediaType `json:"contents,omitempty"`
	Headers     []header    `json:"headers,omitempty"`
}

type header struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      *openapiSchema `json:"schema"`
}

type requestBody struct {
	Description string      `json:"description"`
	Contents    []mediaType `json:"contents,omitempty"`
	Required    bool        `json:"required"`
}

type mediaType struct {
	Type   string         `json:"type"`
	Schema *openapiSchema `json:"schema"`
}

type server struct {
	Url         string `json:"url"`
	Description string `json:"description"`
}

type securityRequirement map[string]securityScheme

type securityScheme struct {
	Scopes  []string `json:"scopes"`
	Configs any      `json:"configs"`
}

type tag struct {
	Name        string `yaml:"name" json:"name"`
	Summary     string `yaml:"summary" json:"summary"`
	Description string `yaml:"description" json:"description"`
	Parent      string `yaml:"parent" json:"parent"`
	Kind        string `yaml:"kind" json:"kind"`
}

type httpMetrics struct {
	Requests      float64 `json:"requests_total"`
	RequestErrors float64 `json:"requests_errors_total"`
	LastRequest   float64 `json:"request_timestamp"`
}

type openapiSchema struct {
	*schema.Schema
}

func getHttpServices(s *runtime.HttpStore, m *monitor.Monitor) []service {
	list := s.List()
	result := make([]service, 0, len(list))
	for _, hs := range list {
		cfg := hs.Config()
		if cfg == nil {
			continue
		}
		s := service{
			Name:        cfg.Info.Name,
			Description: cfg.Info.Description,
			Version:     cfg.Info.Version,
			Type:        ServiceHttp,
			Status:      cfg.GetStatus().String(),
			Items:       getHttpItems(cfg),
			Webhooks:    getHttpWebhookItems(cfg),
		}

		if cfg.Info.Summary != "" {
			s.Description = cfg.Info.Summary
		}

		if cfg.Info.Contact != nil {
			c := cfg.Info.Contact
			s.Contact = &contact{
				Name:  c.Name,
				Url:   c.Url,
				Email: c.Email,
			}
		}

		s.Metrics = httpMetrics{
			Requests:      m.Http.RequestCounter.Sum(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
			RequestErrors: m.Http.RequestErrorCounter.Sum(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
			LastRequest:   m.Http.LastRequest.Max(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
		}

		result = append(result, s)
	}
	return result
}

func (h *handler) setupHttp() {
	r := h.router.PathPrefix("/api/services/http").Subrouter()

	r.HandleFunc("", h.getHttpServices).Methods(http.MethodGet)
	r.HandleFunc("/{api}", h.getHttpApi).Methods(http.MethodGet)
	r.HandleFunc("/{api}/openapi.{ext}", h.exportHttp).Methods(http.MethodGet)
	r.HandleFunc("/{api}/bruno.{format}", h.exportHttpBruno).Methods(http.MethodGet)
	r.HandleFunc("/{api}/operations", h.getHttpOperations).Methods(http.MethodGet)
	r.HandleFunc("/{api}/override", h.getHttpOverride).Methods(http.MethodGet)
	r.HandleFunc("/{api}/override", h.setHttpOverride).Methods(http.MethodPut)
	r.HandleFunc("/{api}/override", h.removeHttpOverride).Methods(http.MethodDelete)
	r.HandleFunc("/{api}/webhooks", h.getHttpWebhooks).Methods(http.MethodGet)
}

func (h *handler) getHttpServices(w http.ResponseWriter, _ *http.Request) {
	services := getHttpServices(h.app.Http, h.app.Monitor)
	write(w, services)
}

func (h *handler) getHttpApi(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	info := h.app.Http.Get(vars["api"])
	if info == nil {
		w.WriteHeader(404)
		return
	}
	cfg, files := info.Snapshot()
	if cfg == nil {
		w.WriteHeader(404)
		return
	}

	write(w, h.getHttpService(cfg, files, info.Overrides()))
}

func (h *handler) getHttpOperations(w http.ResponseWriter, r *http.Request) {
	info, cfg := h.httpInfoOrNotFound(w, r)
	if cfg == nil {
		return
	}

	method := r.URL.Query().Get("method")
	p := r.URL.Query().Get("path")
	result := getOperations(cfg, p, method, h.app.Monitor.Http, info.Overrides())
	write(w, result)
}

// httpOperationOrFail returns the API and the method and path (as written in the specification)
// of the operation the request addresses with its query. It answers 404 if the API or the
// operation does not exist and 400 if the query is incomplete, and returns false.
func (h *handler) httpOperationOrFail(w http.ResponseWriter, r *http.Request) (info *runtime.HttpInfo, method, path string, ok bool) {
	info, cfg := h.httpInfoOrNotFound(w, r)
	if cfg == nil {
		return nil, "", "", false
	}
	method, path = r.URL.Query().Get("method"), r.URL.Query().Get("path")
	for name, value := range map[string]string{"method": method, "path": path} {
		if value == "" {
			writeError(w, fmt.Errorf("query parameter %v is required", name), http.StatusBadRequest)
			return nil, "", "", false
		}
	}
	if err := openapi.RequireOperation(cfg, method, path); err != nil {
		writeError(w, err, http.StatusNotFound)
		return nil, "", "", false
	}
	return info, method, path, true
}

func (h *handler) getHttpOverride(w http.ResponseWriter, r *http.Request) {
	info, method, path, ok := h.httpOperationOrFail(w, r)
	if !ok {
		return
	}
	o, found := info.Overrides().Get(method, path)
	if !found {
		writeError(w, fmt.Errorf("no override for %v", operationLabel(method, path)), http.StatusNotFound)
		return
	}
	write(w, newOverrideResult(method, path, o))
}

func (h *handler) setHttpOverride(w http.ResponseWriter, r *http.Request) {
	info, method, path, ok := h.httpOperationOrFail(w, r)
	if !ok {
		return
	}
	var req overrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, fmt.Errorf("invalid body: %w", err), http.StatusBadRequest)
		return
	}
	o := openapi.Override{StatusCode: req.StatusCode, Delay: time.Duration(req.Delay) * time.Millisecond}
	if err := openapi.ValidateOverride(info.Config(), method, path, o); err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}
	o = info.Overrides().Set(method, path, o)
	log.Infof("override of %v in API '%v' set: status %v, delay %v", operationLabel(method, path), info.Config().Info.Name, o.StatusCode, o.Delay)
	write(w, newOverrideResult(method, path, o))
}

func (h *handler) removeHttpOverride(w http.ResponseWriter, r *http.Request) {
	info, method, path, ok := h.httpOperationOrFail(w, r)
	if !ok {
		return
	}
	info.Overrides().Remove(method, path)
	log.Infof("override of %v in API '%v' removed", operationLabel(method, path), info.Config().Info.Name)
	w.WriteHeader(http.StatusNoContent)
}

// operationLabel names an operation in messages, e.g. "GET /pets/{petId}".
func operationLabel(method, path string) string {
	return strings.ToUpper(method) + " " + path
}

// getOverrideInfo returns the override of an operation, nil if it has none.
func getOverrideInfo(overrides *openapi.OverrideRegistry, method, path string) *overrideInfo {
	o, ok := overrides.Get(method, path)
	if !ok {
		return nil
	}
	return newOverrideInfo(o)
}

func newOverrideInfo(o openapi.Override) *overrideInfo {
	return &overrideInfo{StatusCode: o.StatusCode, Delay: o.Delay.Milliseconds(), Since: o.Since}
}

func newOverrideResult(method, path string, o openapi.Override) overrideResult {
	return overrideResult{Method: strings.ToLower(method), Path: path, overrideInfo: *newOverrideInfo(o)}
}

func (h *handler) getHttpWebhooks(w http.ResponseWriter, r *http.Request) {
	_, cfg := h.httpInfoOrNotFound(w, r)
	if cfg == nil {
		return
	}

	write(w, getWebhookOperations(cfg, r.URL.Query().Get("name"), r.URL.Query().Get("method")))
}

// httpInfoOrNotFound returns the API in the request and its config. It answers 404 and returns
// nil for the config if the API or its config does not exist.
func (h *handler) httpInfoOrNotFound(w http.ResponseWriter, r *http.Request) (*runtime.HttpInfo, *openapi.Config) {
	info := h.app.Http.Get(mux.Vars(r)["api"])
	if info == nil {
		w.WriteHeader(404)
		return nil, nil
	}
	cfg := info.Config()
	if cfg == nil {
		w.WriteHeader(404)
		return nil, nil
	}
	return info, cfg
}

func (h *handler) getHttpService(s *openapi.Config, configs []*dynamic.Config, overrides *openapi.OverrideRegistry) httpInfo {
	result := httpInfo{
		Name:        s.Info.Name,
		Description: s.Info.Description,
		Version:     s.Info.Version,
	}

	if s.Info.Contact != nil {
		result.Contact = &contact{
			Name:  s.Info.Contact.Name,
			Url:   s.Info.Contact.Url,
			Email: s.Info.Contact.Email,
		}
	}

	for _, item := range s.Servers {
		result.Servers = append(result.Servers, server{
			Url:         item.Url,
			Description: item.Description,
		})
	}

	if s.Paths != nil {
		for it := s.Paths.Iter(); it.Next(); {
			path := it.Key()
			p := it.Value()
			if p.Value == nil {
				continue
			}
			pi := pathItem{
				Path:        path,
				Summary:     p.Value.Summary,
				Description: p.Value.Description,
				Status:      p.Value.Status.String(),
			}
			if len(p.Summary) > 0 {
				pi.Summary = p.Summary
			}
			if len(p.Description) > 0 {
				pi.Description = p.Description
			}

			for _, err := range p.Value.Errors {
				pi.Errors = append(pi.Errors, errorData{Message: err.Message})
			}

			for method, o := range p.Value.Operations() {
				data := httpMetrics{
					Requests: h.app.Monitor.Http.RequestCounter.Sum(metrics.NewQuery(
						metrics.ByLabel("service", s.Info.Name),
						metrics.ByLabel("endpoint", p.Value.Path),
						metrics.ByLabel("method", method),
					)),
					RequestErrors: h.app.Monitor.Http.RequestErrorCounter.Sum(metrics.NewQuery(
						metrics.ByLabel("service", s.Info.Name),
						metrics.ByLabel("endpoint", p.Value.Path),
						metrics.ByLabel("method", method),
					)),
					LastRequest: h.app.Monitor.Http.LastRequest.Max(metrics.NewQuery(
						metrics.ByLabel("service", s.Info.Name),
						metrics.ByLabel("endpoint", p.Value.Path),
						metrics.ByLabel("method", method),
					)),
				}

				pi.Operations = append(pi.Operations, operationInfo{
					Method:      strings.ToLower(method),
					Summary:     o.Summary,
					Description: o.Description,
					OperationId: o.OperationId,
					Deprecated:  o.IsDeprecated(),
					Tags:        o.Tags,
					Streaming:   o.HasStreamingResponse(),
					Status:      o.Status.String(),
					Errors:      getErrors(o.Errors),
					Metrics:     data,
					Override:    getOverrideInfo(overrides, method, p.Value.Path),
				})
			}
			result.Paths = append(result.Paths, pi)
		}

		for _, t := range s.Tags {
			result.Tags = append(result.Tags, tag{
				Name:        t.Name,
				Summary:     t.Summary,
				Description: t.Description,
				Parent:      t.Parent,
				Kind:        t.Kind,
			})
		}
	}

	for _, name := range slices.Sorted(maps.Keys(s.Webhooks)) {
		if w := s.Webhooks[name]; w != nil && w.Value != nil {
			result.Webhooks = append(result.Webhooks, newWebhookItem(name, w))
		}
	}

	result.Configs = getConfigs(configs)

	return result
}

// newWebhookItem converts a webhook to its dashboard representation.
func newWebhookItem(name string, w *openapi.PathRef) webhookItem {
	wi := webhookItem{
		Name:        name,
		Summary:     w.Value.Summary,
		Description: w.Value.Description,
	}
	if len(w.Summary) > 0 {
		wi.Summary = w.Summary
	}
	if len(w.Description) > 0 {
		wi.Description = w.Description
	}
	for _, method := range slices.Sorted(maps.Keys(w.Value.Operations())) {
		o := w.Value.Operation(method)
		wi.Operations = append(wi.Operations, webhookOperationInfo{
			Method:      strings.ToLower(method),
			Summary:     o.Summary,
			Description: o.Description,
			OperationId: o.OperationId,
			Deprecated:  o.IsDeprecated(),
			Tags:        o.Tags,
		})
	}
	return wi
}

// operationMethods returns the given method, or all methods of the path sorted if none is given.
func operationMethods(p *openapi.Path, method string) []string {
	if method != "" {
		return []string{method}
	}
	return slices.Sorted(maps.Keys(p.Operations()))
}

func getOperations(s *openapi.Config, path, method string, monitor *monitor.Http, overrides *openapi.OverrideRegistry) []operation {
	var paths []string
	if path != "" {
		paths = append(paths, path)
	} else {
		paths = s.Paths.Keys()
	}

	operations := make([]operation, 0, len(paths))
	for _, ps := range paths {

		p, ok := s.Paths.Get(ps)
		if !ok || p.Value == nil {
			continue
		}

		for _, m := range operationMethods(p.Value, method) {
			o := p.Value.Operation(m)
			if o == nil {
				continue
			}

			op := newOperation(s, p.Value, m, o)
			op.Path = ps
			op.Override = getOverrideInfo(overrides, m, ps)

			op.Metrics = &httpMetrics{
				Requests: monitor.RequestCounter.Sum(metrics.NewQuery(
					metrics.ByLabel("service", s.Info.Name),
					metrics.ByLabel("endpoint", p.Value.Path),
					metrics.ByLabel("method", m),
				)),
				RequestErrors: monitor.RequestErrorCounter.Sum(metrics.NewQuery(
					metrics.ByLabel("service", s.Info.Name),
					metrics.ByLabel("endpoint", p.Value.Path),
					metrics.ByLabel("method", m),
				)),
				LastRequest: monitor.LastRequest.Max(metrics.NewQuery(
					metrics.ByLabel("service", s.Info.Name),
					metrics.ByLabel("endpoint", p.Value.Path),
					metrics.ByLabel("method", m),
				)),
			}

			operations = append(operations, op)
		}
	}
	return operations
}

// newOperation converts an operation of a path item, a path or a webhook, to its dashboard
// representation without path and metrics.
func newOperation(s *openapi.Config, p *openapi.Path, method string, o *openapi.Operation) operation {
	op := operation{
		Method:      strings.ToLower(method),
		Summary:     o.Summary,
		Description: o.Description,
		OperationId: o.OperationId,
		Deprecated:  o.IsDeprecated(),
		Tags:        o.Tags,
		Status:      o.Status.String(),
	}
	if o.RequestBody != nil && o.RequestBody.Value != nil {
		op.RequestBody = &requestBody{
			Description: o.RequestBody.Value.Description,
			Required:    o.RequestBody.Value.IsRequired(),
		}
		if len(o.RequestBody.Summary) > 0 {
			op.Summary = o.RequestBody.Summary
		}

		for ct, rb := range o.RequestBody.Value.Content {
			op.RequestBody.Contents = append(op.RequestBody.Contents, mediaType{
				Type:   ct,
				Schema: toOpenApiSchema(rb.Schema),
			})
		}
	}
	op.Parameters = getParameters(p.Parameters)
	op.Parameters = append(op.Parameters, getParameters(o.Parameters)...)

	if o.Responses != nil {
		for it := o.Responses.Iter(); it.Next(); {
			statusCode := it.Key()
			r := it.Value()
			if r.Value == nil {
				continue
			}
			res := response{
				StatusCode:  statusCode,
				Description: r.Value.Description,
			}
			if len(r.Description) > 0 {
				res.Description = r.Description
			}

			for ct, r := range r.Value.Content {
				res.Contents = append(res.Contents, mediaType{
					Type:   ct,
					Schema: toOpenApiSchema(r.Schema),
				})
			}
			for name, h := range r.Value.Headers {
				if h.Value == nil {
					continue
				}

				hi := header{
					Name:        name,
					Description: h.Value.Description,
					Schema:      toOpenApiSchema(h.Value.Schema),
				}
				if len(h.Description) > 0 {
					hi.Description = h.Description
				}

				res.Headers = append(res.Headers, hi)
			}

			op.Responses = append(op.Responses, res)
		}
	}

	for _, sec := range s.SecurityOf(o) {
		req := securityRequirement{}
		for n, scopes := range sec {
			secConfig := s.Components.SecuritySchemes[n]
			scheme := securityScheme{
				Scopes:  scopes,
				Configs: secConfig,
			}
			req[n] = scheme
		}
		op.Security = append(op.Security, req)
	}
	if o.Errors != nil {
		for _, err := range o.Errors {
			op.Errors = append(op.Errors, errorData{Message: err.Message})
		}
	}
	return op
}

// getWebhookOperations returns the operations of the webhook name, or of all webhooks sorted by
// name, filtered by method.
func getWebhookOperations(s *openapi.Config, name, method string) []operation {
	var names []string
	if name != "" {
		names = append(names, name)
	} else {
		names = slices.Sorted(maps.Keys(s.Webhooks))
	}

	operations := make([]operation, 0, len(names))
	for _, n := range names {
		w, ok := s.Webhooks[n]
		if !ok || w == nil || w.Value == nil {
			continue
		}

		for _, m := range operationMethods(w.Value, method) {
			o := w.Value.Operation(m)
			if o == nil {
				continue
			}
			operations = append(operations, newOperation(s, w.Value, m, o))
		}
	}
	return operations
}

func getParameters(params openapi.Parameters) (result []param) {
	for _, p := range params {
		if p.Value == nil {
			continue
		}

		pi := param{
			Name:          p.Value.Name,
			Type:          string(p.Value.Type),
			Description:   p.Value.Description,
			Required:      p.Value.IsRequired(),
			Deprecated:    p.Value.IsDeprecated(),
			Style:         p.Value.Style,
			Explode:       p.Value.IsExplode(),
			AllowReserved: p.Value.IsAllowReserved(),
			Schema:        toOpenApiSchema(p.Value.Schema),
		}
		if len(p.Description) > 0 {
			pi.Description = p.Description
		}

		result = append(result, pi)
	}
	return
}

func getErrors(err []openapi.Error) []errorData {
	var errData []errorData
	for _, e := range err {
		errData = append(errData, errorData{Message: e.Message})
	}
	return errData
}

func (h *handler) exportHttp(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	info := h.app.Http.Get(vars["api"])
	if info == nil {
		w.WriteHeader(404)
		return
	}
	s := info.Config()
	if s == nil {
		w.WriteHeader(404)
		return
	}

	e := s.Export()

	ext := vars["ext"]
	var b []byte
	var err error
	var ct string
	switch ext {
	case "json":
		b, err = json.Marshal(e)
		ct = "application/json"
		break
	case "yaml":
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		err = enc.Encode(e)
		if err != nil {
			err = enc.Close()
		}
		b = buf.Bytes()
		ct = "application/yaml"
	}

	if err != nil {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(err.Error()))
		return
	}

	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(b)
}

func (h *handler) exportHttpBruno(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	info := h.app.Http.Get(vars["api"])
	if info == nil {
		w.WriteHeader(404)
		return
	}
	s := info.Config()
	if s == nil {
		w.WriteHeader(404)
		return
	}

	baseUrl, err := brunoBaseUrl(r)
	if err != nil {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	opt := openapi.BrunoExportOptions{BaseUrl: baseUrl}

	qFolderArrangement := r.URL.Query().Get("folderArrangement")
	if qFolderArrangement != "" {
		switch qFolderArrangement {
		case "paths":
			opt.FolderArrangement = openapi.PathFolderArrangement
		default:
			opt.FolderArrangement = openapi.TagsFolderArrangement
		}
	}

	qItemName := r.URL.Query().Get("itemName")
	if qItemName != "" {
		switch qItemName {
		case "path":
			opt.HttpItemName = openapi.PathHttpItemName
		default:
			opt.HttpItemName = openapi.SummaryHttpItemName
		}
	}

	c, err := s.ExportBruno(opt)
	if err != nil {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(err.Error()))
		return
	}
	writeBruno(w, c, s.Info.Name)
}

// brunoBaseUrl returns the host that servers without hostname are completed with in a Bruno
// collection: the query parameter baseUrl, otherwise the host of the request.
func brunoBaseUrl(r *http.Request) (string, error) {
	if q := r.URL.Query().Get("baseUrl"); q != "" {
		return url.QueryUnescape(q)
	}
	if r.Host != "" {
		return r.Host, nil
	}
	return "localhost", nil
}

func writeBruno(w http.ResponseWriter, c bruno.Collection, serviceName string) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	err := enc.Encode(c)
	if err == nil {
		err = enc.Close()
	}
	if err != nil {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(err.Error()))
		return
	}

	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.yaml\"", serviceName))
	_, _ = w.Write(buf.Bytes())
}

func toOpenApiSchema(s *schema.Schema) *openapiSchema {
	if s == nil {
		return nil
	}
	return &openapiSchema{Schema: s}
}

func (s *openapiSchema) MarshalJSON() ([]byte, error) {
	e := schema.Encoder{KeepRef: true}
	return e.ToJSON(s.Schema)
}
