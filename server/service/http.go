package service

import (
	"cmp"
	"context"
	"crypto/tls"
	"fmt"
	"maps"
	"mokapi/engine/callchain"
	"mokapi/lib"
	"mokapi/providers/openapi"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"mokapi/server/cert"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

type HttpServer struct {
	server   *http.Server
	ln       net.Listener
	handlers map[string]*HttpHost
	eh       events.Handler
	m        sync.RWMutex
	isTls    bool
}

type HttpService struct {
	Url        *url.URL
	Handler    openapi.Handler
	Name       string
	IsInternal bool
}

type HttpHost struct {
	Paths map[string]HttpServices
}

type HttpServices map[string]*HttpService

func NewHttpServer(port string, eh events.Handler) *HttpServer {
	s := &HttpServer{
		server:   &http.Server{Addr: fmt.Sprintf(":%v", port)},
		handlers: map[string]*HttpHost{},
		eh:       eh,
		isTls:    false,
	}
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	s.server = &http.Server{
		Addr:      fmt.Sprintf(":%v", port),
		Handler:   s,
		Protocols: &protocols,
	}
	return s
}

func NewHttpServerTls(port string, store *cert.Store, eh events.Handler) *HttpServer {
	s := NewHttpServer(port, eh)
	s.server.TLSConfig = &tls.Config{
		GetCertificate: store.GetCertificate,
		MinVersion:     tls.VersionTLS12,
		MaxVersion:     tls.VersionTLS13,
	}
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)

	s.server.Protocols = &protocols
	s.isTls = true
	return s
}

func (s *HttpServer) AddOrUpdate(service *HttpService) error {
	s.m.Lock()
	defer s.m.Unlock()

	hostname := service.Url.Hostname()
	host, ok := s.handlers[hostname]
	if !ok {

		log.Infof("adding new %s host '%s' on binding %s", s.getProto(), hostname, s.server.Addr)
		host = &HttpHost{Paths: map[string]HttpServices{}}
		s.handlers[hostname] = host
	}

	path := service.Url.Path
	if len(path) == 0 {
		path = "/"
	}

	services, ok := host.Paths[path]
	if !ok {
		services = HttpServices{}
		host.Paths[path] = services
	}

	return services.Add(service, s.server.Addr, path)
}

func (s *HttpServer) RemoveUrl(u *url.URL) {
	s.m.Lock()
	defer s.m.Unlock()

	hostname := u.Hostname()
	if host, ok := s.handlers[hostname]; ok {
		path := u.Path
		if len(path) == 0 {
			path = "/"
		}
		delete(host.Paths, path)
		if len(host.Paths) == 0 {
			delete(s.handlers, hostname)
		}
	}
}

func (s *HttpServer) Remove(name string) {
	s.m.Lock()
	defer s.m.Unlock()

	for hostname, host := range s.handlers {
		for path, services := range host.Paths {
			_, ok := services[name]
			if ok {
				log.Infof("removing service '%v' on binding %v on path %v", name, s.server.Addr, path)
				delete(services, name)
			}
			if len(services) == 0 {
				delete(host.Paths, path)
			}
		}
		if len(host.Paths) == 0 {
			delete(s.handlers, hostname)
		}
	}
}

// Start binds the port before it returns, so a bind error reaches the caller and the port
// accepts connections as soon as Start returns.
func (s *HttpServer) Start() error {
	ln, err := net.Listen("tcp", s.server.Addr)
	if err != nil {
		return err
	}
	s.ln = ln

	go func() {
		var err error
		switch {
		case s.isTls:
			err = s.server.ServeTLS(ln, "", "")
		default:
			err = s.server.Serve(ln)
		}
		if !errors.Is(err, http.ErrServerClosed) {
			log.Errorf("failed to serve %s server %s: %s", s.getProto(), s.server.Addr, err)
		}
	}()
	return nil
}

