package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"mokapi/config/static"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime"
	"mokapi/webui"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

type Handler interface {
	http.Handler
	RegisterHealthHandler(path string, h http.Handler)
	RegisterMcpHandler(path string, h http.Handler)
}

type handler struct {
	config        static.Api
	path          string
	base          string
	app           *runtime.App
	fileServer    http.Handler
	index         string
	healthPath    string
	healthHandler http.Handler
	mcpPath       string
	mcpHandler    http.Handler
	router        *mux.Router
	cors          corsPolicy
	// rootFS is the file system the container memory is read from
	rootFS fs.FS
	// startup is how Mokapi was started, GET /api/system/config
	startup StartupReport
}

type info struct {
	Version        string      `json:"version"`
	BuildTime      string      `json:"buildTime"`
	ActiveServices []string    `json:"activeServices,omitempty"`
	Search         featureInfo `json:"search"`
	Playground     featureInfo `json:"playground"`
}

type featureInfo struct {
	Enabled bool `json:"enabled"`
}

type serviceType string

var (
	ServiceHttp      serviceType = "http"
	ServiceKafka     serviceType = "kafka"
	ServiceMail      serviceType = "mail"
	ServiceLdap      serviceType = "ldap"
	ServiceMqtt      serviceType = "mqtt"
	ServiceWebsocket serviceType = "websocket"
)

type service struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Contact     *contact      `json:"contact,omitempty"`
	Version     string        `json:"version,omitempty"`
	Type        serviceType   `json:"type"`
	Status      string        `json:"status,omitempty"`
	Metrics     any           `json:"metrics,omitempty"`
	Items       []serviceItem `json:"items,omitempty"`
	Webhooks    []serviceItem `json:"webhooks,omitempty"`
}

type contact struct {
	Name  string `json:"name"`
	Url   string `json:"url"`
	Email string `json:"email"`
}

type apiError struct {
	Message string `json:"message"`
}

func New(app *runtime.App, config static.Api, options ...Option) Handler {
	h := &handler{
		config: config,
		path:   config.Path,
		base:   config.Base,
		app:    app,
		router: mux.NewRouter(),
		cors:   newCorsPolicy(config.Cors),
		rootFS: os.DirFS("/"),
	}
	for _, option := range options {
		option(h)
	}

	if config.Dashboard {
		webapp := webui.App
		b, err := webapp.ReadFile("dist/index.html")
		if err != nil {
			panic(err)
		}
		h.index = string(b)

		dist, err := fs.Sub(webapp, "dist")
		if err != nil {
			panic(err)
		}

		h.fileServer = http.FileServer(http.FS(dist))
	}

	h.setupHttp()
	h.setupKafka()
	h.setupMqtt()
	h.setupWebsocket()
	h.setupFaker()
	h.setupEvents()
	h.setupPlayground()

	return h
}

func BuildUrl(cfg static.Api) ([]*url.URL, error) {
	var urls []*url.URL
	u, err := url.Parse(fmt.Sprintf("http://:%v%v", cfg.Port, cfg.Path))
	if err != nil {
		return urls, err
	}
	urls = append(urls, u)
	u, err = url.Parse(fmt.Sprintf("http://localhost:%v%v", cfg.Port, cfg.Path))
	if err != nil {
		return urls, err
	}
	urls = append(urls, u)
	return urls, nil
}

func (h *handler) RegisterHealthHandler(path string, handler http.Handler) {
	h.healthPath = path
	h.healthHandler = handler
}

func (h *handler) RegisterMcpHandler(path string, handler http.Handler) {
	h.mcpPath = path
	h.mcpHandler = handler
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.cors.guard(w, r) {
		h.route(w, r)
	}
}

