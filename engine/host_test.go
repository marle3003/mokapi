package engine

import (
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	mokapiruntime "mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"testing"
	"time"

	r "github.com/stretchr/testify/require"
)

type hostTestLogger struct{}

func (*hostTestLogger) Info(...interface{})        {}
func (*hostTestLogger) Warn(...interface{})        {}
func (*hostTestLogger) Error(...interface{})       {}
func (*hostTestLogger) Debug(...interface{})       {}
func (*hostTestLogger) IsLevelEnabled(string) bool { return true }

func TestScriptHost_EventLogger(t *testing.T) {
	tests := []struct {
		name     string
		act      func(sh *scriptHost)
		expected []hostTestLog
	}{
		{
			name: "log before event handler ends",
			act: func(sh *scriptHost) {
				sh.Info("message")
				sh.endEventHandler()
			},
			expected: []hostTestLog{{level: "log", message: "message"}},
		},
		{
			name: "log after event handler ends",
			act: func(sh *scriptHost) {
				sh.endEventHandler()
				sh.Info("message")
			},
			expected: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var logs []hostTestLog
			sh := &scriptHost{engine: &Engine{logger: &hostTestLogger{}}}
			sh.startEventHandler(func(level, message string) {
				logs = append(logs, hostTestLog{level: level, message: message})
			})

			test.act(sh)

			r.Equal(t, test.expected, logs)
		})
	}
}

func TestScriptHost_EndEventHandlerWaitsForActiveLogger(t *testing.T) {
	sh := &scriptHost{engine: &Engine{logger: &hostTestLogger{}}}
	loggerStarted := make(chan struct{})
	releaseLogger := make(chan struct{})
	loggerDone := make(chan struct{})
	handlerEnded := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseLogger:
		default:
			close(releaseLogger)
		}
	})

	var logs []hostTestLog
	// Keep the logger active until endEventHandler is waiting for it.
	sh.startEventHandler(func(level, message string) {
		close(loggerStarted)
		<-releaseLogger
		logs = append(logs, hostTestLog{level: level, message: message})
	})

	go func() {
		sh.Info("message")
		close(loggerDone)
	}()
	<-loggerStarted

	go func() {
		sh.endEventHandler()
		close(handlerEnded)
	}()

	// A pending writer makes TryRLock fail, proving that endEventHandler
	// is waiting instead of clearing the logger while it is in use.
	writerWaiting := false
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	for !writerWaiting {
		select {
		case <-handlerEnded:
			r.FailNow(t, "event handler ended while logger was active")
		case <-deadline.C:
			r.FailNow(t, "event handler did not attempt to acquire the logger lock")
		default:
		}

		if sh.eventLoggerMu.TryRLock() {
			sh.eventLoggerMu.RUnlock()
			runtime.Gosched()
			continue
		}
		writerWaiting = true
	}

	// Once the logger returns, both operations must finish and retain the log.
	close(releaseLogger)
	select {
	case <-loggerDone:
	case <-deadline.C:
		r.FailNow(t, "logger did not finish")
	}
	select {
	case <-handlerEnded:
	case <-deadline.C:
		r.FailNow(t, "event handler did not finish")
	}

	r.Equal(t, []hostTestLog{{level: "log", message: "message"}}, logs)
}

type hostTestLog struct {
	level   string
	message string
}

type stubJob struct {
	next time.Time
}

func (j stubJob) NextRun() time.Time { return j.next }

type stubScheduler struct {
	removed []Job
	// registered are the functions of the jobs, so a test can run them
	registered []func()
}

func (*stubScheduler) Start() {}
func (*stubScheduler) Close() {}
func (s *stubScheduler) Every(_ string, do func(), _ common.JobOptions) (Job, error) {
	s.registered = append(s.registered, do)
	return nil, nil
}
func (s *stubScheduler) Cron(_ string, do func(), _ common.JobOptions) (Job, error) {
	s.registered = append(s.registered, do)
	return nil, nil
}
func (s *stubScheduler) Remove(job Job) { s.removed = append(s.removed, job) }

func newTestHost(jobs map[int]*jobEntry) *scriptHost {
	return &scriptHost{
		name: "/scripts/test.js",
		file: &dynamic.Config{Info: dynamic.ConfigInfo{Url: &url.URL{Scheme: "file", Path: "/scripts/test.js"}}},
		jobs: jobs,
	}
}

