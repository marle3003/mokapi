// Package callchain follows synchronous calls between scripts.
//
// A script that waits for a synchronous call (get() of mokapi/http, webhook()) blocks its event
// loop. If the answer needs a handler of the same script, that handler can only run while the
// loop waits. A Call is such a wait. It knows the call it was made for (its parent), the
// connections of its requests and the goroutine that serves the request of another call, so the
// event loop can tell which job belongs to the call it waits for.
package callchain

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// MaxDepth is the number of calls that can wait for each other in a row.
const MaxDepth = 20

var (
	ErrTooDeep = fmt.Errorf("scripts call each other more than %d times in a row", MaxDepth)
	// ErrNeverFinishes ends a call whose handler has not finished when it returns. goja runs the
	// continuation of an await only when the outermost call returns, which is the waiting one.
	ErrNeverFinishes = errors.New("a handler of this script uses await and can't finish while the script waits for the answer. Use await fetch(...) in an async handler")
)

// IsRefused tells whether err is the answer to a call that scripts can't serve, as opposed to an
// error of the request itself.
func IsRefused(err error) bool {
	return errors.Is(err, ErrTooDeep) || errors.Is(err, ErrNeverFinishes)
}

// mu guards the two registries and the state of every call. One lock keeps a lookup
// consistent with the end of a call.
var (
	mu          sync.Mutex
	byGoroutine = map[uint64]*Call{}
	byAddress   = map[string]*Call{}
)

type Call struct {
	owner  any
	parent *Call
	ctx    context.Context
	cancel context.CancelCauseFunc

	// guarded by mu
	ended     bool
	addresses []string
}

// Begin starts a call that belongs to the call of the current goroutine. owner is the event loop
// that waits for the answer, nil for a call that nobody waits for (fetch). The caller has to
// End it.
//
// Only calls that have not ended count for MaxDepth. A timer or a fetch continues with the call
// of the handler that started it, which ended long ago, and that is no chain of waiting scripts.
// The new call belongs to the nearest call that is still open, so it doesn't keep ended ones.
func Begin(owner any) (*Call, error) {
	current := Current()

	mu.Lock()
	parent := current.nearestOpen()
	open := 0
	for c := parent; c != nil; c = c.parent.nearestOpen() {
		open++
	}
	mu.Unlock()

	if open >= MaxDepth {
		return nil, ErrTooDeep
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	return &Call{owner: owner, parent: parent, ctx: ctx, cancel: cancel}, nil
}

// nearestOpen returns c or its nearest parent that has not ended. It must be called with mu held.
func (c *Call) nearestOpen() *Call {
	for c != nil && c.ended {
		c = c.parent
	}
	return c
}

// End removes the call from the registry and cancels its context. A call can end more than once.
func (c *Call) End() {
	mu.Lock()
	c.ended = true
	for _, addr := range c.addresses {
		if byAddress[addr] == c {
			delete(byAddress, addr)
		}
	}
	c.addresses = nil
	mu.Unlock()

	c.cancel(nil)
}

// Context ends when the call fails or ends. Requests of the call use it.
func (c *Call) Context() context.Context {
	return c.ctx
}

// Fail ends the requests of the call at once. The first failure is kept, and a call that has
// ended can't fail any more.
func (c *Call) Fail(err error) {
	c.cancel(err)
}

// Failure is the error given to Fail, nil if the call has not failed.
func (c *Call) Failure() error {
	cause := context.Cause(c.ctx)
	if errors.Is(cause, context.Canceled) {
		return nil
	}
	return cause
}

// NoteAddress links the local address of a connection of the call's request. The server that
// accepts the connection sees it as the remote address.
func (c *Call) NoteAddress(addr string) {
	mu.Lock()
	defer mu.Unlock()
	if c.ended {
		return
	}
	byAddress[addr] = c
	c.addresses = append(c.addresses, addr)
}

// Awaiting returns the nearest call of the chain (c and the calls it was made for) that the
// event loop owner waits for and that has not ended, nil if there is none.
func (c *Call) Awaiting(owner any) *Call {
	mu.Lock()
	defer mu.Unlock()
	for ; c != nil; c = c.parent {
		if c.owner == owner && !c.ended {
			return c
		}
	}
	return nil
}

// FromAddress returns the call whose request opened the connection with this local address.
func FromAddress(addr string) *Call {
	mu.Lock()
	defer mu.Unlock()
	return byAddress[addr]
}

// Current returns the call that the current goroutine works for, nil if there is none.
func Current() *Call {
	id := GoID()
	mu.Lock()
	defer mu.Unlock()
	return byGoroutine[id]
}

// Enter makes call the call of the current goroutine until the returned function is called, which
// restores the previous call. Always defer it, also if the work may panic. Entering nil hides
// the call of the goroutine.
func Enter(call *Call) (leave func()) {
	id := GoID()
	mu.Lock()
	previous := byGoroutine[id]
	set(id, call)
	mu.Unlock()

	return func() {
		mu.Lock()
		defer mu.Unlock()
		set(id, previous)
	}
}

// set must be called with mu held.
func set(id uint64, call *Call) {
	if call == nil {
		delete(byGoroutine, id)
		return
	}
	byGoroutine[id] = call
}

// Size is the number of goroutines and addresses that are registered. Tests use it to check
// that nothing is left behind.
func Size() int {
	mu.Lock()
	defer mu.Unlock()
	return len(byGoroutine) + len(byAddress)
}

// GoID returns the id of the current goroutine.
func GoID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	field := strings.Fields(strings.TrimPrefix(string(buf[:n]), "goroutine "))[0]
	id, _ := strconv.ParseUint(field, 10, 64)
	return id
}
