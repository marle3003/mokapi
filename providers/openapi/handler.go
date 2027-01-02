package openapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"mokapi/engine/common"
	"mokapi/lib"
	"mokapi/media"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

type Handler interface {
	ServeHTTP(http.ResponseWriter, *http.Request) *HttpError
}

type operationHandler struct {
	config *Config
	next   http.Handler
	eh     events.Handler
}

type responseHandler struct {
	config       *Config
	eventEmitter common.HttpEventEmitter
	feeds        *FeedRegistry
	// overrides is nil if the API has none
	overrides *OverrideRegistry
}

// HandlerOption configures the handler of an API.
type HandlerOption func(*responseHandler)

// WithFeeds registers the feeds of the handler in registry. Without this option, the handler
// keeps its own.
func WithFeeds(registry *FeedRegistry) HandlerOption {
	return func(h *responseHandler) { h.feeds = registry }
}

// WithOverrides applies the overrides of registry to the responses of the handler.
func WithOverrides(registry *OverrideRegistry) HandlerOption {
	return func(h *responseHandler) { h.overrides = registry }
}

// NewHandler returns the handler of an API.
func NewHandler(config *Config, eventEmitter common.HttpEventEmitter, eh events.Handler, opts ...HandlerOption) Handler {
	next := &responseHandler{
		config:       config,
		eventEmitter: eventEmitter,
		feeds:        NewFeedRegistry(),
	}
	for _, opt := range opts {
		opt(next)
	}
	return &operationHandler{config: config, next: next, eh: eh}
}