func (s *HttpServer) Stop() {
	err := s.server.Close()
	if err != nil {
		log.Errorf("failed to stop %s server %s: %s", s.getProto(), s.server.Addr, err)
	}
	// Serve only learns about the listener once its goroutine runs, so Close alone can leave the port open.
	if s.ln != nil {
		_ = s.ln.Close()
	}
}

func (s *HttpServer) CanClose() bool {
	s.m.RLock()
	defer s.m.RUnlock()

	return len(s.handlers) == 0
}

func (s *HttpServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(context.WithValue(r.Context(), "time", time.Now()))

	// A request that a script sent to its own mock is part of the call the script waits for. The
	// handlers run on this goroutine, so it works for the call until the request is done.
	if call := callchain.FromAddress(r.RemoteAddr); call != nil {
		defer callchain.Enter(call)()
	}

	httpError := s.dispatchRequest(w, r)
	if httpError != nil {
		serveError(w, r, httpError, s.eh)
	}
}

type logHttpRequestContext struct {
	logged bool
}

func (s *HttpServer) dispatchRequest(rw http.ResponseWriter, r *http.Request) *openapi.HttpError {
	hostname, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		hostname = r.Host
	}

	r = r.WithContext(context.WithValue(r.Context(), "logHttpRequestContext", &logHttpRequestContext{logged: false}))

	var httpError *openapi.HttpError
	if services, ok := s.matchHost(hostname, r); ok {
		httpError = s.serve(services, rw, r)
		if httpError == nil || httpError.StatusCode != http.StatusNotFound {
			return httpError
		}
	}

	// any host
	if services, ok := s.matchHost("", r); ok {
		httpError = s.serve(services, rw, r)
		if httpError == nil || httpError.StatusCode != http.StatusNotFound {
			return httpError
		}
	}

	// try every host
	for _, services := range s.matchEveryHost(r) {
		httpError = s.serve(services, rw, r)
		if httpError == nil || httpError.StatusCode != http.StatusNotFound {
			return httpError
		}
	}

	if httpError != nil {
		return httpError
	}

	return &openapi.HttpError{
		StatusCode: http.StatusNotFound,
		Message:    fmt.Sprintf("There was no service listening at %s", lib.GetUrl(r)),
		Traits:     openapi.NewRequestTraits(),
	}
}

// matchHost and matchEveryHost look up services under the read lock and return copies, so the
// caller invokes the handlers without holding the lock. A handler (e.g. a script) may trigger
// config changes that need the write lock.
func (s *HttpServer) matchHost(hostname string, r *http.Request) (map[string][]*HttpService, bool) {
	s.m.RLock()
	defer s.m.RUnlock()

	host, ok := s.handlers[hostname]
	if !ok {
		return nil, false
	}
	return matchPath(host.Paths, r), true
}

func (s *HttpServer) matchEveryHost(r *http.Request) []map[string][]*HttpService {
	s.m.RLock()
	defer s.m.RUnlock()

	var result []map[string][]*HttpService
	for _, host := range s.handlers {
		result = append(result, matchPath(host.Paths, r))
	}
	return result
}

func (s *HttpServer) serve(services map[string][]*HttpService, rw http.ResponseWriter, r *http.Request) *openapi.HttpError {
	keys := slices.Collect(maps.Keys(services))
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Compare(len(a), len(b))
	})

	var httpError *openapi.HttpError
	for _, key := range keys {
		r = r.WithContext(context.WithValue(r.Context(), "servicePath", key))
		for _, service := range services[key] {
			if !service.IsInternal {
				ctx := r.Context().Value("logHttpRequestContext").(*logHttpRequestContext)
				if !ctx.logged {
					ctx.logged = true
					events.LogOnly().Infof("processing %s request %s %s", s.getProto(), r.Method, lib.GetUrl(r))
				}
			}

			if service.Handler == nil {
				return &openapi.HttpError{
					StatusCode: http.StatusInternalServerError,
					Message:    fmt.Sprintf("Handler is nil for %s", lib.GetUrl(r)),
					Traits:     openapi.NewRequestTraits(),
				}
			}

			httpError = service.Handler.ServeHTTP(rw, r)
			if httpError == nil || httpError.StatusCode != http.StatusNotFound {
				return httpError
			}
		}
	}

	if httpError != nil {
		return httpError
	}

	return &openapi.HttpError{
		StatusCode: http.StatusNotFound,
		Message:    fmt.Sprintf("There was no service listening at %s", lib.GetUrl(r)),
		Traits:     openapi.NewRequestTraits(),
	}
}

