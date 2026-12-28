package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

var (
	supportedExts = []string{".yaml", ".yml", ".json"}
)

type FSReader interface {
	ReadFile(name string) ([]byte, error)
	FileExists(name string) bool
}

type FileReader struct{}

func (r *FileReader) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(name)
}

func (r *FileReader) FileExists(name string) bool {
	_, err := os.Stat(name)
	if err != nil {
		return false
	}
	return true
}

var fileReader FSReader = &FileReader{}

func SetFileReader(r FSReader) {
	fileReader = r
}

// readConfigFile reads the config file into the config and notes where the file is, or where it was searched.
func (c *Command) readConfigFile(rec *recorder, startup *Startup) error {
	file := c.configFile
	if file == "" {
		file = c.findConfigFile()
	}

	if file == "" {
		for _, path := range c.configFileCandidates() {
			startup.Searched = append(startup.Searched, absolutePath(path))
		}
		return nil
	}
	startup.ConfigFile = absolutePath(file)

	rec.from = &origin{source: SourceFile}
	defer func() { rec.from = nil }()
	err := readConfigFile(file, c.Config, rec)
	if err != nil {
		return fmt.Errorf("read config file '%s' failed: %w", file, err)
	}

	return nil
}

func (c *Command) findConfigFile() string {
	for _, path := range c.configFileCandidates() {
		if fileReader.FileExists(path) {
			return path
		}
	}
	return ""
}

// configFileCandidates are the places where the config file is searched, in the order of the search.
func (c *Command) configFileCandidates() []string {
	name := c.configFileName
	if name == "" {
		name = strings.ToLower(c.Name)
	}

	var paths []string
	for _, dir := range c.configPaths {
		for _, ext := range supportedExts {
			paths = append(paths, filepath.Join(dir, fmt.Sprintf("%s%s", name, ext)))
		}
	}
	return paths
}

func absolutePath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func readConfigFile(path string, config any, rec *recorder) error {
	data, err := fileReader.ReadFile(path)
	if err != nil {
		return err
	}
	switch filepath.Ext(path) {
	case ".yaml", ".yml":
		err = unmarshalYaml(data, config, rec)
	case ".json":
		err = unmarshalJson(data, config, rec)
	default:
		err = fmt.Errorf("unsupported file extension: %v", filepath.Ext(path))
	}

	if err != nil {
		return fmt.Errorf("parse file '%v' failed: %w", path, err)
	}
	return nil
}

func unmarshalYaml(b []byte, config any, rec *recorder) error {
	m := map[string]interface{}{}
	err := yaml.Unmarshal(b, m)
	if err != nil {
		return err
	}

	return (&configFileMapper{format: "yaml", rec: rec}).mapValueToConfig(m, reflect.ValueOf(config), nil)
}

func unmarshalJson(b []byte, config any, rec *recorder) error {
	m := map[string]interface{}{}
	err := json.Unmarshal(b, &m)
	if err != nil {
		return err
	}

	return (&configFileMapper{format: "json", rec: rec}).mapValueToConfig(m, reflect.ValueOf(config), nil)
}

var caser = cases.Title(language.English)

// configFileMapper writes the content of a config file to the config. key is where the value is in the file.
type configFileMapper struct {
	format string
	rec    *recorder
}

