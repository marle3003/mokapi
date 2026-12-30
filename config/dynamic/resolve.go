package dynamic

import (
	"fmt"
	"mokapi/sortedmap"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"

	log "github.com/sirupsen/logrus"
)

type PathResolver interface {
	Resolve(token string) (interface{}, error)
}

type Converter interface {
	ConvertTo(i any) (any, error)
}

func resolve[T any](ref string, config *Config, reader Reader) (T, error) {
	var err error
	var result T

	var fragment string
	isLocal := true
	// target is the config that holds the referenced value
	target := config
	if len(ref) > 0 && !strings.HasPrefix(ref, "#") {
		fragment, target, err = resolveResource[T](ref, config, reader)
		if err != nil {
			return result, fmt.Errorf("resolve reference '%v' failed: %w", ref, err)
		}
		isLocal = false
	} else if len(ref) > 0 {
		fragment = ref[1:]
	}

	result, err = resolveFragment[T](fragment, target, false)

	if err != nil {
		return result, fmt.Errorf("resolve reference '%v' failed: %w", ref, err)
	}

	// Parse the referenced schema again in the current context.
	// This ensures nested $ref and $dynamicRef are resolved relative
	// to the correct dynamic scope.
	v := reflect.ValueOf(result)
	p, ok := v.Interface().(Parser)
	if !ok {
		return result, nil
	}

	res, release := config.resolvingRefs()
	defer release()
	if res.inLoad(target.file()) {
		res.loadReferences++
	}
	key := resolutionKey{file: target.file(), fragment: fragment, typ: reflect.TypeFor[T]()}
	if prior, found := res.resolutions[key]; found {
		res.referTo(prior)
		if !prior.finished {
			// a circle, the value is still being parsed
			return valueAs[T](prior.value), nil
		}
		return valueAs[T](prior.value), wrapResolveError(ref, prior.err)
	}

	plan := res.planFor(target, fragment)
	view := config
	// node is the value in the copy, the version remembers it
	var node any
	switch plan.access {
	case readPublished:
		return result, nil
	case readCompleted:
		completed, err := valueAt[T](plan.completed.node, plan.rest)
		if err != nil {
			return result, nil
		}
		return completed, wrapResolveError(ref, plan.completed.err)
	case completeShared, completeOnCopy, completePrivately:
		completed, copiedView, ok := valueInCopy[T](res, plan, target.file(), fragment)
		if !ok {
			// nothing is parsed, the published data is the best there is and mustn't be written
			return result, nil
		}
		result, p, view, node = completed.value, any(completed.value).(Parser), copiedView, completed.node
	case parseInPlace:
		if !isLocal {
			view = target.viewOf(copyData(target.Data()), res)
		}
	}
	if view != config {
		// set parent scope hierarchy, references found in this context belong to the referenced file
		view.Scope().SetParent(*config.Scope())
	}

	shared := plan.access == completeShared || plan.access == completeOnCopy
	started := res.enter(key, result)
	err = p.Parse(view, reader)
	var remembered *dependent
	if shared {
		remembered = &dependent{version: plan.version, fragment: fragment}
	}
	private := res.leave(key, err, started, remembered)
	if shared {
		plan.version.record(fragment, node, err, private)
	}
	return result, wrapResolveError(ref, err)
}

// copiedValue is a value in a copy of a file, as the type of the reference and as the node of the file.
type copiedValue[T any] struct {
	value T
	node  any
}

// valueInCopy returns the value at fragment in the copy that the plan completes it in, with a view of
// the copy to parse it on. It reports false if there is no copy.
func valueInCopy[T any](res *Resolving, p plan, file *Config, fragment string) (copiedValue[T], *Config, bool) {
	root := res.copyFor(p, file)
	if root == nil {
		return copiedValue[T]{}, nil, false
	}
	node, err := resolvePath(fragment, root.Data())
	if err != nil {
		return copiedValue[T]{}, nil, false
	}
	value, err := convertTo[T](node)
	if err != nil {
		return copiedValue[T]{}, nil, false
	}
	view := root.viewOf(copyData(root.Data()), res)
	view.private = p.access != completeShared
	return copiedValue[T]{value: value, node: node}, view, true
}

