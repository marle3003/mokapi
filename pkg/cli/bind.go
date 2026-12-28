package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic/provider/file"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type flagConfigBinder struct {
	rec *recorder
}

type ValueSetter interface {
	Set(v any) error
}

type bindContext struct {
	path    string
	paths   []string
	element reflect.Value
	value   any
	// key is where the element is in the config file, as segments
	key []string
}

// Decode binds all set flags to element. A flag that replaces a whole list is bound
// before flags with an index path (e.g. repositories[0]-auth-github-privatekey),
// so that index flags refine the items of the new list instead of being discarded.
func (f *flagConfigBinder) Decode(flags *FlagSet, element interface{}) error {
	var indexed []*Flag
	seen := map[*Flag]bool{}
	bindFlag := func(flag *Flag) error {
		// a flag with a shorthand or an alias is in the flag set several times, but it is recorded once
		first := !seen[flag]
		seen[flag] = true
		return f.bindRecorded(flag, element, first)
	}
	err := flags.Visit(func(flag *Flag) error {
		if !flag.Value.IsSet() {
			return nil
		}
		if hasIndexPath(flag.Name) {
			indexed = append(indexed, flag)
			return nil
		}
		return bindFlag(flag)
	})
	if err != nil {
		return err
	}
	for _, flag := range indexed {
		if err := bindFlag(flag); err != nil {
			return err
		}
	}
	return nil
}

// bindRecorded binds the value of the flag and records where it comes from, together with the values that the flag lost.
func (f *flagConfigBinder) bindRecorded(flag *Flag, element any, record bool) error {
	if f.rec == nil || !record {
		return f.bind(flag, element)
	}
	mark := f.rec.mark()
	f.rec.from = flag.heldOrigin()
	err := f.bind(flag, element)
	f.rec.from = nil
	if err != nil {
		return err
	}
	attachLost(f.rec.ops[mark:], f.lostValues(flag, element))
	return nil
}

// lostValues binds each value that the flag lost into an empty config, to learn which keys it would have set.
func (f *flagConfigBinder) lostValues(flag *Flag, element any) []op {
	lost := &flagConfigBinder{rec: &recorder{}}
	for i, a := range flag.assignments {
		// the last assignment of a list that was added to holds all of it
		extended := i+1 < len(flag.assignments) && flag.assignments[i+1].appended
		if !a.lost || extended {
			continue
		}
		lost.rec.from = &origin{source: a.Source, name: a.Name}
		lost.rec.batch = i
		mark := lost.rec.mark()
		if err := lost.bindValue(flag.Name, a.value, newEmptyConfig(element)); err != nil {
			lost.rec.rollback(mark)
		}
	}
	return lost.rec.ops
}

func newEmptyConfig(element any) any {
	t := reflect.TypeOf(element)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return reflect.New(t).Interface()
}

// hasIndexPath reports whether the flag name addresses a list item,
// either as repositories[0] or, for environment variables, as repositories-0.
func hasIndexPath(name string) bool {
	for _, p := range ParsePath(name) {
		if _, err := strconv.Atoi(p); err == nil || strings.HasPrefix(p, "[") {
			return true
		}
	}
	return false
}

func (f *flagConfigBinder) bind(flag *Flag, element interface{}) error {
	return f.bindValue(flag.Name, flag.Value.Value(), element)
}

func (f *flagConfigBinder) bindValue(name string, v any, element interface{}) error {
	paths := ParsePath(name)
	ctx := &bindContext{path: name, paths: paths, value: v, element: reflect.ValueOf(element)}
	err := f.setValue(ctx)
	if err != nil {
		return fmt.Errorf("configuration error '%v' value '%v': %w", name, v, err)
	}
	return nil
}

