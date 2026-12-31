package http_test

import (
	"io"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"net/http"
	"net/http/httptest"
	"testing"

	r "github.com/stretchr/testify/require"
)

// receivedRequest is what the server got: the bytes of the body and the announced length.
type receivedRequest struct {
	method        string
	contentType   string
	body          string
	contentLength int64
}

func TestHttp_NoBody(t *testing.T) {
	const plain = `{ headers: { 'Content-Type': 'text/plain' } }`

	testcases := []struct {
		name          string
		call          string
		method        string
		contentType   string
		body          string
		contentLength int64
	}{
		// a request without a body sends no body
		{name: "fetch url", call: `m.fetch(url)`, method: "GET"},
		{name: "fetch POST", call: `m.fetch(url, { method: 'POST' })`, method: "POST"},
		{name: "fetch POST body null", call: `m.fetch(url, { method: 'POST', body: null })`, method: "POST"},
		{name: "fetch POST body undefined", call: `m.fetch(url, { method: 'POST', body: undefined })`, method: "POST"},
		{name: "post", call: `m.post(url)`, method: "POST"},
		{name: "put", call: `m.put(url)`, method: "PUT"},
		{name: "patch", call: `m.patch(url)`, method: "PATCH"},
		{name: "del", call: `m.del(url)`, method: "DELETE"},
		{name: "options", call: `m.options(url)`, method: "OPTIONS"},
		{name: "post null", call: `m.post(url, null)`, method: "POST"},

		// no body and a Content-Type that is not JSON is not an encoding error
		{name: "fetch text/plain", call: `m.fetch(url, ` + plain + `)`, method: "GET", contentType: "text/plain"},
		{name: "post undefined text/plain", call: `m.post(url, undefined, ` + plain + `)`, method: "POST", contentType: "text/plain"},

		// controls
		{name: "get", call: `m.get(url)`, method: "GET"},
		{name: "head", call: `m.head(url)`, method: "HEAD"},
		{name: "post empty string", call: `m.post(url, '')`, method: "POST"},
		{name: "post string null", call: `m.post(url, 'null')`, method: "POST", body: "null", contentLength: 4},
		{name: "post 0", call: `m.post(url, 0)`, method: "POST", body: "0", contentLength: 1},
		{name: "post false", call: `m.post(url, false)`, method: "POST", body: "false", contentLength: 5},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			received := make(chan receivedRequest, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				b, _ := io.ReadAll(req.Body)
				received <- receivedRequest{method: req.Method, contentType: req.Header.Get("Content-Type"), body: string(b), contentLength: req.ContentLength}
			}))
			defer server.Close()

			loop := scriptRuntime(t, func(common.HttpClientOptions) common.HttpClient {
				return &enginetest.HttpClient{DoFunc: server.Client().Do}
			})

			// the call runs in an async function so that synchronous and asynchronous
			// functions end the same way, either with "ok" or with the error message
			_, err := evalOnLoop(loop, `
				const m = require('mokapi/http')
				const url = '`+server.URL+`'
				let result;
				(async () => { await `+tc.call+` })().then(() => result = 'ok').catch(e => result = String(e))
			`)
			r.NoError(t, err)
			r.Equal(t, "ok", awaitResult(t, loop))

			got := <-received
			r.Equal(t, receivedRequest{method: tc.method, contentType: tc.contentType, body: tc.body, contentLength: tc.contentLength}, got)
		})
	}
}
