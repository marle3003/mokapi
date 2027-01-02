package eventloop

import (
	"context"
	"errors"
	"fmt"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

// timer is the id that setTimeout and setInterval hand to the script. It owns one share of
// EventLoop.jobCount from its start until release, which gives the share back exactly once.
//
// release and the callbacks of a timer run on the loop goroutine, like the script that calls
// clearTimeout or clearInterval. Only the Go timer or ticker behind it runs on other goroutines,
// and it only queues the callback.
type timer struct {
	loop     *EventLoop
	released atomic.Bool
	// stopSource ends the Go timer or the goroutine of the interval. Set by setTimeout and
	// setInterval before the callback can run.
	stopSource func()
}

// job is a function the loop runs, together with the event that caused it, the log of its run and
// the call whose goroutine handed it over.
type job struct {
	run         func()
	cause       string
	call        *callchain.Call
	eventLogger func(level, message string)
}

type JobFunc func(vm *goja.Runtime) (goja.Value, error)

type JobContext struct {
	// EventLogger takes the log lines of the run: everything the job writes, also later from a
	// timer or after an await. A job without one that the loop runs inside another job (faker)
	// writes to the log of the running job.
	EventLogger func(level, message string)
	// Cause is the id of the event this job handles. Everything the job starts, also later from a
	// timer or after an await, points back to it.
	Cause string
}

// ErrStopped is returned by RunSync and RunAsync when the loop is stopped before the job's result is available.
var ErrStopped = errors.New("event loop stopped")

// RejectionError is the error of a rejected promise. Its text is the reason, without a position.
type RejectionError struct {
	message string
	// exception has the stack of a reason that is an Error. Read its value only on the loop.
	exception *goja.Exception
}

func (e *RejectionError) Error() string {
	return e.message
}

func (e *RejectionError) Unwrap() error {
	return e.exception
}

// outcome is the result of a RunSync or RunAsync job. It is written to the job's result channel exactly once.
type outcome struct {
	value goja.Value
	err   error
}

type EventLoop struct {
	vm   *goja.Runtime
	host common.Host

	exports goja.Value

	queueChan chan job
	// stopChan is closed by Stop, also if the loop was never started
	stopChan chan struct{}
	stopOnce sync.Once
	// stopped is closed by the loop goroutine when it exits
	stopped  chan struct{}
	running  atomic.Bool
	jobCount atomic.Int32

	loopGoID uint64
	// cause and eventLogger belong to the job that is running. Only the loop goroutine reads and
	// writes them. The host gets eventLogger for the duration of the job.
	cause       string
	eventLogger func(level, message string)

	// While the loop waits for calls (see Wait), jobs of these calls are handed over in nested.
	// waits and nested are guarded by m, nestedWake tells the waiting loop about a new job.
	m          sync.Mutex
	waits      int
	nested     []job
	nestedWake chan struct{}
}

func New(vm *goja.Runtime, host common.Host) *EventLoop {
	r := &EventLoop{
		vm:        vm,
		host:      host,
		queueChan: make(chan job, 1),
		stopChan:  make(chan struct{}),
		stopped:   make(chan struct{}),

		nestedWake: make(chan struct{}, 1),
	}

	r.exports = vm.NewObject()
	_ = vm.Set("exports", r.exports)
	_ = vm.Set("setTimeout", r.setTimeout)
	_ = vm.Set("clearTimeout", r.clearTimer)
	_ = vm.Set("setInterval", r.setInterval)
	_ = vm.Set("clearInterval", r.clearTimer)

	return r
}

func (loop *EventLoop) Run(fn func(vm *goja.Runtime)) {
	if loop.running.Load() {
		loop.enqueue(job{run: func() { fn(loop.vm) }})
	} else {
		fn(loop.vm)
	}
}

// enqueue hands the function to the loop. After Stop the loop starts no queued job, and it may never
// have been started, so the function is dropped instead of blocking the caller's goroutine forever.
func (loop *EventLoop) enqueue(j job) {
	select {
	case loop.queueChan <- j:
	case <-loop.stopChan:
	}
}

// RunSync runs fn on the loop and waits for its result. Like Run, it calls fn directly
// when the loop isn't running. It returns ErrStopped if the loop stops before the result is available.
//
// Called on the loop goroutine of another script, the caller waits like for any call, see Wait.
func (loop *EventLoop) RunSync(fn func(vm *goja.Runtime) (goja.Value, error)) (goja.Value, error) {
	if loop.onLoopGoroutine() || !loop.running.Load() {
		return fn(loop.vm)
	}

	return waitingLoopOf(func(abandon context.Context) (goja.Value, error) {
		return loop.runSync(fn, abandon)
	})
}

func (loop *EventLoop) runSync(fn func(vm *goja.Runtime) (goja.Value, error), abandon context.Context) (goja.Value, error) {
	result := make(chan outcome, 1)
	call := callchain.Current()
	j := job{call: call, run: func() {
		// the caller waits for the result, so a panic is handed over as error
		defer func() {
			if r := recover(); r != nil {
				result <- outcome{err: panicAsError(r)}
			}
		}()
		v, err := fn(loop.vm)
		result <- outcome{value: v, err: err}
	}}
	if loop.offerToWaitingCall(call, func(*callchain.Call) job { return j }) {
		return loop.awaitOutcome(result, abandon)
	}
	return loop.submitAndWait(j, result, abandon)
}

// RunAsync runs fn on the loop and waits until the promise it returns is settled. Called on the
// loop goroutine of another script, the caller waits like for any call, see Wait.
func (loop *EventLoop) RunAsync(fn JobFunc, ctx *JobContext) (goja.Value, error) {
	if loop.onLoopGoroutine() {
		// a handler of the same script can run inside another one, e.g. a sync produce
		outer := loop.cause
		loop.cause = ctx.Cause
		restoreLogger := loop.useEventLogger(loop.orRunning(ctx.EventLogger))
		defer func() {
			restoreLogger()
			loop.cause = outer
		}()
		return fn(loop.vm)
	}

	if !loop.running.Load() {
		return nil, fmt.Errorf("event loop not started")
	}

	select {
	case <-loop.stopped:
		return nil, ErrStopped
	default:
	}

	return waitingLoopOf(func(abandon context.Context) (goja.Value, error) {
		return loop.runAsync(fn, ctx, abandon)
	})
}

func (loop *EventLoop) runAsync(fn JobFunc, ctx *JobContext, abandon context.Context) (goja.Value, error) {
	result := make(chan outcome, 1)
	call := callchain.Current()
	offered := loop.offerToWaitingCall(call, func(waiting *callchain.Call) job {
		// A handler that awaits can't finish inside the wait, so the waiting call gets an error
		neverFinishes := func() { waiting.Fail(callchain.ErrNeverFinishes) }
		return job{run: loop.newJob(fn, result, neverFinishes), cause: ctx.Cause, call: call, eventLogger: ctx.EventLogger}
	})
	if offered {
		return loop.awaitOutcome(result, abandon)
	}

	return loop.submitAndWait(job{run: loop.newJob(fn, result, nil), cause: ctx.Cause, call: call, eventLogger: ctx.EventLogger}, result, abandon)
}

// submitAndWait hands the job to the loop and waits for its outcome. The result channel
// must be buffered, so a job that still runs after the caller gave up never blocks the loop.
func (loop *EventLoop) submitAndWait(j job, result <-chan outcome, abandon context.Context) (goja.Value, error) {
	select {
	case loop.queueChan <- j:
	case <-loop.stopped:
		return nil, ErrStopped
	case <-abandon.Done():
		return nil, context.Cause(abandon)
	}

	return loop.awaitOutcome(result, abandon)
}

// awaitOutcome gives up when abandon is done, e.g. because the call that waits for the job has
// failed. The job is not stopped, it finishes later and its outcome is dropped.
func (loop *EventLoop) awaitOutcome(result <-chan outcome, abandon context.Context) (goja.Value, error) {
	select {
	case o := <-result:
		return o.value, o.err
	case <-loop.stopped:
		return nil, ErrStopped
	case <-abandon.Done():
		return nil, context.Cause(abandon)
	}
}

// newJob wraps fn so that everything touching goja values, including the promise
// state, happens on the loop goroutine.
//
// onPending (optional) is called if the job returns a promise that is not settled yet.
func (loop *EventLoop) newJob(fn JobFunc, result chan<- outcome, onPending func()) func() {
	return func() {
		defer func() {
			if r := recover(); r != nil {
				result <- outcome{err: panicAsError(r)}
			}
		}()

		v, err := fn(loop.vm)
		if err != nil {
			result <- outcome{err: err}
			return
		}
		loop.deliver(v, result, onPending)
	}
}

func panicAsError(recovered any) error {
	if err, ok := recovered.(error); ok {
		return err
	}
	return fmt.Errorf("%v", recovered)
}

func (loop *EventLoop) deliver(v goja.Value, result chan<- outcome, onPending func()) {
	if v == nil {
		v = goja.Undefined()
	}

	p, ok := v.Export().(*goja.Promise)
	switch {
	case !ok:
		result <- outcome{value: v}
	case p.State() == goja.PromiseStatePending:
		loop.deliverWhenSettled(v, p, result)
		if onPending != nil {
			onPending()
		}
	default:
		result <- loop.settledOutcome(p)
	}
}

// deliverWhenSettled registers Go reactions on the pending promise. goja offers no Go API
// for that, so it calls the promise's JS "then". jobCount stays above zero while the
// promise is pending, so HasJobs reports the loop as busy.
func (loop *EventLoop) deliverWhenSettled(v goja.Value, p *goja.Promise, result chan<- outcome) {
	loop.jobCount.Add(1)
	onSettled := loop.vm.ToValue(func(goja.FunctionCall) goja.Value {
		loop.jobCount.Add(-1)
		result <- loop.settledOutcome(p)
		return goja.Undefined()
	})

	then, _ := goja.AssertFunction(v.ToObject(loop.vm).Get("then"))
	if _, err := then(v, onSettled, onSettled); err != nil {
		loop.jobCount.Add(-1)
		result <- outcome{err: err}
	}
}

func (loop *EventLoop) settledOutcome(p *goja.Promise) outcome {
	if p.State() == goja.PromiseStateRejected {
		reason := p.Result()
		return outcome{err: &RejectionError{
			message: reason.ToString().String(),
			// goja only gives access to the stack of an Error by throwing it
			exception: loop.vm.Try(func() { panic(reason) }),
		}}
	}
	return outcome{value: p.Result()}
}

// StartLoop starts the loop once. After Stop the loop ends without running a job.
func (loop *EventLoop) StartLoop() {
	if !loop.running.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer close(loop.stopped)
		id := callchain.GoID()
		atomic.StoreUint64(&loop.loopGoID, id)
		loopsByGoroutine.Store(id, loop)
		defer loopsByGoroutine.Delete(id)
	LOOP:
		for {
			select {
			case j := <-loop.queueChan:
				if loop.stopRequested() {
					// the callers of the dropped job learn about it when stopped is closed
					break LOOP
				}
				loop.execute(j)
			case <-loop.stopChan:
				break LOOP
			}
		}
	}()
}

