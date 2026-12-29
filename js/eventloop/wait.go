package eventloop

import (
	"context"
	"fmt"
	"mokapi/engine/callchain"
	"runtime/debug"
	"sync"

	"github.com/dop251/goja"
	log "github.com/sirupsen/logrus"
)

// loopsByGoroutine finds the loop that runs on a goroutine.
var loopsByGoroutine sync.Map

// waitingLoopOf runs hand, which hands a job to this loop and waits for it. If the caller is the
// loop goroutine of another script, that loop waits for the job like for a call: the job
// carries the call, and the handlers of the waiting script that the job needs can run meanwhile
// (a sync produce() of A triggers a handler of B, which produces to a topic that A handles).
// hand gets a context that ends when the call fails, so the wait doesn't outlast it.
func waitingLoopOf(hand func(abandon context.Context) (goja.Value, error)) (goja.Value, error) {
	waiter, ok := loopsByGoroutine.Load(callchain.GoID())
	if !ok {
		return hand(context.Background())
	}

	var v goja.Value
	err := waiter.(*EventLoop).Wait(func(call *callchain.Call) error {
		var err error
		v, err = hand(call.Context())
		return err
	})
	return v, err
}

// workResult is how the work of a Wait ended.
type workResult struct {
	err error
	// panicked and recovered carry a panic of the work over to the loop goroutine
	panicked  bool
	recovered any
}

// Wait runs work on another goroutine and returns its error. It is for a call the script waits
// for, e.g. an HTTP request that another handler of the same script answers.
//
// While it waits, the loop runs the jobs that belong to the call: a request that work started,
// or one of the requests that it caused in turn, may need a handler of this script. Everything
// else (timers, unrelated requests) waits in the queue until Wait returns. The loop goroutine
// is the only one that touches the goja runtime, work must not.
//
// Wait returns an error of the call (callchain.Fail, callchain.ErrTooDeep) instead of the error
// of work, so an answer that arrives at the same moment can't win. A panic of work is raised
// again on the loop goroutine.
//
// If the loop is not running, or Wait is not called on the loop goroutine, nobody can hand jobs
// over and work runs on the calling goroutine.
func (loop *EventLoop) Wait(work func(call *callchain.Call) error) error {
	call, err := callchain.Begin(loop)
	if err != nil {
		return err
	}
	if !loop.onLoopGoroutine() {
		defer call.End()
		return work(call)
	}

	loop.beginWait()
	// a job that panics must not leave the loop waiting for nobody
	defer func() {
		call.End()
		loop.endWait()
	}()

	done := make(chan workResult, 1)
	go func() {
		var r workResult
		defer func() {
			if p := recover(); p != nil {
				r = workResult{panicked: true, recovered: p}
			}
			done <- r
		}()
		// what the work starts, e.g. a job for another loop, belongs to the call. The entry is
		// gone before the loop learns that the work has ended.
		defer callchain.Enter(call)()
		r.err = work(call)
	}()

	r := loop.runJobsOfCallUntil(done)
	if failure := call.Failure(); failure != nil {
		return failure
	}
	if r.panicked {
		panic(r.recovered)
	}
	return r.err
}

func (loop *EventLoop) runJobsOfCallUntil(done <-chan workResult) workResult {
	for {
		select {
		case r := <-done:
			return r
		case <-loop.nestedWake:
			loop.runNestedJobs()
		}
	}
}

// beginWait lets offerToWaitingCall hand jobs over. It has to be called before the work starts.
func (loop *EventLoop) beginWait() {
	loop.m.Lock()
	defer loop.m.Unlock()
	loop.waits++
}

// endWait stops accepting jobs once the last wait ended. A job that was handed over before
// runs now, because nobody else would run it. A job that arrives later is queued as usual.
func (loop *EventLoop) endWait() {
	loop.m.Lock()
	loop.waits--
	var leftover []job
	if loop.waits == 0 {
		leftover = loop.nested
		loop.nested = nil
	}
	loop.m.Unlock()

	for _, j := range leftover {
		loop.runNested(j)
	}
}

// offerToWaitingCall hands the job to the loop if the loop waits for a call of the chain that
// from belongs to. build gets that call. It returns false if the job has to be queued as usual:
// the loop doesn't wait for the chain, or the call ended meanwhile.
func (loop *EventLoop) offerToWaitingCall(from *callchain.Call, build func(waiting *callchain.Call) job) bool {
	loop.m.Lock()
	defer loop.m.Unlock()

	if loop.waits == 0 {
		return false
	}
	waiting := from.Awaiting(loop)
	if waiting == nil {
		return false
	}

	loop.nested = append(loop.nested, build(waiting))
	select {
	case loop.nestedWake <- struct{}{}:
	default:
	}
	return true
}

func (loop *EventLoop) runNestedJobs() {
	loop.m.Lock()
	jobs := loop.nested
	loop.nested = nil
	loop.m.Unlock()

	for _, j := range jobs {
		loop.runNested(j)
	}
}

// runNested runs a job inside the running one.
func (loop *EventLoop) runNested(j job) {
	j.eventLogger = loop.orRunning(j.eventLogger)
	loop.execute(j)
}

// execute runs the job with its cause, log and call, and restores those of the running job afterwards,
// also if the job panics. A job without a log runs without one on the host.
func (loop *EventLoop) execute(j job) {
	outer := loop.cause
	loop.cause = j.cause
	leave := callchain.Enter(j.call)
	restoreLogger := loop.useEventLogger(j.eventLogger)
	defer func() {
		restoreLogger()
		leave()
		loop.cause = outer
	}()
	defer loop.recoverPanic()
	j.run()
}

// recoverPanic is the last resort of a job that didn't catch its panic: it ends the job, not the
// loop and not Mokapi. The error goes to the log of the job, so call it before that is restored.
// Call it only with defer.
//
// The jobs of RunSync and RunAsync hand a panic to their caller. An exception that a Go function
// throws with goja's own values is caught by goja inside the running script and never gets here.
func (loop *EventLoop) recoverPanic() {
	if r := recover(); r != nil {
		// for Mokapi's own log only, the stack doesn't help in the log lines of the run
		log.Debugf("js: recovered from panic: %v", string(debug.Stack()))
		loop.host.Error(fmt.Sprintf("recovered from panic: %v", r))
	}
}

// useEventLogger makes the logger the one of the host and returns the function that gives the host
// the logger of the running job back. Call it only on the loop goroutine.
func (loop *EventLoop) useEventLogger(logger func(level, message string)) (restore func()) {
	outer := loop.eventLogger
	loop.eventLogger = logger
	loop.host.SetEventLogger(logger)
	return func() {
		loop.eventLogger = outer
		loop.host.SetEventLogger(outer)
	}
}

// orRunning returns the logger, or the one of the running job if there is none: a job that runs
// inside the running one without a log of its own writes to the log of the running job.
func (loop *EventLoop) orRunning(logger func(level, message string)) func(level, message string) {
	if logger != nil {
		return logger
	}
	return loop.eventLogger
}
