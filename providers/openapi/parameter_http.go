package openapi

import (
	"context"
	"errors"
	"fmt"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/parser"
	"net/http"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

const requestKey = "requestParameters"

var p = parser.Parser{
	ConvertStringToNumber:  true,
	ConvertStringToBoolean: true,
}

type RequestParameters struct {
	Path        map[string]RequestParameterValue
	Query       map[string]RequestParameterValue
	Header      map[string]RequestParameterValue
	Cookie      map[string]RequestParameterValue
	QueryString *RequestParameterValue
}

type RequestParameterValue struct {
	Value any
	Raw   *string
}

type decoder func(string) (string, error)

func NewContext(ctx context.Context, rp *RequestParameters) context.Context {
	return context.WithValue(ctx, requestKey, rp)
}

func FromContext(ctx context.Context) (*RequestParameters, bool) {
	rp, ok := ctx.Value(requestKey).(*RequestParameters)
	return rp, ok
}

// FromRequest parses the parameters of a request. Each reference needs a value, as in
// Operation.EffectiveParameters.
func FromRequest(params Parameters, route string, r *http.Request) (*RequestParameters, error) {
	parameters := &RequestParameters{
		Query:  make(map[string]RequestParameterValue),
		Header: make(map[string]RequestParameterValue),
		Cookie: make(map[string]RequestParameterValue),
	}

	var pathParams []*Parameter
	for _, ref := range params {
		pv := ref.Value
		if pv.Type == ParameterPath {
			pathParams = append(pathParams, pv)
			continue
		}
		v, err := parseParameter(pv, r)
		if err != nil {
			return nil, fmt.Errorf("parse %s parameter '%v' failed: %w", pv.Type, pv.Name, err)
		}
		parameters.set(pv, v)
	}

	var err error
	parameters.Path, err = findPathValues(pathParams, route, r)
	if err != nil {
		return nil, err
	}
	for _, param := range pathParams {
		if _, ok := parameters.Path[param.Name]; !ok {
			return nil, fmt.Errorf("parse path parameter '%s' failed: path parameter %s not found in route %s", param.Name, param.Name, route)
		}
	}

	validate(route, parameters)

	return parameters, nil
}

// parseParameter parses a cookie, query, header or querystring parameter from the request.
// It returns nil if the parameter is not present and not required.
func parseParameter(param *Parameter, r *http.Request) (*RequestParameterValue, error) {
	switch param.Type {
	case ParameterCookie:
		return parseCookie(param, r)
	case ParameterQuery:
		return parseQuery(param, r.URL)
	case ParameterHeader:
		return parseHeader(param, r.Header)
	case ParameterQueryString:
		return parseQueryString(param, r)
	}
	return nil, nil
}

func (rp *RequestParameters) set(param *Parameter, v *RequestParameterValue) {
	if v == nil {
		return
	}
	switch param.Type {
	case ParameterCookie:
		rp.Cookie[param.Name] = *v
	case ParameterQuery:
		rp.Query[param.Name] = *v
	case ParameterHeader:
		rp.Header[param.Name] = *v
	case ParameterQueryString:
		rp.QueryString = v
	}
}

func parseObject(p *Parameter, value string, separator string, explode bool, decode decoder) (map[string]interface{}, error) {
	if explode {
		return parseExplodeObject(p, value, separator, decode)
	}
	return parseUnExplodeObject(p, value, separator)
}

func parseExplodeObject(param *Parameter, value, separator string, decode decoder) (map[string]interface{}, error) {
	m := make(map[string]interface{})
	values := strings.Split(value, separator)
	for _, i := range values {
		kv := strings.Split(i, "=")
		if len(kv) != 2 {
			return nil, fmt.Errorf("invalid format")
		}
		key, err := decode(kv[0])
		if err != nil {
			return nil, err
		}
		val, err := decode(kv[1])
		if err != nil {
			return nil, err
		}
		prop := param.Schema.Properties.Get(key)
		if prop == nil && !param.Schema.IsFreeForm() && !param.Schema.IsDictionary() {
			return nil, fmt.Errorf("property '%v' not defined in schema: %s", kv[0], param.Schema)
		}

		if v, err := p.ParseWith(val, schema.ConvertToJsonSchema(prop)); err == nil {
			m[key] = v
		} else {
			return nil, err
		}
	}
	return m, nil
}

func parseUnExplodeObject(param *Parameter, value, _ string) (map[string]interface{}, error) {
	m := make(map[string]interface{})
	elements := strings.Split(value, ",")
	i := 0
	for {
		if i >= len(elements) {
			break
		}
		key := elements[i]
		i++

		prop := param.Schema.Properties.Get(key)
		if prop == nil {
			continue
		}
		if i >= len(elements) {
			return nil, fmt.Errorf("invalid number of property pairs")
		}
		if v, err := p.ParseWith(elements[i], schema.ConvertToJsonSchema(prop)); err != nil {
			return nil, fmt.Errorf("parse property '%v' failed: %w", key, err)
		} else {
			m[key] = v
		}
		i++
	}
	return m, nil
}

func parseArray(param *Parameter, value []string) (interface{}, error) {
	return p.ParseWith(value, schema.ConvertToJsonSchema(param.Schema))
}

func defaultDecode(s string) (string, error) {
	return s, nil
}

func validate(route string, params *RequestParameters) {
	re := regexp.MustCompile(`\{([^}]+)}`)
	matches := re.FindAllStringSubmatch(route, -1)

	var err error
	for _, match := range matches {
		if len(match) > 1 {
			if _, found := params.Path[match[1]]; !found {
				err = errors.Join(err, fmt.Errorf("invalid path parameter '%v'", match[1]))
			}
		}
	}

	if err != nil {
		log.Warnf("missing parameter definition for route %s: %s", route, err)
	}
}
