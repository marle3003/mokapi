package engine

import (
	"bytes"
	"io"
	"mokapi/engine/common"
	"mokapi/providers/openapi"
	"mokapi/runtime/events"
	"net/http"
	"path/filepath"
	"time"

	log "github.com/sirupsen/logrus"
)

// loggingHttpClient pushes an event for every request the script sends. The event starts with the
// request and is caused by the event whose handler or job sends it.
type loggingHttpClient struct {
	client   common.HttpClient
	host     *scriptHost
	causedBy string
}

func (c *loggingHttpClient) Do(r *http.Request) (*http.Response, error) {
	origin := events.Begin(c.causedBy)
	requestBody := readRequestBody(r)

	res, err := c.client.Do(r)
	var responseBody []byte
	if err == nil {
		// the log keeps the body, so the caller gets a copy to read
		responseBody, err = io.ReadAll(res.Body)
		_ = res.Body.Close()
		res.Body = io.NopCloser(bytes.NewReader(responseBody))
	}

	c.host.pushClientEvent(origin, openapi.NewClientLog(r, requestBody, res, responseBody, time.Since(origin.Time), err))
	if err != nil {
		// a cut-off body is a failed call, not a success with less data
		return nil, err
	}
	return res, nil
}

// readRequestBody returns the body without consuming it, nil if the request can't give it twice.
func readRequestBody(r *http.Request) []byte {
	if r.GetBody == nil {
		return nil
	}
	body, err := r.GetBody()
	if err != nil {
		return nil
	}
	defer func() { _ = body.Close() }()
	b, _ := io.ReadAll(body)
	return b
}

func (sh *scriptHost) pushClientEvent(origin events.Origin, l *openapi.HttpLog) {
	if sh.sm == nil {
		return
	}
	l.Script = sh.file.Info.Key()
	traits := openapi.NewClientTraits(filepath.Base(sh.name)).With("method", l.Request.Method)
	if _, err := sh.sm.PushFrom(origin, l, traits); err != nil {
		log.Debugf("failed to log http request of script: %v", err)
	}
}
