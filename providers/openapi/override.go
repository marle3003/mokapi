package openapi

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

var (
	// ErrOperationNotFound is returned for an override of an operation the API does not define.
	ErrOperationNotFound = errors.New("operation not found")
	// ErrInvalidOverride is returned for an override that cannot be applied to its operation.
	ErrInvalidOverride = errors.New("invalid override")
)

// Override changes the response of an operation after all handlers ran. It is immutable.
type Override struct {
	// StatusCode is the status of the response, 0 keeps the status of the handlers
	StatusCode int
	// Delay holds the response back
	Delay time.Duration
	// Since is when the override was set
	Since time.Time
}

// overrideSkippedStream is why an override is not applied to a request whose handler started a stream.
const overrideSkippedStream = "stream"

// log is how the request log tells that the override applied, or why it was skipped.
func (o Override) log(skipped string) *HttpOverrideLog {
	return &HttpOverrideLog{StatusCode: o.StatusCode, Delay: o.Delay.Milliseconds(), Skipped: skipped}
}

// overrideStep is the step of the trace for an override that was applied or tried.
func overrideStep(o Override) TraceStep {
	return TraceStep{Kind: TraceOverride, StatusCode: o.StatusCode, Delay: o.Delay.Milliseconds()}
}

// OverrideRegistry keeps the overrides of an API, one per operation. It lives as long as the
// API, so the overrides survive a reload of scripts and specs as long as their operation and
// status are still defined.
type OverrideRegistry struct {
	mu        sync.RWMutex
	overrides map[overrideKey]Override
}

// overrideKey addresses an operation by its HTTP method and the path of the specification
// (/pets/{petId}).
type overrideKey struct {
	method string
	path   string
}

func newOverrideKey(method, path string) overrideKey {
	return overrideKey{method: strings.ToUpper(method), path: path}
}

func (k overrideKey) String() string {
	return k.method + " " + k.path
}

func NewOverrideRegistry() *OverrideRegistry {
	return &OverrideRegistry{overrides: map[overrideKey]Override{}}
}

// Get returns the override of an operation. A nil registry has none.
func (r *OverrideRegistry) Get(method, path string) (Override, bool) {
	if r == nil {
		return Override{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	o, ok := r.overrides[newOverrideKey(method, path)]
	return o, ok
}

// Set replaces the override of an operation and returns it with the time it was set.
func (r *OverrideRegistry) Set(method, path string, o Override) Override {
	o.Since = time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.overrides[newOverrideKey(method, path)] = o
	return o
}

// Remove removes the override of an operation, if there is one.
func (r *OverrideRegistry) Remove(method, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.overrides, newOverrideKey(method, path))
}

// RemoveUnlessIn removes the overrides whose operation or status is not defined by cfg anymore
// and logs each of them. A nil cfg means the API is gone, api is its name.
func (r *OverrideRegistry) RemoveUnlessIn(api string, cfg *Config) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, o := range r.overrides {
		reason := staleReason(cfg, key, o)
		if reason == "" {
			continue
		}
		delete(r.overrides, key)
		log.Infof("override of %v in API '%v' removed: %v", key, api, reason)
	}
}

// staleReason says why an override cannot be applied to cfg anymore, "" if it still can.
func staleReason(cfg *Config, key overrideKey, o Override) string {
	if cfg == nil {
		return "API no longer defined"
	}
	op := cfg.OperationOf(key.method, key.path)
	if op == nil {
		return "operation no longer defined"
	}
	if o.StatusCode != 0 && op.Responses.GetResponse(o.StatusCode) == nil {
		return fmt.Sprintf("status %v no longer defined", o.StatusCode)
	}
	return ""
}

// RequireOperation returns ErrOperationNotFound if cfg has no operation for a method and a path of
// the specification.
func RequireOperation(cfg *Config, method, path string) error {
	_, err := operationOf(cfg, method, path)
	return err
}

func operationOf(cfg *Config, method, path string) (*Operation, error) {
	op := cfg.OperationOf(method, path)
	if op == nil {
		return nil, &overrideError{kind: ErrOperationNotFound, message: fmt.Sprintf("operation %v not found", newOverrideKey(method, path))}
	}
	return op, nil
}

// ValidateOverride checks that o can be applied to the operation of cfg. The error is
// ErrOperationNotFound or ErrInvalidOverride.
func ValidateOverride(cfg *Config, method, path string, o Override) error {
	op, err := operationOf(cfg, method, path)
	if err != nil {
		return err
	}
	switch {
	case o.StatusCode == 0 && o.Delay == 0:
		return invalidOverride("override needs a status code or a delay")
	case o.Delay < 0:
		return invalidOverride("delay must not be negative")
	case o.StatusCode != 0 && (o.StatusCode < 100 || o.StatusCode > 599):
		return invalidOverride("status code %v must be between 100 and 599", o.StatusCode)
	case o.StatusCode != 0 && op.Responses.GetResponse(o.StatusCode) == nil:
		return invalidOverride("status code %v is not defined for %v", o.StatusCode, newOverrideKey(method, path))
	}
	return nil
}

func invalidOverride(format string, args ...any) error {
	return &overrideError{kind: ErrInvalidOverride, message: fmt.Sprintf(format, args...)}
}

// overrideError is an error of one of the kinds above whose message is meant for the user.
type overrideError struct {
	kind    error
	message string
}

func (e *overrideError) Error() string { return e.message }

func (e *overrideError) Unwrap() error { return e.kind }