func (f *flagConfigBinder) setValue(ctx *bindContext) error {
	switch ctx.element.Kind() {
	case reflect.Struct:
		if len(ctx.paths) == 0 {
			return f.convert(ctx.value, ctx.element, ctx.key)
		}
		err := ctx.setFieldFromStruct()
		if err != nil {
			if len(ctx.paths) > 1 {
				ctx.paths = []string{strings.Join(ctx.paths, "-")}
			}
			if len(ctx.paths) == 1 {
				if arr, ok := ctx.value.([]string); ok {
					return f.explode(ctx.element, ctx.paths[0], arr, ctx.key)
				}
				if s, ok := ctx.value.(string); ok {
					return f.explode(ctx.element, ctx.paths[0], []string{s}, ctx.key)
				}
			}
			// skip: field not found
			return nil
		}
		return f.setValue(ctx)
	case reflect.Pointer:
		if ctx.element.IsNil() {
			ctx.element.Set(reflect.New(ctx.element.Type().Elem()))
		}
		ctx.element = ctx.element.Elem()
		return f.setValue(ctx)
	case reflect.Slice:
		return f.setArray(ctx)
	case reflect.Map:
		return f.setMap(ctx)
	case reflect.Bool:
		switch v := ctx.value.(type) {
		case bool:
			ctx.element.SetBool(v)
			f.rec.leaf(ctx.key, v)
			return nil
		case string:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("value %v cannot be parsed as bool: %w", ctx.value, err)
			}
			ctx.element.SetBool(b)
			f.rec.leaf(ctx.key, v)
			return nil
		}
		return fmt.Errorf("value %v cannot be parsed as bool", ctx.value)
	case reflect.String:
		if s, ok := ctx.value.(string); ok {
			return f.convert(s, ctx.element, ctx.key)
		}
		return fmt.Errorf("expected string but got '%v'", ctx.value)
	case reflect.Int:
		if i, ok := ctx.value.(int); ok {
			ctx.element.SetInt(int64(i))
			f.rec.leaf(ctx.key, i)
			return nil
		}
		return fmt.Errorf("expected integer but got '%v'", ctx.value)
	case reflect.Int64:
		if i, ok := ctx.value.(int); ok {
			ctx.element.SetInt(int64(i))
			f.rec.leaf(ctx.key, i)
			return nil
		}
		if s, ok := ctx.value.(string); ok {
			i, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return fmt.Errorf("parse int64 failed: %v", err)
			}
			ctx.element.SetInt(i)
			f.rec.leaf(ctx.key, s)
			return nil
		}
		return fmt.Errorf("value %v cannot be parsed as integer", ctx.value)
	case reflect.Float32:
		if i, ok := ctx.value.(float32); ok {
			ctx.element.SetFloat(float64(i))
			f.rec.leaf(ctx.key, i)
			return nil
		}
		if i, ok := ctx.value.(float64); ok {
			ctx.element.SetFloat(i)
			f.rec.leaf(ctx.key, i)
			return nil
		}
		return fmt.Errorf("expected floating number but got '%v'", ctx.value)
	case reflect.Float64:
		if i, ok := ctx.value.(float32); ok {
			ctx.element.SetFloat(float64(i))
			f.rec.leaf(ctx.key, i)
			return nil
		}
		if i, ok := ctx.value.(float64); ok {
			ctx.element.SetFloat(i)
			f.rec.leaf(ctx.key, i)
			return nil
		}
		return fmt.Errorf("expected floating number but got '%v'", ctx.value)
	case reflect.Interface:
		if ctx.value == "" {
			ctx.element.Set(reflect.ValueOf(true))
		} else {
			ctx.element.Set(reflect.ValueOf(ctx.value))
		}
		f.rec.leaf(ctx.key, ctx.element.Interface())
		return nil
	default:
		return fmt.Errorf("unsupported config type: %v", ctx.element.Kind())
	}
}

func ParsePath(key string) []string {
	var paths []string
	split := strings.FieldsFunc(key, func(r rune) bool {
		return r == '.' || r == '-'
	})

	for _, v := range split {
		if strings.HasSuffix(v, "]") {
			index := strings.Index(v, "[")
			paths = append(paths, v[:index], v[index:])
		} else {
			paths = append(paths, v)
		}
	}
	return paths
}

