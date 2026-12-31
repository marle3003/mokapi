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

	result, node, err := find[T](fragment, target, config)
	if err != nil {
		return result, wrapResolveError(ref, err)
	}
	if node != nil {
		return resolveContent[T](ref, fragment, node, config, target, reader)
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
	res.countReferenceTo(target.file())
	key := resolutionKey{file: target.file(), fragment: fragment, typ: reflect.TypeFor[T]()}
	if prior, found, err := resolvedInLoad[T](res, key, ref); found {
		return prior, err
	}

	plan := res.planFor(target, fragment)
	view := config
	// original is the value in the copy, the version remembers it
	var original any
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
		result, p, view, original = completed.value, any(completed.value).(Parser), copiedView, completed.node
	case parseInPlace:
		if !isLocal {
			view = target.viewOf(copyData(target.Data()), target.content(), res)
		}
	}
	if view != config {
		// set parent scope hierarchy, references found in this context belong to the referenced file
		view.Scope().SetParent(*config.Scope())
	}

	var version *resolvedValues
	if plan.access == completeShared || plan.access == completeOnCopy {
		version = plan.version
	}
	err = res.complete(key, result, version, valueKey{pointer: fragment}, original, func() error { return p.Parse(view, reader) })
	return result, wrapResolveError(ref, err)
}

// resolvedInLoad returns the value of key if this load has resolved it already. A value that is still being
// parsed is a circle, a reference to it gets the value as it is.
func resolvedInLoad[T any](res *Resolving, key resolutionKey, ref string) (value T, found bool, err error) {
	prior, found := res.resolutions[key]
	if !found {
		return value, false, nil
	}
	res.referTo(prior)
	if !prior.finished {
		return valueAs[T](prior.value), true, nil
	}
	return valueAs[T](prior.value), true, wrapResolveError(ref, prior.err)
}

// find returns what fragment leads to in target. It is a node if it has to be decoded from the content of the
// file, because the type of its data doesn't know the name or holds something else there. referrer is the file
// that has the reference.
func find[T any](fragment string, target, referrer *Config) (result T, node contentNode, err error) {
	text := target.content()
	if text == nil {
		result, err = resolveFragment[T](fragment, target, false)
		return result, nil, err
	}

	names := pointerTokens(fragment)
	if len(names) == 0 || partOfStructure(reflect.TypeOf(target.Data()), names) {
		result, err = resolveFragment[T](fragment, target, false)
		isAnchor := len(names) == 0 && fragment != ""
		if err == nil || isAnchor || isOtherKind(fragment, target, referrer) {
			return result, nil, err
		}
	}

	node, nodeErr := text.at(fragment)
	if nodeErr != nil {
		// a name that the data knows is reported as it does
		if err == nil {
			err = nodeErr
		}
		return result, nil, err
	}
	return result, node, nil
}

// isOtherKind reports whether the file has the structure of the referrer and the pointer leads to a value of
// another kind in it, e.g. to a schema instead of a parameter. That is a mistake of the reference.
func isOtherKind(pointer string, target, referrer *Config) bool {
	if reflect.TypeOf(target.Data()) != reflect.TypeOf(referrer.Data()) {
		return false
	}
	_, err := resolvePath(pointer, target.Data())
	return err == nil
}

// resolveContent decodes the node that a reference leads to into the type the reference needs and parses it.
// The value is an object of its own, so published data is never written.
func resolveContent[T any](ref, fragment string, node contentNode, config, target *Config, reader Reader) (T, error) {
	res, release := config.resolvingRefs()
	defer release()
	file := target.file()
	res.countReferenceTo(file)
	key := resolutionKey{file: file, fragment: fragment, typ: reflect.TypeFor[T](), decoded: true}
	if prior, found, err := resolvedInLoad[T](res, key, ref); found {
		return prior, err
	}

	vk := valueKey{pointer: fragment, decoded: key.typ}
	plan := res.planForDecoded(target, vk)
	if plan.access == readCompleted {
		return valueAs[T](plan.completed.node), wrapResolveError(ref, plan.completed.err)
	}
	result, err := decodeNode[T](target.content(), node)
	if err != nil {
		return result, wrapResolveError(ref, err)
	}
	p, ok := any(result).(Parser)
	if !ok {
		return result, nil
	}

	// a scope of its own: the same text decoded twice has its anchors twice
	view := decodingView(res, target, plan)
	view.Scope().SetParent(*config.Scope())
	err = res.complete(key, result, plan.version, vk, result, func() error { return p.Parse(view, reader) })
	return result, wrapResolveError(ref, err)
}

