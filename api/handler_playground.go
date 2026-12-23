package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"mokapi/runtime"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	log "github.com/sirupsen/logrus"
)

// maxPlaygroundBody leaves room for the escaping of a source of the largest size in JSON.
const maxPlaygroundBody = 6 * runtime.PlaygroundMaxSourceSize

type playgroundRunRequest struct {
	Source string `json:"source"`
}

type playgroundOutput struct {
	Lines []runtime.PlaygroundLine `json:"lines"`
	Next  int                      `json:"next"`
}

// The playground endpoints are used by the dashboard only, they are not part of the documented API.
func (h *handler) setupPlayground() {
	r := h.router.PathPrefix("/api/playground/scripts").Subrouter()

	r.HandleFunc("", h.getPlaygroundScripts).Methods(http.MethodGet)
	r.HandleFunc("/{name}", h.runPlaygroundScript).Methods(http.MethodPut)
	r.HandleFunc("/{name}", h.stopPlaygroundScript).Methods(http.MethodDelete)
	r.HandleFunc("/{name}/output", h.getPlaygroundOutput).Methods(http.MethodGet)
}

// servePlayground serves a request of the playground endpoints if the playground is enabled and
// the request comes from a page or host that may run code in Mokapi.
func (h *handler) servePlayground(w http.ResponseWriter, r *http.Request) {
	if !h.config.Playground {
		writeError(w, errors.New("the playground is disabled, enable it with api.playground"), http.StatusForbidden)
		return
	}
	if err := h.cors.allowPlayground(r); err != nil {
		// a rejection is logged at INFO like the cors guard does, it is no error of Mokapi
		log.Infof("API request rejected: %v", err)
		respondError(w, err, http.StatusForbidden)
		return
	}
	h.router.ServeHTTP(w, r)
}

func (h *handler) getPlaygroundScripts(w http.ResponseWriter, _ *http.Request) {
	write(w, h.app.Playground.List())
}

func (h *handler) runPlaygroundScript(w http.ResponseWriter, r *http.Request) {
	var req playgroundRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPlaygroundBody)).Decode(&req); err != nil {
		writeError(w, fmt.Errorf("invalid body: %w", err), http.StatusBadRequest)
		return
	}
	script, err := h.app.Playground.Run(mux.Vars(r)["name"], req.Source)
	if err != nil {
		writePlaygroundError(w, err)
		return
	}
	write(w, script)
}

func (h *handler) stopPlaygroundScript(w http.ResponseWriter, r *http.Request) {
	if err := h.app.Playground.Stop(mux.Vars(r)["name"]); err != nil {
		writePlaygroundError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) getPlaygroundOutput(w http.ResponseWriter, r *http.Request) {
	since := 0
	if q := r.URL.Query().Get("since"); q != "" {
		var err error
		if since, err = strconv.Atoi(q); err != nil {
			writeError(w, fmt.Errorf("invalid query parameter 'since': must be a number"), http.StatusBadRequest)
			return
		}
	}
	name := mux.Vars(r)["name"]
	lines, next, ok := h.app.Playground.Output(name, since)
	if !ok {
		writeError(w, fmt.Errorf("script %v is not running", name), http.StatusNotFound)
		return
	}
	write(w, playgroundOutput{Lines: lines, Next: next})
}

func writePlaygroundError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, runtime.ErrPlaygroundInvalidInput):
		status = http.StatusBadRequest
	case errors.Is(err, runtime.ErrPlaygroundNotStarted):
		status = http.StatusServiceUnavailable
	}
	writeError(w, err, status)
}
