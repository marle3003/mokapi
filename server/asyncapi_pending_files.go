package server

import (
	"mokapi/config/dynamic"
	"mokapi/runtime"
	"path/filepath"
	"sort"

	log "github.com/sirupsen/logrus"
)

// What a manager does with a changed AsyncAPI file.
type fileAction int

const (
	fileIgnore   fileAction = iota
	fileRemember            // wait for the file that creates the service
	fileAdd                 // add or update the file in the service
	fileRemove              // remove the file from the service
)

// routeFile decides what to do with e. A file that starts a service on its own is always added.
// Any other file (e.g. a patch with only info) belongs to the service with its title: without
// one it is remembered, with one it is merged only if it sorts after the first startable file,
// because patches are applied in file name order. files are the files of the existing service,
// startable tells whether a file starts a service on its own.
func routeFile(e dynamic.ConfigEvent, ownStartable, serviceExists bool, files []*dynamic.Config, startable func(*dynamic.Config) bool) fileAction {
	switch {
	case e.Event == dynamic.Delete:
		if serviceExists {
			return fileRemove
		}
		return fileIgnore
	case ownStartable:
		return fileAdd
	case !serviceExists:
		return fileRemember
	case sortsAfterStartableFile(e.Config, files, startable):
		return fileAdd
	default:
		// A reloaded file may still be in the service from the time it sorted after a startable file.
		return fileRemove
	}
}

// sortsAfterStartableFile reports whether c sorts after the first startable file of files, not
// counting c itself. It is false if there is none.
func sortsAfterStartableFile(c *dynamic.Config, files []*dynamic.Config, startable func(*dynamic.Config) bool) bool {
	first := ""
	found := false
	for _, f := range files {
		if f.Info.Url.String() == c.Info.Url.String() || !startable(f) {
			continue
		}
		if !found || fileName(f) < first {
			first, found = fileName(f), true
		}
	}
	return found && fileName(c) > first
}

func hasStartableFile(files []*dynamic.Config, startable func(*dynamic.Config) bool) bool {
	for _, f := range files {
		if startable(f) {
			return true
		}
	}
	return false
}

// pendingFiles remembers AsyncAPI files that cannot start a service on their own and arrive
// before a service with their title exists. Providers deliver files concurrently, so a patch
// can reach the manager before its base file. The zero value is ready to use. The manager's lock
// guards it.
type pendingFiles struct {
	files map[string]*dynamic.Config // key: file URL
}

func (p *pendingFiles) remember(c *dynamic.Config) {
	if p.files == nil {
		p.files = map[string]*dynamic.Config{}
	}
	p.files[c.Info.Url.String()] = c
}

func (p *pendingFiles) forget(c *dynamic.Config) {
	delete(p.files, c.Info.Url.String())
}

// replay adds, in file name order, the remembered files of the title of base (the file that just
// created the service) that sort after it. All remembered files of that title are dropped.
func (p *pendingFiles) replay(base *dynamic.Config, startable func(*dynamic.Config) bool, add func(*dynamic.Config) error) {
	title := titleOf(base)
	var patches []*dynamic.Config
	for url, f := range p.files {
		if titleOf(f) != title {
			continue
		}
		delete(p.files, url)
		if sortsAfterStartableFile(f, []*dynamic.Config{base}, startable) {
			patches = append(patches, f)
		}
	}
	sort.Slice(patches, func(i, j int) bool { return fileName(patches[i]) < fileName(patches[j]) })
	for _, f := range patches {
		if err := add(f); err != nil {
			log.Errorf("add config %v failed: %v", f.Info.Url, err)
		}
	}
}

func titleOf(c *dynamic.Config) string {
	cfg, ok := runtime.IsAsyncApiConfig(c)
	if !ok {
		return ""
	}
	return cfg.Info.Name
}

// fileName is the key by which the stores order the files of a service.
func fileName(c *dynamic.Config) string {
	return filepath.Base(c.Info.Url.String())
}
