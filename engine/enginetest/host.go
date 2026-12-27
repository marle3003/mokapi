package enginetest

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/schema/json/generator"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
)

type Host struct {
	CleanupFuncs []func()

	OpenFileFunc        func(file, hint string) (string, string, error)
	OpenFunc            func(file, hint string) (*dynamic.Config, error)
	InfoFunc            func(args ...interface{})
	WarnFunc            func(args ...interface{})
	ErrorFunc           func(args ...interface{})
	DebugFunc           func(args ...interface{})
	EventLogger         func(level, message string)
	IsLevelEnabledFunc  func(level string) bool
	HttpClientTest      *HttpClient
	HttpClientFunc      func(opts common.HttpClientOptions) common.HttpClient
	KafkaClientTest     *KafkaClient
	MqttClientTest      *MqttClient
	MailClientTest      *MailClient
	WebsocketClientTest *WebsocketClient
	HttpFeedClientTest  *HttpFeedClient
	EveryFunc           func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions)
	CronFunc            func(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions)

	OnHttpFunc      func(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs)
	OnKafkaFunc     func(filter common.KafkaFilter, do common.EventHandlerFunc, args common.EventArgs)
	OnMqttFunc      func(filter common.MqttFilter, do common.EventHandlerFunc, args common.EventArgs)
	OnWebsocketFunc func(filter common.WebsocketFilter, do common.EventHandlerFunc, args common.EventArgs)
	OnMailFunc      func(filter common.MailFilter, do common.EventHandlerFunc, args common.EventArgs)
	OnLdapFunc      func(filter common.LdapFilter, do common.EventHandlerFunc, args common.EventArgs)

	FindFakerNodeFunc func(name string) *generator.Node
	m                 sync.Mutex
	StoreTest         *engine.Store
	CwdFunc           func() string
	WebhookFunc       func(name string, url string, args common.WebhookArgs, opts common.HttpClientOptions, causedBy string) (*common.WebhookResponse, error)
}

type HttpClient struct {
	LastRequest *http.Request
	DoFunc      func(request *http.Request) (*http.Response, error)
}

type KafkaClient struct {
	ProduceFunc func(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error)
}

type MqttClient struct {
	PublishFunc func(args *common.MqttPublishArgs) (*common.MqttPublishResult, error)
}

type MailClient struct {
	SendFunc func(args *common.MailSendArgs) error
}

func (h *Host) Info(args ...interface{}) {
	if h.InfoFunc != nil {
		h.InfoFunc(args...)
	}
	if h.EventLogger != nil {
		h.EventLogger("log", fmt.Sprint(args...))
	}
}

func (h *Host) Warn(args ...interface{}) {
	if h.WarnFunc != nil {
		h.WarnFunc(args...)
	}
	if h.EventLogger != nil {
		h.EventLogger("warn", fmt.Sprint(args...))
	}
}

func (h *Host) Error(args ...interface{}) {
	if h.ErrorFunc != nil {
		h.ErrorFunc(args...)
	}
	if h.EventLogger != nil {
		h.EventLogger("error", fmt.Sprint(args...))
	}
}

func (h *Host) Debug(args ...interface{}) {
	if h.DebugFunc != nil {
		h.DebugFunc(args...)
	}
	if h.EventLogger != nil {
		h.EventLogger("debug", fmt.Sprint(args...))
	}
}

func (h *Host) IsLevelEnabled(level string) bool {
	if h.IsLevelEnabledFunc == nil {
		return true
	}
	return h.IsLevelEnabledFunc(level)
}

func (h *Host) SetEventLogger(fn func(level, message string)) {
	h.EventLogger = fn
}

func (h *Host) OpenFile(file, hint string) (*dynamic.Config, error) {
	if h.OpenFileFunc != nil {
		p, src, err := h.OpenFileFunc(file, hint)
		if err != nil {
			return nil, err
		}
		return &dynamic.Config{Raw: []byte(src), Info: dynamic.ConfigInfo{Url: mustParse(p)}}, nil
	}
	if h.OpenFunc != nil {
		return h.OpenFunc(file, hint)
	}
	return nil, fmt.Errorf("file %v not found (hint: %v)", file, hint)
}

func (h *Host) Every(every string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
	if h.EveryFunc != nil {
		h.EveryFunc(every, do, opt)
	}
	return 0, nil
}

