package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"strings"

	"github.com/stretchr/testify/require"
)

const playgroundScript = `import { on } from 'mokapi'

export default function() {
    on('http', (request, response) => {
        console.log('order requested')
        response.data = { status: 'shipped' }
    })
}
`

// PlaygroundSuite verifies that a script run from the dashboard playground changes a mock like a
// script file does, reports its console output and is gone after Stop.
type PlaygroundSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *PlaygroundSuite) SetupSuite() {
	t := suite.T()
	httpPort := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	dir := writeFixtures(t, "playground", map[string]int{"HTTP": httpPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Api.Playground = true
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	try.GetRequest(t, suite.baseUrl+"/orders/1", nil, try.HasStatusCode(http.StatusOK), try.BodyContains("created"))
}

func (suite *PlaygroundSuite) scriptUrl(name string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/api/playground/scripts/%s", suite.cfg.Api.Port, name)
}

type playgroundLine struct {
	Run     int    `json:"run"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
	EventId string `json:"eventId"`
}

type playgroundOutput struct {
	Lines []playgroundLine `json:"lines"`
}

// ofKind returns the lines that are of the given kind, "" is a line the script logged.
func (o playgroundOutput) ofKind(kind string) []playgroundLine {
	var lines []playgroundLine
	for _, l := range o.Lines {
		if l.Kind == kind {
			lines = append(lines, l)
		}
	}
	return lines
}

func (suite *PlaygroundSuite) output(name string) playgroundOutput {
	res, err := http.Get(suite.scriptUrl(name) + "/output")
	suite.Require().NoError(err)
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	suite.Require().NoError(err)
	suite.Require().Equal(http.StatusOK, res.StatusCode, string(b))
	var out playgroundOutput
	suite.Require().NoError(json.Unmarshal(b, &out))
	return out
}

func (suite *PlaygroundSuite) TestScriptFromPlaygroundChangesResponse() {
	t := suite.T()
	const name = "orders.js"

	body, err := json.Marshal(map[string]string{"source": playgroundScript})
	require.NoError(t, err)
	try.Request(t, http.MethodPut, suite.scriptUrl(name), map[string]string{"Content-Type": "application/json"},
		strings.NewReader(string(body)), try.HasStatusCode(http.StatusOK))

	try.GetRequest(t, suite.baseUrl+"/orders/1", nil, try.BodyContains("shipped"))

	events := fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "http", "path": "/orders/{orderId}"})
	require.NotEmpty(t, events)
	eventIds := make([]string, 0, len(events))
	for _, e := range events {
		eventIds = append(eventIds, e.Id)
	}
	try.WaitFor(t, func() bool {
		for _, l := range suite.output(name).Lines {
			if l.Message == "order requested" && l.EventId != "" {
				return true
			}
		}
		return false
	})
	for _, l := range suite.output(name).Lines {
		if l.Message == "order requested" {
			require.Contains(t, eventIds, l.EventId, "the line belongs to the event of the request")
		}
	}

	try.Request(t, http.MethodDelete, suite.scriptUrl(name), nil, nil, try.HasStatusCode(http.StatusNoContent))

	try.GetRequest(t, suite.baseUrl+"/orders/1", nil, try.BodyContains("created"))
}

// A handler that neither changes nor logs anything leaves nothing on the event of the request.
// The output has to say that it was called, also if the script sets the tag file itself.
func (suite *PlaygroundSuite) TestSilentHandlerIsReportedAsHandled() {
	t := suite.T()
	const name = "silent.js"
	source := `import { on } from 'mokapi'

export default function() {
    on('http', () => {}, { tags: { file: 'my-script' } })
}
`
	// run returns the loaded lines of all runs so far, the output keeps those of the earlier ones
	run := func(runs int) []playgroundLine {
		body, err := json.Marshal(map[string]string{"source": source})
		require.NoError(t, err)
		try.Request(t, http.MethodPut, suite.scriptUrl(name), map[string]string{"Content-Type": "application/json"},
			strings.NewReader(string(body)), try.HasStatusCode(http.StatusOK))
		var loaded []playgroundLine
		try.WaitFor(t, func() bool {
			loaded = suite.output(name).ofKind("loaded")
			return len(loaded) >= runs
		})
		require.Len(t, loaded, runs)
		return loaded
	}
	defer func() {
		try.Request(t, http.MethodDelete, suite.scriptUrl(name), nil, nil, try.HasStatusCode(http.StatusNoContent))
	}()

	loaded := run(1)
	try.GetRequest(t, suite.baseUrl+"/orders/1", nil, try.HasStatusCode(http.StatusOK), try.BodyContains("created"))

	var handled []playgroundLine
	try.WaitFor(t, func() bool {
		handled = suite.output(name).ofKind("handled")
		return len(handled) > 0
	})
	require.Len(t, handled, 1)
	events := fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "http", "path": "/orders/{orderId}"})
	eventIds := make([]string, 0, len(events))
	for _, e := range events {
		eventIds = append(eventIds, e.Id)
	}
	require.Contains(t, eventIds, handled[0].EventId, "the line belongs to the event of the request")
	require.Empty(t, handled[0].Message)
	require.Equal(t, loaded[0].Run, handled[0].Run)

	loaded = run(2)
	require.Greater(t, loaded[1].Run, handled[0].Run, "a second run has a higher number")
}

// PlaygroundOffSuite starts Mokapi without the option: nothing can be run.
type PlaygroundOffSuite struct {
	BaseSuite
}

func (suite *PlaygroundOffSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	suite.initCmd(cfg)
}

func (suite *PlaygroundOffSuite) TestPlaygroundIsOffByDefault() {
	url := fmt.Sprintf("http://127.0.0.1:%d/api/playground/scripts/orders.js", suite.cfg.Api.Port)
	try.Request(suite.T(), http.MethodPut, url, map[string]string{"Content-Type": "application/json"},
		strings.NewReader(`{"source":"export default function() {}"}`), try.HasStatusCode(http.StatusForbidden))
}