func newTestEntry(maxRuns int, job Job) *jobEntry {
	return &jobEntry{
		job:      job,
		schedule: "5m",
		maxRuns:  maxRuns,
		tags:     map[string]string{"name": "test.js"},
		state:    newJobState(maxRuns),
	}
}

func TestScriptHost_Jobs(t *testing.T) {
	t.Run("job lookup after close finds nothing", func(t *testing.T) {
		sh := &scriptHost{jobs: map[int]*jobEntry{0: newTestEntry(0, stubJob{})}}
		r.NotNil(t, sh.entry(0))

		sh.takeJobs()

		r.Nil(t, sh.entry(0))
	})

	t.Run("cancel unknown job", func(t *testing.T) {
		sh := &scriptHost{jobs: map[int]*jobEntry{}}

		r.EqualError(t, sh.Cancel(1), "job not defined")
	})

	t.Run("jobs registered", func(t *testing.T) {
		sh := &scriptHost{jobs: map[int]*jobEntry{0: newTestEntry(0, stubJob{})}}
		r.True(t, sh.hasJobs())

		sh.takeJobs()

		r.False(t, sh.hasJobs())
	})

	t.Run("cancel removes the job from the scheduler and marks it cancelled", func(t *testing.T) {
		scheduler := &stubScheduler{}
		job := stubJob{next: time.Now().Add(time.Hour)}
		sh := newTestHost(map[int]*jobEntry{0: newTestEntry(0, job)})
		sh.engine = &Engine{scheduler: scheduler}

		r.NoError(t, sh.Cancel(0))

		r.Equal(t, []Job{job}, scheduler.removed)
		info := sh.listJobs()
		r.Len(t, info, 1)
		r.Equal(t, common.JobStateCancelled, info[0].State)
		r.True(t, info[0].NextRun.IsZero())
	})

	t.Run("cancel a job without scheduler job", func(t *testing.T) {
		scheduler := &stubScheduler{}
		sh := newTestHost(map[int]*jobEntry{0: newTestEntry(1, nil)})
		sh.engine = &Engine{scheduler: scheduler}

		r.NoError(t, sh.Cancel(0))

		r.Equal(t, []Job{nil}, scheduler.removed)
		r.Equal(t, common.JobStateCancelled, sh.listJobs()[0].State)
	})
}

func TestJobState(t *testing.T) {
	run := common.JobRun{EventId: "evt", Status: common.JobStatusSuccess}

	tests := []struct {
		name    string
		maxRuns int
		act     func(s *jobState)
		runs    int
		state   string
		hasRun  bool
	}{
		{name: "not run yet", maxRuns: -1, act: func(s *jobState) {},
			runs: 0, state: common.JobStateScheduled},
		{name: "one run", maxRuns: -1, act: func(s *jobState) { s.finishRun(run) },
			runs: 1, state: common.JobStateScheduled, hasRun: true},
		{name: "unlimited job never finishes", maxRuns: -1,
			act:  func(s *jobState) { s.finishRun(run); s.finishRun(run); s.finishRun(run) },
			runs: 3, state: common.JobStateScheduled, hasRun: true},
		{name: "limited job is scheduled until its last run", maxRuns: 2,
			act:  func(s *jobState) { s.finishRun(run) },
			runs: 1, state: common.JobStateScheduled, hasRun: true},
		{name: "limited job finishes with its last run", maxRuns: 2,
			act:  func(s *jobState) { s.finishRun(run); s.finishRun(run) },
			runs: 2, state: common.JobStateFinished, hasRun: true},
		{name: "limited job with one run finishes after it", maxRuns: 1,
			act:  func(s *jobState) { s.finishRun(run) },
			runs: 1, state: common.JobStateFinished, hasRun: true},
		{name: "cancelled job", maxRuns: -1, act: func(s *jobState) { s.cancel() },
			runs: 0, state: common.JobStateCancelled},
		{name: "cancelled wins over a finishing run", maxRuns: 1,
			act:  func(s *jobState) { s.cancel(); s.finishRun(run) },
			runs: 1, state: common.JobStateCancelled, hasRun: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newJobState(tc.maxRuns)

			tc.act(s)

			snapshot := s.snapshot()
			r.Equal(t, tc.runs, snapshot.runs)
			r.Equal(t, tc.state, snapshot.state)
			if tc.hasRun {
				r.Equal(t, &run, snapshot.lastRun)
			} else {
				r.Nil(t, snapshot.lastRun)
			}
		})
	}

	t.Run("next run number counts the run in progress", func(t *testing.T) {
		s := newJobState(-1)
		r.Equal(t, 1, s.nextRunNumber())
		s.finishRun(run)
		r.Equal(t, 2, s.nextRunNumber())
	})
}

