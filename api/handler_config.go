package api

import (
	"fmt"
	"mime"
	"mokapi/config/dynamic"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

type configInfo struct {
	Id       string    `json:"id"`
	Url      string    `json:"url"`
	Provider string    `json:"provider"`
	Time     time.Time `json:"time"`
}

type config struct {
	Id       string       `json:"id"`
	Url      string       `json:"url"`
	Provider string       `json:"provider"`
	Time     time.Time    `json:"time"`
	Refs     []configInfo `json:"refs,omitempty"`
	Tags     []string     `json:"tags,omitempty"`
	// Error is only set by /api/configs, the files of a service don't have it.
	Error *configError `json:"error,omitempty"`
}

// configError says why the newest content of a file is not in use.
type configError struct {
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	// ActiveSince is the time of the version that is still in use.
	ActiveSince time.Time `json:"activeSince,omitzero"`
}

func (h *handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	segments := strings.Split(r.URL.Path, "/")
	if len(segments) == 3 {
		h.getConfigs(w)
	} else if len(segments) == 4 {
		h.getConfigMetaData(w, segments[3])
	} else if len(segments) == 5 {
		h.getConfigData(w, r, segments[3])
	} else {
		w.WriteHeader(http.StatusBadRequest)
	}
}

func (h *handler) getConfigs(w http.ResponseWriter) {
	var configs []config
	files := h.app.Configs()
	loadError := h.app.LoadErrors()
	for _, c := range files {
		configs = append(configs, toLoadedConfig(c, loadError))
	}
	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, configs)
}

func (h *handler) getConfigMetaData(w http.ResponseWriter, key string) {
	c := h.app.FindConfig(key)
	if c == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, toLoadedConfig(c, h.app.LoadErrors()))
}

func (h *handler) getConfigData(w http.ResponseWriter, r *http.Request, key string) {
	c := h.app.FindConfig(key)
	if c == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// content and info of the same load, the watcher may write the next version meanwhile
	state := c.LoadState()
	token := r.Header.Get("If-None-Match")
	checksum := fmt.Sprintf(`"%x"`, state.Info.Checksum)
	if token != "" && token == checksum {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	path := state.Info.Kernel().Path()
	ext := filepath.Ext(path)
	mt := mime.TypeByExtension(filepath.Ext(ext))
	if mt == "" {
		if ext == "" {
			values, err := mime.ExtensionsByType(state.Info.Kernel().ContentType)
			if err == nil && len(values) > 0 {
				ext = values[0]
				path += ext
				mt = mime.TypeByExtension(filepath.Ext(ext))
			}
		}
		if mt == "" {
			mt = "text/plain"
		}
	}
	w.Header().Set("Last-Modified", state.Info.Time.UTC().Format(http.TimeFormat))
	w.Header().Set("Content-Type", mt)
	w.Header().Set("Content-Disposition", "inline; filename=\""+filepath.Base(path)+"\"")
	w.Header().Set("ETag", checksum)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	_, err := w.Write(state.Raw)
	if err != nil {
		log.Errorf("http write file %v failed: %v", state.Info.Url.String(), err)
	}
}

func getConfigInfos(list []*dynamic.Config) []configInfo {
	var result []configInfo
	for _, c := range list {
		result = append(result, toConfigInfo(&c.Info))
	}
	return result
}

func toConfigInfo(info *dynamic.ConfigInfo) configInfo {
	return configInfo{
		Id:       info.Key(),
		Url:      filepath.ToSlash(info.Path()),
		Provider: info.Provider,
		Time:     info.Time,
	}
}

func getConfigs(src []*dynamic.Config) (dst []config) {
	for _, cfg := range src {
		dst = append(dst, toConfig(cfg))
	}
	return
}

func toConfig(cfg *dynamic.Config) config {
	return newConfig(&cfg.Info, getConfigInfos(cfg.Refs.List(false)))
}

// toLoadedConfig describes a file of App.Configs as it was at the end of its newest load.
func toLoadedConfig(cfg *dynamic.Config, loadError func(*dynamic.Config, *dynamic.LoadState) *dynamic.LoadError) config {
	var refs []configInfo
	for _, ref := range cfg.Refs.List(false) {
		if state := ref.LoadState(); state != nil && !ref.Deleted() {
			refs = append(refs, toConfigInfo(&state.Info))
		}
	}

	state := cfg.LoadState()
	result := newConfig(&state.Info, refs)
	if err := loadError(cfg, state); err != nil {
		result.Error = &configError{Message: err.Message, Line: err.Line, ActiveSince: err.ActiveSince}
	}
	return result
}

func newConfig(info *dynamic.ConfigInfo, refs []configInfo) config {
	c := toConfigInfo(info)
	return config{
		Id:       c.Id,
		Url:      c.Url,
		Provider: c.Provider,
		Time:     c.Time,
		Refs:     refs,
		Tags:     info.Tags,
	}
}