func (h *responseHandler) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	op, ok := OperationFromContext(r.Context())
	if !ok {
		return
	}
	logHttp, ok := LogEventFromContext(r.Context())
	if logHttp != nil {
		defer func() {
			logHttp.modify(func() {
				if t, ok := r.Context().Value("time").(time.Time); ok {
					logHttp.Duration = time.Since(t).Milliseconds()
				}
				logHttp.Open = false
				logHttp.Response.addMissingHeaders(rw.Header())
			})
			logHttp.republish()
		}()
	}

	opStep := operationStep(r, op)
	if op.Status == StatusInvalid {
		msg := "operation status invalid"
		if len(op.Errors) > 1 {
			for _, e := range op.Errors {
				msg = fmt.Sprintf("%s\n", e.Message)
			}
		} else if len(op.Errors) > 0 {
			msg = op.Errors[0].Message
		}
		h.fail(rw, r, opStep, fmt.Errorf("operation could not be executed due to parsing errors: %s", msg))
		return
	}
	logHttp.addTrace(opStep)

	// The request is validated before the response is chosen, so a request that is wrong is
	// answered with that error, whatever the specification says about the response.
	var requestBody *Body
	if op.RequestBody != nil {
		var err error
		requestBody, err = BodyFromRequest(r, op)
		if requestBody != nil && logHttp != nil {
			logHttp.Request.Body = requestBody.Raw
		}
		if err != nil {
			h.fail(rw, r, TraceStep{Kind: TraceRequest},
				newInvalidRequestError(err).WithValidation(events.LocatedError{Location: requestBodyLocation, Err: err}))
			return
		}
	} else {
		// Not reading the request body can cause a couple of problems.
		// Go’s HTTP server uses connection pooling by default.
		// If you don’t read and fully consume (or close) the request body, the remaining unread bytes will stay in the TCP buffer.
		drainRequestBody(r)
	}
	logHttp.addTrace(TraceStep{Kind: TraceRequest})

	status, res, reason, err := op.getFirstSuccessResponse()
	if err != nil {
		h.fail(rw, r, TraceStep{Kind: TraceStatus},
			fmt.Errorf("resolve success response failed for '%s %s': %w", r.Method, op.Path.Path, err))
		return
	} else if res == nil {
		h.fail(rw, r, TraceStep{Kind: TraceStatus, StatusCode: status, Reason: reason},
			fmt.Errorf("response not defined for HTTP status %v", status))
		return
	}
	logHttp.addTrace(TraceStep{Kind: TraceStatus, StatusCode: status, Reason: reason})
	chosen := chosenResponse{status: status, key: strconv.Itoa(status), res: res}
	if reason == reasonDefault {
		chosen.key = "default"
	}

	accept := r.Header.Get("accept")
	negotiated, err := negotiate(accept, res)
	if err != nil {
		h.fail(rw, r, TraceStep{Kind: TraceContentType, Accept: accept}, err)
		return
	}
	contentType, mediaType := negotiated.contentType, negotiated.mediaType
	chosen.contentType = contentType
	if len(res.Content) > 0 {
		logHttp.addTrace(negotiated.step(accept))
	}

	request, ctx := NewEventRequest(r, contentType, h.config.Info.Name)
	r = r.WithContext(ctx)
	if requestBody != nil {
		request.Body = requestBody.Value
	}

	h.serveSecurity(r, h.config.SecurityOf(op))

	response := NewEventResponse(status, contentType)
	setResponseRebuild(response, request, op, accept)
	scripted := &scriptedStream{}
	h.setResponseStream(response, scripted, rw, r, op, chosen, logHttp)

	dataStep, err := setResponseData(response, mediaType, request)
	if err != nil {
		h.fail(rw, r, dataStep, err)
		return
	}
	if mediaType == nil || !mediaType.ContentType.IsStreaming() {
		logHttp.addTrace(dataStep)
	}

	err = setResponseHeader(response, res.Headers)
	if err != nil {
		h.fail(rw, r, TraceStep{Kind: TraceResponse}, err)
		return
	}

	tracer := newHandlerTracer(logHttp, response)
	actions := h.eventEmitter.EmitHttp(logHttp.eventId(), request, response, tracer)
	if logHttp != nil {
		logHttp.modify(func() { logHttp.Actions = actions })
	}

	override, hasOverride := h.overrides.Get(r.Method, op.Path.Path)
	streamed := scripted.finish(response, actions)
	if streamed {
		if hasOverride {
			step := overrideStep(override)
			step.Skipped = overrideSkippedStream
			logHttp.addTrace(step)
			logHttp.setOverride(override.log(overrideSkippedStream))
		}
		// the stream is committed already, so the response is complete while a feed is open
		logHttp.addTrace(scripted.responseStep)
	}
	// a feed is already published when its handler returns
	logHttp.republish()
	if streamed {
		scripted.holdOpen(r.Context(), h.feeds)
		return
	}

	if hasOverride {
		step, err := h.applyOverride(r, request, response, op, override, tracer)
		if err != nil {
			if r.Context().Err() == nil {
				h.fail(rw, r, step, err)
			} else {
				// the client is gone and there is nobody to answer
				logHttp.addTrace(step)
			}
			return
		}
		logHttp.addTrace(step)
		logHttp.setOverride(override.log(""))
	}

	emitted, err := h.resolveEmittedResponse(rw, r, op, chosen, response)
	if err != nil {
		h.fail(rw, r, TraceStep{Kind: TraceResponse}, err)
		return
	}
	res, contentType, mediaType = emitted.res, emitted.contentType, emitted.mediaType
	traceResponse := func(bodySource string) {
		step := emitted.step()
		step.BodySource = bodySource
		logHttp.addTrace(step)
	}

	if len(res.Content) == 0 {
		if response.Body == "" {
			traceResponse(bodyNone)
			// no response content and no response body is defined which means body is empty
			rw.Header().Del("Content-Type")
			rw.Header().Set("Content-Length", "0")
		}
		if response.StatusCode > 0 {
			rw.WriteHeader(response.StatusCode)
			if logHttp != nil {
				logHttp.Response.StatusCode = response.StatusCode
			}
		}
		if response.Body != "" {
			traceResponse(bodyScript)
			// Write body even specification defines no content.
			// Useful for development, UI testing, or when working with incomplete specs.
			_, err = rw.Write([]byte(response.Body))
			if err != nil {
				log.Errorf("write HTTP body failed for %v: %v", r.URL.String(), err)
			}
			if logHttp != nil {
				logHttp.Response.Body = response.Body
				logHttp.Response.Size = len(response.Body)
			}
		}
		return
	}

	if contentType.IsStreaming() {
		if response.Data != nil {
			log.Warnf("response.data is ignored for %v, use response.stream()", contentType.Key())
		}
		if len(response.Body) == 0 {
			items, itemsStep, err := streamItems(mediaType, request)
			if err != nil {
				h.fail(rw, r, itemsStep, err)
				return
			}
			logHttp.addTrace(itemsStep)
			traceResponse(bodyStream)
			stream := startResponseStream(rw, r, logHttp, contentType, mediaType, response.StatusCode)
			defer stream.Close()
			stream.sendAll(items, generatedItemInterval)
			return
		}
	}

	var body []byte
	bodySource := bodyNone

	if len(response.Body) > 0 {
		// we do not validate body against schema
		body = []byte(response.Body)
		bodySource = bodyScript
	} else if response.Data != nil {
		bodySource = bodyData
		if b, ok := response.Data.([]byte); ok {
			body = b
			if contentType.Subtype == "*" {
				contentType = media.ParseContentType(http.DetectContentType(b))
			}
		} else {
			body, err = mediaType.Schema.Marshal(response.Data, contentType)
			if err != nil {
				// a mistake of the mock, so the request is not marked as invalid
				failed := newHttpErrorf(http.StatusInternalServerError, "%s", newMarshalError(response.Data, err).Error()).
					WithValidation(events.LocatedError{Location: responseBodyLocation, Err: err})
				h.fail(rw, r, TraceStep{Kind: TraceResponse}, failed)
				return
			}
		}
	}

	traceResponse(bodySource)
	if response.StatusCode > 0 {
		rw.WriteHeader(response.StatusCode)
		if logHttp != nil {
			logHttp.Response.StatusCode = response.StatusCode
		}
	}

	_, err = rw.Write(body)
	if err != nil {
		log.Errorf("write HTTP body failed for %v: %v", r.URL.String(), err)
	}
	if logHttp != nil {
		logHttp.Response.Body = string(body)
		logHttp.Response.Size = len(body)
	}
}

