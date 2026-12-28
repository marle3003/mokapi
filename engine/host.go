package engine

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/provider/file"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"mokapi/providers/openapi"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/schema/json/generator"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	log "github.com/sirupsen/logrus"
)

type Snapshotter interface {
	Snapshot() any
}

type scriptHost struct {
	name string

	engine *Engine

	script common.Script
	jobs   map[int]*jobEntry
	jobsMu sync.Mutex // guards jobs; separate from m, which close() holds while closing the script
	file   *dynamic.Config
	// load is ended with the result of the run
	load *dynamic.Load
	// closed is guarded by m: the host can be closed while its script is still loading
	closed bool

	eventLogger   func(level, message string)
	eventLoggerMu sync.RWMutex
	cleanupFuncs  []func()
	sm            *events.StoreManager

	// playground is set for a script of the dashboard playground: its output and load result are
	// reported to the store under playgroundName. File scripts have none.
	playground     *runtime.PlaygroundStore
	playgroundName string
	// playgroundRun is the checksum of the event that created this host. It is a snapshot: the
	// config watcher updates file.Info.Checksum in place when a newer run replaces this host.
	playgroundRun []byte

	m sync.Mutex
}

func newScriptHost(evt dynamic.ConfigEvent, load *dynamic.Load, engine *Engine) *scriptHost {
	file := evt.Config
	sh := &scriptHost{
		name:   file.Info.Path(),
		jobs:   make(map[int]*jobEntry),
		file:   file,
		load:   load,
		engine: engine,
	}
	if engine.app != nil {
		sh.sm = engine.app.Events
		if file.Info.Provider == dynamic.PlaygroundProvider {
			sh.playground = engine.app.Playground
			sh.playgroundName = strings.TrimPrefix(file.Info.Url.Path, "/")
			sh.playgroundRun = evt.Checksum
		}
	}

	return sh
}

func (sh *scriptHost) Name() string {
	return sh.name
}

func (sh *scriptHost) Run() (err error) {
	if sh.engine.loader == nil {
		return fmt.Errorf("loader not defined")
	}
	if sh.script == nil {
		// Load without holding sh.m (the script may lock the host), but set the field under it:
		// a newer run can close this host while it is still loading.
		script, err := sh.engine.loader.Load(sh.file, sh)
		if err != nil {
			return err
		}
		sh.Lock()
		closed := sh.closed
		if !closed {
			sh.script = script
		}
		sh.Unlock()
		if closed {
			script.Close()
			return nil
		}
	}
	if source, ok := sh.file.Data().(string); ok && importsMokapi(source) {
		sh.file.MarkUsed()
	}
	log.Infof("executing script %v", sh.name)
	err = sh.script.Run()
	if script, ok := sh.script.(defaultFunctionRunner); ok && script.HasRunDefault() {
		sh.file.MarkUsed()
	}
	return err
}

// endLoad records the result of the run on the file of the script and tells the App.
func (sh *scriptHost) endLoad(err error) {
	switch {
	case errors.Is(err, UnsupportedError):
		// not run, so it says nothing about the file and its references
	case err != nil:
		sh.load.ScriptFailed(dynamic.DescribeError(err, sh.load.Info()))
	default:
		sh.load.Succeeded()
	}
	if sh.engine.app != nil {
		sh.engine.app.ScriptRan(sh.file)
	}
}

// Every and Cron are only called from the script's event loop (single caller). That keeps the
// id allocation in Cron safe without holding jobsMu across scheduler.Cron, whose inline
// immediate run would otherwise deadlock or invert the lock order with the scheduler's mutex.
func (sh *scriptHost) Every(every string, handler func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
	// The scheduler may run the job immediately. Holding the lock until the job is
	// registered makes the first run wait, so it can look up its own job.
	sh.jobsMu.Lock()
	defer sh.jobsMu.Unlock()

	id := len(sh.jobs)
	entry := sh.newJobEntry(every, opt)
	do := sh.newJobFunc(handler, entry, id)
	job, err := sh.engine.scheduler.Every(every, do, opt)
	if err != nil {
		return -1, err
	}

	entry.job = job
	sh.jobs[id] = entry
	return id, nil
}

func (sh *scriptHost) Cron(expr string, handler func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
	id := sh.nextJobId()

	entry := sh.newJobEntry(expr, opt)
	do := sh.newJobFunc(handler, entry, id)
	job, err := sh.engine.scheduler.Cron(expr, do, opt)
	if err != nil {
		return -1, err
	}

	// must not hold jobsMu across scheduler.Cron: an immediate first run executes inline
	sh.jobsMu.Lock()
	defer sh.jobsMu.Unlock()
	entry.job = job
	sh.jobs[id] = entry
	return id, nil
}

func (sh *scriptHost) nextJobId() int {
	sh.jobsMu.Lock()
	defer sh.jobsMu.Unlock()
	return len(sh.jobs)
}

