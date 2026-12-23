package openapi

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/media"
	jsonSchema "mokapi/schema/json/schema"
	"mokapi/version"
	"net/http"
	"strings"

	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

var (
	supportedVersions = []version.Version{
		version.New("3.0"),
		version.New("3.1"),
		version.New("3.2"),
	}

	//go:embed schema.yaml
	validationSchemaRaw []byte
	validationSchema    *jsonSchema.Schema
)

func init() {
	err := yaml.Unmarshal(validationSchemaRaw, &validationSchema)
	if err != nil {
		panic(err)
	}
	cfg := &dynamic.Config{}
	cfg.SetData(validationSchema)
	err = validationSchema.Parse(cfg, nil)
	if err != nil {
		panic(err)
	}
}

type Status byte

const (
	StatusValid Status = iota
	StatusInvalid
	StatusValidationError
)

type Config struct {
	OpenApi version.Version `yaml:"openapi" json:"openapi"`
	Info    Info            `yaml:"info" json:"info"`
	Servers []*Server       `yaml:"servers,omitempty" json:"servers,omitempty"`

	// A relative path to an individual endpoint. The path MUST begin
	// with a forward slash ('/'). The path is appended to the url from
	// server objects url field in order to construct the full URL
	Paths *PathItems `yaml:"paths,omitempty" json:"paths,omitempty"`

	Webhooks map[string]*PathRef `yaml:"webhooks,omitempty" json:"webhooks,omitempty"`

	Security []SecurityRequirement `yaml:"security,omitempty" json:"security,omitempty"`

	Components Components `yaml:"components,omitempty" json:"components,omitempty"`

	ExternalDocs *ExternalDocs `yaml:"externalDocs,omitempty" json:"externalDocs,omitempty"`

	Tags []*Tag `yaml:"tags,omitempty" json:"tags,omitempty"`
}

type Error struct {
	Message string `yaml:"message" json:"message"`
}

type ExternalDocs struct {
	Description string `yaml:"description" json:"description"`
	Url         string `yaml:"url" json:"url"`
}

func (e *ExternalDocs) patch(patch *ExternalDocs) {
	if patch == nil {
		return
	}
	if len(patch.Description) > 0 {
		e.Description = patch.Description
	}
	if len(patch.Url) > 0 {
		e.Url = patch.Url
	}
}

func IsHttpStatusSuccess(status int) bool {
	return status == http.StatusOK ||
		status == http.StatusCreated ||
		status == http.StatusAccepted ||
		status == http.StatusNonAuthoritativeInfo ||
		status == http.StatusNoContent ||
		status == http.StatusResetContent ||
		status == http.StatusPartialContent ||
		status == http.StatusMultiStatus ||
		status == http.StatusAlreadyReported ||
		status == http.StatusIMUsed
}

func (c *Config) Validate() (err error) {
	if c.OpenApi.IsEmpty() {
		err = errors.Join(err, fmt.Errorf("no OpenApi version defined"))
	} else {
		if !c.OpenApi.IsSupported(supportedVersions...) {
			err = errors.Join(err, fmt.Errorf("not supported version: %v", &c.OpenApi))
		}
	}

	if len(c.Info.Name) == 0 {
		err = errors.Join(err, errors.New("an openapi title is required"))
	}

	// a warning only: the webhooks stay usable and an error would skip the whole file
	if len(c.Webhooks) > 0 && c.OpenApi.IsLower(version.New("3.1")) {
		log.Warnf("webhooks are not supported in OpenAPI 3.0.x, use 3.1 or later: '%s'", c.Info.Name)
	}

	if c.Paths != nil {
		for it := c.Paths.Iter(); it.Next(); {
			name := it.Key()
			path := it.Value()
			if !strings.HasPrefix(name, "/") {
				if path.Value == nil {
					err = errors.Join(err, fmt.Errorf("should only have path names that start with `/`: '%s'", name))
				} else {
					path.Value.Status = StatusValidationError
					path.Value.Errors = append(path.Value.Errors, Error{Message: "path should start with `/`"})
				}
			}
		}
	}

	/*if feature.IsEnabled("openapi-validation") {
		p := &parser.Parser{}
		_, errParse := p.Parse(c, validation_schema)
		if errParse != nil {
			err = errors.Join(err, errParse)
		}
	}*/

	return err
}