func (loop *EventLoop) Stop() {
	loop.stopOnce.Do(func() { close(loop.stopChan) })
}

// stopRequested tells that Stop was called. The loop picks randomly between a queued job and
// the stop signal, so it asks before it starts a job.
func (loop *EventLoop) stopRequested() bool {
	select {
	case <-loop.stopChan:
		return true
	default:
		return false
	}
}

func (loop *EventLoop) HasJobs() bool {
	return loop.jobCount.Load() > 0
}

// Cause returns the id of the event the running job handles, or "" for a job without one.
// Call it only on the loop goroutine, from a script or a Go function the script calls.
func (loop *EventLoop) Cause() string {
	return loop.cause
}

// Continuation captures the cause, the log and the call of the running job. The returned function queues fn
// on the loop later, from any goroutine, with that cause, log and call. Work that settles after the job has ended
// (timers, async clients, delays) uses it, so its effects still point to the event and its lines
// go to the log of the run that started it.
// Call Continuation only on the loop goroutine.
func (loop *EventLoop) Continuation() func(fn func()) {
	cause := loop.cause
	eventLogger := loop.eventLogger
	call := callchain.Current()
	return func(fn func()) { loop.enqueue(job{run: fn, cause: cause, call: call, eventLogger: eventLogger}) }
}

