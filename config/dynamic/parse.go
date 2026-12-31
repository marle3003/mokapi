package dynamic

import (
	"encoding/json"
	"fmt"
	"mokapi/version"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"

	"github.com/pkg/errors"
	"gopkg.in/yaml.v3"
)

type dynamicObject struct {
	data any
	// hasHeader is set if the text says which type it has, e.g. openapi: 3.0.1
	hasHeader bool
}

type Reader interface {
	// Read reads data from the given url. If v is not nil then
	// read uses the type of v as a hint for parsing. v itself is not filled,
	// the parsed data is available by Config.Data().
	Read(u *url.URL, v any) (*Config, error)
}

// Loader is a Reader that runs the parse of files as a load: no other load runs meanwhile, because a load
// completes values of published files and two of them must not do that at the same time. Code that
// parses outside of a load of the Reader, e.g. a merge of the files of an API, uses RunLoad.
type Loader interface {
	Reader
	// Load calls parse with the reader of the load and returns its error. The caller must not hold
	// a lock that a load takes.
	Load(parse func(Reader) error) error
}

// RunLoad calls parse as a load of r if r is a Loader, otherwise with r itself.
func RunLoad(r Reader, parse func(Reader) error) error {
	if l, ok := r.(Loader); ok {
		return l.Load(parse)
	}
	return parse(r)
}

// resolvingReader is a Reader that reads the files of one load. The files share its Resolving, so
// a reference that leads back to a file of the load is noticed, and Read can hand out the data of a
// file that is still being parsed, see Resolving.Unfinished.
type resolvingReader interface {
	Resolving() *Resolving
}

// resolvingOf returns the Resolving of the load of r, a Parse that has no load has one of its own and ends it.
func resolvingOf(r Reader) (res *Resolving, own bool) {
	if lr, ok := r.(resolvingReader); ok {
		return lr.Resolving(), false
	}
	return NewResolving(), true
}

type Context struct {
	Config *Config
	Reader Reader
}

type Parser interface {
	Parse(config *Config, reader Reader) error
}

// Parse parses Raw and publishes the result as data of c. If it fails, data and scope of the
// last successful parse stay.
func Parse(c *Config, r Reader) error {
	return ParseAs(c, nil, r)
}

// ParseAs is Parse with a hint for the type of the data. The hint is only used for this call and
// is never published. Without a hint the type of the current data is used.
func ParseAs(c *Config, typeHint any, r Reader) error {
	return parseAndPublish(c, typeHint, r, func(*Config) error { return nil })
}

// ValidationError is the error of content that can be parsed but isn't valid.
type ValidationError struct {
	Err error
}

func (e *ValidationError) Error() string {
	return e.Err.Error()
}

// ParseAndValidate is Parse for a file that is brought into use: a result that isn't valid isn't
// published either.
func ParseAndValidate(c *Config, r Reader) error {
	return parseAndPublish(c, nil, r, func(view *Config) error {
		if err := Validate(view); err != nil {
			return &ValidationError{Err: err}
		}
		return nil
	})
}

func parseAndPublish(c *Config, typeHint any, r Reader, check func(*Config) error) error {
	if typeHint == nil {
		typeHint = c.Data()
	}
	data, text, err := parse(c, typeHint)
	if err != nil {
		return err
	}

	// The hook fills the fresh object on a view of the config and the result is published
	// as a whole afterwards, so readers that still hold the previous object never see it change.
	raw := c.Raw
	res, ownsRes := resolvingOf(r)
	if ownsRes {
		defer res.End()
	}
	// a file that another file reads can be part of a circle that is still open, so only the file that no other
	// file is reading completes the references
	outermost := !res.isParsing()
	view := c.viewOf(data, text, res)
	view.Scope().SetName(c.Info.Path())
	res.beginParse(c, view)
	defer res.endParse(c)
	dynamicRefs := res.dynamicRefs
	if p, ok := data.(Parser); ok {
		if err = p.Parse(view, r); err != nil {
			return errors.Wrapf(err, "parsing file %v", c.Info.Path())
		}
	}
	if outermost {
		// Nothing writes into the data of this file after it is published. The files that this parse has read were
		// published when their own parse ended, because the parse that reads them needs their data. They aren't
		// parsed for others before the load ends, so only code that holds one of these configs already could see
		// them before the references are complete.
		res.Complete()
	}
	if err = check(view); err != nil {
		return err
	}
	published := *view.data.Load()
	published.resolved = newResolvedValues(raw, res.dynamicRefs != dynamicRefs, res.resolvedValuesOf(c, published.value))
	c.data.Store(&published)
	res.finishParse(c)

	return nil
}

