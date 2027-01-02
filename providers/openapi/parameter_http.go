package openapi

import (
	"context"
	"errors"
	"fmt"
	"mokapi/providers/openapi/schema"
	"mokapi/runtime/events"
	"mokapi/schema/json/parser"
	"net/http"
	"regexp"
	"slices"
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
	parameters, invalid := parseParameters(params, route, r)
	if len(invalid) > 0 {
		return nil, invalid
	}

	validate(route, parameters)

	return parameters, nil
}

// parameterError is why a parameter of a request doesn't satisfy the specification.
type parameterError struct {
	events.LocatedError
	// prefix names the parameter in the message, errors of path parameters already do
	prefix string
}

// parameterErrors are the errors of all invalid parameters of a request.
type parameterErrors []parameterError

func newParameterError(in Location, name, prefix string, err error) parameterError {
	location := "request." + in.String()
	if name != "" {
		location += "." + name
	}
	return parameterError{LocatedError: events.LocatedError{Location: location, Err: err}, prefix: prefix}
}

func (e parameterError) Error() string {
	return e.prefix + e.Err.Error()
}

func (errs parameterErrors) Error() string {
	messages := make([]string, len(errs))
	for i, e := range errs {
		messages[i] = e.Error()
	}
	return strings.Join(messages, "\n")
}

func (errs parameterErrors) located() []events.LocatedError {
	result := make([]events.LocatedError, len(errs))
	for i, e := range errs {
		result[i] = e.LocatedError
	}
	return result
}

// parseParameters parses the parameters of a request. It goes on after an invalid one, so all of them
// are reported.
func parseParameters(params Parameters, route string, r *http.Request) (*RequestParameters, parameterErrors) {
	parameters := &RequestParameters{
		Query:  make(map[string]RequestParameterValue),
		Header: make(map[string]RequestParameterValue),
		Cookie: make(map[string]RequestParameterValue),
	}

	var invalid parameterErrors
	var pathParams []*Parameter
	for _, ref := range params {
		pv := ref.Value
		if pv.Type == ParameterPath {
			pathParams = append(pathParams, pv)
			continue
		}
		v, err := parseParameter(pv, r)
		if err != nil {
			prefix := fmt.Sprintf("parse %s parameter '%v' failed: ", pv.Type, pv.Name)
			invalid = append(invalid, newParameterError(pv.Type, pv.Name, prefix, err))
			continue
		}
		parameters.set(pv, v)
	}

	path, invalidPath := parsePathParameters(pathParams, route, r)
	parameters.Path = path

	return parameters, append(invalid, invalidPath...)
}

func parsePathParameters(params []*Parameter, route string, r *http.Request) (map[string]RequestParameterValue, parameterErrors) {
	var invalid parameterErrors

	values, err := findPathValues(params, route, r)
	if err == nil {
		for _, param := range params {
			if _, ok := values[param.Name]; !ok {
				prefix := fmt.Sprintf("parse path parameter '%s' failed: ", param.Name)
				notFound := fmt.Errorf("path parameter %s not found in route %s", param.Name, route)
				invalid = append(invalid, newParameterError(ParameterPath, param.Name, prefix, notFound))
			}
		}
		return values, invalid
	}

	// findPathValues stops at the first error. Checking one parameter at a time names the
	// failing ones, an error that no single parameter explains is reported for the first.
	for i, param := range params {
		if _, err := findPathValues(checkingOnly(params, i), route, r); err != nil {
			invalid = append(invalid, newParameterError(ParameterPath, param.Name, "", err))
		}
	}
	if len(invalid) == 0 {
		name := ""
		if len(params) > 0 {
			name = params[0].Name
		}
		invalid = parameterErrors{newParameterError(ParameterPath, name, "", err)}
	}
	// a path that doesn't match the route fails in every check
	return nil, slices.CompactFunc(invalid, func(a, b parameterError) bool { return a.Error() == b.Error() })
}

// checkingOnly returns the parameters with all but the one at index accepting any value. Parameters that
// share a segment of the path can't be parsed without each other.
func checkingOnly(params []*Parameter, index int) []*Parameter {
	result := make([]*Parameter, len(params))
	for i, param := range params {
		if i != index {
			accepting := *param
			accepting.Schema = &schema.Schema{}
			param = &accepting
		}
		result[i] = param
	}
	return result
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
			return nil, parser.ErrorAt(err, key)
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
			return nil, fmt.Errorf("parse property '%v' failed: %w", key, parser.ErrorAt(err, key))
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