func (h *handler) route(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if h.isApiPreflight(r) {
		h.servePreflight(w, origin)
		return
	}
	if !h.isMethodAllowed(r) {
		http.Error(w, fmt.Sprintf("method %v is not allowed", r.Method), http.StatusMethodNotAllowed)
		return
	}
	h.cors.allowOrigin(w, origin)

	switch p := r.URL.Path; {
	case len(h.path) > 0 && strings.HasPrefix(p, h.path):
		r.URL.Path = r.URL.Path[len(h.path):]
		h.route(w, r)
	case p == "/api/info":
		h.getInfo(w, r)
	case p == "/api/services":
		h.getServices(w, r)
	case strings.HasPrefix(p, "/api/services/mail/"):
		h.handleMailService(w, r)
	case strings.HasPrefix(p, "/api/services/ldap/"):
		h.handleLdapService(w, r)
	case p == "/api/dashboard":
		h.getDashboard(w, r)
	case strings.HasPrefix(p, "/api/metrics"):
		h.getMetrics(w, r)
	case p == "/api/schema/example":
		h.getExampleData(w, r)
	case p == "/api/schema/validate":
		h.validate(w, r)
	case p == "/api/services/http/validate":
		h.validateHttpExchange(w, r)
	case p == "/api/services/websocket/validate":
		h.validateWebsocketMessage(w, r)
	case strings.HasPrefix(p, "/api/system/"):
		h.serveSystem(w, r)
	case strings.HasPrefix(p, "/api/configs"):
		h.handleConfig(w, r)
	case p == "/api/jobs":
		h.getJobs(w, r)
	case strings.HasPrefix(p, "/api/search"):
		h.getSearchResults(w, r)
	case strings.HasPrefix(p, "/api/playground"):
		h.servePlayground(w, r)
	case strings.HasPrefix(p, h.healthPath) && h.healthHandler != nil:
		h.healthHandler.ServeHTTP(w, r)
	case strings.HasPrefix(p, h.mcpPath) && h.mcpHandler != nil:
		h.mcpHandler.ServeHTTP(w, r)
	case strings.HasPrefix(p, "/api/"):
		h.router.ServeHTTP(w, r)
	case h.fileServer != nil:
		if r.Method != "GET" {
			http.Error(w, fmt.Sprintf("method %v is not allowed", r.Method), http.StatusMethodNotAllowed)
			return
		}
		if isAsset(r.URL.Path) {
			r.URL.Path = "/assets/" + filepath.Base(r.URL.Path)
		} else if isImage(r.URL.Path) {
			// don't change url
		} else {
			if len(h.path) > 0 || len(h.base) > 0 {
				base := h.path
				if len(h.base) > 0 {
					base = h.base
				}
				html := strings.Replace(h.index, "<base href=\"/\" />", fmt.Sprintf("<base href=\"%v/\" />", base), 1)
				html = h.replaceMeta(r.URL, html)

				_, err := w.Write([]byte(html))
				if err != nil {
					log.Errorf("unable to write index.html: %v", err)
				}
				return
			} else {
				r.URL.Path = "/"
			}
		}
		h.fileServer.ServeHTTP(w, r)
	default:
		log.Errorf("dashboard file not found: %v", r.URL)
		http.Error(w, "not found", http.StatusNotFound)
	}
}

// isMethodAllowed reports whether the API serves the method of r. Only the routes of the HTTP
// services (overrides of operations) and of the playground (run and stop a script) change state
// with PUT and DELETE, all other routes read with GET or run an action with POST.
func (h *handler) isMethodAllowed(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		return true
	case http.MethodPut, http.MethodDelete:
		p := strings.TrimPrefix(r.URL.Path, h.path)
		return strings.HasPrefix(p, "/api/services/http/") || strings.HasPrefix(p, "/api/playground/")
	default:
		return false
	}
}

// isApiPreflight reports whether r is a CORS preflight request for the REST API, which
// browser clients on another origin (e.g. Storybook) send before a POST with a JSON body.
func (h *handler) isApiPreflight(r *http.Request) bool {
	return r.Method == http.MethodOptions && strings.HasPrefix(strings.TrimPrefix(r.URL.Path, h.path), "/api/")
}

