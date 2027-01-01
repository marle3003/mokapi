package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"mokapi/config/dynamic"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/encoding"
	"mokapi/schema/json/parser"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"gopkg.in/yaml.v3"
)

var defaultContentType = media.ParseContentType("application/octet-stream")

type RequestBodies map[string]*RequestBodyRef

type RequestBodyRef struct {
	dynamic.Reference[*RequestBodyRef]
	Value *RequestBody
}

type RequestBody struct {
	// A brief description of the request body. This could contain
	// examples of use. CommonMark syntax MAY be used for rich text representation.
	Description string `yaml:"description,omitempty" json:"description,omitempty"`

	// The content of the request body. The key is a media type or media type range
	// and the value describes it. For requests that match multiple keys, only the
	// most specific key is applicable. e.g. text/plain overrides text/*
	Content Content `yaml:"content,omitempty" json:"content,omitempty"`

	// Determines if the request body is required in the request. Defaults to false.
	Required *bool `yaml:"required,omitempty" json:"required,omitempty"`
}

type Body struct {
	Value any
	Raw   string
}

func (r *RequestBodyRef) UnmarshalJSON(b []byte) error {
	return r.Reference.UnmarshalJson(b, &r.Value)
}

func (r *RequestBodyRef) MarshalJSON() ([]byte, error) {
	if r.Value != nil {
		return json.Marshal(r.Value)
	}
	return json.Marshal(r.Reference)
}

func (r *RequestBodyRef) UnmarshalYAML(node *yaml.Node) error {
	return r.Reference.UnmarshalYaml(node, &r.Value)
}

func (r *RequestBodyRef) MarshalYAML() (any, error) {
	if r.Value != nil {
		return r.Value, nil
	}
	return r.Reference, nil
}

// BodyFromRequest reads and parses the request body. A request without data has no body:
// it is an error if the operation requires one, otherwise the body is empty and not parsed,
// whatever the Content-Type says.
func BodyFromRequest(r *http.Request, op *Operation) (*Body, error) {
	contentType := media.ParseContentType(r.Header.Get("content-type"))
	_, mt := getMedia(contentType, op.RequestBody.Value)

	data, err := ReadAllBody(r)
	if err != nil {
		if mt == nil {
			// the operation doesn't define this Content-Type, so the message doesn't name it
			return nil, describeBodyError(media.Empty, err)
		}
		return nil, describeBodyError(contentType, err)
	}
	if len(data) == 0 {
		if op.RequestBody.Value.IsRequired() {
			return nil, fmt.Errorf("request body is required")
		}
		return &Body{}, nil
	}

	if !contentType.IsEmpty() && mt == nil {
		return noMatch(data, contentType, op)
	}

	var b *Body
	if contentType.IsEmpty() {
		b, err = parseBodyDetectContentType(data, op.RequestBody.Value.Content, false)
	} else {
		b, err = readBody(r, data, contentType, mt)
	}
	return b, describeBodyError(contentType, err)
}

func describeBodyError(contentType media.ContentType, err error) error {
	switch {
	case err == nil:
		return nil
	case contentType.IsEmpty():
		return fmt.Errorf("read request body failed: %w", err)
	default:
		return fmt.Errorf("read request body '%v' failed: %w", contentType, err)
	}
}

func noMatch(data []byte, contentType media.ContentType, op *Operation) (*Body, error) {
	supported := slices.Collect(maps.Keys(op.RequestBody.Value.Content))
	err := fmt.Errorf("Unsupported Content-Type: %s\nThis operation only accepts: %s\nPlease set the Content-Type header to one of the supported types.", contentType.String(), strings.Join(supported, ", "))
	return &Body{Raw: BytesToString(data)}, err
}

func ReadAllBody(r *http.Request) ([]byte, error) {
	if r.ContentLength > 0 {
		buf := bytes.NewBuffer(make([]byte, 0, r.ContentLength))
		_, err := buf.ReadFrom(r.Body)
		return buf.Bytes(), err
	}
	return io.ReadAll(r.Body)
}

