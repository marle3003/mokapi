package openapi

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/media"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

var NoSuccessResponse = errors.New("neither success response (HTTP 2xx) nor 'default' response found")

type Operation struct {
	// A list of tags for API documentation control. Tags can be used for
	// logical grouping of operations by resources or any other qualifier.
	Tags []string `yaml:"tags,omitempty" json:"tags,omitempty"`

	// A short summary of what the operation does.
	Summary string `yaml:"summary,omitempty" json:"summary,omitempty"`

	// A verbose explanation of the operation behavior.
	// CommonMark syntax MAY be used for rich text representation.
	Description string `yaml:"description,omitempty" json:"description,omitempty"`

	Deprecated *bool `yaml:"deprecated,omitempty" json:"deprecated,omitempty"`

	// Unique string used to identify the operation. The id MUST be unique
	// among all operations described in the API. The operationId value is
	// case-sensitive. Tools and libraries MAY use the operationId to uniquely
	// identify an operation, therefore, it is RECOMMENDED to follow common
	// programming naming conventions.
	OperationId string `yaml:"operationId,omitempty" json:"operationId,omitempty"`

	// A list of parameters that are applicable for this operation.
	// If a parameter is already defined at the Path Item, the new definition
	// will override it but can never remove it. The list MUST NOT include
	// duplicated parameters. A unique parameter is defined by a combination
	// of a name and location
	Parameters Parameters `yaml:"parameters,omitempty" json:"parameters,omitempty"`

	RequestBody *RequestBodyRef `yaml:"requestBody,omitempty" json:"requestBody,omitempty"`

	// The list of possible responses as they are returned from executing this
	// operation.
	Responses *Responses `yaml:"responses,omitempty" json:"responses,omitempty"`

	Security []SecurityRequirement `yaml:"security,omitempty" json:"security,omitempty"`

	Method string  `yaml:"-" json:"-"`
	Path   *Path   `yaml:"-" json:"-"`
	Status Status  `yaml:"-" json:"-"`
	Errors []Error `yaml:"-" json:"-"`
}

// Reasons of a status step
const (
	reasonFirstSuccess = "firstSuccess"
	reasonDefault      = "default"
)

// getFirstSuccessResponse returns the first 2xx response, or the default response if there is none,
// and why it was chosen.
func (o *Operation) getFirstSuccessResponse() (status int, res *Response, reason string, err error) {
	if o.Responses == nil {
		return 0, nil, "", NoSuccessResponse
	}
	for it := o.Responses.Iter(); it.Next(); {
		status := it.Key()
		i, err := strconv.Atoi(status)
		if err != nil {
			continue
		}
		if IsHttpStatusSuccess(i) {
			r := it.Value()
			i, err := strconv.Atoi(status)
			if err != nil {
				return 0, nil, "", err
			}
			if r != nil {
				return i, r.Value, reasonFirstSuccess, nil
			}
			return i, nil, reasonFirstSuccess, nil
		}
	}

	if r := o.getResponse(0); r != nil {
		return http.StatusOK, r, reasonDefault, nil
	}

	return 0, nil, "", NoSuccessResponse
}

func (o *Operation) getResponse(statusCode int) *Response {
	return o.Responses.GetResponse(statusCode)
}

func (o *Operation) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if o == nil {
		return nil
	}

	if err := o.Parameters.Parse(config, reader); err != nil {
		return err
	}

	if err := o.RequestBody.Parse(config, reader); err != nil {
		return fmt.Errorf("parse request body failed: %w", err)
	}

	return o.Responses.parse(config, reader)
}

// HasStreamingResponse reports whether any response is sent as a sequence of items,
// e.g. server-sent events.
func (o *Operation) HasStreamingResponse() bool {
	if o.Responses == nil {
		return false
	}
	for it := o.Responses.Iter(); it.Next(); {
		r := it.Value()
		if r == nil || r.Value == nil {
			continue
		}
		for contentType := range r.Value.Content {
			if media.ParseContentType(contentType).IsStreaming() {
				return true
			}
		}
	}
	return false
}

func (o *Operation) IsDeprecated() bool {
	return o.Deprecated != nil && *o.Deprecated
}

func (o *Operation) patch(patch *Operation) {
	if patch == nil {
		return
	}

	if len(patch.Summary) > 0 {
		o.Summary = patch.Summary
	}
	if len(patch.Description) > 0 {
		o.Description = patch.Description
	}
	if len(patch.OperationId) > 0 {
		o.OperationId = patch.OperationId
	}
	if patch.Deprecated != nil {
		o.Deprecated = clonePointer(patch.Deprecated)
	}

	for _, tag := range patch.Tags {
		if !slices.Contains(o.Tags, tag) {
			o.Tags = append(o.Tags, tag)
		}
	}

	if o.RequestBody == nil {
		o.RequestBody = patch.RequestBody.clone()
	} else {
		o.RequestBody.patch(patch.RequestBody)
	}

	if o.Responses == nil {
		o.Responses = patch.Responses.clone()
	} else {
		o.Responses.patch(patch.Responses)
	}

	o.Parameters.Patch(patch.Parameters)

	if patch.Security != nil {
		o.Security = cloneSecurityRequirements(patch.Security)
	}
}

// clone leaves Method and Path empty: they belong to the Path that holds the clone,
// see Path.bindOperations.
func (o *Operation) clone() *Operation {
	if o == nil {
		return nil
	}
	c := *o
	c.Method, c.Path = "", nil
	c.Deprecated = clonePointer(o.Deprecated)
	c.Errors = slices.Clone(o.Errors)
	c.Tags = slices.Clone(o.Tags)
	c.Parameters = o.Parameters.clone()
	c.RequestBody = o.RequestBody.clone()
	c.Responses = o.Responses.clone()
	c.Security = cloneSecurityRequirements(o.Security)
	return &c
}

// EffectiveParameters returns the parameters that apply to the operation: those of the path item
// first, then those of the operation. A parameter of the operation replaces the one of the path
// item with the same location and name, it keeps the position of the replaced one. Only header
// names are compared without case. OpenAPI forbids duplicates within one list, the last one wins.
// References without value are left out.
// The result is a new slice, so callers may append to it.
func (o *Operation) EffectiveParameters() Parameters {
	var pathParams Parameters
	if o.Path != nil {
		pathParams = o.Path.Parameters
	}

	result := make(Parameters, 0, len(pathParams)+len(o.Parameters))
	position := map[string]int{}
	for _, ref := range slices.Concat(pathParams, o.Parameters) {
		if ref == nil || ref.Value == nil {
			continue
		}
		name := ref.Value.Name
		if ref.Value.Type == ParameterHeader {
			name = strings.ToLower(name)
		}
		key := string(ref.Value.Type) + ":" + name
		if i, ok := position[key]; ok {
			result[i] = ref
			continue
		}
		position[key] = len(result)
		result = append(result, ref)
	}
	return result
}

func (o *Operation) MarshalJSON() ([]byte, error) {
	type alias Operation
	temp := alias(*o)

	if o.Responses != nil && o.Responses.Len() == 0 {
		temp.Responses = nil
	}

	return json.Marshal(&temp)
}

func (o *Operation) MarshalYAML() (any, error) {
	temp := *o

	if temp.Responses != nil && temp.Responses.Len() == 0 {
		temp.Responses = nil
	}

	return temp, nil
}
