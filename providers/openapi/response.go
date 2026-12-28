package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/media"
	"mokapi/sortedmap"
	"net/http"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Responses struct {
	sortedmap.LinkedHashMap[string, *ResponseRef]
} // map[HttpStatus]*ResponseRef

type ResponseBodies map[string]*ResponseRef

type ResponseRef struct {
	dynamic.Reference[*ResponseRef]
	Value *Response
}

type Response struct {
	// A short description of the response. CommonMark syntax
	// MAY be used for rich text representation.
	Description string `yaml:"description,omitempty" json:"description,omitempty"`

	// A map containing descriptions of potential response payloads.
	// The key is a media type or media type range and the value describes
	// it. For responses that match multiple keys, only the most specific
	// key is applicable. e.g. text/plain overrides text/*
	Content Content `yaml:"content,omitempty" json:"content,omitempty"`

	// Maps a header name to its definition. RFC7230 states header names are
	// case-insensitive. If a response header is defined with the name
	// "Content-Type", it SHALL be ignored.
	Headers Headers `yaml:"headers,omitempty" json:"headers,omitempty"`
}

func (r *Responses) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); ok && delim != '{' {
		return fmt.Errorf("expected openapi.Responses map, got %s", token)
	}
	r.LinkedHashMap = sortedmap.LinkedHashMap[string, *ResponseRef]{}
	for {
		token, err = dec.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok && delim == '}' {
			return nil
		}
		key := token.(string)
		val := &ResponseRef{}
		err = dec.Decode(&val)
		if err != nil {
			return &dynamic.SchemaError{
				Field:   key,
				Message: err,
			}
		}
		switch m := any(&r.LinkedHashMap).(type) {
		case *sortedmap.LinkedHashMap[string, *ResponseRef]:
			if !isValidStatusCode(key) {
				return fmt.Errorf("invalid http status code '%v': only valid HTTP status codes, default or range (1XX, 2XX,...) are allowed", key)
			}
			m.Set(key, val)
		}
	}
}

func (r *ResponseRef) UnmarshalJSON(b []byte) error {
	return r.Reference.UnmarshalJson(b, &r.Value)
}

func (r *ResponseRef) MarshalJSON() ([]byte, error) {
	if r.Value != nil {
		return json.Marshal(r.Value)
	}
	return json.Marshal(r.Reference)
}

func (r *Responses) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("expected openapi.Responses map, got %v", value.Tag)
	}
	r.LinkedHashMap = sortedmap.LinkedHashMap[string, *ResponseRef]{}
	for i := 0; i < len(value.Content); i += 2 {
		var key string
		err := value.Content[i].Decode(&key)
		if err != nil {
			return err
		}
		val := &ResponseRef{}
		err = value.Content[i+1].Decode(&val)
		if err != nil {
			return err
		}
		switch m := any(&r.LinkedHashMap).(type) {
		case *sortedmap.LinkedHashMap[string, *ResponseRef]:
			if !isValidStatusCode(key) {
				msg := fmt.Sprintf("invalid http status code '%v': only valid HTTP status codes, default or range (1XX, 2XX,...) are allowed", key)
				return &dynamic.SourceError{
					Line:    value.Line,
					Column:  value.Column,
					Message: msg,
					Err:     fmt.Errorf("%s at line %d, column %d", msg, value.Line, value.Column),
				}
			}
			m.Set(key, val)
		}
	}

	return nil
}

func (r *ResponseRef) UnmarshalYAML(node *yaml.Node) error {
	return r.Reference.UnmarshalYaml(node, &r.Value)
}

func (r *ResponseRef) MarshalYAML() (interface{}, error) {
	if r.Value != nil {
		return r.Value, nil
	}
	return r.Reference, nil
}

func (r *Responses) Resolve(token string) (interface{}, error) {
	var res *ResponseRef
	switch m := any(&r.LinkedHashMap).(type) {
	case *sortedmap.LinkedHashMap[int, *ResponseRef]:
		i, err := strconv.Atoi(token)
		if err != nil {
			return nil, err
		}
		res, _ = m.Get(i)
	case *sortedmap.LinkedHashMap[string, *ResponseRef]:
		res, _ = m.Get(token)
	}
	if res == nil {
		return nil, fmt.Errorf("unable to resolve %v", token)
	}
	return res.Value, nil
}

func (r *Responses) GetResponse(httpStatus int) *Response {
	_, res := r.lookup(httpStatus)
	if res == nil {
		return nil
	}
	return res.Value
}