func (f *flagConfigBinder) setArray(ctx *bindContext) error {
	if len(ctx.paths) > 0 {
		index, err := f.parseArrayIndex(ctx.paths[0])
		if err != nil {
			return fmt.Errorf("parse array index failed: %v", err)
		}

		if index >= ctx.element.Cap() {
			n := index + 1
			nCap := 2 * n
			if nCap < 4 {
				nCap = 4
			}
			if ctx.element.IsNil() {
				s := reflect.MakeSlice(ctx.element.Type(), n, nCap)
				ctx.element.Set(s)
			} else {
				s := reflect.MakeSlice(ctx.element.Type(), n, nCap)
				reflect.Copy(s, ctx.element)
				ctx.element.Set(s)
			}
		}
		if index >= ctx.element.Len() {
			ctx.element.SetLen(index + 1)
		}

		return f.setValue(ctx.Next(ctx.element.Index(index), indexSegment(index)))
	}

	var values []string
	if arr, ok := ctx.value.([]string); ok {
		if arr == nil {
			return nil
		}
		values = arr
	} else if s, ok := ctx.value.(string); ok {
		values = []string{s}
	}

	if len(values) == 1 {
		values = splitArrayItems(values[0])
	}

	if len(values) == 0 {
		// an empty value does not clear the list of a lower source
		return nil
	}

	ctx.element.Set(reflect.MakeSlice(ctx.element.Type(), 0, len(values)))
	f.rec.list(ctx.key, true)
	for i, v := range values {
		ptr := reflect.New(ctx.element.Type().Elem())
		ctxItem := &bindContext{
			paths:   ctx.paths,
			element: ptr,
			value:   v,
			key:     appendKey(ctx.key, indexSegment(i)),
		}
		if err := f.setValue(ctxItem); err != nil {
			return err
		}
		ctx.element.Set(reflect.Append(ctx.element, ptr.Elem()))
	}

	return nil
}

func (f *flagConfigBinder) parseArrayIndex(path string) (int, error) {
	if strings.HasPrefix(path, "[") {
		s := strings.TrimPrefix(path, "[")
		s = strings.TrimSuffix(s, "]")
		return strconv.Atoi(s)

	}
	return strconv.Atoi(path)
}

func (f *flagConfigBinder) setMap(ctx *bindContext) error {
	var values []string
	if arr, ok := ctx.value.([]string); ok {
		values = arr
	} else if s, ok := ctx.value.(string); ok {
		if s == "" {
			return nil
		}
		values = []string{s}
	}

	m := ctx.element
	if m.IsNil() {
		m.Set(reflect.MakeMap(ctx.element.Type()))
	}

	var key reflect.Value
	if len(ctx.paths) >= 1 {
		key = reflect.ValueOf(ctx.paths[0])
	} else if len(ctx.paths) == 0 {
		if len(values) == 1 {
			kv := strings.Split(values[0], "=")
			if len(kv) != 2 {
				return fmt.Errorf("expected value with key value pair for map like key=value: %s", values[0])
			}
			key = reflect.ValueOf(kv[0])
			ctx.value = kv[1]
		}
	}

	if !key.IsValid() {
		return fmt.Errorf("expected key to set map value")
	}

	v := m.MapIndex(key)
	if !v.IsValid() {
		v = reflect.New(m.Type().Elem())
	} else {
		p := reflect.New(m.Type().Elem())
		p.Elem().Set(v)
		v = p
	}

	ctx.element = v

	if len(ctx.paths) >= 1 {
		v = ctx.element
		if err := f.setValue(ctx.Next(ctx.element, key.String())); err != nil {
			return err
		}
	} else {
		ctx.key = appendKey(ctx.key, key.String())
		if err := f.setValue(ctx); err != nil {
			return err
		}
	}

	m.SetMapIndex(key, v.Elem())

	return nil
}

func (f *flagConfigBinder) explode(v reflect.Value, name string, value []string, key []string) error {
	i := fieldIndexByTag(v.Type(), name, "explode")
	if i < 0 {
		return nil
	}
	field := v.Field(i)
	listKey := appendKey(key, segmentName(v.Type().Field(i)))
	f.rec.list(listKey, false)

	for _, val := range value {
		o := reflect.New(field.Type().Elem())
		err := f.convert(val, o.Elem(), appendKey(listKey, indexSegment(field.Len())))
		if err != nil {
			return err
		}
		field.Set(reflect.Append(field, o.Elem()))
	}

	return nil
}

func getFieldByTag(structValue reflect.Value, name, tag string) reflect.Value {
	if i := fieldIndexByTag(structValue.Type(), name, tag); i >= 0 {
		return structValue.Field(i)
	}
	return reflect.Value{}
}