func TestScriptHost_ListJobs(t *testing.T) {
	newHost := newTestHost

	t.Run("registered job that has not run", func(t *testing.T) {
		next := time.Now().Add(time.Hour)
		sh := newHost(map[int]*jobEntry{0: newTestEntry(3, stubJob{next: next})})

		info := sh.listJobs()

		r.Len(t, info, 1)
		r.Equal(t, sh.file.Info.Key()+"-0", info[0].Id)
		r.Equal(t, "test.js", info[0].Name)
		r.Equal(t, "5m", info[0].Schedule)
		r.Equal(t, 3, info[0].MaxRuns)
		r.Equal(t, 0, info[0].Runs)
		r.Equal(t, common.JobStateScheduled, info[0].State)
		r.Equal(t, next, info[0].NextRun)
		r.Equal(t, map[string]string{"name": "test.js"}, info[0].Tags)
		r.Nil(t, info[0].LastRun)
	})

	t.Run("job after a run", func(t *testing.T) {
		entry := newTestEntry(-1, stubJob{})
		run := common.JobRun{EventId: "evt", Time: time.Now(), Duration: 12, Status: common.JobStatusWarning}
		entry.state.finishRun(run)
		sh := newHost(map[int]*jobEntry{0: entry})

		info := sh.listJobs()

		r.Equal(t, 1, info[0].Runs)
		r.Equal(t, &run, info[0].LastRun)
		r.True(t, info[0].NextRun.IsZero())
	})

	t.Run("finished job has no next run", func(t *testing.T) {
		entry := newTestEntry(1, stubJob{next: time.Now().Add(time.Hour)})
		entry.state.finishRun(common.JobRun{})
		sh := newHost(map[int]*jobEntry{0: entry})

		info := sh.listJobs()

		r.Equal(t, common.JobStateFinished, info[0].State)
		r.True(t, info[0].NextRun.IsZero())
	})

	t.Run("finished job without scheduler job has no next run", func(t *testing.T) {
		entry := newTestEntry(1, nil)
		entry.state.finishRun(common.JobRun{})
		sh := newHost(map[int]*jobEntry{0: entry})

		info := sh.listJobs()

		r.Equal(t, common.JobStateFinished, info[0].State)
		r.True(t, info[0].NextRun.IsZero())
	})

	t.Run("id uses the file key even if the fileKey tag is overridden", func(t *testing.T) {
		entry := newTestEntry(-1, stubJob{})
		entry.tags["fileKey"] = "custom"
		sh := newHost(map[int]*jobEntry{0: entry})

		info := sh.listJobs()

		r.Equal(t, sh.file.Info.Key()+"-0", info[0].Id)
		r.Equal(t, "custom", info[0].Tags["fileKey"])
	})

	t.Run("jobs are ordered by their index", func(t *testing.T) {
		sh := newHost(map[int]*jobEntry{
			2: newTestEntry(-1, stubJob{}),
			0: newTestEntry(-1, stubJob{}),
			1: newTestEntry(-1, stubJob{}),
		})

		info := sh.listJobs()

		key := sh.file.Info.Key()
		r.Equal(t, []string{key + "-0", key + "-1", key + "-2"}, []string{info[0].Id, info[1].Id, info[2].Id})
	})

	t.Run("no jobs after close", func(t *testing.T) {
		sh := newHost(map[int]*jobEntry{0: newTestEntry(-1, stubJob{})})

		sh.takeJobs()

		r.Empty(t, sh.listJobs())
	})
}