// entry returns nil if the job is not registered (yet) or the host is closed.
func (sh *scriptHost) entry(id int) *jobEntry {
	sh.jobsMu.Lock()
	defer sh.jobsMu.Unlock()
	return sh.jobs[id]
}

func (sh *scriptHost) newJobEntry(schedule string, opt common.JobOptions) *jobEntry {
	tags := map[string]string{
		"name":    filepath.Base(sh.name),
		"file":    sh.name,
		"fileKey": sh.file.Info.Key(),
	}
	maps.Copy(tags, opt.Tags)

	return &jobEntry{
		schedule: schedule,
		maxRuns:  opt.Times,
		tags:     tags,
		state:    newJobState(opt.Times),
	}
}

// ensureJobStore gives the job a store of its own, so a frequent job does not push out the runs of
// the others. A store that is already there is kept, so a reload keeps the runs.
func (sh *scriptHost) ensureJobStore(jobId string) {
	t := events.NewTraits().WithNamespace("job").With("jobId", jobId)
	for _, s := range sh.sm.GetStores(t) {
		if s.Traits.Get("jobId") == jobId {
			return
		}
	}
	sh.sm.SetStore(int(sh.engine.cfgEvent.Store["default"].Size), t)
}

func (sh *scriptHost) newJobFunc(handler func(cause string, eventLogger func(level, message string)), entry *jobEntry, id int) func() {
	jobId := sh.jobId(id)
	sh.ensureJobStore(jobId)
	t := events.NewTraits().WithNamespace("job").WithName(entry.tags["name"]).With("jobId", jobId)

	return func() {
		var nextRun time.Time
		if e := sh.entry(id); e != nil && e.job != nil {
			nextRun = e.job.NextRun()
		} else {
			log.Debugf("no job found with id %d", id)
		}

		sh.engine.app.Monitor.JobCounter.Add(1)

		exec := common.JobExecution{
			Schedule: entry.schedule,
			MaxRuns:  entry.maxRuns,
			Runs:     entry.state.nextRunNumber(),
			NextRun:  nextRun,
			Tags:     entry.tags,
		}

		// the run is an event of its own: its id is reserved now, so what the handler starts can
		// point to it, and its time is the start of the run
		origin := events.Begin("")
		start := origin.Time
		jobLog := newRunLog(exec.AppendLog)
		var logged atomic.Bool

		defer func() {
			exec.Duration = time.Since(start).Milliseconds()

			r := recover()
			if r != nil {
				log.Debugf("script error %v: %v", sh.Name(), string(debug.Stack()))
				log.Errorf("script error %v: %v", sh.Name(), r)
				exec.Error = &common.Error{Message: fmt.Sprintf("%v", r)}
				sh.writeOutput("error", exec.Error.Message, origin.Id)
			}

			jobLog.Close()

			evt, err := sh.sm.PushFrom(origin, &exec, t)
			if err != nil {
				log.Errorf("failed to push event: %v", err)
			}
			entry.state.finishRun(common.JobRun{
				EventId:  evt.Id,
				Time:     start,
				Duration: exec.Duration,
				Status:   exec.Status(),
			})
		}()

		handler(origin.Id, sh.withOutput(jobLog.Write, origin.Id, &logged))
		if !logged.Load() {
			sh.writeHandled(origin.Id)
		}
	}
}

func (sh *scriptHost) Cancel(jobId int) error {
	entry := sh.entry(jobId)
	if entry == nil {
		return fmt.Errorf("job not defined")
	}
	sh.engine.scheduler.Remove(entry.job)
	entry.state.cancel()
	return nil
}

func (sh *scriptHost) close() {
	sh.Lock()
	defer sh.Unlock()
	sh.closed = true

	for _, entry := range sh.takeJobs() {
		sh.engine.scheduler.Remove(entry.job)
	}

	if sh.script != nil {
		sh.script.Close()
	}

	for index := len(sh.cleanupFuncs) - 1; index >= 0; index-- {
		sh.cleanupFuncs[index]()
	}

	sh.engine.Clear(sh.name)
}

// takeJobs empties the job registry and returns the jobs that were registered.
func (sh *scriptHost) takeJobs() map[int]*jobEntry {
	sh.jobsMu.Lock()
	defer sh.jobsMu.Unlock()
	jobs := sh.jobs
	sh.jobs = nil
	return jobs
}

func (sh *scriptHost) hasJobs() bool {
	sh.jobsMu.Lock()
	defer sh.jobsMu.Unlock()
	return len(sh.jobs) > 0
}

func (sh *scriptHost) AddCleanupFunc(f func()) {
	sh.cleanupFuncs = append(sh.cleanupFuncs, f)
}