func (c *Config) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if c == nil {
		return nil
	}

	config.Scope().OpenIfNeeded(config.Info.Path())

	err := c.Paths.Parse(config, reader)
	if err != nil {
		return err
	}
	for _, path := range c.Webhooks {
		if err = path.Parse(config, reader); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) Patch(patch *Config) {
	if c.OpenApi.IsEmpty() {
		c.OpenApi = patch.OpenApi
	}
	c.Info.patch(patch.Info)
	c.patchServers(patch.Servers)
	if c.Paths == nil {
		c.Paths = patch.Paths.clone()
	} else {
		c.Paths.patch(patch.Paths)
	}
	c.Components.patch(patch.Components)

	if patch.Security != nil {
		c.Security = cloneSecurityRequirements(patch.Security)
	}
	if c.ExternalDocs == nil {
		c.ExternalDocs = clonePointer(patch.ExternalDocs)
	} else {
		c.ExternalDocs.patch(patch.ExternalDocs)
	}

	for _, pt := range patch.Tags {
		var st *Tag
		for _, tag := range c.Tags {
			if tag.Name == pt.Name {
				st = tag
			}
		}
		if st == nil {
			c.Tags = append(c.Tags, pt.clone())
		} else {
			st.patch(pt)
		}
	}

	if c.Webhooks == nil {
		c.Webhooks = cloneMap(patch.Webhooks, (*PathRef).clone)
	} else {
		for k, w := range patch.Webhooks {
			pw, ok := c.Webhooks[k]
			if !ok {
				c.Webhooks[k] = w.clone()
			} else {
				pw.patch(w)
			}
		}
	}
}

func (r *RequestBody) GetMedia(contentType media.ContentType) *MediaType {
	for _, v := range r.Content {
		if v.ContentType.Match(contentType) {
			return v
		}
	}

	return nil
}

func (s Status) String() string {
	switch s {
	case StatusValid:
		return "valid"
	case StatusInvalid:
		return "invalid"
	case StatusValidationError:
		return "validation error"
	default:
		return "unknown"
	}
}

func getName(cfg *dynamic.Config) string {
	if c, ok := cfg.Data().(*Config); ok {
		return c.Info.Name
	}
	return ""
}

// SecurityOf returns the security requirements that apply to the operation. An operation's
// security replaces the global one, even if it is empty (security: []), which means no security.
func (c *Config) SecurityOf(o *Operation) []SecurityRequirement {
	if o.Security != nil {
		return o.Security
	}
	return c.Security
}

// OperationOf returns the operation of a method and a path of the specification (/pets/{petId},
// not a concrete request path), nil if there is none.
func (c *Config) OperationOf(method, path string) *Operation {
	if c.Paths == nil {
		return nil
	}
	p, ok := c.Paths.Get(path)
	if !ok || p == nil || p.Value == nil {
		return nil
	}
	return p.Value.Operation(method)
}

func (c *Config) GetStatus() Status {
	if c.Paths == nil {
		return StatusValid
	}
	for it := c.Paths.Iter(); it.Next(); {
		pi := it.Value()
		if pi.Value == nil {
			continue
		}
		if pi.Value.Status != StatusValid {
			return pi.Value.Status
		}
		for _, op := range pi.Value.Operations() {
			if op.Status != StatusValid {
				return op.Status
			}
		}
	}
	return StatusValid
}

type config struct {
	OpenApi      string                `yaml:"openapi" json:"openapi"`
	Info         Info                  `yaml:"info" json:"info"`
	Servers      []*Server             `yaml:"servers,omitempty" json:"servers,omitempty"`
	Paths        *PathItems            `yaml:"paths,omitempty" json:"paths,omitempty"`
	Webhooks     map[string]*PathRef   `yaml:"webhooks,omitempty" json:"webhooks,omitempty"`
	Security     []SecurityRequirement `yaml:"security,omitempty" json:"security,omitempty"`
	Components   *Components           `yaml:"components,omitempty" json:"components,omitempty"`
	ExternalDocs *ExternalDocs         `yaml:"externalDocs,omitempty" json:"externalDocs,omitempty"`
	Tags         []*Tag                `yaml:"tags,omitempty" json:"tags,omitempty"`
}

func (c *Config) MarshalJSON() ([]byte, error) {
	type alias Config
	temp := struct {
		Version string `json:"openapi"`
		alias
		Components *Components `json:"components,omitempty"`
	}{
		alias:      alias(*c), // real value copy — mutating temp never touches c
		Version:    c.OpenApi.String(),
		Components: &c.Components,
	}

	if len(temp.Servers) == 1 && temp.Servers[0].IsDefault {
		temp.Servers = nil
	}

	if c.Components.IsEmpty() {
		temp.Components = nil
	}

	return json.Marshal(&temp)
}

func (c *Config) MarshalYAML() (any, error) {
	temp := &config{
		OpenApi:      c.OpenApi.String(),
		Info:         c.Info,
		Servers:      c.Servers,
		Paths:        c.Paths,
		Webhooks:     c.Webhooks,
		Security:     c.Security,
		Components:   &c.Components,
		ExternalDocs: c.ExternalDocs,
		Tags:         c.Tags,
	}

	if len(temp.Servers) == 1 && temp.Servers[0].IsDefault {
		temp.Servers = nil
	}

	if c.Components.IsEmpty() {
		temp.Components = nil
	}

	return temp, nil
}
