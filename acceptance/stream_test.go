package acceptance

import (
	"bufio"
	"encoding/json"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

type StreamSuite struct{ BaseSuite }

func (suite *StreamSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: "./stream"}}
	suite.initCmd(cfg)
}

// TestSpecOnlySseStreamSendsItemsOneByOne verifies that a spec with an itemSchema and no script
// streams its examples as server-sent events: every event is flushed when it is written,
// the events arrive with a pause between them and the stream ends after the last one.
func (suite *StreamSuite) TestSpecOnlySseStreamSendsItemsOneByOne() {
	const baseUrl = "http://localhost:18098"

	var res *http.Response
	try.WaitFor(suite.T(), func() bool {
		req, err := http.NewRequest(http.MethodPost, baseUrl+"/chat/completions", nil)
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
	const baseUrl = "http://localhost:18098"

	var res *http.Response
	try.WaitFor(suite.T(), func() bool {
		var err error
		res, err = http.Get(baseUrl + "/chat/chunks")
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

type StreamScriptSuite struct{ BaseSuite }

func (suite *StreamScriptSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: "./stream-script"}}
	suite.initCmd(cfg)
}

// TestScriptStreamsEventsWithDelay verifies that a handler takes over the stream with
// response.stream(): every send() reaches the client at once, the pauses of delay() show on the wire
// and the stream ends when the handler returns.
func (suite *StreamScriptSuite) TestScriptStreamsEventsWithDelay() {
	const baseUrl = "http://localhost:18101"

	waitForScript(suite.T(), baseUrl)

	req, err := http.NewRequest(http.MethodPost, baseUrl+"/chat/completions", nil)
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

// readEvents reads n server-sent events, each ends with an empty line, and returns them with
// the time they arrived and the reader for what follows.
func readEvents(suite suite.TestingSuite, res *http.Response, n int) ([]string, []time.Time, *bufio.Reader) {
	reader := bufio.NewReader(res.Body)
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