func TestScriptHost_JobRunWithoutStoredEvent(t *testing.T) {
	sh := newTestHost(map[int]*jobEntry{})
	sh.sm = events.NewStoreManager(nil)
	sh.engine = &Engine{app: &mokapiruntime.App{Monitor: monitor.New()}}
	entry := newTestEntry(-1, stubJob{})
	sh.jobs[0] = entry
	run := sh.newJobFunc(func(string) {}, entry, 0)
	// without its store PushEvent fails ("no store found")
	sh.sm.ResetStores(events.NewTraits().WithNamespace("job"))

	before := time.Now()
	run()

	info := sh.listJobs()
	r.Equal(t, 1, info[0].Runs)
	r.NotNil(t, info[0].LastRun)
	r.Empty(t, info[0].LastRun.EventId)
	r.False(t, info[0].LastRun.Time.Before(before), "lastRun.Time must be the time of the run, got %v", info[0].LastRun.Time)
}

func TestScriptHost_JobRunIsAnEventOfItsOwn(t *testing.T) {
	newJobHost := func() (*scriptHost, *jobEntry, *events.StoreManager) {
		sm := events.NewStoreManager(nil)
		sm.SetStore(10, events.NewTraits().WithNamespace("job"))
		sh := newTestHost(map[int]*jobEntry{})
		sh.sm = sm
		sh.engine = &Engine{app: &mokapiruntime.App{Monitor: monitor.New()}}
		entry := newTestEntry(-1, stubJob{})
		sh.jobs[0] = entry
		return sh, entry, sm
	}
	runEvents := func(sm *events.StoreManager) []events.Event {
		return sm.GetEvents(events.NewTraits().WithNamespace("job"))
	}

	t.Run("handler gets the id of the event of the run", func(t *testing.T) {
		sh, entry, sm := newJobHost()
		var cause string
		run := sh.newJobFunc(func(c string) { cause = c }, entry, 0)

		run()

		evts := runEvents(sm)
		r.Len(t, evts, 1)
		r.NotEmpty(t, cause)
		r.Equal(t, cause, evts[0].Id)
		r.Equal(t, cause, sh.listJobs()[0].LastRun.EventId)
	})

	t.Run("event time is the start of the run", func(t *testing.T) {
		sh, entry, sm := newJobHost()
		run := sh.newJobFunc(func(string) { time.Sleep(50 * time.Millisecond) }, entry, 0)

		before := time.Now()
		run()

		evt := runEvents(sm)[0]
		r.False(t, evt.Time.Before(before))
		r.Less(t, time.Since(evt.Time), 2*time.Second)
		r.WithinDuration(t, before, evt.Time, 40*time.Millisecond, "time is taken before the handler runs, not after")
		r.Equal(t, evt.Time, sh.listJobs()[0].LastRun.Time)
	})

	t.Run("run has no cause", func(t *testing.T) {
		sh, entry, sm := newJobHost()
		run := sh.newJobFunc(func(string) {}, entry, 0)

		run()

		r.Empty(t, runEvents(sm)[0].CausedBy)
	})

	t.Run("every run gets its own id", func(t *testing.T) {
		sh, entry, _ := newJobHost()
		var causes []string
		run := sh.newJobFunc(func(c string) { causes = append(causes, c) }, entry, 0)

		run()
		run()

		r.Len(t, causes, 2)
		r.NotEqual(t, causes[0], causes[1])
	})
}