// valueAt returns the value that the pointer leads to below a completed node.
func valueAt[T any](node any, rest string) (T, error) {
	below, err := resolvePath(rest, node)
	if err != nil {
		return *new(T), err
	}
	return convertTo[T](below)
}

func wrapResolveError(ref string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("resolve reference '%v' failed: %w", ref, err)
}

func valueAs[T any](v any) T {
	t, _ := v.(T)
	return t
}

func ResolveDynamic[T any](ref string, config *Config, reader Reader) (T, error) {
	var err error
	var result T
	res, release := config.resolvingRefs()
	defer release()
	res.dynamicRefs++

	fragment := ref[1:]
	if !strings.HasPrefix(ref, "#") {
		fragment, config, err = resolveResource[T](ref, config, reader)
		if err != nil {
			return result, fmt.Errorf("resolve reference '%v' failed: %w", ref, err)
		}
	}

	result, err = resolveFragment[T](fragment, config, true)

	if err != nil {
		return result, fmt.Errorf("resolve reference '%v' failed: %w", ref, err)
	}
	return result, nil
}

func resolveFragment[T any](fragment string, config *Config, dynamic bool) (result T, err error) {
	val := config.Data()
	if fragment == "" {
		// resolve to current (root) element
	} else if strings.HasPrefix(fragment, "/") {
		val, err = resolvePath(fragment, config.Data())
	} else if dynamic {
		val, err = config.Scope().GetDynamic(fragment)
	} else {
		val, err = config.Scope().GetLexical(fragment)
	}
	if err != nil {
		return
	}

	result, err = convertTo[T](val)
	return
}

func convertTo[T any](val any) (T, error) {
	if val == nil {
		return *new(T), fmt.Errorf("value is null")
	}

	if p, ok := val.(PathResolver); ok {
		var err error
		val, err = p.Resolve("")
		if err != nil {
			return *new(T), err
		}
	}

	val = convert[T](val)

	// types are identical
	if v, ok := val.(T); ok {
		return v, nil
	}

	valType := reflect.TypeOf(val)
	targetType := reflect.TypeOf((*T)(nil)).Elem()

	// val is pointer but T not
	if valType != nil && valType.Kind() == reflect.Ptr && valType.Elem() == targetType {
		v := reflect.ValueOf(val)
		if !v.IsNil() {
			return v.Elem().Interface().(T), nil
		}
	}

	// T is pointer but val not
	if valType != nil && reflect.PointerTo(valType) == targetType {
		vp := reflect.New(valType)
		vp.Elem().Set(reflect.ValueOf(val))
		return vp.Interface().(T), nil
	}

	var result T
	return result, fmt.Errorf("expected type %T, got %T", result, val)
}

func get(token string, node interface{}) (interface{}, error) {
	if len(token) == 0 {
		return node, nil
	}

	if m, ok := node.(*sortedmap.LinkedHashMap[string, interface{}]); ok {
		if mv, ok := m.Get(token); ok {
			return mv, nil
		}
	}

	rValue := reflect.Indirect(reflect.ValueOf(node))
	switch rValue.Kind() {
	case reflect.Struct:
		// if node is a "ref wrapper" like SchemaRef
		if f := rValue.FieldByName("Value"); f.IsValid() {
			return get(token, f.Interface())
		}
		if f := caseInsensitiveFieldByName(rValue, token); f.IsValid() {
			return f.Interface(), nil
		}
		for i := 0; i < rValue.NumField(); i++ {
			f := rValue.Field(i)
			if !f.CanInterface() {
				continue
			}

			json := rValue.Type().Field(i).Tag.Get("json")
			if strings.Split(json, ",")[0] == token {
				return f.Interface(), nil
			}
		}

	case reflect.Map:
		mv := rValue.MapIndex(reflect.ValueOf(token))
		if mv.IsValid() {
			return mv.Interface(), nil
		}
	default:
		break
	}

	return nil, fmt.Errorf("path element '%v' not found", token)
}