// applyOverride replaces the response of the handlers with the response of the override
// and holds it back for its delay. The step tells what the override did; it is not added to the
// trace. The error is why the override failed, or the end of the request during the delay.
func (h *responseHandler) applyOverride(r *http.Request, request *common.HttpEventRequest, response *common.HttpEventResponse, op *Operation, o Override, tracer *handlerTracer) (TraceStep, error) {
	step := overrideStep(o)
	tracer.beginOverride()
	if o.StatusCode != 0 {
		if err := rebuildResponse(response, request, op, o.StatusCode, "", r.Header.Get("accept")); err != nil {
			return step, err
		}
		tracer.recordOverrideChanges(&step)
	}
	if o.Delay > 0 {
		start := time.Now()
		timer := time.NewTimer(o.Delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			elapsed := time.Since(start).Milliseconds()
			step.Elapsed = &elapsed
			return step, r.Context().Err()
		}
	}
	return step, nil
}

// fail ends the trace with the failing step and answers with the error.
func (h *responseHandler) fail(rw http.ResponseWriter, r *http.Request, step TraceStep, err error) {
	step.Error = err.Error()
	logHttp, _ := LogEventFromContext(r.Context())
	logHttp.addTrace(step)
	writeError(rw, r, err, h.config.Info.Name)
}

// setResponseStream lets a handler take over the stream with response.stream(): it commits
// status code and headers and returns the stream. Further calls return the same stream.
func (h *responseHandler) setResponseStream(response *common.HttpEventResponse, scripted *scriptedStream, rw http.ResponseWriter, r *http.Request, op *Operation, chosen chosenResponse, logHttp *HttpLog) {
	response.Stream = func(opts common.HttpStreamOptions) (common.HttpStream, error) {
		scripted.mu.Lock()
		defer scripted.mu.Unlock()
		if scripted.stream == nil {
			if scripted.finished {
				// the handler returned already, the response is complete
				return nil, errStreamClosed
			}

			emitted, err := h.resolveEmittedResponse(rw, r, op, chosen, response)
			if err != nil {
				return nil, err
			}
			if !emitted.contentType.IsStreaming() {
				return nil, newNotStreamingError(emitted.contentType)
			}

			scripted.stream = startResponseStream(rw, r, logHttp, emitted.contentType, emitted.mediaType, response.StatusCode)
			scripted.responseStep = emitted.step()
			scripted.responseStep.BodySource = bodyStream
			scripted.statusCode = response.StatusCode
			scripted.headers = headersSnapshot(response.Headers)
			response.Streaming = true
		}
		if opts.KeepOpen {
			scripted.keepOpen(h.feeds, op.Path.Path, requestPath(r))
		}
		return scripted.stream, nil
	}
}

// scriptedStream is the stream a handler took over with response.stream().
type scriptedStream struct {
	mu         sync.Mutex
	finished   bool
	stream     *responseStream
	statusCode int
	headers    string
	// feed is set if the stream stays open after the handlers returned
	feed *feed
	// responseStep is the response step of the trace, set when the stream starts
	responseStep TraceStep
}

