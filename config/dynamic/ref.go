package dynamic

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

type Reference[T any] struct {
	Ref        string `yaml:"$ref,omitempty" json:"$ref,omitempty"`
	DynamicRef string `yaml:"$dynamicRef,omitempty" json:"$dynamicRef,omitempty"`

	Summary     string `yaml:"summary,omitempty" json:"summary,omitempty"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`

	origin *Config
}

func (r *Reference[T]) UnmarshalYaml(node *yaml.Node, val interface{}) error {
	err := node.Decode(r)
	if err == nil && len(r.Ref) > 0 {
		return nil
	}

	return node.Decode(val)
}

func (r *Reference[T]) UnmarshalJson(b []byte, val interface{}) error {
	var m map[string]string
	_ = json.Unmarshal(b, &m)
	if _, ok := m["$ref"]; ok {
		return UnmarshalJSON(b, r)
	}

	err := UnmarshalJSON(b, val)
	return err
}

func (r *Reference[T]) Parse(config *Config, _ Reader) error {
	if r.Ref == "" || r.origin != nil {
		return nil
	}
	r.origin = config
	return nil
}

func (r *Reference[T]) HasRef() bool {
	return r.Ref != "" || r.DynamicRef != ""
}

func (r *Reference[T]) IsLocalRef() bool {
	return strings.HasPrefix(r.Ref, "#")
}

// pendingKey identifies the reference of a value that holds one, see Resolving.isIncomplete.
func (r *Reference[T]) pendingKey() any {
	return r
}

// Pending tells whether a reference has not been applied to the value that holds it yet, see
// Reference.ResolveAndApply.
type Pending func(ref any) bool

// ResolveAndApply resolves the reference and calls apply with its target. The reference is pending until
// apply has returned: a copy of the value that holds it is as empty as the value is now, so apply has to
// share a pending value instead of copying it, also the one that holds the reference itself.
//
// A target that has nothing to apply yet is applied later: one that is still being parsed, because the reference
// leads back to it, and one that is pending itself, e.g. a name for a schema in a circle. apply is called when
// the references of the load are complete, see Resolving.Complete. Until then every reference that refers to
// the target is pending too, so nothing copies a value that is not complete.
func (r *Reference[T]) ResolveAndApply(config *Config, reader Reader, apply func(target T, pending Pending)) (T, error) {
	// if this is the first reference, it ends the state of the references after it has applied its target
	res, release := config.resolvingRefs()
	defer release()

	// What a $dynamicRef leads to depends on the schema that uses it, so it is applied at once and never shared:
	// the schema that is applied later copies it with what it has at that time. That gives every use its own copy
	// if the $dynamicRef is a property of the target. Below items, allOf and the like the value is shared by all
	// uses, and keeps what the last use applied.
	if r.Ref == "" && r.DynamicRef != "" {
		target, err := r.Resolve(config, reader)
		if err == nil {
			apply(target, res.isPending)
		}
		return target, err
	}

	res.addPending(r)
	target, err := r.Resolve(config, reader)
	if err != nil {
		res.removePending(r)
		return target, err
	}
	if res.isIncomplete(target) {
		res.addOpen(func() bool { return !res.isIncomplete(target) }, func() {
			apply(target, res.isPending)
			res.removePending(r)
		})
		return target, nil
	}
	apply(target, res.isPending)
	res.removePending(r)
	return target, nil
}

func (r *Reference[T]) Resolve(config *Config, reader Reader) (T, error) {
	var err error
	var result T

	if err := r.Parse(config, reader); err != nil {
		return result, err
	}

	if r.Ref != "" {
		ref := r.Ref
		if !r.IsLocalRef() {
			u, err := resolveUrl(r.Ref, r.origin)
			if err != nil {
				return result, fmt.Errorf("resolve reference '%s' failed: %v", r.Ref, err)
			}
			ref = u.String()
		}

		result, err = resolve[T](ref, config, reader)
		return result, err
	}

	result, err = ResolveDynamic[T](r.DynamicRef, config, reader)
	return result, err
}

func RefName(ref string) string {
	if strings.HasPrefix(ref, "#/") {
		parts := strings.Split(ref, "/")
		return parts[len(parts)-1]
	}

	u, err := url.Parse(ref)
	if err != nil {
		return sanitize(ref)
	}

	file := strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
	if u.Path == "" || u.Path == "/" {
		file = ""
	}

	if u.Host != "" {
		if file != "" {
			file = u.Host + "_" + file
		} else {
			file = u.Host
		}
	}

	var pointer string
	if u.Fragment != "" {
		segs := strings.Split(strings.Trim(u.Fragment, "/"), "/")
		last := segs[len(segs)-1]
		last = strings.ReplaceAll(last, "~1", "/")
		last = strings.ReplaceAll(last, "~0", "~")
		pointer = last
	}

	switch {
	case file != "" && pointer != "":
		return sanitize(file + "_" + pointer)
	case pointer != "":
		return sanitize(pointer)
	default:
		return sanitize(file)
	}
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	name := b.String()
	if name == "" {
		return "_"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "_" + name // avoid a leading digit
	}
	return name
}