func (m *configFileMapper) mapValueToConfig(value interface{}, configElement reflect.Value, key []string) (err error) {
	defer func() {
		r := recover()
		if r != nil {
			err = fmt.Errorf("cannot unmarshal %v into %v", toTypeName(reflect.ValueOf(value)), toTypeName(configElement))
		}
	}()

	switch configElement.Type().Kind() {
	case reflect.Pointer:
		if configElement.IsNil() {
			configElement.Set(reflect.New(configElement.Type().Elem()))
		}
		return m.mapValueToConfig(value, configElement.Elem(), key)
	case reflect.Bool, reflect.Int, reflect.Float64:
		configElement.Set(reflect.ValueOf(value))
		m.rec.leaf(key, value)
	case reflect.Int64:
		switch i := value.(type) {
		case int:
			configElement.SetInt(int64(i))
		case int64:
			configElement.SetInt(i)
		default:
			return fmt.Errorf("cannot unmarshal %v into %v", toTypeName(reflect.ValueOf(value)), toTypeName(configElement))
		}
		m.rec.leaf(key, value)

	case reflect.String:
		if s, ok := value.(string); ok {
			t := configElement.Type()
			if !reflect.TypeOf(value).AssignableTo(t) {
				configElement.Set(reflect.ValueOf(value).Convert(t))
			} else {
				configElement.Set(reflect.ValueOf(value))
			}
			m.rec.leaf(key, s)
		} else {
			var b []byte
			b, err = json.Marshal(value)
			if err != nil {
				return
			}
			configElement.Set(reflect.ValueOf(string(b)))
			m.rec.leaf(key, string(b))
		}
	case reflect.Slice:
		v := reflect.ValueOf(value)
		if v.Type().Kind() != reflect.Slice {
			ptr := reflect.New(configElement.Type().Elem())
			err = m.mapValueToConfig(value, ptr.Elem(), appendKey(key, indexSegment(configElement.Len())))
			if err != nil {
				return
			}
			configElement.Set(reflect.Append(configElement, ptr.Elem()))
		} else {
			arr, ok := value.([]any)
			if !ok {
				return fmt.Errorf("expected array, got: %v", value)
			}
			configElement.Set(reflect.Zero(configElement.Type()))
			m.rec.list(key, true)
			for _, item := range arr {
				err = m.mapValueToConfig(item, configElement, key)
				if err != nil {
					return
				}
			}
		}
	case reflect.Struct:
		fields, ok := value.(map[string]any)
		if !ok {
			err = useValueSetter(configElement, value)
			if err == nil {
				m.rec.leaf(key, value)
			}
			return err
		}
		for k, v := range fields {
			f, name, found := m.findField(configElement, k)
			if !found {
				continue
			}
			err = m.mapValueToConfig(v, f, appendKey(key, name))
			if err != nil {
				return
			}
		}
	case reflect.Map:
		entries, ok := value.(map[string]interface{})
		if !ok {
			return fmt.Errorf("expected object structure, got: %v", value)
		}
		if configElement.IsNil() {
			configElement.Set(reflect.MakeMap(configElement.Type()))
		}
		for k, v := range entries {
			ptr := reflect.New(configElement.Type().Elem())
			// the entry is replaced as a whole, a field it doesn't set is not kept
			entryKey := appendKey(key, k)
			m.rec.list(entryKey, true)
			err = m.mapValueToConfig(v, ptr.Elem(), entryKey)
			if err != nil {
				return
			}
			configElement.SetMapIndex(reflect.ValueOf(k), ptr.Elem())
		}
	default:
		return fmt.Errorf("type not supported: %v", configElement.Type().Kind())
	}

	return
}

// findField returns the field of the struct for a key of the config file and the name of the field in the file.
// The key is matched by the tag of the file format, then by the name of the field, then by an explode tag.
func (m *configFileMapper) findField(structValue reflect.Value, key string) (reflect.Value, string, bool) {
	t := structValue.Type()
	if i := fieldIndexByTag(t, key, m.format); i >= 0 {
		return structValue.Field(i), segmentName(t.Field(i)), true
	}
	name := caser.String(key)
	if sf, ok := t.FieldByNameFunc(func(f string) bool { return f == name }); ok {
		return structValue.FieldByIndex(sf.Index), segmentName(sf), true
	}
	if i := fieldIndexByTag(t, key, "explode"); i >= 0 {
		return structValue.Field(i), segmentName(t.Field(i)), true
	}
	return reflect.Value{}, "", false
}

func toTypeName(v reflect.Value) string {
	switch v.Type().Kind() {
	case reflect.Slice:
		return "array"
	case reflect.Struct, reflect.Map:
		return "object"
	default:
		return v.Type().Kind().String()
	}
}