// fieldIndexByTag returns the index of the field whose tag contains name, or -1.
func fieldIndexByTag(t reflect.Type, name, tag string) int {
	for i := 0; i < t.NumField(); i++ {
		for _, tagValue := range strings.Split(t.Field(i).Tag.Get(tag), ",") {
			if tagValue == name {
				return i
			}
		}
	}
	return -1
}

// FilePath returns the path of the file that a value of a flag or environment variable refers to, e.g. file:///path.
// The binder replaces such a value by the content of the file.
func FilePath(value string) (string, bool) {
	u, err := url.ParseRequestURI(value)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	path := u.Host + u.Path
	if len(u.Opaque) > 0 {
		path = u.Opaque
	}
	return path, true
}

// convert sets the target from the value. It records the value as it was given, even if a file: value is replaced by its content.
func (f *flagConfigBinder) convert(value any, target reflect.Value, key []string) error {
	kind := target.Type().Kind()
	raw := value

	if s, ok := value.(string); ok {
		if path, ok := FilePath(s); ok {
			b, err := fileReader.ReadFile(path)
			if err != nil {
				return err
			}
			// remove bom sequence if present
			if len(b) >= 4 && bytes.Equal(b[0:3], file.Bom) {
				b = b[3:]
			}
			s = string(b)
		}

		if kind == reflect.Struct {
			mark := f.rec.mark()
			err := f.convertJson(s, target, key)
			if err == nil {
				return nil
			}
			// the attempt may have set some values before it failed
			f.rec.rollback(mark)
		}

		if kind == reflect.Struct {
			if s == "" {
				return nil
			}
			err := useValueSetter(target, s)
			if err == nil {
				f.rec.leaf(key, raw)
				return nil
			}
			pairs := strings.Split(s, ",")
			for _, pair := range pairs {
				kv := strings.Split(pair, "=")
				if len(kv) != 2 {
					return fmt.Errorf("parse shorthand failed: %v", s)
				}
				err = f.setValue(&bindContext{paths: []string{kv[0]}, value: kv[1], element: target, key: key})
				if err != nil {
					return err
				}
			}
			return nil
		} else if kind == reflect.Slice {
			return f.setValue(&bindContext{paths: []string{}, element: target, value: []string{s}, key: key})
		} else if kind == reflect.String {
			v := reflect.ValueOf(s)
			t := target.Type()
			if v.Type().AssignableTo(t) {
				target.Set(v)
				f.rec.leaf(key, raw)
				return nil
			} else if v.Type().ConvertibleTo(t) {
				target.Set(v.Convert(t))
				f.rec.leaf(key, raw)
				return nil
			}
		}

		value = s
	}

	v := reflect.ValueOf(value)
	if v.Type().AssignableTo(target.Type()) {
		target.Set(v)
		f.rec.leaf(key, raw)
		return nil
	}

	return fmt.Errorf("not supported")
}

func (f *flagConfigBinder) convertJson(s string, v reflect.Value, key []string) error {
	m := map[string]interface{}{}
	err := json.Unmarshal([]byte(s), &m)
	if err != nil {
		return err
	}

	return f.setJson(v, m, key)
}

func splitArrayItems(s string) []string {
	quoted := false
	splitC := getSplitCharsForList(s)
	items := strings.FieldsFunc(s, func(r rune) bool {
		if r == '"' {
			quoted = !quoted
		}
		return !quoted && slices.Contains(splitC, r)
	})
	for i, item := range items {
		items[i] = strings.Trim(item, "\"")
	}
	return items
}

