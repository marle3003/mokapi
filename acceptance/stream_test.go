package acceptance

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type StreamSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *StreamSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "stream", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestSpecOnlySseStreamSendsItemsOneByOne verifies that a spec with an itemSchema and no script
// streams its examples as server-sent events: every event is flushed when it is written,
// the events arrive with a pause between them and the stream ends after the last one.
func (suite *StreamSuite) TestSpecOnlySseStreamSendsItemsOneByOne() {

	var res *http.Response
	try.WaitFor(suite.T(), func() bool {
		req, err := http.NewRequest(http.MethodPost, suite.baseUrl+"/chat/completions", nil)
		suite.Require().NoError(err)
		req.Header.Set("Accept", "text/event-stream")
		res, err = http.DefaultClient.Do(req)
		return err == nil
	})
	defer res.Body.Close()
	suite.Require().Equal(http.StatusOK, res.StatusCode)
	suite.Equal("text/event-stream", res.Header.Get("Content-Type"))

	events, arrivals, reader := readEvents(suite, res, 3)

	suite.Equal("event: chunk\ndata: Hello\n", events[0])
	suite.Equal("event: chunk\ndata:  world\n", events[1])
	suite.Equal("event: done\ndata: [DONE]\n", events[2])
	suite.GreaterOrEqual(arrivals[2].Sub(arrivals[0]), 100*time.Millisecond, "events must arrive one by one")

	_, err := reader.ReadByte()
	suite.Error(err, "the stream must end after the last event")
}

// TestSpecOnlySseStreamGeneratesJsonData verifies that the data of generated events is JSON
// that matches the contentSchema, not a random string.
func (suite *StreamSuite) TestSpecOnlySseStreamGeneratesJsonData() {

	var res *http.Response
	try.WaitFor(suite.T(), func() bool {
		var err error
		res, err = http.Get(suite.baseUrl + "/chat/chunks")
		return err == nil
	})
	defer res.Body.Close()
	suite.Require().Equal(http.StatusOK, res.StatusCode)

	events, _, _ := readEvents(suite, res, 5)
	for _, event := range events {
		var data string
		for _, line := range strings.Split(event, "\n") {
			if strings.HasPrefix(line, "data: ") {
				data = strings.TrimPrefix(line, "data: ")
			}
		}
		var chunk struct {
			Content *string `json:"content"`
			Index   *int    `json:"index"`
		}
		suite.Require().NoError(json.Unmarshal([]byte(data), &chunk), event)
		suite.NotNil(chunk.Content, event)
		suite.NotNil(chunk.Index, event)
	}
}

// TestSpecOnlySseStreamIsLoggedWithEvents verifies that the log entry of a generated stream lists
// every sent event with its fields and the time it was sent, once the stream has ended.
func (suite *StreamSuite) TestSpecOnlySseStreamIsLoggedWithEvents() {
	const path = "/chat/completions"
	before := suite.httpEvents(path).Total

	var res *http.Response
	try.WaitFor(suite.T(), func() bool {
		req, err := http.NewRequest(http.MethodPost, suite.baseUrl+path, nil)
		suite.Require().NoError(err)
		req.Header.Set("Accept", "text/event-stream")
		res, err = http.DefaultClient.Do(req)
		return err == nil
	})
	defer res.Body.Close()
	_, err := io.Copy(io.Discard, res.Body)
	suite.Require().NoError(err)

	logged := suite.waitForLoggedStream(path, before)
	suite.assertLoggedEvents([]loggedStreamEvent{
		{Event: "chunk", Data: "Hello"},
		{Event: "chunk", Data: " world"},
		{Event: "done", Data: "[DONE]"},
	}, logged.Data.Response.Events, 90*time.Millisecond)
}

type StreamScriptSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *StreamScriptSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "stream-script", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestScriptStreamsEventsWithDelay verifies that a handler takes over the stream with
// response.stream(): every send() reaches the client at once, the pauses of delay() show on the wire
// and the stream ends when the handler returns.
func (suite *StreamScriptSuite) TestScriptStreamsEventsWithDelay() {

	waitForScript(suite.T(), suite.baseUrl)

	req, err := http.NewRequest(http.MethodPost, suite.baseUrl+"/chat/completions", nil)
	suite.Require().NoError(err)
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	suite.Require().NoError(err)
	defer res.Body.Close()
	suite.Require().Equal(http.StatusOK, res.StatusCode)
	suite.Equal("text/event-stream", res.Header.Get("Content-Type"))

	events, arrivals, reader := readEvents(suite, res, 3)

	suite.Equal("event: chunk\ndata: Hello\n", events[0])
	suite.Equal("event: chunk\ndata:  world\n", events[1])
	suite.Equal("event: done\ndata: [DONE]\n", events[2])
	suite.GreaterOrEqual(arrivals[1].Sub(arrivals[0]), 90*time.Millisecond, "the pause of delay() must show between events")
	suite.GreaterOrEqual(arrivals[2].Sub(arrivals[1]), 90*time.Millisecond, "the pause of delay() must show between events")

	_, err = reader.ReadByte()
	suite.Error(err, "the stream must end when the handler returns")
}

// TestScriptStreamIsLoggedWithEvents verifies that every send() of a handler shows up in the log
// entry with its offset, so the pauses of delay() are visible.
func (suite *StreamScriptSuite) TestScriptStreamIsLoggedWithEvents() {
	const path = "/chat/completions"

	waitForScript(suite.T(), suite.baseUrl)
	before := suite.httpEvents(path).Total

	req, err := http.NewRequest(http.MethodPost, suite.baseUrl+path, nil)
	suite.Require().NoError(err)
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	suite.Require().NoError(err)
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, res.Body)
	suite.Require().NoError(err)

	logged := suite.waitForLoggedStream(path, before)
	suite.assertLoggedEvents([]loggedStreamEvent{
		{Event: "chunk", Data: "Hello"},
		{Event: "chunk", Data: " world"},
		{Event: "done", Data: "[DONE]"},
	}, logged.Data.Response.Events, 90*time.Millisecond)
}

