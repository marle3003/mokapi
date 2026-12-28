package compiler

import (
	"errors"
	"fmt"
	"github.com/dop251/goja"
	"github.com/evanw/esbuild/pkg/api"
	"mokapi/config/dynamic"
	"path/filepath"
	"unicode"
)

type Compiler struct {
	babel *babel
}

func New() (*Compiler, error) {
	c := &Compiler{}

	var err error
	c.babel, err = newBabel()
	if err != nil {
		return nil, err
	}

	return c, nil
}

func (c *Compiler) CompileModule(filename, src string) (*goja.Program, error) {
	if src != "" {
		opts := api.TransformOptions{
			Loader:     getLoader(filename),
			Target:     api.DefaultTarget,
			Platform:   api.PlatformDefault,
			Format:     api.FormatCommonJS,
			Sourcefile: filename,
			Sourcemap:  api.SourceMapInline,
		}

		result := api.Transform(src, opts)
		if len(result.Errors) > 0 {
			return nil, syntaxError(filename, result.Errors[0])
		}
		src = string(result.Code)
	}

	src = fmt.Sprintf("(function(exports, module, require) {%s\n})", src)
	return compile(filename, src)
}

func (c *Compiler) Compile(filename, src string) (*goja.Program, error) {
	if src != "" {
		opts := api.TransformOptions{
			Loader:     getLoader(filename),
			Target:     api.DefaultTarget,
			Platform:   api.PlatformDefault,
			Format:     api.FormatCommonJS,
			Sourcefile: filename,
			Sourcemap:  api.SourceMapInline,
		}

		result := api.Transform(src, opts)
		if len(result.Errors) > 0 {
			return nil, syntaxError(filename, result.Errors[0])
		}
		src = string(result.Code)
	}

	return compile(filename, src)
}

// compile runs goja, which finds some syntax errors that the transformation lets through.
func compile(filename, src string) (*goja.Program, error) {
	program, err := goja.Compile(filename, src, false)
	var se *goja.CompilerSyntaxError
	if errors.As(err, &se) && se.File != nil {
		position := se.File.Position(se.Offset)
		return nil, &dynamic.SourceError{
			Line: position.Line,
			// goja counts columns of a source map from 0, the text of the error keeps that
			Column:  position.Column + 1,
			Message: "SyntaxError: " + se.Message,
			Err:     err,
		}
	}
	return program, err
}

func syntaxError(filename string, m api.Message) error {
	text := m.Text
	if len(text) > 0 {
		text = string(unicode.ToLower(rune(text[0]))) + text[1:]
	}
	line, column := m.Location.Line, m.Location.Column
	return &dynamic.SourceError{
		Line: line,
		// esbuild counts columns from 0, the text of the error keeps that
		Column:  column + 1,
		Message: text,
		Err:     fmt.Errorf("script error: %s: %s:%d:%d", text, filename, line, column),
	}
}

func getLoader(filename string) api.Loader {
	switch filepath.Ext(filename) {
	case ".ts", ".tsx":
		return api.LoaderTS
	default:
		return api.LoaderJS
	}
}
