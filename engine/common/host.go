package common

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine/callchain"
	"mokapi/schema/json/generator"
	"mokapi/smtp"
	"net/http"
	"strings"
	"time"
)

type EventEmitter interface {
	HttpEventEmitter
	KafkaEventEmitter
	MqttEventEmitter
	WebsocketEventEmitter
	MailEventEmitter
	LdapEventEmitter
}

type HttpEventEmitter interface {
	// EmitHttp calls the matching handlers. Observers are told about every handler that is
	// called, also those that are not part of the returned actions.
	EmitHttp(eventId string, request *HttpEventRequest, response *HttpEventResponse, observers ...HandlerObserver) []*Action
}

type KafkaEventEmitter interface {
	EmitKafka(eventId string, record *KafkaEventRecord) []*Action
}

type MqttEventEmitter interface {
	EmitMqtt(eventId string, message *MqttMessageEvent) []*Action
}

type WebsocketEventEmitter interface {
	EmitWebsocketConnect(eventId string, event *WebsocketConnectEvent) []*Action
	EmitWebsocketMessage(eventId string, event *WebsocketMessageEvent) []*Action
	EmitWebsocketClose(eventId string, event *WebsocketCloseEvent) []*Action
}

type MailEventEmitter interface {
	EmitSmtp(eventId string, event *MailEvent) []*Action
}

type LdapEventEmitter interface {
	EmitLdap(eventId string, event *LdapEvent) []*Action
}

// HandlerObserver is told about each event handler a dispatcher calls, in call order.
type HandlerObserver interface {
	// BeforeHandler is called before each handler runs.
	BeforeHandler()
	AfterHandler(HandlerCall)
}

// HandlerCall is what a HandlerObserver learns about one handler that has run.
type HandlerCall struct {
	Tags map[string]string
	// Duration is in milliseconds
	Duration int64
	// Action is the recorded action of the handler, nil if the handler is not recorded
	// (it changed nothing and logged nothing)
	Action *Action
	// StoppedPropagation is true if the handler ended the calls of the remaining handlers
	StoppedPropagation bool
}

type Script interface {
	Run() error
	Close()
	CanClose() bool
}

type JobOptions struct {
	Times                 int
	SkipImmediateFirstRun bool
	Tags                  map[string]string
}

type EventArgs struct {
	Tags     map[string]string
	Priority int
}

type Host interface {
	Logger
	SetEventLogger(func(level, message string))

	// Every and Cron call do on each run with the id of the event of that run and the logger that
	// takes the lines of that run. What the run starts points back to the event, what it logs
	// goes to the logger, also later from a timer until the run has ended.
	Every(every string, do func(cause string, eventLogger func(level, message string)), opt JobOptions) (int, error)
	Cron(expr string, do func(cause string, eventLogger func(level, message string)), opt JobOptions) (int, error)
	Cancel(jobId int) error

	// OpenFile returns a file that has an error together with the error.
	OpenFile(file string, hint string) (*dynamic.Config, error)

	OnHttp(filter HttpFilter, do EventHandlerFunc, args EventArgs)
	OnKafka(filter KafkaFilter, do EventHandlerFunc, args EventArgs)
	OnMqtt(filter MqttFilter, do EventHandlerFunc, args EventArgs)
	OnWebsocket(filter WebsocketFilter, do EventHandlerFunc, args EventArgs)
	OnMail(filter MailFilter, do EventHandlerFunc, args EventArgs)
	OnLdap(filter LdapFilter, do EventHandlerFunc, args EventArgs)

	// Webhook sends the webhook request. causedBy is the id of the event whose script sends it.
	Webhook(name string, url string, args WebhookArgs, opts HttpClientOptions, causedBy string) (*WebhookResponse, error)

	KafkaClient() KafkaClient
	MqttClient() MqttClient
	MailClient() MailClient
	HttpClient(HttpClientOptions) HttpClient
	WebsocketClient() WebsocketClient
	HttpFeedClient() HttpFeedClient

	Name() string

	FindFakerNode(name string) *generator.Node
	AddCleanupFunc(f func())

	Lock()
	Unlock()

	Store() Store

	Cwd() string
}

type Logger interface {
	Info(args ...any)
	Warn(args ...any)
	Error(args ...any)
	Debug(args ...any)
	IsLevelEnabled(level string) bool
}

type KafkaClient interface {
	Produce(args *KafkaProduceArgs) (*KafkaProduceResult, error)
}

type KafkaProduceArgs struct {
	Cluster                string
	Topic                  string
	Messages               []KafkaMessage
	AllowAutoTopicCreation bool
	Retry                  RetryArgs
	ClientId               string
	ScriptFile             string
	// CausedBy is the id of the event whose script produces the messages
	CausedBy string
}

type KafkaMessage struct {
	// MessageId is the key of the message under channels.<channel>.messages
	MessageId string
	Key       any
	Value     Optional[[]byte]
	Data      Optional[any]
	Headers   map[string]string
	Partition int
}

type Optional[T any] struct {
	IsSet bool
	Value T
}

type RetryArgs struct {
	MaxRetryTime     time.Duration
	InitialRetryTime time.Duration
	Factor           int
	Retries          int
}

type KafkaProduceResult struct {
	Api      string
	Topic    string
	Messages []KafkaMessageResult
}

type KafkaMessageResult struct {
	Key       string
	Value     string
	Offset    int64
	Headers   map[string]string
	Partition int
}

type HttpClient interface {
	Do(r *http.Request) (*http.Response, error)
}