func TestScriptHost_JobRunsOfOneJob(t *testing.T) {
	newJobHost := func(sm *events.StoreManager, scheduler *stubScheduler, storeSize int64) *scriptHost {
		sh := newTestHost(map[int]*jobEntry{})
		sh.sm = sm
		sh.engine = &Engine{
			scheduler: scheduler,
			app:       &mokapiruntime.App{Monitor: monitor.New()},
			cfgEvent:  static.Event{Store: map[string]static.Store{"default": {Size: storeSize}}},
		}
		return sh
	}
	runsOf := func(sm *events.StoreManager, jobId string) []events.Event {
		return sm.GetEvents(events.NewTraits().WithNamespace("job").With("jobId", jobId))
	}

	t.Run("jobId is the id of the job list", func(t *testing.T) {
		scheduler := &stubScheduler{}
		sm := events.NewStoreManager(nil)
		sh := newJobHost(sm, scheduler, 10)

		_, err := sh.Every("1m", func(string) {}, common.JobOptions{})
		r.NoError(t, err)
		_, err = sh.Cron("* * * * *", func(string) {}, common.JobOptions{})
		r.NoError(t, err)
		for _, do := range scheduler.registered {
			do()
		}

		jobs := sh.listJobs()
		r.Len(t, jobs, 2)
		for _, job := range jobs {
			evts := runsOf(sm, job.Id)
			r.Len(t, evts, 1, job.Id)
			r.Equal(t, job.Id, evts[0].Traits.Get("jobId"))
			r.Equal(t, evts[0].Id, job.LastRun.EventId)
		}
	})

	t.Run("a frequent job does not remove the runs of another job", func(t *testing.T) {
		scheduler := &stubScheduler{}
		sm := events.NewStoreManager(nil)
		sh := newJobHost(sm, scheduler, 2)
		_, _ = sh.Every("1s", func(string) {}, common.JobOptions{})
		_, _ = sh.Every("1h", func(string) {}, common.JobOptions{})

		scheduler.registered[1]()
		for i := 0; i < 5; i++ {
			scheduler.registered[0]()
		}

		jobs := sh.listJobs()
		r.Len(t, runsOf(sm, jobs[0].Id), 2, "limited to the size of its own store")
		r.Len(t, runsOf(sm, jobs[1].Id), 1)
	})

	t.Run("a reload keeps the runs and adds no second store", func(t *testing.T) {
		sm := events.NewStoreManager(nil)
		first := &stubScheduler{}
		_, _ = newJobHost(sm, first, 10).Every("1m", func(string) {}, common.JobOptions{})
		first.registered[0]()

		second := &stubScheduler{}
		reloaded := newJobHost(sm, second, 10)
		_, _ = reloaded.Every("1m", func(string) {}, common.JobOptions{})
		second.registered[0]()

		jobId := reloaded.listJobs()[0].Id
		r.Len(t, runsOf(sm, jobId), 2)
		r.Len(t, sm.GetStores(events.NewTraits().WithNamespace("job").With("jobId", jobId)), 1)
	})

	t.Run("a run that throws has its duration", func(t *testing.T) {
		scheduler := &stubScheduler{}
		sm := events.NewStoreManager(nil)
		sh := newJobHost(sm, scheduler, 10)
		_, _ = sh.Every("1m", func(string) {
			time.Sleep(20 * time.Millisecond)
			panic("job failed")
		}, common.JobOptions{})

		scheduler.registered[0]()

		job := sh.listJobs()[0]
		exec := runsOf(sm, job.Id)[0].Data.(*common.JobExecution)
		r.Equal(t, "job failed", exec.Error.Message)
		r.GreaterOrEqual(t, exec.Duration, int64(20))
		r.Equal(t, exec.Duration, job.LastRun.Duration)
	})
}