// TestScriptPushesToOpenFeed verifies that a handler keeps a feed open with
// res.stream({ keepOpen: true }), that another handler reaches it with http.send(), that the log
// entry of the feed is listed as open and that send() reaches no feed once the client is gone.
func (suite *StreamScriptSuite) TestScriptPushesToOpenFeed() {
	const userId = "feed-user-1"

	waitForScript(suite.T(), suite.baseUrl)

	req, err := http.NewRequest(http.MethodGet, suite.baseUrl+"/users/"+userId+"/events", nil)
	suite.Require().NoError(err)
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	suite.Require().NoError(err)
	defer res.Body.Close()
	suite.Require().Equal(http.StatusOK, res.StatusCode)

	events, _, reader := readEvents(suite, res, 1)
	suite.Equal("event: hello\ndata: "+userId+"\n", events[0])

	suite.Equal(1, suite.postOrder(userId), "the open feed must be notified")
	pushed, _, _ := readEventsFrom(suite, reader, 1)
	suite.Equal("event: order.created\ndata: 42\n", pushed[0])

	logged := suite.httpEvents("/users/{userId}/events")
	suite.Require().NotEmpty(logged.Items)
	suite.True(logged.Items[0].Data.Open, "the log entry must show the feed as open")

	suite.Equal(0, suite.postOrder("other-user"), "a feed of another user must not be notified")

	_ = res.Body.Close()
	try.WaitFor(suite.T(), func() bool {
		return suite.postOrder(userId) == 0
	})
}

// postOrder creates an order and returns the number of feeds that were notified about it.
func (suite *StreamScriptSuite) postOrder(userId string) int {
	suite.T().Helper()
	res, err := http.Post(suite.baseUrl+"/users/"+userId+"/orders", "application/json", nil)
	suite.Require().NoError(err)
	defer res.Body.Close()
	suite.Require().Equal(http.StatusOK, res.StatusCode)
	var body struct {
		Notified int `json:"notified"`
	}
	suite.Require().NoError(json.NewDecoder(res.Body).Decode(&body))
	return body.Notified
}

// loggedStreamEvent is one entry of response.events in the log entry of a streamed response.
type loggedStreamEvent struct {
	Offset int64  `json:"offset"`
	Event  string `json:"event"`
	Id     string `json:"id"`
	Retry  string `json:"retry"`
	Data   string `json:"data"`
}

type loggedHttpEvent struct {
	Data struct {
		Open     bool `json:"open"`
		Response struct {
			Events []loggedStreamEvent `json:"events"`
		} `json:"response"`
	} `json:"data"`
}

type loggedHttpEventPage struct {
	Total int               `json:"total"`
	Items []loggedHttpEvent `json:"items"`
}

// httpEvents returns the HTTP events of an operation path from the dashboard REST API, newest first.
func (suite *BaseSuite) httpEvents(path string) loggedHttpEventPage {
	suite.T().Helper()
	u := fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=http&traits[path]=%s", suite.cfg.Api.Port, url.QueryEscape(path))
	res, err := http.Get(u)
	suite.Require().NoError(err)
	defer func() { _ = res.Body.Close() }()
	var page loggedHttpEventPage
	suite.Require().NoError(json.NewDecoder(res.Body).Decode(&page))
	return page
}

// waitForLoggedStream waits until the log entry of a finished stream appears: it is pushed
// when the stream ends, after the client has read the last byte.
func (suite *BaseSuite) waitForLoggedStream(path string, countBefore int) loggedHttpEvent {
	suite.T().Helper()
	var page loggedHttpEventPage
	try.WaitFor(suite.T(), func() bool {
		page = suite.httpEvents(path)
		return page.Total == countBefore+1
	})
	return page.Items[0]
}

// assertLoggedEvents compares event and data per entry and expects offsets that do not decrease
// and are at least minGap apart, the pause between two items.
func (suite *BaseSuite) assertLoggedEvents(exp []loggedStreamEvent, actual []loggedStreamEvent, minGap time.Duration) {
	suite.T().Helper()
	suite.Require().Len(actual, len(exp))
	for i, e := range exp {
		suite.Equal(e.Event, actual[i].Event, "event %d", i)
		suite.Equal(e.Data, actual[i].Data, "event %d", i)
		if i > 0 {
			suite.GreaterOrEqual(actual[i].Offset-actual[i-1].Offset, minGap.Milliseconds(), "offset of event %d", i)
		}
	}
}

// readEvents reads n server-sent events, each ends with an empty line, and returns them with
// the time they arrived and the reader for what follows.
func readEvents(suite suite.TestingSuite, res *http.Response, n int) ([]string, []time.Time, *bufio.Reader) {
	return readEventsFrom(suite, bufio.NewReader(res.Body), n)
}

// readEventsFrom is readEvents for a reader that already has read events of the same response.
func readEventsFrom(suite suite.TestingSuite, reader *bufio.Reader, n int) ([]string, []time.Time, *bufio.Reader) {
	var events []string
	var arrivals []time.Time
	for range n {
		var event strings.Builder
		for {
			line, err := reader.ReadString('\n')
			suite.T().Helper()
			require.NoError(suite.T(), err)
			if line == "\n" {
				break
			}
			event.WriteString(line)
		}
		events = append(events, event.String())
		arrivals = append(arrivals, time.Now())
	}
	return events, arrivals, reader
}