// keepOpen registers the stream as a feed. A stream that was finished already cannot be
// opened again, and a feed does not turn back into a finite stream. It must be called with the lock held.
func (s *scriptedStream) keepOpen(feeds *FeedRegistry, route, path string) {
	if s.feed == nil && !s.finished {
		s.feed = feeds.add(route, path, s.stream)
	}
}

// holdOpen blocks while the stream is a feed: until the client disconnects, the server stops or
// the feed is closed, e.g. because its route is gone. Then it removes the feed and closes the stream.
func (s *scriptedStream) holdOpen(ctx context.Context, feeds *FeedRegistry) {
	s.mu.Lock()
	f := s.feed
	s.mu.Unlock()
	if f == nil {
		return
	}
	select {
	case <-ctx.Done():
	case <-f.done:
	}
	feeds.remove(f)
	s.stream.Close()
}

// finish ends the stream after the last handler has run and reports whether there was one.
// Changes the handlers made to the response after the commit can't be applied anymore. If an
// action failed, e.g. because the event loop stopped, its handler may still run and change the
// response, so the response is not read for the warnings.
func (s *scriptedStream) finish(response *common.HttpEventResponse, actions []*common.Action) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finished = true
	if s.stream == nil {
		return false
	}
	if s.feed == nil {
		s.stream.Close()
	}
	if slices.ContainsFunc(actions, func(a *common.Action) bool { return a.Error != nil }) {
		return true
	}
	if response.StatusCode != s.statusCode {
		log.Warn("response already streaming, statusCode change ignored")
	}
	if headersSnapshot(response.Headers) != s.headers {
		log.Warn("response already streaming, headers change ignored")
	}
	return true
}

func headersSnapshot(headers map[string]any) string {
	b, _ := json.Marshal(headers)
	return string(b)
}

// chosenResponse is the response Mokapi chose before the event handlers ran.
type chosenResponse struct {
	status      int
	key         string
	res         *Response
	contentType media.ContentType
}

// emittedResponse is the response after the event handlers: its definition in the specification
// and where its key and content type came from.
type emittedResponse struct {
	res         *Response
	contentType media.ContentType
	mediaType   *MediaType
	// key is the key of the specification: a status code, its range (4XX) or default
	key               string
	contentTypeSource string
}

// Where the content type or the body of the response came from, as in the response step.
const (
	contentTypeFromHeader = "header"
	contentTypeNegotiated = "negotiated"

	bodyData   = "data"
	bodyScript = "body"
	bodyStream = "stream"
	bodyNone   = "none"
)

func (e emittedResponse) step() TraceStep {
	return TraceStep{Kind: TraceResponse, Response: e.key, ContentTypeSource: e.contentTypeSource}
}

// resolveEmittedResponse applies what the event handlers did to the response: it looks up the
// response definition of a changed status code (falling back to "default"), sets the headers and
// returns the content type and media type of the response. A response without content has no media
// type.
func (h *responseHandler) resolveEmittedResponse(rw http.ResponseWriter, r *http.Request, op *Operation, chosen chosenResponse, response *common.HttpEventResponse) (emittedResponse, error) {
	emitted := emittedResponse{res: chosen.res, contentType: media.Empty, key: chosen.key}
	if chosen.status != response.StatusCode {
		key, ref := op.Responses.lookup(response.StatusCode)
		if ref == nil || ref.Value == nil {
			// try to get "default" response, also if it is defined as status code 0
			key, ref = op.Responses.lookup(0)
		}
		if ref == nil || ref.Value == nil {
			// a response that changed the status code must be defined
			return emitted, fmt.Errorf(
				"no configuration was found for HTTP status code %v, https://swagger.io/docs/specification/describing-responses",
				response.StatusCode)
		}
		emitted.res, emitted.key = ref.Value, key
	}

	// todo: only specified headers should be written
	if err := setHeaders(response.Headers, emitted.res.Headers, rw); err != nil {
		return emitted, err
	}

	if len(emitted.res.Content) == 0 {
		return emitted, nil
	}

	if ct, err := getContentType(response.Headers); ct != "" && err == nil {
		emitted.contentType = media.ParseContentType(ct)
		emitted.contentTypeSource = contentTypeFromHeader
		if emitted.contentType.String() == chosen.contentType.String() {
			emitted.contentTypeSource = contentTypeNegotiated
		}
	} else if err != nil {
		return emitted, err
	} else {
		n, err := negotiate(r.Header.Get("accept"), emitted.res)
		if err != nil {
			return emitted, err
		}
		emitted.contentType, emitted.contentTypeSource = n.contentType, contentTypeNegotiated
	}

	emitted.mediaType = emitted.res.GetContent(emitted.contentType)
	if emitted.mediaType == nil {
		return emitted, fmt.Errorf("response has no definition for content type: %v", emitted.contentType)
	}
	return emitted, nil
}

