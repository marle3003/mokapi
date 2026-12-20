package js

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	engine "mokapi/engine/common"
	"mokapi/js/console"
	"mokapi/js/encoding"
	"mokapi/js/eventloop"
	"mokapi/js/faker"
	"mokapi/js/file"
	"mokapi/js/http"
	"mokapi/js/kafka"
	"mokapi/js/ldap"
	"mokapi/js/mail"
	"mokapi/js/mokapi"
	"mokapi/js/mqtt"
	"mokapi/js/mustache"
	"mokapi/js/process"
	"mokapi/js/require"
	"mokapi/js/yaml"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/dop251/goja"
	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

var (
	NoDefaultFunction = errors.New("js: no default function found")
	errClosing        = errors.New("closing")

	singletonRegistry *require.Registry
	registryOne       sync.Once
	registryErr       error
)

type Script struct {
	// mu guards runtime, loop and closed. It is never held while script code runs,
	// so Close does not wait for long-running top-level code.
	mu       sync.Mutex
	closed   bool
	runtime  *goja.Runtime
	host     engine.Host
	file     *dynamic.Config
	loop     *eventloop.EventLoop
	registry *require.Registry
	cfg      static.JavaScript
}

func New(file *dynamic.Config, host engine.Host, cfg static.JavaScript) (*Script, error) {
	s := &Script{
		host: host,
		file: file,
		cfg:  cfg,
	}

	var err error

	return s, err
}

func NewScript(opts ...Option) (*Script, error) {
	s := &Script{}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

func (s *Script) Run() error {
	if err := s.ensureRuntime(); err != nil {
		if isClosingError(err) {
			return nil
		}
		return err
	}

	_, err := s.RunDefault()
	if err != nil {
		if errors.Is(err, NoDefaultFunction) {
			log.Debugf(
				"skipping JavaScript file %s: no default export (not an executable script)",
				s.file.Info.Url,
			)
			return nil
		}
		if isClosingError(err) {
			return nil
		}
		return err
	}

	return nil
}

func (s *Script) RunDefault() (goja.Value, error) {
	if err := s.ensureRuntime(); err != nil {
		return nil, err
	}

	loop, err := s.startLoop()
	if err != nil {
		return nil, err
	}

	result, err := loop.RunAsync(func(vm *goja.Runtime) (goja.Value, error) {
		v := vm.Get("module")
		if v == goja.Null() {
			return nil, NoDefaultFunction
		}
		mod := v.ToObject(vm)
		exports := mod.Get("exports").ToObject(vm)
		if f, ok := goja.AssertFunction(exports.Get("default")); ok {
			return f(goja.Undefined())
		} else {
			data := exports.Get("mokapi")
			if data != nil && !goja.IsUndefined(data) && !goja.IsNull(data) {
				return data, nil
			}
		}
		return nil, NoDefaultFunction
	}, &eventloop.JobContext{})

	if err != nil {
		return nil, err
	}

	// the result may be an object that is only safe to read on the loop
	_, err = loop.RunSync(func(*goja.Runtime) (goja.Value, error) {
		s.processObject(result)
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Script) RunFunc(fn func(vm *goja.Runtime)) error {
	if err := s.ensureRuntime(); err != nil {
		return err
	}

	s.mu.Lock()
	loop := s.loop
	s.mu.Unlock()
	loop.Run(fn)
	return nil
}

func (s *Script) Close() {
	s.mu.Lock()
	s.closed = true
	loop, runtime := s.loop, s.runtime
	s.mu.Unlock()

	if loop != nil {
		loop.Stop()
	}
	if runtime != nil {
		runtime.Interrupt(errClosing)
	}
}

func (s *Script) CanClose() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loop == nil || !s.loop.HasJobs()
}

// startLoop starts the event loop unless the script was closed in the meantime.
// A loop started after Close would never be stopped.
func (s *Script) startLoop() (*eventloop.EventLoop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errClosing
	}
	s.loop.StartLoop()
	return s.loop, nil
}

// newRuntime creates runtime and loop once. It returns nil for both if they already exist.
func (s *Script) newRuntime() (*goja.Runtime, *eventloop.EventLoop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, errClosing
	}
	if s.runtime != nil {
		return nil, nil, nil
	}
	s.runtime = goja.New()
	s.loop = eventloop.New(s.runtime, s.host)
	return s.runtime, s.loop, nil
}