func (sh *scriptHost) Info(args ...any) {
	sh.engine.logger.Info(args...)
	sh.logEvent("info", "log", args...)
}

func (sh *scriptHost) Warn(args ...any) {
	sh.engine.logger.Warn(args...)
	sh.logEvent("warn", "warn", args...)
}

func (sh *scriptHost) Error(args ...any) {
	sh.engine.logger.Error(args...)
	sh.logEvent("error", "error", args...)
}

func (sh *scriptHost) Debug(args ...any) {
	sh.engine.logger.Debug(args...)
	sh.logEvent("debug", "debug", args...)
}

func (sh *scriptHost) SetEventLogger(logger func(level, message string)) {
	sh.eventLoggerMu.Lock()
	defer sh.eventLoggerMu.Unlock()
	sh.eventLogger = logger
}

// logEvent adds the message to the log of the running handler or job. The output of a playground
// script gets every level, also the ones the log filters out, and also top-level messages.
func (sh *scriptHost) logEvent(configuredLevel, eventLevel string, args ...any) {
	capture := sh.playground != nil
	if !capture && !sh.IsLevelEnabled(configuredLevel) {
		return
	}

	message := fmt.Sprint(args...)
	sh.eventLoggerMu.RLock()
	eventLogger := sh.eventLogger
	sh.eventLoggerMu.RUnlock()
	switch {
	case eventLogger != nil:
		eventLogger(eventLevel, message)
	case capture:
		sh.writeOutput(eventLevel, message, "")
	}
}

// withOutput returns an event logger that also writes to the output of a playground script, with
// the id of the event the handler runs for. The event keeps the level filter of the log. logged is
// set as soon as the handler writes a line, also one that the level filter keeps out of the event,
// because it is in the output. A timer of the script can write while the run ends, so it is atomic.
func (sh *scriptHost) withOutput(eventLog func(level, message string), eventId string, logged *atomic.Bool) func(level, message string) {
	if sh.playground == nil {
		return eventLog
	}
	return func(level, message string) {
		logged.Store(true)
		sh.writeOutput(level, message, eventId)
		if eventLog != nil && sh.IsLevelEnabled(configuredLevel(level)) {
			eventLog(level, message)
		}
	}
}

// captureOutput makes an event handler write its log and its error to the output of a playground
// script. A handler that ended without logging anything or failing writes a handled line: the
// output is the only place that says it was called.
func (sh *scriptHost) captureOutput(f common.EventHandlerFunc) common.EventHandlerFunc {
	if sh.playground == nil {
		return f
	}
	return func(ctx *common.EventContext) (bool, error) {
		var logged atomic.Bool
		ctx.EventLogger = sh.withOutput(ctx.EventLogger, ctx.EventId, &logged)
		handled, err := f(ctx)
		switch {
		case err != nil:
			sh.writeOutput("error", err.Error(), ctx.EventId)
		case !logged.Load():
			sh.writeHandled(ctx.EventId)
		}
		return handled, err
	}
}

func (sh *scriptHost) writeOutput(level, message, eventId string) {
	if sh.playground != nil {
		sh.playground.Log(sh.playgroundName, sh.playgroundRun, level, message, eventId)
	}
}

func (sh *scriptHost) writeHandled(eventId string) {
	if sh.playground != nil {
		sh.playground.Handled(sh.playgroundName, sh.playgroundRun, eventId)
	}
}

// reportLoadResult tells the playground whether the script could be loaded.
func (sh *scriptHost) reportLoadResult(err error) {
	if sh.playground == nil {
		return
	}
	if err != nil {
		sh.playground.LoadFailed(sh.playgroundName, sh.playgroundRun, err)
	} else {
		sh.playground.Loaded(sh.playgroundName, sh.playgroundRun)
	}
}

// configuredLevel is the log level of an event log level, console.log is logged at info.
func configuredLevel(eventLevel string) string {
	if eventLevel == "log" {
		return "info"
	}
	return eventLevel
}

func (sh *scriptHost) IsLevelEnabled(level string) bool {
	return sh.engine.IsLevelEnabled(level)
}

func (sh *scriptHost) OpenFile(path string, hint string) (*dynamic.Config, error) {
	u, err := url.Parse(path)
	if err != nil || len(u.Scheme) == 0 || len(u.Opaque) > 0 {
		if !filepath.IsAbs(path) {
			if len(hint) > 0 {
				path = filepath.Join(hint, path)
			} else {
				cwd := sh.Cwd()
				path = filepath.Join(cwd, path)
			}
		}

		u, err = file.ParseUrl(path)
		if err != nil {
			if len(hint) > 0 {
				return sh.OpenFile(path, "")
			}
			return nil, err
		}
	}

	// a file with an error is returned with the error, the script references it anyway
	return sh.engine.reader.Read(u, nil)
}