// lookup finds the response of a status code and the key it is defined under: the status code
// itself, its range (4XX) or default.
func (r *Responses) lookup(httpStatus int) (string, *ResponseRef) {
	if r == nil {
		return "", nil
	}
	key := fmt.Sprintf("%v", httpStatus)
	res, _ := r.Get(key)
	if res == nil {
		key = fmt.Sprintf("%vXX", httpStatus/100)
		if res, _ = r.Get(key); res == nil {
			key = "default"
			res, _ = r.Get(key)
		}
	}
	return key, res
}

func (r *Response) GetContent(contentType media.ContentType) *MediaType {
	var found *MediaType

	for _, v := range r.Content {
		if v.ContentType.Match(contentType) {
			found = getBestMediaType(found, v)
		}
	}

	return found
}

func getBestMediaType(m1, m2 *MediaType) *MediaType {
	if m1 == nil {
		return m2
	}
	if !m1.ContentType.IsAny() && !m1.ContentType.IsRange() {
		return m1
	}
	if !m2.ContentType.IsAny() && !m2.ContentType.IsRange() {
		return m2
	}
	if !m1.ContentType.IsAny() {
		return m1
	}
	if !m2.ContentType.IsAny() {
		return m2
	}
	return m1
}

func (r *Responses) parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}

	for it := r.Iter(); it.Next(); {
		res := it.Value()
		if err := res.Parse(config, reader); err != nil {
			return fmt.Errorf("parse response '%v' failed: %w", it.Key(), err)
		}
	}

	return nil
}

func (r ResponseBodies) parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}

	for k, res := range r {
		if err := res.Parse(config, reader); err != nil {
			return fmt.Errorf("parse response '%v' failed: %w", k, err)
		}
	}

	return nil
}

func (r *ResponseRef) Parse(config *dynamic.Config, reader dynamic.Reader) error {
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

	return r.Value.Parse(config, reader)
}

func (r *Response) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if r == nil {
		return nil
	}

	if err := r.Headers.Parse(config, reader); err != nil {
		return err
	}

	return r.Content.Parse(config, reader)
}

func (r *Responses) patch(patch *Responses) {
	if patch == nil {
		return
	}

	for it := patch.Iter(); it.Next(); {
		res := it.Value()
		if res == nil || res.Value == nil {
			continue
		}
		statusCode := it.Key()
		if v, _ := r.Get(statusCode); v != nil && v.Value != nil {
			v.Value.patch(res.Value)
		} else {
			r.Set(statusCode, res.clone())
		}
	}
}

func (r ResponseBodies) patch(patch ResponseBodies) {
	if patch == nil {
		return
	}

	for k, v := range patch {
		if v.Value == nil {
			continue
		}
		if e, ok := r[k]; ok {
			if e.Value == nil {
				r[k] = v.clone()
			} else {
				e.Value.patch(v.Value)
			}
		} else {
			r[k] = v.clone()
		}
	}
}

func (r *Response) patch(patch *Response) {
	if len(patch.Description) > 0 {
		r.Description = patch.Description
	}

	if r.Content == nil {
		r.Content = patch.Content.clone()
	} else {
		r.Content.patch(patch.Content)
	}

	if len(r.Headers) == 0 {
		r.Headers = patch.Headers.clone()
	} else {
		r.Headers.patch(patch.Headers)
	}
}

func (r *Responses) clone() *Responses {
	if r == nil {
		return nil
	}
	return &Responses{LinkedHashMap: r.CloneWith((*ResponseRef).clone)}
}

func (r ResponseBodies) clone() ResponseBodies {
	return cloneMap(r, (*ResponseRef).clone)
}

func (r *ResponseRef) clone() *ResponseRef {
	if r == nil {
		return nil
	}
	return &ResponseRef{Reference: r.Reference, Value: r.Value.clone()}
}

func (r *Response) clone() *Response {
	if r == nil {
		return nil
	}
	c := *r
	c.Content = r.Content.clone()
	c.Headers = r.Headers.clone()
	return &c
}

func isValidStatusCode(status string) bool {
	switch status {
	case "default", "1XX", "2XX", "3XX", "4XX", "5XX":
		return true
	default:
		i, err := strconv.Atoi(status)
		if err != nil {
			return false
		}
		// It returns the empty string if the code is unknown.
		if http.StatusText(i) == "" {
			return false
		}
		return true
	}
}