// parse returns the data of the text of c. The content is nil if the file has a header or isn't structured text.
func parse(c *Config, typeHint any) (any, *content, error) {
	name := getFileName(c)

	b := c.Raw
	isTemplate := filepath.Ext(name) == ".tmpl"
	if isTemplate {
		var err error
		b, err = renderTemplate(b)
		if err != nil {
			return nil, nil, templateError(c.Info.Path(), err)
		}
		name = name[0 : len(name)-len(filepath.Ext(name))]
	}

	// the hint is never filled, see newTarget
	result := typeHint
	var hasHeader, isJson bool
	var err error
	switch filepath.Ext(name) {
	case ".yml", ".yaml":
		result, hasHeader, err = parseYaml(b, result)
	case ".json":
		isJson = true
		result, hasHeader, err = parseJson(b, result)
	case ".lua", ".js", ".cjs", ".mjs", ".ts", ".ldif":
		return string(b), nil, nil
	default:
		// try parse from JSON and YAML
		v, header, jsonErr := parseJson(b, result)
		if jsonErr == nil {
			c.Info.ContentType = "application/json"
			return v, contentOf(c, b, header, isTemplate, true), nil
		}
		v, header, yamlErr := parseYaml(b, result)
		if v != nil && yamlErr == nil {
			c.Info.ContentType = "application/yaml"
			return v, contentOf(c, b, header, isTemplate, false), nil
		}
		// any other file that can't be parsed is just text
		if yamlErr != nil && LooksLikeSpec(b) {
			err = yamlErr
			if startsLikeJson(b) {
				err = jsonErr
			}
		}
		if err != nil {
			return nil, nil, locate(err, c.Info.Path(), isTemplate)
		}
		return string(b), nil, nil
	}

	if err != nil {
		return nil, nil, locate(err, c.Info.Path(), isTemplate)
	}
	return result, contentOf(c, b, hasHeader, isTemplate, isJson), nil
}

// contentOf returns the content of a file that has no header: the type of its data depends on who read it
// first, so what the type can't serve is decoded from the text.
func contentOf(c *Config, text []byte, hasHeader, isTemplate, isJson bool) *content {
	if hasHeader {
		return nil
	}
	return newContent(c.Info.Path(), text, isTemplate, isJson)
}

// locate records the file of the position of an error of parsing it. A template has no position,
// because the rendered text that was parsed has other lines than the file.
func locate(err error, path string, isTemplate bool) error {
	var se *SourceError
	if errors.As(err, &se) {
		se.Path = path
		if isTemplate {
			se.Line, se.Column = 0, 0
		}
	}
	return err
}

// templatePosition is how text/template names the position, here without the name of a template.
var templatePosition = regexp.MustCompile(`template: :\d+(?::\d+)?: `)

func templateError(path string, err error) error {
	return &SourceError{
		Path:    path,
		Message: "unable to render template: " + templatePosition.ReplaceAllString(err.Error(), ""),
		Err:     fmt.Errorf("unable to render template %v: %w", path, err),
	}
}

func parseJson(b []byte, v any) (data any, hasHeader bool, err error) {
	d := &dynamicObject{data: v}
	if err = UnmarshalJSON(b, d); err != nil {
		return nil, false, jsonError(b, d.data, err)
	}
	return d.data, d.hasHeader, nil
}

func parseYaml(b []byte, v any) (data any, hasHeader bool, err error) {
	d := &dynamicObject{data: v}
	if err = yaml.Unmarshal(b, d); err != nil {
		return nil, false, yamlError(err)
	}
	return d.data, d.hasHeader, nil
}

func (d *dynamicObject) UnmarshalJSON(b []byte) error {
	if ct := getConfigType(topLevelValues(b)); ct != nil {
		d.hasHeader = true
		d.data = reflect.New(ct.configType).Interface()
		return UnmarshalJSON(b, d.data)
	}

	if d.data == nil {
		return nil
	}

	if err := d.newTarget(); err != nil {
		return err
	}

	err := UnmarshalJSON(b, &d.data)
	if err != nil {
		return err
	}

	return nil
}

// topLevelValues returns the members of the top-level object, whatever their type, so the header of
// a specification is found at any position. Strings are unquoted, any other value is its JSON text.
// The text of a number lets the config type report the wrong type of the header with its position.
// The syntax of b has been checked by the caller, otherwise nothing is found.
func topLevelValues(b []byte) map[string]string {
	var members map[string]json.RawMessage
	_ = json.Unmarshal(b, &members)

	values := make(map[string]string, len(members))
	for name, raw := range members {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			s = string(raw)
		}
		values[name] = s
	}
	return values
}

func (d *dynamicObject) UnmarshalYAML(unmarshal func(any) error) error {
	data := make(map[string]string)
	_ = unmarshal(data)

	if ct := getConfigType(data); ct != nil {
		d.hasHeader = true
		d.data = reflect.New(ct.configType).Interface()
		return unmarshal(d.data)
	}

	if d.data == nil {
		return nil
	}

	if err := d.newTarget(); err != nil {
		return err
	}

	err := unmarshal(d.data)
	if err != nil {
		return err
	}

	return nil
}

// newTarget replaces the type hint with a new, empty value of the same type,
// so that the hint itself is never modified.
func (d *dynamicObject) newTarget() error {
	rt := reflect.TypeOf(d.data)
	if rt.Kind() != reflect.Pointer {
		return fmt.Errorf("dynamic data must have a pointer to a struct")
	}
	d.data = reflect.New(rt.Elem()).Interface()
	return nil
}

func getFileName(c *Config) string {
	info := c.Info
	for {
		inner := info.Inner()
		if inner == nil {
			break
		}
		info = *inner
	}

	if info.Url == nil {
		return ""
	}

	path := info.Url.Path
	if len(info.Url.Opaque) > 0 {
		path = info.Url.Opaque
	}
	_, name := filepath.Split(path)
	return name
}

func getConfigType(data map[string]string) *configType {
	configTypesMu.RLock()
	defer configTypesMu.RUnlock()
	for _, ct := range configTypes {
		if s, ok := data[ct.header]; ok {
			if ct.checkVersion == nil || ct.checkVersion(version.New(s)) {
				return ct
			}
		}
	}
	return nil
}

type EmptyReader struct{}

func (e *EmptyReader) Read(u *url.URL, _ any) (*Config, error) {
	return nil, fmt.Errorf("not found %v", u.String())
}
