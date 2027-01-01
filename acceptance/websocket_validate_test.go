package acceptance

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// WebsocketValidateSuite uses the validate endpoint like a client such as the Storybook addon: it
// sends WebSocket messages that were captured elsewhere and expects the documented result.
type WebsocketValidateSuite struct {
	BaseSuite
	apiUrl string
}

const chatContract = `{
  "asyncapi": "3.0.0",
  "info": { "title": "Chat API", "version": "1" },
  "servers": { "production": { "host": "localhost:%d", "protocol": "ws" } },
  "channels": {
    "room": {
      "address": "/rooms/{room}",
      "parameters": { "room": {} },
      "messages": {
        "welcome": {
          "contentType": "application/json",
          "payload": {
            "type": "object",
            "required": ["type", "text"],
            "properties": { "type": { "const": "welcome" }, "text": { "type": "string" } }
          }
        },
        "say": {
          "contentType": "application/json",
          "payload": {
            "type": "object",
            "required": ["text"],
            "properties": { "text": { "type": "string" } }
          }
        }
      }
    }
  },
  "operations": {
    "sendWelcome": {
      "action": "send",
      "channel": { "$ref": "#/channels/room" },
      "messages": [ { "$ref": "#/channels/room/messages/welcome" } ]
    },
    "receiveSay": {
      "action": "receive",
      "channel": { "$ref": "#/channels/room" },
      "messages": [ { "$ref": "#/channels/room/messages/say" } ]
    }
  }
}`

func (suite *WebsocketValidateSuite) SetupSuite() {
	dir := suite.T().TempDir()
	suite.Require().NoError(os.WriteFile(filepath.Join(dir, "chat.json"),
		[]byte(fmt.Sprintf(chatContract, try.GetFreePort())), 0o600))

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	suite.apiUrl = fmt.Sprintf("http://localhost:%d/api", cfg.Api.Port)
	try.GetRequest(suite.T(), suite.apiUrl+"/services?type=websocket", nil,
		try.BodyContains(`"Chat API"`))
}

func (suite *WebsocketValidateSuite) validate(payload string, conditions ...try.ResponseCondition) {
	try.Request(suite.T(), http.MethodPost, suite.apiUrl+"/services/websocket/validate",
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(payload), conditions...)
}

func (suite *WebsocketValidateSuite) TestValidServerMessage() {
	suite.validate(`{
  "api": "Chat API",
  "url": "/rooms/room1",
  "direction": "send",
  "data": "{\"type\":\"welcome\",\"text\":\"Hi\"}"
}`,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			assert.JSONEq(t, `{
				"valid": true,
				"operation": { "api": "Chat API", "channel": "/rooms/{room}", "operation": "sendWelcome", "message": "welcome" },
				"errors": []
			}`, body)
		}))
}

func (suite *WebsocketValidateSuite) TestInvalidClientMessage() {
	suite.validate(`{
  "api": "Chat API",
  "url": "/rooms/room1?user=jane",
  "direction": "receive",
  "data": "{\"text\":42}"
}`,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			assert.JSONEq(t, `{
				"valid": false,
				"operation": { "api": "Chat API", "channel": "/rooms/{room}", "operation": "receiveSay", "message": "say" },
				"errors": [
					{ "location": "message.payload", "schema": "#/text/type", "path": "/text", "keyword": "type", "message": "invalid type, expected string but got number" }
				]
			}`, body)
		}))
}

func (suite *WebsocketValidateSuite) TestUrlWithoutChannel() {
	suite.validate(`{ "url": "/lobby", "direction": "send", "data": "{}" }`,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			assert.JSONEq(t, `{
				"valid": false,
				"errors": [ { "location": "operation", "message": "no channel found for /lobby" } ]
			}`, body)
		}))
}

func (suite *WebsocketValidateSuite) TestValidationCreatesNoEvent() {
	var before string
	try.GetRequest(suite.T(), suite.apiUrl+"/events", nil,
		try.AssertBody(func(t *testing.T, body string) { before = body }))

	suite.validate(`{ "url": "/rooms/room1", "direction": "send", "data": "{\"type\":\"welcome\",\"text\":\"Hi\"}" }`,
		try.HasStatusCode(http.StatusOK))

	try.GetRequest(suite.T(), suite.apiUrl+"/events", nil,
		try.AssertBody(func(t *testing.T, body string) { assert.Equal(t, before, body) }))
}

func (suite *WebsocketValidateSuite) TestPreflight() {
	try.Request(suite.T(), http.MethodOptions, suite.apiUrl+"/services/websocket/validate", nil, nil,
		try.HasStatusCode(http.StatusNoContent),
		try.HasHeader("Access-Control-Allow-Origin", "*"),
		try.HasHeader("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE"),
		try.HasHeader("Access-Control-Allow-Headers", "Content-Type"))
}