func (s *Script) ensureRuntime() error {
	vm, loop, err := s.newRuntime()
	if err != nil || vm == nil {
		return err
	}

	defer func() {
		if r := recover(); r != nil {
			log.Debugf("js: recovered from panic %v: %v", s.file.Info.Path(), string(debug.Stack()))
			log.Errorf("js: recovered from panic %v: %v", s.file.Info.Path(), r)
		}
	}()

	vm.SetFieldNameMapper(&customFieldNameMapper{})
	registry, err := s.getRegistry(s.cfg.Modules.Aliases)
	if err != nil {
		return err
	}

	EnableInternal(vm, s.host, loop, s.file)

	registry.Enable(vm)
	console.Enable(vm)
	file.Enable(vm, s.host, s.file)
	process.Enable(vm)

	prg, err := registry.GetProgram(s.file)
	if err != nil {
		return err
	}

	loop.Run(func(vm *goja.Runtime) {
		mod := vm.NewObject()
		_ = mod.Set("exports", vm.NewObject())
		_ = vm.Set("module", mod)

		_, err = vm.RunProgram(prg)
	})
	return err
}

func EnableInternal(vm *goja.Runtime, host engine.Host, loop *eventloop.EventLoop, file *dynamic.Config) {
	o := vm.NewObject()
	_ = o.Set("host", host)
	_ = o.Set("loop", loop)
	_ = o.Set("file", file)
	err := vm.Set("mokapi/internal", o)
	if err != nil {
		log.Errorf("js: internal error: %s", err)
	}
}

func (s *Script) processObject(v goja.Value) {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return
	}
	m, ok := v.Export().(map[string]interface{})
	if !ok {
		return
	}
	if h, ok := m["http"]; ok {
		s.addHttpEvent(h)
	}
}

func (s *Script) addHttpEvent(i interface{}) {
	f := func(ctx *engine.EventContext) (bool, error) {
		if len(ctx.Args) != 2 {
			return false, fmt.Errorf("expected args: request, response")
		}
		req := ctx.Args[0].(*engine.HttpEventRequest)
		res := ctx.Args[1].(*engine.HttpEventResponse)
		return engine.HttpEventHandler(req, res, i)
	}

	s.host.OnHttp(engine.HttpFilter{}, f, engine.EventArgs{})
}

// customFieldNameMapper default implementation filters out
// "invalid" identifiers but also prevents accessing by
// index operator such as object['prop']
type customFieldNameMapper struct {
}

func (cfm customFieldNameMapper) FieldName(_ reflect.Type, f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if len(tag) == 0 {
		return uncapitalize(f.Name)
	}
	if idx := strings.IndexByte(tag, ','); idx != -1 {
		tag = tag[:idx]
	}

	return tag
}

func (cfm customFieldNameMapper) MethodName(_ reflect.Type, m reflect.Method) string {
	return uncapitalize(m.Name)
}

func uncapitalize(s string) string {
	return strings.ToLower(s[0:1]) + s[1:]
}

func (s *Script) getRegistry(aliases map[string]string) (*require.Registry, error) {
	if s.registry != nil {
		return s.registry, nil
	}

	registryOne.Do(func() {
		singletonRegistry, registryErr = require.NewRegistry(aliases)
		if registryErr != nil {
			return
		}

		RegisterNativeModules(singletonRegistry)
	})
	return singletonRegistry, registryErr
}

func RegisterNativeModules(registry *require.Registry) {
	registry.RegisterNativeModule("mokapi", mokapi.Require)
	registry.RegisterNativeModule("mokapi/faker", faker.Require)
	registry.RegisterNativeModule("mokapi/kafka", kafka.Require)
	registry.RegisterNativeModule("mokapi/mqtt", mqtt.Require)
	registry.RegisterNativeModule("mokapi/http", http.Require)
	registry.RegisterNativeModule("mokapi/mustache", mustache.Require)
	registry.RegisterNativeModule("mokapi/yaml", yaml.Require)
	registry.RegisterNativeModule("mokapi/mail", mail.Require)
	registry.RegisterNativeModule("mokapi/smtp", mail.Require)
	registry.RegisterNativeModule("mokapi/ldap", ldap.Require)
	registry.RegisterNativeModule("mokapi/encoding", encoding.Require)
	registry.RegisterNativeModule("mokapi/file", file.Require)
}

func isClosingError(err error) bool {
	return errors.Is(err, errClosing)
}
