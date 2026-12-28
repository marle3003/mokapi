package require

import (
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/js/compiler"
	"net/url"
	"path/filepath"
	"slices"
	"sync"
	"text/template"

	"github.com/dop251/goja"
	log "github.com/sirupsen/logrus"
)

type ModuleLoader func(vm *goja.Runtime, module *goja.Object)

type SourceLoader interface {
	OpenFile(file, hint string) (*dynamic.Config, error)
}

type entry struct {
	program *goja.Program
	// source is the content the program was compiled from
	source string
	m      sync.Mutex
}

type Registry struct {
	native  map[string]ModuleLoader
	modules map[string]*entry
	scripts map[string]*entry
	aliases aliasTable

	compiler *compiler.Compiler

	m sync.Mutex
}

func NewRegistry(aliases map[string]string) (*Registry, error) {
	reg := &Registry{
		native:  map[string]ModuleLoader{},
		modules: map[string]*entry{},
		scripts: map[string]*entry{},
		aliases: newAliasTable(aliases),
	}
	var err error
	reg.compiler, err = compiler.New()
	return reg, err
}

// Enable adds require to vm and returns a function that describes an error of running the program
// with the given name: a JavaScript exception gets its message without positions and its position
// in that program. Call it on the goroutine that runs the script.
func (r *Registry) Enable(vm *goja.Runtime) (describe func(err error, program string) error) {
	o := vm.Get("mokapi/internal").(*goja.Object)
	host := o.Get("host").Export().(common.Host)
	file := o.Get("file").Export().(*dynamic.Config)

	m := &module{
		registry:      r,
		host:          host,
		vm:            vm,
		modules:       map[string]*goja.Object{},
		currentSource: file,
		messages:      map[string]string{},
	}
	if err := vm.Set("require", m.require); err != nil {
		log.Errorf("enabling require module: %v", err)
	}
	return m.describe
}

func (r *Registry) RegisterNativeModule(name string, loader ModuleLoader) {
	r.m.Lock()
	defer r.m.Unlock()

	r.native[name] = loader
}

// nativeModules returns the names of the modules that Mokapi provides, sorted.
func (r *Registry) nativeModules() []string {
	r.m.Lock()
	defer r.m.Unlock()

	names := make([]string, 0, len(r.native))
	for name := range r.native {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (r *Registry) getModuleProgram(modPath string, file *dynamic.Config) (*goja.Program, error) {
	r.m.Lock()
	e, found := r.modules[modPath]
	if !found {
		e = &entry{}
		r.modules[modPath] = e
	}
	r.m.Unlock()

	e.m.Lock()
	defer e.m.Unlock()

	content := sourceOf(file)
	if e.program == nil || e.source != content {
		source := content
		if filepath.Ext(modPath) == ".json" {
			source = "module.exports = JSON.parse('" + template.JSEscapeString(source) + "')"
		}

		prg, err := r.compiler.CompileModule(file.Info.Kernel().Path(), source)
		if err != nil {
			return nil, err
		}
		e.program = prg
		e.source = content
	}
	return e.program, nil
}

// ScriptName is the name of the program of a script, as its stack frames have it.
func ScriptName(file *dynamic.Config) string {
	return getScriptPath(file.Info.Kernel().Url)
}

func (r *Registry) GetProgram(file *dynamic.Config) (*goja.Program, error) {
	path := ScriptName(file)

	r.m.Lock()
	e, found := r.scripts[path]
	if !found {
		e = &entry{}
		r.scripts[path] = e
	}
	r.m.Unlock()

	e.m.Lock()
	defer e.m.Unlock()

	source := sourceOf(file)
	if e.program == nil || e.source != source {
		prg, err := r.compiler.Compile(path, source)
		if err != nil {
			return nil, err
		}
		e.program = prg
		e.source = source
	}
	return e.program, nil
}

// sourceOf returns the content of a text file. Its data is the content and, unlike Raw, safe to
// read while the file is updated.
func sourceOf(file *dynamic.Config) string {
	// a config that only has Raw so far, e.g. in a test, has empty or no data
	if s, ok := file.Data().(string); ok && s != "" {
		return s
	}
	return string(file.Raw)
}

func getScriptPath(u *url.URL) string {
	if len(u.Path) > 0 {
		return u.Path
	}
	return u.Opaque
}
