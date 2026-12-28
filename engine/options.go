package engine

import (
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/runtime"

	"github.com/sirupsen/logrus"
)

// WithParallel runs each script in its own goroutine, as Mokapi does.
func WithParallel() Options {
	return func(e *Engine) {
		e.parallel = true
	}
}

func WithScriptLoader(loader ScriptLoader) Options {
	return func(e *Engine) {
		e.loader = loader
	}
}

func WithReader(reader dynamic.Reader) Options {
	return func(e *Engine) {
		e.reader = reader
	}
}

func WithKafkaClient(client common.KafkaClient) Options {
	return func(e *Engine) {
		e.kafkaClient = client
	}
}

func WithMqttClient(client common.MqttClient) Options {
	return func(e *Engine) {
		e.mqttClient = client
	}
}

func WithScheduler(scheduler Scheduler) Options {
	return func(e *Engine) {
		e.scheduler = scheduler
	}
}

func WithDefaultLogger() Options {
	return func(e *Engine) {
		e.logger = newLogger(logrus.StandardLogger())
	}
}

func WithLogger(logger common.Logger) Options {
	return func(e *Engine) {
		e.logger = logger
	}
}

func WithApp(app *runtime.App) Options {
	return func(e *Engine) {
		e.app = app
	}
}

func WithHttpFeedClient(client common.HttpFeedClient) Options {
	return func(e *Engine) {
		e.httpFeedClient = client
	}
}

func WithWebsocketClient(client common.WebsocketClient) Options {
	return func(e *Engine) {
		e.websocketClient = client
	}
}
