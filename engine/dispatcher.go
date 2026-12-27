package engine

import (
	"cmp"
	"mokapi/engine/common"
	"mokapi/runtime/events"
	"slices"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

type eventHandler[F any] struct {
	Filter  F
	Execute common.EventHandlerFunc
	Args    common.EventArgs
}

type dispatcher[F any] struct {
	handlers map[string][]*eventHandler[F]
	mu       sync.RWMutex
}

func (d *dispatcher[F]) Register(key string, h *eventHandler[F]) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.handlers == nil {
		d.handlers = make(map[string][]*eventHandler[F])
	}
	d.handlers[key] = append(d.handlers[key], h)
}

func (d *dispatcher[F]) Clear(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	delete(d.handlers, key)
}

func (d *dispatcher[F]) Has(key string) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	_, ok := d.handlers[key]
	return ok
}

type emitOptions[F any] struct {
	// eventId is the id of the event the handlers run for, "" if it has none
	eventId    string
	shouldEmit func(F) bool
	stop       func() bool
	// observer is told about every handler that is called, nil for protocols that don't trace
	observer common.HandlerObserver
	// errorInEvent is true if the event of the request lists the errors of its handlers and the search
	// finds them there, so the log line about a failed handler is only written
	errorInEvent bool
}

func (d *dispatcher[F]) emit(opts emitOptions[F], params ...any) []*common.Action {
	d.mu.RLock()
	var hs []*eventHandler[F]
	for _, h := range d.handlers {
		hs = append(hs, h...)
	}
	d.mu.RUnlock()

	slices.SortStableFunc(hs, func(a, b *eventHandler[F]) int { return -1 * cmp.Compare(a.Args.Priority, b.Args.Priority) })

	var result []*common.Action
	for _, h := range hs {
		if opts.shouldEmit != nil && !opts.shouldEmit(h.Filter) {
			continue
		}
		if h.Execute == nil {
			continue
		}
		if opts.observer != nil {
			opts.observer.BeforeHandler()
		}
		a, duration := runEventHandler(h.Execute, h.Args, opts.eventId, opts.errorInEvent, params...)
		if a != nil {
			result = append(result, a)
		}
		stopped := opts.stop != nil && opts.stop()
		if opts.observer != nil {
			opts.observer.AfterHandler(common.HandlerCall{
				Tags:               h.Args.Tags,
				Duration:           duration.Milliseconds(),
				Action:             a,
				StoppedPropagation: stopped,
			})
		}
		if stopped {
			break
		}
	}

	return result
}

// runEventHandler returns the action of the handler, nil if the handler is not recorded, and how
// long it ran.
func runEventHandler(f common.EventHandlerFunc, args common.EventArgs, eventId string, errorInEvent bool, params ...any) (*common.Action, time.Duration) {
	action := &common.Action{
		Tags: args.Tags,
	}
	start := time.Now()
	logs := len(action.Logs)

	actionLog := newRunLog(action.AppendLog)
	ctx := &common.EventContext{
		EventLogger: actionLog.Write,
		Args:        params,
		EventId:     eventId,
	}

	b, err := f(ctx)
	// the handler may still log later, e.g. from a timer, when it failed or its loop was stopped
	actionLog.Close()
	if err != nil {
		var errorLine log.FieldLogger = log.StandardLogger()
		if errorInEvent {
			errorLine = events.LogOnly()
		}
		errorLine.Errorf("unable to execute event handler: %v", err)
		action.Error = &common.Error{Message: err.Error()}
	} else if !b && logs == len(action.Logs) {
		return nil, time.Since(start)
	}
	log.WithField("handler", action).Debug("processed event handler")

	action.Parameters = getDeepCopy(params)
	duration := time.Since(start)
	action.Duration = duration.Milliseconds()
	return action, duration
}

func newEventHandler[F any](sh *scriptHost, event string, filter F, f common.EventHandlerFunc, args common.EventArgs) *eventHandler[F] {
	addDefaultTags(&args, sh, event)
	return &eventHandler[F]{Filter: filter, Execute: sh.captureOutput(f), Args: args}
}