func (loop *EventLoop) newTimer() *timer {
	loop.jobCount.Add(1)
	return &timer{loop: loop}
}

// release gives back the share of the job count and stops the source of the timer.
// Calling it again, e.g. clearTimeout after the callback has run, does nothing.
func (t *timer) release() {
	if t.released.CompareAndSwap(false, true) {
		t.stopSource()
		t.loop.jobCount.Add(-1)
	}
}

// call runs the callback unless the timer was cleared after the callback was queued.
func (t *timer) call(run func()) {
	if !t.released.Load() {
		run()
	}
}

func (loop *EventLoop) setTimeout(call goja.FunctionCall) goja.Value {
	delay, run := loop.getScheduledFunc(call)
	t := loop.newTimer()
	queue := loop.Continuation()
	source := time.AfterFunc(time.Duration(delay)*time.Millisecond, func() {
		// The share is given back after the callback, so HasJobs stays true until then, and
		// also if the callback fails or starts new timers.
		queue(func() {
			defer t.release()
			t.call(run)
		})
	})
	t.stopSource = func() { source.Stop() }

	return loop.vm.ToValue(t)
}

// clearTimer is clearTimeout and clearInterval. Like in Node, both accept both kinds of timers
// and ignore everything else.
func (loop *EventLoop) clearTimer(call goja.FunctionCall) goja.Value {
	if t, ok := call.Argument(0).Export().(*timer); ok {
		t.release()
	}
	return goja.Undefined()
}

