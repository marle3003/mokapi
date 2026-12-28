package require

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dop251/goja"
	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"
)

var (
	supportedExtensions = []string{".js", ".cjs", ".mjs", ".ts", ".json", ".yaml", ".yml"}
	ModuleFileNotFound  = errors.New("module not found")
)

type module struct {
	registry *Registry
	host     SourceLoader

	vm      *goja.Runtime
	modules map[string]*goja.Object

	currentSource *dynamic.Config
	// messages maps the text of a thrown import error to its message without positions.
	messages map[string]string
}

func (m *module) require(call goja.FunctionCall) (module goja.Value) {
	mod := m.requireModule(call.Arguments[0].String())
	return mod.Get("exports")
}

func (m *module) requireModule(modPath string) *goja.Object {
	if len(modPath) == 0 {
		panic(m.vm.ToValue("missing argument"))
	}

	original := modPath
	modPath = m.registry.aliases.resolve(modPath)

	cmp := m.getCurrentModulePath()

	if loader, ok := m.registry.native[modPath]; ok {
		mod := m.createModuleObject()
		loader(m.vm, mod)
		return mod
	}
	if m.isPlaygroundScript() {
		panic(m.vm.ToValue(fmt.Sprintf("playground scripts can only import Mokapi modules (%v): '%v' is not supported",
			strings.Join(m.registry.nativeModules(), ", "), original)))
	}
	if u, err := url.Parse(modPath); err == nil && len(u.Scheme) > 0 {
		if src, err := m.host.OpenFile(modPath, ""); src != nil {
			mod, err := m.loadOpened(modPath, src, err)
			if err != nil {
				m.throwModuleError(modPath, err)
			}
			return mod
		}
	}

	dir := filepath.Dir(cmp)
	mod, err := m.loadFileModule(filepath.Join(dir, modPath))
	if err == nil && mod != nil {
		return mod
	} else if !errors.Is(err, ModuleFileNotFound) {
		m.throwModuleError(modPath, err)
	}

	mod, err = m.loadNodeModule(modPath, dir)
	if err == nil && mod != nil {
		return mod
	} else if !errors.Is(err, ModuleFileNotFound) {
		m.throwModuleError(modPath, err)
	}

	m.throw(fmt.Sprintf("module %v not found in %v", original, cmp), fmt.Sprintf("module %v not found", original))
	return nil
}

func (m *module) throwModuleError(modPath string, err error) {
	const text = "loaded module %v contains error: %v"
	message := err.Error()
	if se := m.sourceError(err, ""); se != nil {
		message = se.Message
	}
	m.throw(fmt.Sprintf(text, modPath, err), fmt.Sprintf(text, modPath, message))
}

// throw throws text into the script and remembers message as its form without positions.
func (m *module) throw(text, message string) {
	m.messages[text] = message
	panic(m.vm.ToValue(text))
}

func (m *module) describe(err error, program string) error {
	if se := m.sourceError(err, program); se != nil {
		return se
	}
	return err
}

// sourceError returns the error of running or compiling a program with its message without
// positions. For an exception the position is the one in the given program. Nil if err has none.
func (m *module) sourceError(err error, program string) *dynamic.SourceError {
	// an exception comes first: it may wrap the error of another file, e.g. from open
	var ex *goja.Exception
	if !errors.As(err, &ex) {
		var se *dynamic.SourceError
		if errors.As(err, &se) {
			return se
		}
		return nil
	}

	result := &dynamic.SourceError{Message: ex.Value().String(), Err: err}
	if message, ok := m.messages[result.Message]; ok {
		result.Message = message
	}
	for _, frame := range ex.Stack() {
		if frame.SrcName() == program {
			position := frame.Position()
			// columns of a source map are counted from 0, the text of the exception keeps that
			result.Line, result.Column = position.Line, position.Column+1
			break
		}
	}
	return result
}

// isPlaygroundScript reports whether the running script comes from the dashboard playground. Such a
// script has no folder, so it can't import files and node modules.
func (m *module) isPlaygroundScript() bool {
	return m.currentSource != nil && m.currentSource.Info.Provider == dynamic.PlaygroundProvider
}

func (m *module) loadFileModule(modPath string) (*goja.Object, error) {
	ext := filepath.Ext(modPath)
	if len(ext) > 0 && slices.Contains(supportedExtensions, ext) {
		src, err := m.host.OpenFile(modPath, "")
		if src == nil {
			return nil, ModuleFileNotFound
		}

		return m.loadOpened(modPath, src, err)
	}

	for _, ext = range supportedExtensions {
		p := modPath + ext
		if mod, err := m.loadFileModule(p); err == nil {
			return mod, nil
		} else if !errors.Is(err, ModuleFileNotFound) {
			return nil, err
		}
	}

	return m.loadDirectoryModule(modPath)
}

// loadOpened loads a file that was opened, also with an error. It is referenced before it is
// compiled, so that fixing it runs the script again.
func (m *module) loadOpened(modPath string, src *dynamic.Config, openErr error) (*goja.Object, error) {
	dynamic.AddRef(m.currentSource, src)
	if openErr != nil {
		return nil, describeOpenError(openErr, src)
	}

	if filepath.Ext(modPath) == ".yaml" {
		return m.loadYaml(sourceOf(src))
	}
	return m.loadModule(modPath, src)
}