func (h *Host) Cron(expr string, do func(cause string, eventLogger func(level, message string)), opt common.JobOptions) (int, error) {
	if h.CronFunc != nil {
		h.CronFunc(expr, do, opt)
	}
	return 0, nil
}

func (h *Host) OnHttp(filter common.HttpFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if h.OnHttpFunc != nil {
		h.OnHttpFunc(filter, do, args)
	}
}

func (h *Host) OnKafka(filter common.KafkaFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if h.OnKafkaFunc != nil {
		h.OnKafkaFunc(filter, do, args)
	}
}

func (h *Host) OnMqtt(filter common.MqttFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if h.OnMqttFunc != nil {
		h.OnMqttFunc(filter, do, args)
	}
}

func (h *Host) OnWebsocket(filter common.WebsocketFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if h.OnWebsocketFunc != nil {
		h.OnWebsocketFunc(filter, do, args)
	}
}

func (h *Host) OnMail(filter common.MailFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if h.OnMailFunc != nil {
		h.OnMailFunc(filter, do, args)
	}
}

func (h *Host) OnLdap(filter common.LdapFilter, do common.EventHandlerFunc, args common.EventArgs) {
	if h.OnLdapFunc != nil {
		h.OnLdapFunc(filter, do, args)
	}
}

func (h *Host) Cancel(_ int) error {
	return nil
}

func (h *Host) Name() string {
	return "test host"
}

func (h *Host) FindFakerNode(name string) *generator.Node {
	if h.FindFakerNodeFunc != nil {
		return h.FindFakerNodeFunc(name)
	}
	return nil
}

func (h *Host) Lock() {
	h.m.Lock()
}

func (h *Host) Unlock() {
	h.m.Unlock()
}

func (h *Host) HttpClient(opts common.HttpClientOptions) common.HttpClient {
	if h.HttpClientFunc != nil {
		return h.HttpClientFunc(opts)
	}
	return h.HttpClientTest
}

func (h *Host) KafkaClient() common.KafkaClient {
	return h.KafkaClientTest
}

func (h *Host) MqttClient() common.MqttClient { return h.MqttClientTest }

func (h *Host) MailClient() common.MailClient { return h.MailClientTest }

func (h *Host) Store() common.Store {
	if h.StoreTest == nil {
		h.StoreTest = engine.NewStore()
	}
	return h.StoreTest
}

func (c *HttpClient) Do(request *http.Request) (*http.Response, error) {
	c.LastRequest = request
	if c.DoFunc != nil {
		return c.DoFunc(request)
	}
	return &http.Response{}, nil
}

func (c *KafkaClient) Produce(args *common.KafkaProduceArgs) (*common.KafkaProduceResult, error) {
	if c.ProduceFunc != nil {
		return c.ProduceFunc(args)
	}
	return nil, nil
}

func (c *MqttClient) Publish(args *common.MqttPublishArgs) (*common.MqttPublishResult, error) {
	if c.PublishFunc != nil {
		return c.PublishFunc(args)
	}
	return nil, nil
}

func (c *MailClient) Send(args *common.MailSendArgs) error {
	if c.SendFunc != nil {
		return c.SendFunc(args)
	}
	return nil
}

func (h *Host) AddCleanupFunc(f func()) {
	h.CleanupFuncs = append(h.CleanupFuncs, f)
}

func (h *Host) Cwd() string {
	if h.CwdFunc != nil {
		return h.CwdFunc()
	}
	ex, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return filepath.Dir(ex)
}

func (h *Host) Webhook(name string, url string, args common.WebhookArgs, opts common.HttpClientOptions, causedBy string) (*common.WebhookResponse, error) {
	if h.WebhookFunc != nil {
		return h.WebhookFunc(name, url, args, opts, causedBy)
	}
	return nil, nil
}

func mustParse(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

type WebsocketClient struct {
	SendFunc func(args common.WebsocketSendArgs) (*common.WebsocketSendResult, error)
}

func (c *WebsocketClient) Send(args common.WebsocketSendArgs) (*common.WebsocketSendResult, error) {
	return c.SendFunc(args)
}

func (h *Host) WebsocketClient() common.WebsocketClient {
	return h.WebsocketClientTest
}

type HttpFeedClient struct {
	SendFunc func(api, path string, item any) (int, error)
}

func (c *HttpFeedClient) Send(api, path string, item any) (int, error) {
	return c.SendFunc(api, path, item)
}

func (h *Host) HttpFeedClient() common.HttpFeedClient {
	return h.HttpFeedClientTest
}
