package runtime

import (
	"maps"
	"mokapi/config/dynamic"
	"path/filepath"
	"slices"
)

// The App keeps every file that reaches it, but only shows the files that Mokapi uses: a
// specification, an LDIF file, a script that uses Mokapi and what one of these references.
// A file that was used once stays used.

// UpdateConfig takes over a file that was loaded, failed to load or was deleted.
func (a *App) UpdateConfig(e dynamic.ConfigEvent) {
	a.m.Lock()
	defer a.m.Unlock()

	if e.Event == dynamic.Delete {
		key := e.Config.Info.Key()
		// a late event must not remove a file that was created again meanwhile
		if f := a.files[key]; f == e.Config {
			a.unindex(key)
			delete(a.files, key)
		}
		return
	}

	a.addFile(e.Config)
	a.useFiles(e.Config)
}

// ScriptRan takes over what a run of a script found out about the use of files. A run ends after
// the event of its file.
func (a *App) ScriptRan(script *dynamic.Config) {
	a.m.Lock()
	defer a.m.Unlock()

	a.useFiles(script)
}

// Configs returns the files that Mokapi uses. Their LoadState is never nil, LoadErrors says what of
// their errors concerns the user.
func (a *App) Configs() []*dynamic.Config {
	a.m.Lock()
	defer a.m.Unlock()

	a.useAllFiles()

	var result []*dynamic.Config
	for _, f := range a.files {
		if isListed(f) {
			result = append(result, f)
		}
	}
	return result
}

// FindConfig returns the file of Configs with the given key, nil if there is none.
func (a *App) FindConfig(key string) *dynamic.Config {
	a.m.Lock()
	defer a.m.Unlock()

	a.useAllFiles()

	if f, ok := a.files[key]; ok && isListed(f) {
		return f
	}
	return nil
}

// LoadErrors returns a function that gives what of the error of a load state concerns the user,
// nil if nothing does. That depends on who uses the file, which is looked up once: one function
// serves a whole list of files.
func (a *App) LoadErrors() func(f *dynamic.Config, state *dynamic.LoadState) *dynamic.LoadError {
	a.m.Lock()
	defer a.m.Unlock()

	usedBySpec := a.referencedBySpecifications()

	return func(f *dynamic.Config, state *dynamic.LoadState) *dynamic.LoadError {
		err := state.Error
		switch {
		case err == nil || state.IsScriptError():
			return err
		case usedBySpec[f]:
			// a file with only parts of a specification is no mistake while another one uses them
			if state.IsInvalidButReadable() {
				return nil
			}
			return err
		case dynamic.IsRegisteredType(f.Data()):
			return err
		default:
			// only a specification keeps the last good version in use, a script runs again and fails
			return &dynamic.LoadError{Message: err.Message, Line: err.Line}
		}
	}
}

// referencedBySpecifications returns the files that a specification or a part of one references,
// i.e. a file that isn't a script. The caller holds a.m.
func (a *App) referencedBySpecifications() map[*dynamic.Config]bool {
	a.useAllFiles()

	result := map[*dynamic.Config]bool{}
	for _, parent := range a.files {
		if _, isText := parent.Data().(string); isText {
			continue
		}
		for _, ref := range parent.Refs.List(false) {
			result[ref] = true
		}
	}
	return result
}

// useAllFiles finds what was referenced or used since the last event. The caller holds a.m.
func (a *App) useAllFiles() {
	a.useFiles(slices.Collect(maps.Values(a.files))...)
}

// useFiles marks those of the given files that Mokapi uses, and everything they reference, as used
// and brings the search index up to date for them. The caller holds a.m.
func (a *App) useFiles(files ...*dynamic.Config) {
	seen := map[*dynamic.Config]bool{}
	var used []*dynamic.Config
	add := func(f *dynamic.Config) {
		if !seen[f] && !f.Deleted() {
			seen[f] = true
			used = append(used, f)
		}
	}
	for _, f := range files {
		if isUsed(f) {
			add(f)
		}
	}

	// used grows while it is iterated, so references over several steps are found
	for i := 0; i < len(used); i++ {
		f := used[i]
		f.MarkUsed()
		a.addFile(f)
		a.index(f)
		for _, ref := range f.Refs.List(false) {
			add(ref)
		}
	}
}

// addFile keeps the file, unless it is deleted: events can arrive late. The caller holds a.m.
func (a *App) addFile(f *dynamic.Config) {
	if f.Deleted() {
		return
	}
	key := f.Info.Key()
	if a.files[key] != f {
		a.unindex(key)
		a.files[key] = f
	}
}

func isListed(f *dynamic.Config) bool {
	return f.Used() && !f.Deleted() && f.LoadState() != nil
}

// isUsed reports whether Mokapi uses the file on its own, without being referenced.
func isUsed(f *dynamic.Config) bool {
	if f.Used() || dynamic.IsRegisteredType(f.Data()) {
		return true
	}
	state := f.LoadState()
	if state == nil {
		return false
	}
	// every playground script is one the user runs right now
	if state.Info.Provider == dynamic.PlaygroundProvider {
		return true
	}
	// the path of a file in e.g. a Git repository is the one of the innermost info
	if filepath.Ext(state.Info.Kernel().Path()) == ".ldif" {
		return true
	}
	// a broken specification has no data that says what it is
	return state.Error != nil && !state.IsScriptError() && dynamic.LooksLikeSpec(state.Raw)
}