func (h *operationHandler) ServeHTTP(rw http.ResponseWriter, r *http.Request) *HttpError {
	op, errOpResolve := findOperation(r.Method, requestPath(r), h.config.Paths)
	if op != nil {
		route := trimTrailingSlash(op.Path.Path)

		var rp *RequestParameters
		rp, errOpResolve = FromRequest(op.EffectiveParameters(), route, r)

		if errOpResolve == nil {
			r = r.WithContext(NewContext(r.Context(), rp))
			r = r.WithContext(NewOperationContext(r.Context(), op))
			r = r.WithContext(context.WithValue(r.Context(), "endpointPath", op.Path.Path))

			if m, ok := monitor.HttpFromContext(r.Context()); ok {
				m.LastRequest.WithLabel(h.config.Info.Name, op.Path.Path, r.Method).Set(float64(time.Now().Unix()))
				m.RequestCounter.WithLabel(h.config.Info.Name, op.Path.Path, r.Method).Add(1)
			}

			traits := NewRequestTraits().WithName(h.config.Info.Name).With("path", op.Path.Path).With("method", r.Method)
			if ctx, err := NewLogEventContext(
				r,
				op.IsDeprecated(),
				traits,
			); err != nil {
				log.Errorf("failed to log http event: %v", err)
			} else {
				l, _ := LogEventFromContext(ctx)
				l.publishTo(h.eh, traits, beginRequestEvent(r))
				defer l.publish()
				r = r.WithContext(ctx)
			}

			h.next.ServeHTTP(rw, r)
			return nil
		} else {
			var invalid parameterErrors
			errors.As(errOpResolve, &invalid)
			errOpResolve = newInvalidRequestError(errOpResolve).
				WithValidation(invalid.located()...).
				WithTraits(NewRequestTraits().WithName(h.config.Info.Name).With("path", op.Path.Path).With("method", r.Method)).
				WithTrace(operationStep(r, op), TraceStep{Kind: TraceRequest, Error: errOpResolve.Error()})
		}
	}

	record := func(err *HttpError) {
		if m, ok := monitor.HttpFromContext(r.Context()); ok {
			path := err.Traits.Get("path")
			method := err.Traits.Get("method")

			m.LastRequest.WithLabel(h.config.Info.Name, path, method).Set(float64(time.Now().Unix()))
			m.RequestCounter.WithLabel(h.config.Info.Name, path, method).Add(1)
			m.RequestErrorCounter.WithLabel(h.config.Info.Name, path, method).Add(1)
		}
	}

	if errOpResolve == nil {
		return newHttpErrorf(http.StatusNotFound, "no matching endpoint found: %v %v", strings.ToUpper(r.Method), lib.GetUrl(r)).
			WithTraits(NewRequestTraits().WithName(h.config.Info.Name)).
			WithRecorder(record)
	} else {
		var httpError *HttpError
		if errors.As(errOpResolve, &httpError) {
			if httpError.Traits.IsEmpty() {
				httpError.Traits = NewRequestTraits().WithName(h.config.Info.Name)
			}
			return httpError.WithRecorder(record)
		}
		return newHttpErrorf(http.StatusInternalServerError, "%s", errOpResolve.Error()).WithTraits(NewRequestTraits().WithName(h.config.Info.Name)).WithRecorder(record)
	}
}