func (s *HttpServer) getProto() string {
	if s.isTls {
		return "HTTPS"
	}
	return "HTTP"
}

func matchPath(paths map[string]HttpServices, r *http.Request) map[string][]*HttpService {
	results := map[string][]*HttpService{}
	for path, services := range paths {
		if strings.HasPrefix(strings.ToLower(r.URL.Path), strings.ToLower(path)) {
			results[path] = append(results[path], slices.Collect(maps.Values(services))...)
		}
	}
	return results
}

func serveError(w http.ResponseWriter, r *http.Request, err error, eh events.Handler) {
	status := http.StatusInternalServerError
	var msg string

	var hErr *openapi.HttpError
	if errors.As(err, &hErr) {
		status = hErr.StatusCode
		for k, values := range hErr.Header {
			for _, v := range values {
				w.Header().Add(k, v)
			}
		}
		msg = hErr.Message
	} else {
		msg = fmt.Sprintf("%s %v", err.Error(), lib.GetUrl(r))
	}

	entry := events.LogOnly().WithFields(log.Fields{"url": r.URL, "method": r.Method, "status": status})
	entry.Info(msg)
	http.Error(w, formatMessageForResponse(msg), status)

	body, _ := openapi.ReadAllBody(r)
	l := &openapi.HttpLog{
		Request: &openapi.HttpRequestLog{
			Method:      r.Method,
			Url:         lib.GetUrl(r),
			ContentType: r.Header.Get("Content-Type"),
			Body:        openapi.BytesToString(body),
		},
		Response: &openapi.HttpResponseLog{
			Headers:    map[string]string{"Content-Type": w.Header().Get("Content-Type")},
			StatusCode: status,
			Body:       msg,
			Size:       len([]byte(msg)),
		},
		ClientIP: lib.ClientIP(r),
		Error:    msg,
	}

	for k, v := range r.Header {
		raw := strings.Join(v, ",")
		p := openapi.HttpParameter{
			Name: k,
			Type: string(openapi.ParameterHeader),
			Raw:  &raw,
		}
		l.Request.Parameters = append(l.Request.Parameters, p)
	}

	traits := openapi.NewRequestTraits()
	if hErr != nil {
		traits = hErr.Traits
		l.Api = traits.GetName()
		l.Path = traits.Get("path")
		l.Trace = hErr.Trace
		l.Validation = hErr.Validation
		for k, v := range hErr.Header {
			l.Response.Headers[k] = strings.Join(v, ",")
		}
		hErr.Record()
	}

	err = eh.Push(l, traits)
	if err != nil {
		log.Errorf("unable to log event: %v", err)
	}

	if m, ok := monitor.HttpFromContext(r.Context()); ok {
		m.RequestErrorCounter.WithLabel("").Add(1)
	}
}

func formatMessageForResponse(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func (m HttpServices) Add(service *HttpService, addr, path string) error {
	for _, s := range m {
		if s.IsInternal {
			return fmt.Errorf("internal service '%v' is already defined on path '%v'", s.Name, s.Url.Path)
		}
	}

	if _, ok := m[service.Name]; !ok {
		log.Infof("adding service '%v' on binding %v on path %v", service.Name, addr, path)
	}

	m[service.Name] = service
	return nil
}

type StdHandlerAdapter struct {
	H http.Handler
}

func (a *StdHandlerAdapter) ServeHTTP(w http.ResponseWriter, r *http.Request) *openapi.HttpError {
	a.H.ServeHTTP(w, r)
	return nil
}