func (loop *EventLoop) setInterval(call goja.FunctionCall) goja.Value {
	v, run := loop.getScheduledFunc(call)
	t := loop.newTimer()
	milliseconds := time.Duration(v) * time.Millisecond
	// https://nodejs.org/api/timers.html#timers_setinterval_callback_delay_args
	if milliseconds <= 0 {
		milliseconds = time.Millisecond
	}

	stop := make(chan struct{})
	t.stopSource = func() { close(stop) }
	go t.tick(milliseconds, loop.Continuation(), run, stop)

	return loop.vm.ToValue(t)
}

// getScheduledFunc returns the delay and the function that runs the callback of setTimeout or
// setInterval on the loop. Like in Node, the script gets a TypeError if there is no callback.
func (loop *EventLoop) getScheduledFunc(call goja.FunctionCall) (int64, func()) {
	fn, ok := goja.AssertFunction(call.Argument(0))
	if !ok {
		panic(loop.vm.NewTypeError(`The "callback" argument must be of type function. Received %s`, call.Argument(0)))
	}

	delay := call.Argument(1).ToInteger()
	var args []goja.Value
	if len(call.Arguments) > 2 {
		args = append(args, call.Arguments[2:]...)
	}
	return delay, func() {
		if _, err := fn(nil, args...); err != nil {
			loop.reportCallbackError(err)
		}
	}
}

// reportCallbackError logs the error of a callback that nobody waits for, like console.error does.
// A closed script stays silent: Script.Close interrupts the runtime, and that is the only
// source of an *InterruptedError.
func (loop *EventLoop) reportCallbackError(err error) {
	var interrupted *goja.InterruptedError
	if errors.As(err, &interrupted) {
		return
	}
	loop.host.Error(err.Error())
}

// tick queues the callback of an interval until the interval is cleared or the loop is stopped.
func (t *timer) tick(every time.Duration, queue func(fn func()), run func(), stop <-chan struct{}) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.loop.stopChan:
			return
		case <-ticker.C:
			queue(func() { t.call(run) })
		}
	}
}

func (loop *EventLoop) onLoopGoroutine() bool {
	return callchain.GoID() == atomic.LoadUint64(&loop.loopGoID)
}
