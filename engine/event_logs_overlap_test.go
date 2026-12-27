package engine_test

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/runtimetest"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	r "github.com/stretchr/testify/require"
)

// The runs of one script (jobs and event handlers) overlap when they wait for something. The test
// decides when each of them continues: a run waits for a request to a local server (fetch, or get
// that blocks the loop) and the test answers it. So the order is defined and no timing is involved.
func TestScript_OverlappingRunsKeepTheirOwnLogs(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		// sync names the runs that wait with get() and so block the event loop instead of awaiting
		sync []string
		run  func(h *overlap)
	}{
		{
			name: "two jobs await, the first one ends first",
			run: func(h *overlap) {
				h.start("JobA")
				h.start("JobB")
				h.finish("JobA")
				h.finish("JobB")
			},
		},
		{
			name: "two jobs await, the first one ends last",
			run: func(h *overlap) {
				h.start("JobA")
				h.start("JobB")
				h.finish("JobB")
				h.finish("JobA")
			},
		},
		{
			name: "second job is queued while the first one blocks the loop",
			sync: []string{"JobA", "JobB"},
			run: func(h *overlap) {
				h.start("JobA")
				h.startQueued("JobB")
				h.finish("JobA")
				h.waitUntilRequested("JobB")
				h.finish("JobB")
			},
		},
		{
			name: "job awaits, then an event handler starts",
			run: func(h *overlap) {
				h.start("JobA")
				h.start("HttpA")
				h.finish("JobA")
				h.finish("HttpA")
			},
		},
		{
			name: "event handler awaits, then a job starts",
			run: func(h *overlap) {
				h.start("HttpA")
				h.start("JobA")
				h.finish("HttpA")
				h.finish("JobA")
			},
		},
		{
			name: "job is queued while an event handler blocks the loop",
			sync: []string{"HttpA"},
			run: func(h *overlap) {
				h.start("HttpA")
				h.startQueued("JobA")
				h.finish("HttpA")
				h.waitUntilRequested("JobA")
				h.finish("JobA")
			},
		},
		{
			name: "two event handlers await, the first one ends first",
			run: func(h *overlap) {
				h.start("HttpA")
				h.start("HttpB")
				h.finish("HttpA")
				h.finish("HttpB")
			},
		},
		{
			name: "two event handlers await, the first one ends last",
			run: func(h *overlap) {
				h.start("HttpA")
				h.start("HttpB")
				h.finish("HttpB")
				h.finish("HttpA")
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := newOverlap(t, tc.sync)
			tc.run(h)
			h.requireEveryRunHasItsOwnLines()
		})
	}
}

// overlap runs a script with the jobs JobA and JobB and an http event handler. A run called
// "Job..." is the job of that name, a run called "Http..." is the handler for a request with that key.
// Each run logs "<name>-1", waits for a request to the gated server and logs "<name>-2".
type overlap struct {
	t   *testing.T
	sm  *events.StoreManager
	e   *engine.Engine
	srv *gatedServer

	// the fake scheduler hands over what it would run on schedule, in registration order
	jobs []func()
	// closed when the job of that index is entered, i.e. when it was started by the scheduler
	jobEntered []chan struct{}

	m       sync.Mutex
	ran     []string
	actions map[string][]*common.Action
	done    map[string]chan struct{}
}

var jobNames = map[string]int{"JobA": 0, "JobB": 1}

func newOverlap(t *testing.T, sync []string) *overlap {
	syncRuns := map[string]bool{}
	for _, name := range sync {
		syncRuns[name] = true
	}
	syncJson, err := json.Marshal(syncRuns)
	r.NoError(t, err)

	return newOverlapOf(t, func(base string) string {
		return fmt.Sprintf(`
		import { every, on } from 'mokapi'
		import { fetch, get } from 'mokapi/http'

		const base = '%s'
		const sync = %s

		async function run(name) {
			console.log(name + '-1')
			if (sync[name]) {
				get(base + '/' + name)
			} else {
				await fetch(base + '/' + name)
			}
			console.log(name + '-2')
		}

		export default () => {
			every('1m', () => run('JobA'), { tags: { name: 'JobA' } })
			every('1m', () => run('JobB'), { tags: { name: 'JobB' } })
			on('http', (req) => run(req.key))
		}
	`, base, syncJson)
	})
}