func caseInsensitiveFieldByName(v reflect.Value, name string) reflect.Value {
	name = strings.ToLower(name)
	return v.FieldByNameFunc(func(n string) bool { return strings.ToLower(n) == name })
}

func removeFragment(u *url.URL) *url.URL {
	c := new(url.URL)
	// shallow copy
	*c = *u
	c.Fragment = ""
	return c
}

func resolvePath(path string, v interface{}) (interface{}, error) {
	tokens := strings.Split(path, "/")
	cursor := v
	var err error
	for _, t := range tokens[1:] {
		t = strings.ReplaceAll(t, "~1", "/")
		t = strings.ReplaceAll(t, "~0", "~")
		if r, ok := cursor.(PathResolver); ok {
			cursor, err = r.Resolve(t)
			if err != nil {
				return nil, err
			}
			continue
		}

		cursor, err = get(t, cursor)
		if err != nil {
			return nil, err
		}
	}

	return cursor, nil
}

func resolveUrl(ref string, cfg *Config) (*url.URL, error) {
	u, err := url.Parse(ref)
	if err != nil {
		return nil, err
	}

	if u.IsAbs() {
		return u, nil
	}

	id := getId(cfg.Data())
	if id != "" {
		var uId *url.URL
		uId, err = url.Parse(id)
		if err != nil {
			return nil, fmt.Errorf("parse URL from $id failed: %w", err)
		}
		if uId.IsAbs() {
			return uId.Parse(ref)
		}
	}

	info := cfg.Info.Kernel()
	if info.Url == nil {
		return u, nil
	}

	if len(info.Url.Opaque) > 0 {
		p := filepath.Join(filepath.Dir(info.Url.Opaque), u.Path)
		p = fmt.Sprintf("file:%v", p)
		if len(u.Fragment) > 0 {
			p = fmt.Sprintf("%v#%v", p, u.Fragment)
		}
		return url.Parse(p)
	}

	refURL := info.Url.ResolveReference(u)
	if u.Fragment != "" {
		refURL.Fragment = u.Fragment
	}
	return refURL, nil
}

func getId(v interface{}) string {
	if v == nil {
		return ""
	}

	val := reflect.Indirect(reflect.ValueOf(v))
	switch val.Kind() {
	case reflect.Struct:
		for i := 0; i < val.NumField(); i++ {
			f := val.Field(i)
			json := val.Type().Field(i).Tag.Get("json")
			if strings.Split(json, ",")[0] == "$id" {
				return f.Interface().(string)
			}
		}
	case reflect.Map:
		if a := val.MapIndex(reflect.ValueOf("$id")); a.IsValid() {
			return a.Interface().(string)
		}
	default:
		log.Warnf("resolve $id failed: type %v not supported", val.Kind())
	}

	return ""
}

func resolveResource[T any](ref string, config *Config, reader Reader) (string, *Config, error) {
	u, err := resolveUrl(ref, config)
	if err != nil {
		return "", nil, err
	}

	var data interface{}
	if len(u.Fragment) > 0 && strings.Contains(u.Fragment, "/") && config.Data() != nil {
		val := reflect.ValueOf(config.Data()).Elem()
		data = reflect.New(val.Type()).Interface()
	} else {
		var result T
		data = result
	}

	sub, err := reader.Read(removeFragment(u), data)
	// a file with an error is a reference too, fixing it has to reload config
	if sub != nil {
		AddRef(config, sub)
	}
	return u.Fragment, sub, err
}

func copyData(input interface{}) interface{} {
	val := reflect.ValueOf(input)

	if val.Kind() != reflect.Ptr {
		// Not a pointer — return the original or handle differently
		return input
	}

	// Create a new object of the same type
	c := reflect.New(val.Elem().Type())

	// Set the value of the new object to the original
	c.Elem().Set(val.Elem())

	return c.Interface()
}

func convert[T any](val any) any {
	var target T

	if c, ok := val.(Converter); ok {
		result, err := c.ConvertTo(target)
		if err == nil {
			return result
		}
	}

	return val
}