type HttpClientOptions struct {
	MaxRedirects int
	Timeout      time.Duration
	Insecure     bool
	// CausedBy is the id of the event whose script sends the requests of the client. The host
	// logs them as effects of that event.
	CausedBy string
	// Call is the call the request belongs to. The client notes the connections of its requests
	// at the call, so a server of this process can tell that a request is part of the call, and
	// it ends a request when the call fails.
	Call *callchain.Call
}

type MqttClient interface {
	Publish(args *MqttPublishArgs) (*MqttPublishResult, error)
}

type MqttPublishArgs struct {
	Cluster string
	Topic   string
	// MessageId is the key of the message under channels.<channel>.messages
	MessageId string
	Data      Optional[any]
	// Value is the payload as given; an empty, non-nil value is an empty payload.
	// Without Data and Value (nil), a payload is generated.
	Value []byte
	// QoS, Retain and MessageExpiryInterval override the operation binding if set.
	QoS    Optional[byte]
	Retain Optional[bool]
	// MessageExpiryInterval is in seconds.
	MessageExpiryInterval Optional[uint32]
	// ContentType, ResponseTopic and CorrelationData override the message binding if not empty.
	ContentType     string
	ResponseTopic   string
	CorrelationData string
	Retry           RetryArgs
	ClientId        string
	ScriptFile      string
	// CausedBy is the id of the event whose script publishes the message
	CausedBy string
}

type MqttPublishResult struct {
	Api   string
	Topic string
	Value string
}

type MailClient interface {
	Send(args *MailSendArgs) error
}

// MailSendArgs is a mail to deliver into a mail API. An empty Api lets the client choose
// the API from the recipients.
type MailSendArgs struct {
	Api     string
	Message *smtp.Message
}

type Action struct {
	Duration   int64             `json:"duration"`
	Tags       map[string]string `json:"tags"`
	Parameters []string          `json:"parameters"`
	Logs       []Log             `json:"logs"`
	Error      *Error            `json:"error"`
}

type Log struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

type JobExecution struct {
	Schedule string    `json:"schedule"`
	MaxRuns  int       `json:"maxRuns"`
	Runs     int       `json:"runs"`
	NextRun  time.Time `json:"nextRun"`

	Duration int64             `json:"duration"`
	Tags     map[string]string `json:"tags"`
	Logs     []Log             `json:"logs"`
	Error    *Error            `json:"error"`
}

const (
	JobStatusSuccess = "success"
	JobStatusWarning = "warning"
	JobStatusError   = "error"

	JobStateScheduled = "scheduled"
	JobStateFinished  = "finished"
	JobStateCancelled = "cancelled"
)

// JobInfo describes a registered job and its current state.
type JobInfo struct {
	Id       string
	Name     string
	Schedule string
	MaxRuns  int
	Runs     int
	State    string
	// NextRun is the zero time if the job is not scheduled
	NextRun time.Time
	Tags    map[string]string
	// LastRun is nil before the first run
	LastRun *JobRun
}

// JobRun is the result of the latest run of a job. EventId refers to the stored job event.
type JobRun struct {
	EventId  string    `json:"eventId"`
	Time     time.Time `json:"time"`
	Duration int64     `json:"duration"`
	Status   string    `json:"status"`
}

type JobLister interface {
	Jobs() []JobInfo
}

type Error struct {
	Message string `json:"message"`
}

func NewJobOptions() JobOptions {
	return JobOptions{
		Tags:                  map[string]string{},
		Times:                 -1,
		SkipImmediateFirstRun: false,
	}
}

func (a *Action) String() string {
	var sb strings.Builder
	for k, v := range a.Tags {
		if sb.Len() > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprintf("%v=%v", k, v))
	}
	return sb.String()
}

func (a *Action) AppendLog(level, message string) {
	a.Logs = append(a.Logs, Log{Level: level, Message: message})
}

func (e *JobExecution) AppendLog(level, message string) {
	e.Logs = append(e.Logs, Log{Level: level, Message: message})
}

// Status summarizes a run like the dashboard does: an error field or an error log is an
// error, a warn log a warning, everything else a success.
func (e *JobExecution) Status() string {
	if e.Error != nil {
		return JobStatusError
	}
	status := JobStatusSuccess
	for _, l := range e.Logs {
		switch l.Level {
		case "error":
			return JobStatusError
		case "warn":
			status = JobStatusWarning
		}
	}
	return status
}

func (e *JobExecution) Title() string {
	if e.Error != nil {
		return fmt.Sprintf("Error in: %v", e.Tags["name"])
	}
	return e.Tags["name"]
}

func (e *JobExecution) Domain() string {
	return "Job Execution"
}

type FakerNode interface {
	Name() string
	Fake(r *generator.Request) (any, error)
}

type Store interface {
	Get(string) any
	Set(string, any)
	Has(string) bool
	Delete(string)
	Clear()
	Update(key string, fn func(v any) any) any
	Keys() []string
	Namespace(name string) Store
}

type EventHandlerFunc func(ctx *EventContext) (bool, error)

type EventContext struct {
	EventLogger func(level, message string)
	Args        []any
	// EventId is the id of the event the handler runs for, "" if the event has no id. What the
	// handler starts points back to it.
	EventId string
}

type WebhookArgs struct {
	Method  string         `json:"method"`
	Data    any            `json:"data"`
	Body    string         `json:"body"`
	Headers map[string]any `json:"headers"`
	Query   map[string]any `json:"query"`
	Cookies map[string]any `json:"cookies"`
	Api     string         `json:"api"`
}

type WebhookResponse struct {
	StatusCode int            `json:"statusCode"`
	Data       any            `json:"data"`
	Headers    map[string]any `json:"headers"`
}