func (sh *scriptHost) KafkaClient() common.KafkaClient {
	return sh.engine.kafkaClient
}

func (sh *scriptHost) MqttClient() common.MqttClient {
	return sh.engine.mqttClient
}

func (sh *scriptHost) MailClient() common.MailClient {
	return sh.engine.mailClient
}

// HttpClient returns a client that logs every request of the script as an event, caused by the
// event in opts.CausedBy.
func (sh *scriptHost) HttpClient(opts common.HttpClientOptions) common.HttpClient {
	return &loggingHttpClient{client: sh.newHttpClient(opts), host: sh, causedBy: opts.CausedBy}
}

// newHttpClient returns a client that doesn't log. A webhook logs its own event.
func (sh *scriptHost) newHttpClient(opts common.HttpClientOptions) common.HttpClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()

	if opts.Insecure {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}

	if opts.Call != nil {
		noteConnectionsAt(transport, opts.Call)
	}

	var client common.HttpClient = &http.Client{
		Transport: transport,
		Timeout:   opts.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if l := len(via); l > opts.MaxRedirects {
				log.Warnf("Stopped after %d redirects, original URL was %s", opts.MaxRedirects, via[0].URL)
				return http.ErrUseLastResponse
			}
			return nil
		},
	}

	if opts.Call != nil {
		client = &callClient{client: client, call: opts.Call}
	}
	return client
}

// noteConnectionsAt tells the call the local address of every connection the transport opens,
// before the first byte is sent. The server of this process sees it as the remote address of
// the request and so knows that the request is part of the call.
func noteConnectionsAt(transport *http.Transport, call *callchain.Call) {
	dial := transport.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err == nil {
			call.NoteAddress(conn.LocalAddr().String())
		}
		return conn, err
	}
}

// callClient ends a request when its call fails.
type callClient struct {
	client common.HttpClient
	call   *callchain.Call
}

func (c *callClient) Do(r *http.Request) (*http.Response, error) {
	return c.client.Do(r.WithContext(c.call.Context()))
}

func (sh *scriptHost) WebsocketClient() common.WebsocketClient {
	return sh.engine.websocketClient
}

func (sh *scriptHost) HttpFeedClient() common.HttpFeedClient {
	return sh.engine.httpFeedClient
}

func (sh *scriptHost) CanClose() bool {
	if sh.script == nil {
		return true
	}
	return !sh.engine.Has(sh.name) && !sh.hasJobs() && sh.script.CanClose() && len(sh.cleanupFuncs) == 0
}

func (sh *scriptHost) FindFakerNode(name string) *generator.Node {
	return generator.FindByName(name)
}

func (sh *scriptHost) Lock() {
	sh.m.Lock()
}

func (sh *scriptHost) Unlock() {
	sh.m.Unlock()
}

func (sh *scriptHost) Store() common.Store {
	return sh.engine.store
}

func (sh *scriptHost) Cwd() string {
	u := sh.file.Info.Kernel().Url
	if len(u.Path) > 0 {
		return filepath.Dir(u.Path)
	}
	return filepath.Dir(u.Opaque)
}

func (sh *scriptHost) Webhook(name string, url string, args common.WebhookArgs, opts common.HttpClientOptions, causedBy string) (*common.WebhookResponse, error) {
	wh, api, err := sh.engine.app.Http.Webhook(name, args)
	if err != nil {
		return nil, err
	}
	// the event starts with the request, not when the response is in
	origin := events.Begin(causedBy)
	res, l, err := wh.RunWebhook(sh.newHttpClient(opts), url, args)
	if l != nil {
		sh.pushWebhookEvent(origin, l, api, name)
	}
	if err != nil {
		return nil, fmt.Errorf("webhook %s failed: %w", name, err)
	}
	return res, nil
}

// pushWebhookEvent logs a sent webhook request. The event has no path, so the dashboard shows
// it with the webhooks of the API and not with the incoming requests.
func (sh *scriptHost) pushWebhookEvent(origin events.Origin, l *openapi.HttpLog, api, webhook string) {
	l.Api = api
	l.Script = sh.file.Info.Key()
	if sh.sm == nil {
		return
	}

	traits := openapi.NewRequestTraits().WithName(api).
		With("webhook", webhook).With("method", strings.ToUpper(l.Request.Method))
	if _, err := sh.sm.PushFrom(origin, l, traits); err != nil {
		log.Errorf("failed to log webhook event: %v", err)
	}
}

func getScriptPath(u *url.URL) string {
	if len(u.Path) > 0 {
		return u.Path
	}
	return u.Opaque
}

func getDeepCopy(args []any) []string {
	result := make([]string, len(args))
	for i, arg := range args {
		if s, ok := arg.(Snapshotter); ok {
			arg = s.Snapshot()
		}
		b, _ := json.Marshal(arg)
		result[i] = string(b)
	}
	return result
}