func writeError(rw http.ResponseWriter, r *http.Request, err error, serviceName string) {
	message := err.Error()
	status := http.StatusInternalServerError
	invalidRequest := false
	var validation events.Validation

	var hErr *HttpError
	if errors.As(err, &hErr) {
		status = hErr.StatusCode
		invalidRequest = hErr.invalidRequest
		validation = hErr.Validation
		for k, values := range hErr.Header {
			for _, v := range values {
				rw.Header().Add(k, v)
			}
		}
	}

	logMessage := fmt.Sprintf("HTTP request failed with status code %d: %s %s: %s", status, r.Method, r.URL.String(), err.Error())
	// the event of the request has status and error, so the line is only written
	if invalidRequest {
		events.LogOnly().Info(logMessage)
	} else {
		events.LogOnly().Error(logMessage)
	}
	if m, ok := monitor.HttpFromContext(r.Context()); ok {
		endpointPath := r.Context().Value("endpointPath")
		if endpointPath != nil {
			endpointPathString := endpointPath.(string)
			m.RequestErrorCounter.WithLabel(serviceName, endpointPathString, r.Method).Add(1)
			m.LastRequest.WithLabel(serviceName, endpointPathString, r.Method).Set(float64(time.Now().Unix()))
		} else {
			m.RequestErrorCounter.WithLabel(serviceName, "", r.Method).Add(1)
			m.LastRequest.WithLabel(serviceName, "", r.Method).Set(float64(time.Now().Unix()))
		}
	}
	rw.Header().Add("Content-Type", "text/plain")
	http.Error(rw, message, status)
	logHttp, ok := LogEventFromContext(r.Context())
	if ok {
		logHttp.modify(func() {
			logHttp.Error = message
			logHttp.Validation = validation
			logHttp.Response.StatusCode = status
			logHttp.Response.Body = message
			logHttp.Response.Size = len([]byte(message))
			for k, v := range rw.Header() {
				logHttp.Response.Headers[k] = strings.Join(v, ",")
			}
		})
	}
}

func (h *responseHandler) serveSecurity(r *http.Request, requirements []SecurityRequirement) {
	var errs error
	for _, req := range requirements {
		var reqError error
		for name := range req {
			scheme, ok := h.config.Components.SecuritySchemes[name]
			if !ok || scheme == nil {
				log.Warnf("%s: no security scheme found for %v", r.URL.String(), name)
				continue
			}
			err := scheme.Serve(r)
			var notSupported *NotSupportedSecuritySchemeError
			if errors.As(err, &notSupported) {
				log.Warn(notSupported.Error())
			} else if err != nil {
				reqError = errors.Join(reqError, fmt.Errorf("security scheme name '%s' type '%s': %w", name, getSecuritySchemeType(scheme), err))
			}
		}
		if reqError == nil {
			return
		}
		errs = errors.Join(errs, reqError)
	}
	if errs != nil {
		log.Infof("%s: security requirement skipped: %v", r.URL.String(), errs.Error())
	}
}

// trimTrailingSlash removes trailing slashes from a request path or route. There is no official
// specification for trailing slash. For ease of use, mokapi considers it equivalent.
func trimTrailingSlash(path string) string {
	if len(path) > 1 {
		return strings.TrimRight(path, "/")
	}
	return path
}

// requestPath returns the path of the request relative to the base path of the server, as
// the paths of the specification and the paths of feeds are written.
func requestPath(r *http.Request) string {
	path := trimTrailingSlash(r.URL.Path)
	if servicePath, ok := r.Context().Value("servicePath").(string); ok {
		path = stripBasePath(path, servicePath)
	}
	return path
}

// stripBasePath removes the base path of the matched server from the request path.
func stripBasePath(requestPath, basePath string) string {
	basePath = strings.TrimRight(basePath, "/")
	if basePath == "" {
		return requestPath
	}
	requestPath = strings.Replace(requestPath, basePath, "", 1)
	if requestPath == "" {
		return "/"
	}
	return requestPath
}

func findOperation(method, requestPath string, paths *PathItems) (*Operation, error) {
	var lastError error
	var selectedOperation *Operation
	var numParams int

	for m := range matchingPaths(requestPath, paths) {
		op := m.path.Operation(method)
		if op == nil {
			allowed := slices.Collect(maps.Keys(m.path.Operations()))
			lastError = newMethodNotAllowedErrorf(allowed, "Method %s not defined for path %s", method, m.route)
		}

		// Literal/static paths have higher priority than parameterized paths.
		if selectedOperation == nil || numParams > m.numParams {
			selectedOperation = op
			numParams = m.numParams
		}
	}

	return selectedOperation, lastError
}

// pathMatch is a route of the API that matches a request path.
type pathMatch struct {
	// route is the key of the path in the API specification
	route     string
	path      *Path
	numParams int
}