func (f *flagConfigBinder) setJson(element reflect.Value, i interface{}, key []string) error {
	switch o := i.(type) {
	case float64:
		// currently, config uses only int64 as number
		i = int64(o)
		element.Set(reflect.ValueOf(i))
		f.rec.leaf(key, i)
	case int64, string, bool:
		v := reflect.ValueOf(i)
		t := element.Type()
		if v.Type().AssignableTo(t) {
			element.Set(v)
			f.rec.leaf(key, i)
			return nil
		} else if v.Type().ConvertibleTo(t) {
			element.Set(v.Convert(t))
			f.rec.leaf(key, i)
			return nil
		}
		if err := useValueSetter(element, v.Interface()); err != nil {
			return err
		}
		f.rec.leaf(key, i)
		return nil
	case []interface{}:
		// reset array
		element.Set(reflect.MakeSlice(element.Type(), 0, len(o)))
		f.rec.list(key, true)
		for n, item := range o {
			ptr := reflect.New(element.Type().Elem())
			err := f.setJson(ptr.Elem(), item, appendKey(key, indexSegment(n)))
			if err != nil {
				return err
			}
			element.Set(reflect.Append(element, ptr.Elem()))
		}
	case map[string]interface{}:
		for k, v := range o {
			if element.Kind() == reflect.Ptr {
				if element.IsNil() {
					// allocate a new struct of the pointer's element type
					element.Set(reflect.New(element.Type().Elem()))
				}
				element = element.Elem()
			}
			sf, found := element.Type().FieldByNameFunc(func(f string) bool { return strings.ToLower(f) == strings.ToLower(k) })
			if found {
				err := f.setJson(element.FieldByIndex(sf.Index), v, appendKey(key, segmentName(sf)))
				if err != nil {
					return err
				}
			} else {
				i := fieldIndexByTag(element.Type(), k, "explode")
				if i < 0 {
					return nil
				}
				field := element.Field(i)
				listKey := appendKey(key, segmentName(element.Type().Field(i)))
				f.rec.list(listKey, false)
				ptr := reflect.New(field.Type().Elem())
				err := f.setJson(ptr.Elem(), v, appendKey(listKey, indexSegment(field.Len())))
				if err != nil {
					return err
				}
				field.Set(reflect.Append(field, ptr.Elem()))
			}
		}
	}

	return nil
}

func (c *bindContext) setFieldFromStruct() error {
	index, consumed, ok := matchField(c.element.Type(), c.paths)
	if !ok {
		return fmt.Errorf("no configuration found")
	}
	c.key = appendKey(c.key, segmentName(c.element.Type().FieldByIndex(index)))
	c.element = c.element.FieldByIndex(index)
	c.paths = c.paths[consumed:]
	return nil
}

// matchField finds the field of struct type t addressed by the beginning of paths and returns its
// index path and the number of path segments it consumed. A field matches by its name
// (case-insensitive) or, joined by "-" over several segments, by its flag, name or aliases tag.
// The binder and the CLI documentation both use it, so the documented config file key is the one the binder reads.
func matchField(t reflect.Type, paths []string) (index []int, consumed int, ok bool) {
	name := strings.ToLower(paths[0])
	if f, found := t.FieldByNameFunc(func(f string) bool { return strings.ToLower(f) == name }); found {
		return f.Index, 1, true
	}

	for i := 0; i < t.NumField(); i++ {
		names := fieldFlagNames(t.Field(i))
		joined := ""
		for j := range paths {
			if len(joined) > 0 {
				joined += "-"
			}
			joined += paths[j]
			if slices.Contains(names, joined) {
				return []int{i}, j + 1, true
			}
		}
	}
	return nil, 0, false
}

// fieldFlagNames returns the flag names of a field from its flag, name or aliases tag, in this priority.
func fieldFlagNames(f reflect.StructField) []string {
	if tag := f.Tag.Get("flag"); tag != "" {
		return []string{tag}
	}
	if tag := f.Tag.Get("name"); tag != "" {
		return []string{tag}
	}
	if tag := f.Tag.Get("aliases"); tag != "" {
		return strings.Split(tag, ",")
	}
	return nil
}

// Next continues with the element at the next segment of the path. segment is its name in the config file.
func (c *bindContext) Next(element reflect.Value, segment string) *bindContext {
	c.paths = c.paths[1:]
	c.element = element
	c.key = appendKey(c.key, segment)
	return c
}

func getSplitCharsForList(s string) []rune {
	s = strings.Trim(s, "")
	if strings.Contains(s, ",") && strings.Contains(s, " ") || isJsonValue(s) {
		return []rune{' '}
	}
	return []rune{' ', ','}
}

func isJsonValue(s string) bool {
	return (strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")) ||
		(strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}"))
}

func useValueSetter(element reflect.Value, v any) error {
	var target any
	if element.CanAddr() {
		target = element.Addr().Interface()
	} else {
		target = element.Interface()
	}
	vs, ok := target.(ValueSetter)
	if ok {
		return vs.Set(v)
	}
	return fmt.Errorf("value %v can not be set", v)
}