// newOverlapOf runs the script, which gets the url of the gated server, and registers the jobs
// JobA and JobB and an http handler as described at overlap.
func newOverlapOf(t *testing.T, script func(base string) string) *overlap {
	h := &overlap{
		t:       t,
		srv:     newGatedServer(t),
		actions: map[string][]*common.Action{},
		done:    map[string]chan struct{}{},
	}

	app := runtimetest.NewApp()
	app.Monitor.JobCounter = &metrics.Counter{}
	h.sm = app.Events
	scheduler := &enginetest.Scheduler{
		EveryFunc: func(every string, handler func(), opt common.JobOptions) (engine.Job, error) {
			h.jobs = append(h.jobs, handler)
			return nil, nil
		},
	}
	h.e = enginetest.NewEngine(
		engine.WithScheduler(scheduler),
		engine.WithApp(app),
		engine.WithScriptLoader(engine.ScriptLoaderFunc(func(file *dynamic.Config, host common.Host) (common.Script, error) {
			return jstest.New(js.WithFile(file), js.WithHost(&startedJobs{Host: host, h: h}))
		})),
	)
	t.Cleanup(h.e.Close)
	h.e.Start()

	r.NoError(t, h.e.AddScript(newScript("test.js", script(h.srv.URL))))
	r.Len(t, h.jobs, 2)
	return h
}

// startedJobs tells the test that a job is running: its handler is entered when the host has
// started the run.
type startedJobs struct {
	common.Host
	h *overlap
}

func (s *startedJobs) Every(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
	entered := make(chan struct{})
	s.h.jobEntered = append(s.h.jobEntered, entered)
	return s.Host.Every(every, func(cause string, eventLogger func(level, message string)) {
		close(entered)
		do(cause, eventLogger)
	}, opt)
}

// start begins the run and returns when it waits for its request.
func (h *overlap) start(name string) {
	h.begin(name)
	h.waitUntilRequested(name)
}

// startQueued begins a run that can't start before the one before it ends, because that one
// blocks the loop. It returns when the run has been handed to the loop.
func (h *overlap) startQueued(name string) {
	h.begin(name)
	if i, ok := jobNames[name]; ok {
		h.waitFor(h.jobEntered[i], name+" to start")
		return
	}
	h.t.Fatalf("%s is not a job, the test can't tell when it is queued", name)
}

func (h *overlap) begin(name string) {
	done := make(chan struct{})
	h.m.Lock()
	h.ran = append(h.ran, name)
	h.done[name] = done
	h.m.Unlock()

	go func() {
		defer close(done)
		if i, ok := jobNames[name]; ok {
			h.jobs[i]()
			return
		}
		req := &common.HttpEventRequest{Key: name}
		actions := h.e.EmitHttp("", req, &common.HttpEventResponse{})
		h.m.Lock()
		h.actions[name] = actions
		h.m.Unlock()
	}()
}

func (h *overlap) waitUntilRequested(name string) {
	select {
	case got := <-h.srv.requested:
		r.Equal(h.t, name, got, "request of the wrong run")
	case <-time.After(10 * time.Second):
		h.t.Fatalf("%s did not send its request", name)
	}
}

// finish answers the request of the run and waits until the run is over.
func (h *overlap) finish(name string) {
	h.srv.answer(name)
	h.waitFor(h.done[name], name+" to end")
}

func (h *overlap) waitFor(c <-chan struct{}, what string) {
	select {
	case <-c:
	case <-time.After(10 * time.Second):
		h.t.Fatalf("timeout waiting for %s", what)
	}
}

func (h *overlap) requireEveryRunHasItsOwnLines() {
	for _, name := range h.ran {
		assert.Equal(h.t, []string{name + "-1", name + "-2"}, h.logsOf(name), name)
	}
}

func (h *overlap) logsOf(name string) []string {
	var logs []common.Log
	if _, ok := jobNames[name]; ok {
		for _, evt := range h.sm.GetEvents(events.NewTraits().WithNamespace("job")) {
			if exec := evt.Data.(*common.JobExecution); exec.Tags["name"] == name {
				logs = exec.Logs
			}
		}
	} else {
		h.m.Lock()
		defer h.m.Unlock()
		for _, action := range h.actions[name] {
			logs = append(logs, action.Logs...)
		}
	}

	messages := []string{}
	for _, l := range logs {
		messages = append(messages, l.Message)
	}
	return messages
}

// gatedServer answers a request only when the test says so.
type gatedServer struct {
	*httptest.Server
	requested chan string

	m     sync.Mutex
	gates map[string]*gate
}

type gate struct {
	open chan struct{}
	once sync.Once
}

func newGatedServer(t *testing.T) *gatedServer {
	s := &gatedServer{requested: make(chan string, 16), gates: map[string]*gate{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		name := strings.TrimPrefix(req.URL.Path, "/")
		s.requested <- name
		<-s.gate(name).open
	}))
	t.Cleanup(func() {
		// a failed test must not leave a request waiting, Close would block on it
		s.m.Lock()
		for _, g := range s.gates {
			g.once.Do(func() { close(g.open) })
		}
		s.m.Unlock()
		s.Close()
	})
	return s
}

func (s *gatedServer) gate(name string) *gate {
	s.m.Lock()
	defer s.m.Unlock()
	g, ok := s.gates[name]
	if !ok {
		g = &gate{open: make(chan struct{})}
		s.gates[name] = g
	}
	return g
}

func (s *gatedServer) answer(name string) {
	g := s.gate(name)
	g.once.Do(func() { close(g.open) })
}