// parseBodyDetectContentType is used if a message has no Content-Type. It takes the first media
// type of content that parses the data.
func parseBodyDetectContentType(data []byte, content Content, partial bool) (*Body, error) {
	for _, mt := range content {
		if b, err := parseBody(data, mt.ContentType, mt, partial); err == nil {
			return b, err
		}
	}

	return &Body{Raw: BytesToString(data)}, fmt.Errorf("no matching content type defined")
}

func readBody(r *http.Request, data []byte, contentType media.ContentType, mt *MediaType) (*Body, error) {
	b, err := parseBody(data, contentType, mt, false)
	if err != nil {
		prefix := data
		if len(prefix) > 256 {
			prefix = prefix[:256]
		}
		requestFromProxy := strings.HasPrefix(string(prefix), fmt.Sprintf("%s http", r.Method))
		if requestFromProxy && contentType.Type == "multipart" {
			return b, fmt.Errorf(
				"%w (request body looks like an embedded HTTP request; multipart requests through HTTP proxies are not supported. "+
					"Disable the proxy or configure NO_PROXY)",
				err,
			)
		}
		return b, err
	}
	return b, nil
}

func parseBody(body []byte, contentType media.ContentType, mt *MediaType, partial bool) (*Body, error) {
	v, err := mt.parseData(body, contentType, partial)
	return &Body{Value: v, Raw: BytesToString(body)}, err
}

func getMedia(contentType media.ContentType, body *RequestBody) (media.ContentType, *MediaType) {
	best := media.Empty
	var bestMediaType *MediaType
	for _, mt := range body.Content {
		if contentType.Match(mt.ContentType) {
			// text/plain > */* and text/*
			if best.IsPrecise() && (mt.ContentType.IsAny() || mt.ContentType.IsRange()) && isDefaultContentType(best) {
				continue
			}

			// text/* > */*
			if best.IsRange() && mt.ContentType.IsAny() {
				continue
			}

			if !best.IsEmpty() && len(best.Parameters) > len(mt.ContentType.Parameters) {
				continue
			}

			best = mt.ContentType
			bestMediaType = mt
		} else if best.IsEmpty() && mt.ContentType.Match(defaultContentType) {
			best = defaultContentType
			bestMediaType = mt
		}
	}

	return best, bestMediaType
}

func (r RequestBodies) parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}

	for name, body := range r {
		if err := body.Parse(config, reader); err != nil {
			return fmt.Errorf("parse request body '%v' failed: %w", name, err)
		}
	}

	return nil
}

func (r *RequestBodyRef) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}

	if len(r.Ref) > 0 {
		resolved, err := r.Resolve(config, reader)
		if err != nil {
			return err
		}
		r.Value = resolved.Value
		return nil
	}

	return r.Value.Content.Parse(config, reader)
}

func (r RequestBodies) patch(patch RequestBodies) {
	for k, p := range patch {
		if p == nil || p.Value == nil {
			continue
		}
		if v, ok := r[k]; ok && v != nil {
			v.patch(p)
		} else {
			r[k] = p.clone()
		}
	}
}

func (r *RequestBodyRef) patch(patch *RequestBodyRef) {
	if patch == nil || patch.Value == nil {
		return
	}
	if r.Value == nil {
		r.Value = patch.Value.clone()
	} else {
		r.Value.patch(patch.Value)
	}
}

func (r *RequestBody) IsRequired() bool {
	return r.Required != nil && *r.Required
}

func (r *RequestBody) patch(patch *RequestBody) {
	if len(patch.Description) > 0 {
		r.Description = patch.Description
	}
	if patch.Required != nil {
		r.Required = clonePointer(patch.Required)
	}

	if len(r.Content) == 0 {
		r.Content = patch.Content.clone()
		return
	}

	r.Content.patch(patch.Content)
}

func (r RequestBodies) clone() RequestBodies {
	return cloneMap(r, (*RequestBodyRef).clone)
}

func (r *RequestBodyRef) clone() *RequestBodyRef {
	if r == nil {
		return nil
	}
	return &RequestBodyRef{Reference: r.Reference, Value: r.Value.clone()}
}

