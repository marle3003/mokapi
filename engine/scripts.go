package engine

import (
	"errors"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/js"
	"mokapi/lua"
	"path/filepath"
	"regexp"
)

var UnsupportedError = errors.New("unsupported script")

// defaultFunctionRunner is a script that knows whether its default function was run.
type defaultFunctionRunner interface {
	HasRunDefault() bool
}

// mokapiImport matches an import or require of mokapi or one of its modules. It reads the text,
// because a script that fails to compile can't be asked.
var mokapiImport = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*['"]mokapi(?:/[^'"]*)?['"]`)

func importsMokapi(source string) bool {
	return mokapiImport.MatchString(source)
}

type ScriptLoader interface {
	Load(file *dynamic.Config, host common.Host) (common.Script, error)
}

type ScriptLoaderFunc func(file *dynamic.Config, host common.Host) (common.Script, error)

type DefaultScriptLoader struct {
	config *static.Config
}

func (f ScriptLoaderFunc) Load(file *dynamic.Config, host common.Host) (common.Script, error) {
	return f(file, host)
}

func NewDefaultScriptLoader(config *static.Config) ScriptLoader {
	return &DefaultScriptLoader{config: config}
}

func (l *DefaultScriptLoader) Load(file *dynamic.Config, host common.Host) (common.Script, error) {
	s := file.Data().(string)
	filename := file.Info.Path()
	if file.Info.Provider == "git" {
		gitFile := file.Info.Url.Query()["file"]
		if len(gitFile) > 0 {
			filename = gitFile[0]
		}
	}
	ext := filepath.Ext(filename)
	switch ext {
	case ".js", ".cjs", ".mjs", ".ts":
		return js.New(file, host, l.config.JavaScript)
	case ".lua":
		return lua.New(getScriptPath(file.Info.Url), s, host)
	default:
		return nil, UnsupportedError
	}
}
