package openapi

import (
	"fmt"
	"maps"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/parser"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

func parseQuery(param *Parameter, u *url.URL) (*RequestParameterValue, error) {
	var err error

	switch {
	case param.Schema != nil && param.Schema.Type.IsArray():
		rp := &RequestParameterValue{}
		rp.Raw, rp.Value, err = parseQueryArray(param, u)
		return rp, err
	case param.Schema != nil && param.Schema.Type.IsObject():
		rp := &RequestParameterValue{}
		var raw string
		raw, rp.Value, err = parseQueryObject(param, u)
		rp.Raw = &raw
		return rp, err
	default:
		if !u.Query().Has(param.Name) {
			if param.Required != nil && *param.Required {
				return nil, fmt.Errorf("parameter is required")
			}
			v := &RequestParameterValue{}
			if param.Schema != nil && param.Schema.Default != nil {
				v.Value = param.Schema.Default
			}
			return v, err
		}
		raw := u.Query().Get(param.Name)
		rp := &RequestParameterValue{Raw: &raw}
		if len(*rp.Raw) == 0 {
			if param.Required != nil && *param.Required {
				return nil, fmt.Errorf("parameter is required")
			}
			return nil, nil
		}
		rp.Value, err = p.ParseWith(*rp.Raw, schema.ConvertToJsonSchema(param.Schema))
		return rp, err
	}
}

func parseQueryObject(param *Parameter, u *url.URL) (string, any, error) {
	if param.Style == "form" && param.IsExplode() {
		raw := u.RawQuery
		if len(raw) == 0 {
			if param.Required != nil && *param.Required {
				return "", nil, fmt.Errorf("parameter is required")
			}
			return "", param.Schema.Default, nil
		}
		i, err := parseExplodeObject(param, raw, "&", url.QueryUnescape)
		return raw, i, err
	} else if param.Style == "form" {
		raw := u.Query().Get(param.Name)
		if len(raw) == 0 {
			if param.Required != nil && *param.Required {
				return "", nil, fmt.Errorf("parameter is required")
			}
			return "", param.Schema.Default, nil
		}
		i, err := parseUnExplodeObject(param, raw, ",")
		return raw, i, err
	} else if param.Style == "deepObject" && param.IsExplode() {
		paramRegex := regexp.MustCompile(fmt.Sprintf(`^%s\[(?P<name>.+)\]$`, regexp.QuoteMeta(param.Name)))
		obj := map[string]any{}
		raw := strings.Builder{}

		query := u.Query()
		// sorted, so the same request reports the same property
		for _, k := range slices.Sorted(maps.Keys(query)) {
			values := query[k]
			match := paramRegex.FindStringSubmatch(k)
			if match == nil {
				continue
			}
			name := match[1]
			prop := param.Schema.Properties.Get(name)
			if prop == nil && !param.Schema.IsFreeForm() && !param.Schema.IsDictionary() {
				return "", nil, fmt.Errorf("property '%v' not defined in schema: %s", name, param.Schema)
			}

			var data any
			if prop != nil && prop.Type.IsArray() {
				data = values
			} else if len(values) == 1 {
				data = values[0]
			} else {
				data = values
			}

			raw.WriteString(fmt.Sprintf("%v[%v]=%v", param.Name, name, strings.Join(values, ",")))
			if v, err := p.ParseWith(data, schema.ConvertToJsonSchema(prop)); err != nil {
				return "", nil, parser.ErrorAt(err, name)
			} else {
				obj[name] = v
			}
		}
		if len(raw.String()) == 0 {
			if param.Required != nil && *param.Required {
				return "", nil, fmt.Errorf("parameter is required")
			}
			return "", param.Schema.Default, nil
		}
		return raw.String(), obj, nil

	}
	return "", nil, fmt.Errorf("unsupported style '%v', explode '%v'", param.Style, param.IsExplode())
}

func parseQueryArray(p *Parameter, u *url.URL) (*string, any, error) {
	var raw string
	var values []string
	if u.Query().Has(p.Name) {
		if p.IsExplode() {
			values = u.Query()[p.Name]
			raw = strings.Join(values, ",")
		} else {
			raw = u.Query().Get(p.Name)

			switch p.Style {
			case "spaceDelimited":
				values = strings.Split(raw, " ")
			case "pipeDelimited":
				values = strings.Split(raw, "|")
			default:
				values = strings.Split(raw, ",")
			}
		}
		i, err := parseArray(p, values)
		return &raw, i, err
	}
	if p.Schema != nil && p.Schema.Default != nil {
		return nil, p.Schema.Default, nil
	}
	return &raw, nil, nil
}