func TestScriptHost_HttpClient_LogsRequestsOfTheScript(t *testing.T) {
	newHost := func() (*scriptHost, *events.StoreManager) {
		sm := events.NewStoreManager(nil)
		sm.SetUnindexedStore(10, events.NewTraits().WithNamespace("http").WithType(openapi.TypeClient))
		sh := newTestHost(nil)
		sh.sm = sm
		return sh, sm
	}
	clientEvents := func(sm *events.StoreManager) []events.Event {
		return sm.GetEvents(events.NewTraits().WithNamespace("http").WithType(openapi.TypeClient))
	}
	receiver := func(t *testing.T) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			time.Sleep(30 * time.Millisecond)
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("created"))
		}))
		t.Cleanup(s.Close)
		return s
	}

	t.Run("event has request, response, script and cause", func(t *testing.T) {
		sh, sm := newHost()
		server := receiver(t)
		client := sh.HttpClient(common.HttpClientOptions{CausedBy: "request-1"})
		req, err := http.NewRequest(http.MethodPost, server.URL+"/orders", strings.NewReader(`{"id":1}`))
		r.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")

		before := time.Now()
		res, err := client.Do(req)

		r.NoError(t, err)
		body, _ := io.ReadAll(res.Body)
		r.Equal(t, "created", string(body), "the caller still reads the body")
		evts := clientEvents(sm)
		r.Len(t, evts, 1)
		r.Equal(t, "request-1", evts[0].CausedBy)
		r.Equal(t, "test.js", evts[0].Traits.GetName())
		r.WithinDuration(t, before, evts[0].Time, 20*time.Millisecond, "the event starts with the request")
		l := evts[0].Data.(*openapi.HttpLog)
		r.Equal(t, http.MethodPost, l.Request.Method)
		r.Equal(t, server.URL+"/orders", l.Request.Url)
		r.Equal(t, `{"id":1}`, l.Request.Body)
		r.Equal(t, http.StatusCreated, l.Response.StatusCode)
		r.Equal(t, "created", l.Response.Body)
		r.Equal(t, sh.file.Info.Key(), l.Script)
		r.GreaterOrEqual(t, l.Duration, int64(30))
		r.Empty(t, l.Error)
	})

	t.Run("failed request is logged with its error", func(t *testing.T) {
		sh, sm := newHost()
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:1/", nil)

		_, err := sh.HttpClient(common.HttpClientOptions{}).Do(req)

		r.Error(t, err)
		evts := clientEvents(sm)
		r.Len(t, evts, 1)
		r.Empty(t, evts[0].CausedBy)
		l := evts[0].Data.(*openapi.HttpLog)
		r.Nil(t, l.Response)
		r.NotEmpty(t, l.Error)
	})

	t.Run("host without event store sends the request", func(t *testing.T) {
		sh := newTestHost(nil)
		server := receiver(t)
		req, _ := http.NewRequest(http.MethodGet, server.URL, nil)

		res, err := sh.HttpClient(common.HttpClientOptions{}).Do(req)

		r.NoError(t, err)
		r.Equal(t, http.StatusCreated, res.StatusCode)
	})
}

func TestScriptHost_HttpClient_BodyReadFails(t *testing.T) {
	// the server announces 100 bytes and sends 10
	halfBody := func(t *testing.T, then func()) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("0123456789"))
			w.(http.Flusher).Flush()
			then()
		}))
		t.Cleanup(s.Close)
		return s
	}

	t.Run("timeout while the body is read is an error", func(t *testing.T) {
		release := make(chan struct{})
		server := halfBody(t, func() { <-release })
		t.Cleanup(func() { close(release) })
		sh := newTestHost(nil)
		req, _ := http.NewRequest(http.MethodGet, server.URL, nil)

		res, err := sh.HttpClient(common.HttpClientOptions{Timeout: 200 * time.Millisecond}).Do(req)

		r.Error(t, err)
		r.Nil(t, res)
	})

	t.Run("connection closed while the body is read is an error", func(t *testing.T) {
		server := halfBody(t, func() {})
		sh := newTestHost(nil)
		req, _ := http.NewRequest(http.MethodGet, server.URL, nil)

		res, err := sh.HttpClient(common.HttpClientOptions{Timeout: 5 * time.Second}).Do(req)

		r.ErrorIs(t, err, io.ErrUnexpectedEOF)
		r.Nil(t, res)
	})
}