func (h *handler) servePreflight(w http.ResponseWriter, origin string) {
	h.cors.allowOrigin(w, origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) getServices(w http.ResponseWriter, r *http.Request) {
	services := make([]service, 0)

	typ := r.URL.Query().Get("type")

	if typ == "" || typ == "http" {
		services = append(services, getHttpServices(h.app.Http, h.app.Monitor)...)
	}
	if typ == "" || typ == "kafka" {
		services = append(services, getKafkaServices(h.app.Kafka, h.app.Monitor)...)
	}
	if typ == "" || typ == "mail" {
		services = append(services, getMailServices(h.app.Mail, h.app.Monitor)...)
	}
	if typ == "" || typ == "ldap" {
		services = append(services, getLdapServices(h.app.Ldap, h.app.Monitor)...)
	}
	if typ == "" || typ == "mqtt" {
		services = append(services, getMqttServices(h.app.Mqtt, h.app.Monitor)...)
	}
	if typ == "" || typ == "websocket" {
		services = append(services, getWebsocketServices(h.app.Websocket, h.app.Monitor)...)
	}
	slices.SortFunc(services, func(a service, b service) int {
		return strings.Compare(a.Name, b.Name)
	})
	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, services)
}

func writeError(w http.ResponseWriter, err error, status int) {
	log.Error(err)
	respondError(w, err, status)
}

func respondError(w http.ResponseWriter, err error, status int) {
	data, err := json.Marshal(apiError{Message: err.Error()})
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(data)
	if err != nil {
		log.Errorf("write response body failed: %v", err)
	}
}

func (h *handler) getInfo(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	i := info{Version: h.app.Version, BuildTime: h.app.BuildTime, Search: featureInfo{Enabled: h.config.Search.Enabled}, Playground: featureInfo{Enabled: h.config.Playground}}
	if h.app.Http.Len() > 0 {
		i.ActiveServices = append(i.ActiveServices, "http")
	}
	if h.app.Kafka.Len() > 0 {
		i.ActiveServices = append(i.ActiveServices, "kafka")
	}
	if h.app.Mail.Len() > 0 {
		i.ActiveServices = append(i.ActiveServices, "mail")
	}
	if h.app.Ldap.Len() > 0 {
		i.ActiveServices = append(i.ActiveServices, "ldap")
	}
	if h.app.Mqtt.Len() > 0 {
		i.ActiveServices = append(i.ActiveServices, "mqtt")
	}
	if h.app.Websocket.Len() > 0 {
		i.ActiveServices = append(i.ActiveServices, "websocket")
	}

	writeJsonBody(w, i)
}

func write(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, data)
}

// exportAsyncApi writes the AsyncAPI specification of a service as JSON or YAML.
// It responds with 404 if the service has no configuration.
func exportAsyncApi(w http.ResponseWriter, ext string, cfg *asyncapi3.Config) {
	if cfg == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	writeAsyncApi(w, ext, cfg.Export())
}

func writeAsyncApi(w http.ResponseWriter, ext string, spec any) {
	var b []byte
	var err error
	var ct string
	switch ext {
	case "json":
		b, err = json.Marshal(spec)
		ct = "application/json"
	case "yaml":
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		err = enc.Encode(spec)
		if err == nil {
			err = enc.Close()
		}
		b = buf.Bytes()
		ct = "application/yaml"
	}

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(err.Error()))
		return
	}

	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(b)
}

func writeJsonBody(w http.ResponseWriter, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v) // includes newline

	if err != nil {
		writeError(w, err, http.StatusInternalServerError)
		return
	}

	b := bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	_, err = w.Write(b)
	if err != nil {
		log.Errorf("write response body failed: %v", err)
	}
}

func isAsset(path string) bool {
	return strings.Contains(path, "/assets/")
}

func isImage(path string) bool {
	str := filepath.Ext(path)
	switch str {
	case ".jpg", ".jpeg", ".png", ".svg":
		return true
	default:
		return false
	}
}

func getPageInfo(r *http.Request) (index int, limit int, err error) {
	limit = 10

	sIndex := getQueryParamInsensitive(r.URL.Query(), searchIndex)
	if sIndex != "" {
		index, err = strconv.Atoi(sIndex)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid query parameter 'index': must be a number")
		}
	}
	sLimit := getQueryParamInsensitive(r.URL.Query(), searchLimit)
	if sLimit != "" {
		limit, err = strconv.Atoi(sLimit)
		if err != nil {
			return 0, 0, fmt.Errorf("invalid query parameter 'limit': must be a number")
		}
	}
	return
}
