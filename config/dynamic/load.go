package dynamic

import (
	"bytes"
	"time"
)

// LoadState is the outcome of the newest load of a file that has ended. It is published as a whole
// and never modified, so it can be read without a lock.
type LoadState struct {
	// Info and Raw belong to this load, also if the config was changed meanwhile.
	Info ConfigInfo
	Raw  []byte
	// Error is nil if the load succeeded.
	Error        *LoadError
	scriptFailed bool
	importFailed bool
	invalid      bool
}

type LoadError struct {
	Message string
	// Line is 0 if unknown.
	Line int
	// ActiveSince is the time of the version that is still in use, zero if there is none.
	ActiveSince time.Time
}

// Load is one attempt to bring the content of a config into use. It ends with Succeeded, Failed,
// Invalid or ScriptFailed. The end of a load is ignored if a newer load of the config has begun meanwhile.
type Load struct {
	config *Config
	number uint64
	info   ConfigInfo
	raw    []byte
}

// BeginLoad starts a load of the current Info and Raw. The caller must prevent that they are
// written while it runs.
func (c *Config) BeginLoad() *Load {
	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	return &Load{config: c, number: c.loads.Add(1), info: c.Info, raw: c.Raw}
}

// Info is the info of the content that this load brings into use.
func (l *Load) Info() ConfigInfo {
	return l.info
}

// Superseded reports whether a newer load has begun, so the end of this one is ignored.
func (l *Load) Superseded() bool {
	return l.number != l.config.loads.Load()
}

// ImportFailed records that a script module, which has no load of its own, can't be compiled or
// run by a script that imports it. The error stays until the content is published again or the
// module is imported successfully. The error of a run of the module as script is kept.
func (c *Config) ImportFailed(message string, line int) {
	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	// the published state belongs to content that nothing writes, unlike Info and Raw
	state := c.loadState.Load()
	if state == nil {
		state = &LoadState{Info: c.Info, Raw: c.Raw}
	}
	if state.scriptFailed {
		return
	}
	c.loadState.Store(&LoadState{
		Info:         state.Info,
		Raw:          state.Raw,
		Error:        &LoadError{Message: message, Line: line},
		importFailed: true,
	})
}

// ImportSucceeded removes the error of an earlier import, e.g. because a missing module exists now.
func (c *Config) ImportSucceeded() {
	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	if state := c.loadState.Load(); state != nil && state.importFailed {
		c.loadState.Store(&LoadState{Info: state.Info, Raw: state.Raw})
	}
}

// MarkUsed records that Mokapi uses the file. It stays used for the session.
func (c *Config) MarkUsed() {
	c.used.Store(true)
}

func (c *Config) Used() bool {
	return c.used.Load()
}

// MarkDeleted records that the file doesn't exist anymore. Who still has the config, e.g. through a
// reference, must not use it.
func (c *Config) MarkDeleted() {
	c.deleted.Store(true)
}

func (c *Config) Deleted() bool {
	return c.deleted.Load()
}

// IsScriptError reports whether the error is one of running or importing a script, not one of
// parsing or validating the file.
func (s *LoadState) IsScriptError() bool {
	return s.scriptFailed || s.importFailed
}

// IsInvalidButReadable reports whether the only problem is that the content isn't valid on its
// own. It is the content in use, so a reference to it works, e.g. to a file that only has parts of
// a specification.
func (s *LoadState) IsInvalidButReadable() bool {
	return s.invalid
}

// LoadState returns nil if no load has ended yet.
func (c *Config) LoadState() *LoadState {
	return c.loadState.Load()
}

// PublishContent publishes the current Info and Raw as loaded, without a load of their own. It is
// for a file that is only text, e.g. a script or a file that a script opens: its references stay.
// The error of a script run stays while the content is the one that failed, until the script runs
// again. Like BeginLoad, the caller must prevent that Info and Raw are written while it runs.
func (c *Config) PublishContent() {
	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	if s := c.loadState.Load(); s != nil && s.scriptFailed && bytes.Equal(s.Raw, c.Raw) {
		return
	}
	c.loadState.Store(&LoadState{Info: c.Info, Raw: c.Raw})
}

// Succeeded removes the references that this load didn't add. A load that fails keeps all of
// them, so that a change of a referenced file loads the config again.
func (l *Load) Succeeded() {
	l.end(func(*LoadState, *LoadState) {})
}

// Failed ends a load of a file whose last good version, if there is one, stays in use.
func (l *Load) Failed(message string, line int) {
	l.end(func(state, previous *LoadState) {
		state.Error = &LoadError{Message: message, Line: line, ActiveSince: previous.versionInUse()}
	})
}

// Invalid ends a load of a file that never was valid. Its content is published anyway, so there
// is no version from before in use.
func (l *Load) Invalid(message string, line int) {
	l.end(func(state, _ *LoadState) {
		state.Error = &LoadError{Message: message, Line: line}
		state.invalid = true
	})
}

// ScriptFailed ends a run of a script. A new run replaces the previous one, so there is no
// version of the script still in use.
func (l *Load) ScriptFailed(message string, line int) {
	l.end(func(state, _ *LoadState) {
		state.Error = &LoadError{Message: message, Line: line}
		state.scriptFailed = true
	})
}

// end publishes the state that outcome fills, previous is the state of the load before.
func (l *Load) end(outcome func(state, previous *LoadState)) {
	c := l.config
	c.loadMu.Lock()
	defer c.loadMu.Unlock()

	if l.Superseded() {
		return
	}
	state := &LoadState{Info: l.info, Raw: l.raw}
	outcome(state, c.loadState.Load())
	if state.Error == nil {
		previous := c.loadState.Load()
		c.Refs.removeUnused(l.number, previous == nil || !bytes.Equal(previous.Raw, l.raw))
	}
	// parsing detects the content type of a file without a known extension
	state.Info.ContentType = c.Info.ContentType
	c.loadState.Store(state)
}

// versionInUse is the time of the last successful load, zero if there was none.
func (s *LoadState) versionInUse() time.Time {
	switch {
	case s == nil:
		return time.Time{}
	case s.Error != nil:
		return s.Error.ActiveSince
	default:
		return s.Info.Time
	}
}