func TestScriptHost_Webhook(t *testing.T) {
	newApp := func() *mokapiruntime.App {
		app := mokapiruntime.New(&static.Config{}, &dynamictest.Reader{})
		app.Http.Add(dynamictest.NewConfig(openapitest.NewConfig("3.1.0",
			openapitest.WithInfo("Petstore", "", ""),
			openapitest.WithWebhook("newPet",
				openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusAccepted)),
			),
			openapitest.WithWebhook("needsHeader",
				openapitest.WithOperation(http.MethodPost,
					openapitest.WithHeaderParam("X-Signature", true),
					openapitest.WithResponse(http.StatusOK),
				),
			),
		), dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("petstore.yml")))))
		return app
	}
	newHost := func(app *mokapiruntime.App) *scriptHost {
		sh := newTestHost(nil)
		sh.engine = &Engine{app: app}
		sh.sm = app.Events
		return sh
	}
	receiver := func(t *testing.T, status int) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		t.Cleanup(s.Close)
		return s.URL
	}
	webhookEvents := func(app *mokapiruntime.App) []events.Event {
		return app.Events.GetEvents(events.NewTraits().WithNamespace("http").WithName("Petstore"))
	}

	t.Run("sent webhook is pushed with traits and script", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)

		res, err := sh.Webhook("newPet", receiver(t, http.StatusAccepted), common.WebhookArgs{}, common.HttpClientOptions{}, "")

		r.NoError(t, err)
		r.Equal(t, http.StatusAccepted, res.StatusCode)
		evts := webhookEvents(app)
		r.Len(t, evts, 1)
		r.Equal(t, events.Traits{"namespace": "http", "name": "Petstore", "webhook": "newPet", "method": "POST", "type": "request"}, evts[0].Traits)
		l := evts[0].Data.(*openapi.HttpLog)
		r.Equal(t, "Petstore", l.Api)
		r.Equal(t, sh.file.Info.Key(), l.Script)
		r.Equal(t, http.StatusAccepted, l.Response.StatusCode)
		r.Empty(t, l.Error)
	})

	t.Run("webhook event has the cause and starts before the response", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(50 * time.Millisecond)
			w.WriteHeader(http.StatusAccepted)
		}))
		t.Cleanup(slow.Close)

		before := time.Now()
		_, err := sh.Webhook("newPet", slow.URL, common.WebhookArgs{}, common.HttpClientOptions{}, "request-1")

		r.NoError(t, err)
		evt := webhookEvents(app)[0]
		r.Equal(t, "request-1", evt.CausedBy)
		r.WithinDuration(t, before, evt.Time, 40*time.Millisecond)
	})

	t.Run("webhook request is not logged as a request of the script", func(t *testing.T) {
		app := newApp()
		app.Events.SetUnindexedStore(10, events.NewTraits().WithNamespace("http").WithType(openapi.TypeClient))
		sh := newHost(app)

		_, err := sh.Webhook("newPet", receiver(t, http.StatusAccepted), common.WebhookArgs{}, common.HttpClientOptions{}, "")

		r.NoError(t, err)
		r.Len(t, webhookEvents(app), 1)
		r.Empty(t, app.Events.GetEvents(events.NewTraits().WithNamespace("http").WithType(openapi.TypeClient)))
	})

	t.Run("lower case method is a trait in upper case", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)

		_, err := sh.Webhook("newPet", receiver(t, http.StatusAccepted), common.WebhookArgs{Method: "post"}, common.HttpClientOptions{}, "")

		r.NoError(t, err)
		r.Equal(t, "POST", webhookEvents(app)[0].Traits.Get("method"))
	})

	t.Run("failure after sending is pushed with error", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)

		_, err := sh.Webhook("newPet", "http://127.0.0.1:1/hooks", common.WebhookArgs{}, common.HttpClientOptions{}, "")

		r.Error(t, err)
		evts := webhookEvents(app)
		r.Len(t, evts, 1)
		l := evts[0].Data.(*openapi.HttpLog)
		r.Nil(t, l.Response)
		r.Contains(t, l.Error, "connection refused")
		r.Equal(t, sh.file.Info.Key(), l.Script)
	})

	t.Run("no event when nothing was sent", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)

		_, err := sh.Webhook("unknown", receiver(t, http.StatusOK), common.WebhookArgs{}, common.HttpClientOptions{}, "")
		r.Error(t, err)
		_, err = sh.Webhook("needsHeader", receiver(t, http.StatusOK), common.WebhookArgs{}, common.HttpClientOptions{}, "")
		r.Error(t, err)

		r.Empty(t, webhookEvents(app))
	})

	t.Run("without event store manager the webhook is still sent", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)
		sh.sm = nil

		var res *common.WebhookResponse
		var err error
		r.NotPanics(t, func() {
			res, err = sh.Webhook("newPet", receiver(t, http.StatusAccepted), common.WebhookArgs{}, common.HttpClientOptions{}, "")
		})

		r.NoError(t, err)
		r.Equal(t, http.StatusAccepted, res.StatusCode)
		r.Empty(t, webhookEvents(app))
	})

	t.Run("webhook is not an HTTP request in the metrics", func(t *testing.T) {
		app := newApp()
		sh := newHost(app)

		_, err := sh.Webhook("newPet", receiver(t, http.StatusAccepted), common.WebhookArgs{}, common.HttpClientOptions{}, "")

		r.NoError(t, err)
		r.Equal(t, float64(0), app.Monitor.Http.RequestCounter.Sum(metrics.NewQuery()))
		r.Equal(t, float64(0), app.Monitor.Http.LastRequest.Value(metrics.NewQuery()))
	})
}
