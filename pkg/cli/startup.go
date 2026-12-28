package cli

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Startup tells how a command was configured: which config file it read, which values were set by whom,
// and which values are the defaults. The values are raw, they may hold secrets. The caller has to mask them
// before they leave the process; Field tells the field of the config a value belongs to for that.
type Startup struct {
	// ConfigFile is the absolute path of the config file that was read. It is empty if there was none.
	ConfigFile string
	// Searched are the absolute paths where a config file was looked for. It is only set if none was found.
	Searched []string
	// Values are the values that were set, ordered by key.
	Values []StartupValue
	// Defaults are the values that nothing set, ordered by key.
	Defaults []StartupValue

	configType reflect.Type
}

// StartupValue is a value of the config and where it comes from.
type StartupValue struct {
	// Key is the name of the value in the config file, as segments. A list item is a segment like [0],
	// because the name of an entry can contain a dot.
	Key []string
	// Value is the value as the source gave it, e.g. file:/path for a flag with the content of a file.
	Value  string
	Source Source
	// Name is the environment variable or the flag, with its dashes, as the user wrote it. It is empty for other sources.
	Name string
	// Replaces are the values this one replaced, the last one first.
	Replaces []ReplacedValue
}

// ReplacedValue is a value that another source replaced.
type ReplacedValue struct {
	Source Source
	Name   string
	Value  string
}

// KeyString is the key as in the config file, e.g. providers.git.repositories[0].url.
func (v StartupValue) KeyString() string {
	return joinKey(v.Key)
}

// Startup returns how the command was configured. It is nil before Execute and for a command without config.
func (c *Command) Startup() *Startup {
	return c.startup
}

// Field returns the field of the config that holds the value at key. For the item of a list or the entry of a map
// it is the field of the list or the map. It is false if the config has no such field.
func (s *Startup) Field(key []string) (reflect.StructField, bool) {
	var field reflect.StructField
	found := false
	t := s.configType
	for _, segment := range key {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		switch t.Kind() {
		case reflect.Struct:
			sf, ok := fieldOfSegment(t, segment)
			if !ok {
				return reflect.StructField{}, false
			}
			field, found, t = sf, true, sf.Type
		case reflect.Slice:
			if _, ok := listIndex(segment); !ok {
				return reflect.StructField{}, false
			}
			t = t.Elem()
		case reflect.Map:
			t = t.Elem()
		default:
			return reflect.StructField{}, false
		}
	}
	return field, found
}

// AddArgument notes a positional argument that Mokapi added to a list of the config. fields are the segments
// below the item, e.g. "name" for a list of structs. It takes the next index of the list.
func (s *Startup) AddArgument(list []string, value string, fields ...string) {
	next := 0
	for _, v := range slices.Concat(s.Values, s.Defaults) {
		if isBelow(v.Key, list) {
			if n, ok := listIndex(v.Key[len(list)]); ok && n >= next {
				next = n + 1
			}
		}
	}
	key := slices.Concat(list, []string{indexSegment(next)}, fields)
	s.Values = append(s.Values, StartupValue{Key: key, Value: value, Source: SourceArg})
	sortStartupValues(s.Values)
}

func newStartup(config any, flags *FlagSet) (*Startup, []StartupValue) {
	t := reflect.TypeOf(config)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return &Startup{configType: t}, defaultValues(config, flags)
}

// finish sets the values from what the file reader and the binder wrote.
func (s *Startup) finish(ops []op, defaults []StartupValue) {
	state := replay(ops)
	for _, v := range state.values {
		s.Values = append(s.Values, *v)
	}
	for _, d := range defaults {
		if !state.wasReplaced(d.Key) {
			s.Defaults = append(s.Defaults, d)
		}
	}
	sortStartupValues(s.Values)
	sortStartupValues(s.Defaults)
}

func sortStartupValues(values []StartupValue) {
	slices.SortStableFunc(values, func(a, b StartupValue) int { return compareKeys(a.Key, b.Key) })
}

// defaultValues are the values the config has before anything is set, and the defaults of flags where the config has none.
// Only the fields that are in the config file are defaults.
func defaultValues(config any, flags *FlagSet) []StartupValue {
	var defaults []StartupValue
	add := func(key []string, value any) {
		defaults = append(defaults, StartupValue{Key: key, Value: fmt.Sprint(value), Source: SourceDefault})
	}

	root := reflect.ValueOf(config)
	walkValues(root, nil, func(key []string, v reflect.Value) {
		// an empty text is not a value, a false or 0 is
		if v.Kind() != reflect.String || v.Len() > 0 {
			add(key, v.Interface())
		}
	})

	_ = flags.VisitAll(func(flag *Flag) error {
		if flag.DefaultValue == nil || reflect.ValueOf(flag.DefaultValue).IsZero() {
			return nil
		}
		segments, ok := walkConfigKey(root.Type(), ParsePath(flag.Name))
		if !ok || len(segments) == 0 || slices.Contains(segments, listItem) {
			return nil
		}
		if current, ok := valueAtKey(root, segments); ok && current.IsZero() {
			if list, ok := flag.DefaultValue.([]string); ok {
				for i, item := range list {
					add(append(slices.Clone(segments), indexSegment(i)), item)
				}
			} else {
				add(segments, flag.DefaultValue)
			}
		}
		return nil
	})
	return defaults
}

// walkValues calls fn for every number, bool and text of the config, with its key. Fields that are not in the config file are skipped.
func walkValues(v reflect.Value, key []string, fn func(key []string, v reflect.Value)) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			walkValues(v.Elem(), key, fn)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if name, ok := yamlName(v.Type().Field(i)); ok && v.Type().Field(i).IsExported() {
				walkValues(v.Field(i), appendKey(key, name), fn)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			walkValues(v.Index(i), appendKey(key, indexSegment(i)), fn)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			walkValues(v.MapIndex(k), appendKey(key, k.String()), fn)
		}
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int64, reflect.Float32, reflect.Float64:
		fn(key, v)
	}
}

// valueAtKey returns the value of the config at a key made of fields and map keys.
func valueAtKey(v reflect.Value, key []string) (reflect.Value, bool) {
	for _, segment := range key {
		for v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		switch v.Kind() {
		case reflect.Struct:
			sf, ok := fieldOfSegment(v.Type(), segment)
			if !ok {
				return reflect.Value{}, false
			}
			v = v.FieldByIndex(sf.Index)
		case reflect.Map:
			v = v.MapIndex(reflect.ValueOf(segment))
			if !v.IsValid() {
				return reflect.Value{}, false
			}
		default:
			return reflect.Value{}, false
		}
	}
	return v, true
}

func fieldOfSegment(t reflect.Type, segment string) (reflect.StructField, bool) {
	for i := 0; i < t.NumField(); i++ {
		if f := t.Field(i); f.IsExported() && segmentName(f) == segment {
			return f, true
		}
	}
	return reflect.StructField{}, false
}

// segmentName is the name of a field in the config file. A field that is not in the file, like a flag
// that only exists on the command line, has the name of the field.
func segmentName(f reflect.StructField) string {
	if name, ok := yamlName(f); ok {
		return name
	}
	return lowerFirst(f.Name)
}

func appendKey(key []string, segment string) []string {
	return append(slices.Clone(key), segment)
}

func indexSegment(i int) string {
	return "[" + strconv.Itoa(i) + "]"
}

func listIndex(segment string) (int, bool) {
	if !strings.HasPrefix(segment, "[") || !strings.HasSuffix(segment, "]") {
		return 0, false
	}
	n, err := strconv.Atoi(segment[1 : len(segment)-1])
	return n, err == nil
}