// matchingPaths lists the routes that match requestPath in the order of the specification.
func matchingPaths(requestPath string, paths *PathItems) iter.Seq[pathMatch] {
	return func(yield func(pathMatch) bool) {
		if paths == nil {
			return
		}
		for it := paths.Iter(); it.Next(); {
			ref := it.Value()
			if ref.Value == nil {
				continue
			}
			params, err := extractPathParams(trimTrailingSlash(it.Key()), requestPath)
			if err != nil {
				continue
			}
			if !yield(pathMatch{route: it.Key(), path: ref.Value, numParams: len(params)}) {
				return
			}
		}
	}
}

// findPath returns the route that matches requestPath, ignoring the HTTP method. A route with
// fewer parameters wins over one with more parameters.
func findPath(requestPath string, paths *PathItems) (pathMatch, bool) {
	var best pathMatch
	found := false
	for m := range matchingPaths(requestPath, paths) {
		if !found || best.numParams > m.numParams {
			best = m
			found = true
		}
	}
	return best, found
}

func extractPathParams(route, path string) (map[string]string, error) {
	// Find all {param} names
	re := regexp.MustCompile(`\{([^}]+)\}`)
	names := re.FindAllStringSubmatch(route, -1)

	// Replace {param} with regex group
	pattern := "^" + re.ReplaceAllString(route, `([^/]+)`) + "$"
	re = regexp.MustCompile(pattern)

	match := re.FindStringSubmatch(path)
	if match == nil {
		// path parameters are always required
		return nil, fmt.Errorf("url does not match route")
	}

	// Build result map
	params := map[string]string{}
	for i, name := range names {
		params[name[1]] = match[i+1]
	}

	return params, nil
}

func drainRequestBody(r *http.Request) {
	done := make(chan struct{})
	go func() {
		if r.Body != nil {
			_, _ = io.Copy(io.Discard, r.Body)
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		log.Warnf("timeout reading request body for %s %s", r.Method, lib.GetUrl(r))
	}
}

// setResponseRebuild provides response.rebuild(status, contentType) to the handlers. A failure
// panics, so the script that called it fails. The content type follows the Accept header of
// the HTTP request, not the one of the event request that a script may have changed.
func setResponseRebuild(response *common.HttpEventResponse, request *common.HttpEventRequest, op *Operation, accept string) {
	response.Rebuild = func(statusCode int, contentType string) {
		if response.Streaming {
			log.Warn("response already streaming, rebuild ignored")
			return
		}
		if err := rebuildResponse(response, request, op, statusCode, contentType, accept); err != nil {
			panic(err)
		}
	}
}

// negotiateRebuilt chooses the content type of a rebuilt response. The response of the
// specification is another one than the request was negotiated for, so an Accept header that
// matches nothing in it is ignored instead of failing (e.g. Accept: application/json and a 404
// that only defines application/problem+json).
func negotiateRebuilt(accept string, res *Response) (negotiation, error) {
	n, err := negotiate(accept, res)
	if err != nil {
		return negotiate("", res)
	}
	return n, nil
}

// rebuildResponse replaces the entire response with the response of the specification for
// statusCode (or its default): status code, headers, data and body. Without contentType it is
// negotiated for accept like for a normal response.
func rebuildResponse(response *common.HttpEventResponse, request *common.HttpEventRequest, op *Operation, statusCode int, contentType string, accept string) error {
	res := op.Responses.GetResponse(statusCode)
	if res == nil {
		res = op.getResponse(0)
		if res == nil {
			return fmt.Errorf(
				"no configuration was found for HTTP status code %v, https://swagger.io/docs/specification/describing-responses",
				statusCode,
			)
		}
	}
	var mediaType *MediaType
	if contentType != "" {
		mediaType = res.Content[contentType]
		if mediaType == nil {
			return fmt.Errorf("content type '%s' is not specified for HTTP status code %v", contentType, statusCode)
		}
	} else {
		n, err := negotiateRebuilt(accept, res)
		if err != nil {
			return err
		}
		contentType, mediaType = n.contentType.String(), n.mediaType
	}

	response.StatusCode = statusCode
	response.Headers = map[string]any{}
	response.Body = ""
	response.Data = nil

	if _, err := setResponseData(response, mediaType, request); err != nil {
		return err
	}

	if contentType != "" {
		response.Headers["Content-Type"] = contentType
	}

	return setResponseHeader(response, res.Headers)
}