func (r *RequestBody) clone() *RequestBody {
	if r == nil {
		return nil
	}
	c := *r
	c.Content = r.Content.clone()
	c.Required = clonePointer(r.Required)
	return &c
}

type urlValueDecoder struct {
	mt *MediaType
}

func (d urlValueDecoder) decode(propName string, val any) (any, error) {
	values := val.([]string)

	prop := d.mt.Schema.Properties.Get(propName)
	if prop == nil {
		return val, nil
	}
	switch {
	case prop.Type.IsOneOf("integer", "number", "string"):
		return values[0], nil
	case prop.Type.IsArray():
		return d.decodeArray(propName, values)
	case prop.Type.IsObject():
		return d.decodeObject(propName, values)
	default:
		return nil, fmt.Errorf("unsupported type %v", prop.Type)
	}
}

func (d urlValueDecoder) decodeArray(propName string, values []string) (any, error) {
	enc, ok := d.mt.Encoding[propName]
	if !ok || enc.IsExplode() {
		return values, nil
	}
	switch enc.Style {
	case "spaceDelimited":
		return strings.Split(values[0], " "), nil
	case "pipeDelimited":
		return strings.Split(values[0], "|"), nil
	default:
		return strings.Split(values[0], ","), nil
	}
}

func (d urlValueDecoder) decodeObject(propName string, values []string) (any, error) {
	enc, ok := d.mt.Encoding[propName]
	if !ok {
		return nil, fmt.Errorf("behavior not specified for complex serialization without content-type: see https://swagger.io/docs/specification/v3_0/describing-request-body/describing-request-body/")
	}
	p := &parser.Parser{Schema: schema.ConvertToJsonSchema(d.mt.Schema.Properties.Get(propName)), ValidateAdditionalProperties: true}
	opts := []encoding.DecodeOptions{
		encoding.WithContentType(media.ParseContentType(enc.ContentType)),
		encoding.WithParser(p),
	}
	v, err := encoding.Decode([]byte(strings.Join(values, "&")), opts...)
	return v, parser.ErrorAt(err, propName)
}

type multipartForm struct {
	mt *MediaType
	p  parser.Parser
}

func (d multipartForm) decode(m map[string]any, part *multipart.Part) error {
	name := part.FormName()
	b, err := io.ReadAll(part)
	if err != nil {
		return err
	}
	if d.mt.Schema == nil {
		m[name] = b
		return nil
	}

	prop := d.mt.Schema.Properties.Get(name)
	if prop == nil {
		m[name] = b
		return nil
	}

	p := &parser.Parser{}
	if prop.Type.IsArray() {
		// Array properties are handled by applying the same name to multiple parts, as is recommended by RFC7578
		p.Schema = schema.ConvertToJsonSchema(prop.Items)
	} else {
		p.Schema = schema.ConvertToJsonSchema(prop)
	}

	ct := media.ParseContentType(part.Header.Get("Content-Type"))
	if e, ok := d.mt.Encoding[name]; ok && e.ContentType != "" {
		expected := media.ParseContentType(e.ContentType)
		if !expected.Match(defaultContentType) {
			if !ct.Match(media.ParseContentType(e.ContentType)) {
				return fmt.Errorf("part '%s' does not match content type: %v", name, e.ContentType)
			}
		}
	}

	v, err := encoding.Decode(b,
		encoding.WithContentType(ct),
		encoding.WithParser(p),
	)
	if err != nil {
		if prop.Type.IsArray() {
			items, _ := m[name].([]any)
			return parser.ErrorAt(err, name, strconv.Itoa(len(items)))
		}
		return parser.ErrorAt(err, name)
	}

	if prop.Type.IsArray() {
		var arr []any
		if m[name] == nil {
			arr = make([]any, 0)
		} else {
			arr = m[name].([]any)
		}
		m[name] = append(arr, v)
	} else {
		m[name] = v
	}

	return nil
}

func isDefaultContentType(mt media.ContentType) bool {
	if mt.String() == defaultContentType.String() {
		return true
	}
	return false
}

// BytesToString returns a string that shares memory with b (no copy).
// b MUST NOT be modified or reused afterward.
func BytesToString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}