func describeOpenError(err error, src *dynamic.Config) error {
	// the published state can be read while the file is updated, Info can't
	var info dynamic.ConfigInfo
	if state := src.LoadState(); state != nil {
		info = state.Info
	} else {
		info = src.Info
	}
	message, line := dynamic.DescribeError(err, info)
	return &dynamic.SourceError{Line: line, Message: message, Err: err}
}

func (m *module) loadDirectoryModule(modPath string) (*goja.Object, error) {
	if len(modPath) == 0 {
		return nil, ModuleFileNotFound
	}
	if mod, err := m.loadFromPackageFile(modPath); err == nil {
		return mod, err
	} else if !errors.Is(err, ModuleFileNotFound) {
		return nil, err
	}
	if mod, err := m.loadFileModule(filepath.Join(modPath, "index.js")); err == nil {
		return mod, nil
	} else if !errors.Is(err, ModuleFileNotFound) {
		return nil, err
	}
	if mod, err := m.loadFileModule(filepath.Join(modPath, "index.ts")); err == nil {
		return mod, nil
	} else if !errors.Is(err, ModuleFileNotFound) {
		return nil, err
	}
	if mod, err := m.loadFileModule(filepath.Join(modPath, "index.json")); err == nil {
		return mod, nil
	} else if !errors.Is(err, ModuleFileNotFound) {
		return nil, err
	}
	if mod, err := m.loadFileModule(fmt.Sprintf("%s.js", modPath)); err == nil {
		return mod, nil
	} else if !errors.Is(err, ModuleFileNotFound) {
		return nil, err
	}

	return nil, ModuleFileNotFound
}

func (m *module) loadFromPackageFile(modPath string) (*goja.Object, error) {
	src, err := m.host.OpenFile(filepath.Join(modPath, "package.json"), "")
	if src == nil {
		return nil, ModuleFileNotFound
	}
	dynamic.AddRef(m.currentSource, src)
	if err != nil {
		return nil, describeOpenError(err, src)
	}

	pkg := struct {
		Main string
	}{}
	err = json.Unmarshal(src.Raw, &pkg)
	if err != nil {
		return nil, fmt.Errorf("unable to parse package.json")
	}

	modPath = filepath.Join(modPath, pkg.Main)
	return m.loadFileModule(modPath)
}

func (m *module) loadNodeModule(modPath, dir string) (*goja.Object, error) {
	for len(dir) > 0 {
		p := filepath.Join(dir, "node_modules", modPath)
		if mod, err := m.loadDirectoryModule(p); err == nil {
			return mod, nil
		} else if !errors.Is(err, ModuleFileNotFound) {
			return nil, err
		}
		if p == string(filepath.Separator) {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return nil, ModuleFileNotFound
}

// loadModule compiles and runs a module and records the outcome on its file.
func (m *module) loadModule(modPath string, source *dynamic.Config) (*goja.Object, error) {
	if mod, ok := m.modules[modPath]; ok {
		return mod, nil
	}

	prg, err := m.registry.getModuleProgram(modPath, source)
	if err != nil {
		m.recordImport(source, err)
		return nil, err
	}

	parent := m.currentSource
	m.currentSource = source
	defer func() {
		m.currentSource = parent
	}()

	f, err := m.vm.RunProgram(prg)
	if err != nil {
		return nil, err
	}
	if call, ok := goja.AssertFunction(f); ok {
		mod := m.createModuleObject()
		exports := mod.Get("exports")
		require := m.vm.Get("require")

		_, err = call(exports, exports, mod, require)
		m.modules[modPath] = mod
		m.recordImport(source, err)
		return mod, err
	} else {
		return nil, fmt.Errorf("invalid module")
	}
}

// recordImport writes the outcome of an import to the module. An interrupted script tells nothing
// about the module.
func (m *module) recordImport(source *dynamic.Config, err error) {
	if err == nil {
		source.ImportSucceeded()
		return
	}
	// the name of the module's program, see getModuleProgram
	if se := m.sourceError(err, source.Info.Kernel().Path()); se != nil {
		source.ImportFailed(se.Message, se.Line)
	}
}

func (m *module) getCurrentModulePath() string {
	var buf [2]goja.StackFrame
	frames := m.vm.CaptureCallStack(2, buf[:0])
	if len(frames) < 2 {
		return "."
	}
	return frames[1].SrcName()
}

func (m *module) createModuleObject() *goja.Object {
	mod := m.vm.NewObject()
	mod.Set("exports", m.vm.NewObject())
	return mod
}

func (m *module) loadYaml(source string) (*goja.Object, error) {
	mod := m.createModuleObject()
	result := make(map[string]interface{})
	err := yaml.Unmarshal([]byte(source), result)
	if err != nil {
		return nil, err
	}
	mod.Set("exports", m.vm.ToValue(result))
	return mod, nil
}