// decodingView returns the view that a decoded value is parsed on. A reference of the value to the typed part of
// the file must not write published data, so a load that completes privately parses on a copy of the file that
// only it has, as valueInCopy does. A file that can't be copied is read, which never writes.
func decodingView(res *Resolving, target *Config, plan plan) *Config {
	base, private := target, false
	if plan.access == completePrivately {
		if target.private {
			private = true
		} else if version := target.resolvedValues(); version != nil {
			if root := res.privateCopy(target.file(), version, false); root != nil {
				base, private = root, true
			}
		}
	}
	view := base.viewOf(copyData(base.Data()), base.content(), res)
	view.private, view.decoding = private, true
	return view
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
	view := root.viewOf(copyData(root.Data()), root.content(), res)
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
	cursor := v
	var err error
	for _, t := range pointerTokens(path) {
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

// pointerTokens returns the names of a JSON pointer.
func pointerTokens(pointer string) []string {
	tokens := strings.Split(pointer, "/")[1:]
	for i, t := range tokens {
		tokens[i] = strings.ReplaceAll(strings.ReplaceAll(t, "~1", "/"), "~0", "~")
	}
	return tokens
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
	if text := cfg.content(); id == "" && text != nil {
		id = text.id()
	}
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

	sub, err := reader.Read(removeFragment(u), typeHint[T](u.Fragment, config.Data()))
	// a file with an error is a reference too, fixing it has to reload config
	if sub != nil {
		AddRef(config, sub)
	}
	return u.Fragment, sub, err
}

// typeHint returns the type to read a file with. A pointer into the structure of the referring file, e.g.
// #/components/schemas/Pet, needs its type. A pointer to any other name leads to something of the type of
// the reference, which is decoded from the text, so the file has no type, see untyped.
func typeHint[T any](fragment string, referrer any) any {
	t := reflect.TypeOf(referrer)
	if !strings.Contains(fragment, "/") || t == nil || t.Kind() != reflect.Pointer {
		var whole T
		return whole
	}
	// only a JSON pointer has names, as before any other fragment with a slash is read with the type of the referrer
	if strings.HasPrefix(fragment, "/") && !partOfStructure(t, pointerTokens(fragment)) {
		return &untyped{}
	}
	return reflect.New(t.Elem()).Interface()
}

// partOfStructure reports whether a JSON pointer leads into the structure of the type, like
// #/components/schemas/Pet. A pointer to one name, e.g. #/info, is a value like the ones of any other name: its
// file has no structure of its own, and the name that the type knows is only a name in it.
func partOfStructure(t reflect.Type, names []string) bool {
	return len(names) > 1 && holds(t, names[0])
}

// holds reports whether the type has a member with the name that can hold the target of a reference: a value with
// members of its own, or a map.
func holds(t reflect.Type, name string) bool {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return false
	}
	switch t.Kind() {
	case reflect.Map:
		return true
	case reflect.Struct:
	default:
		return false
	}
	// a wrapper of a value that can be a reference
	if f, ok := t.FieldByName("Value"); ok {
		return holds(f.Type, name)
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if tag != name && (tag != "" || !strings.EqualFold(f.Name, name)) {
			continue
		}
		kind := f.Type
		for kind.Kind() == reflect.Pointer {
			kind = kind.Elem()
		}
		return kind.Kind() == reflect.Struct || kind.Kind() == reflect.Map
	}
	return false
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
