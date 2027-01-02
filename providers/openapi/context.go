package openapi

import (
	"context"
	"mokapi/media"
	"net/http"
	"strings"
)

const operationKey = "operation"

func NewOperationContext(ctx context.Context, o *Operation) context.Context {
	return context.WithValue(ctx, operationKey, o)
}

func OperationFromContext(ctx context.Context) (*Operation, bool) {
	o, ok := ctx.Value(operationKey).(*Operation)
	return o, ok
}

func ContentTypeFromRequest(r *http.Request, res *Response) (media.ContentType, *MediaType, error) {
	accept := r.Header.Get("accept")
	return NegotiateContentType(accept, res)
}

func NegotiateContentType(accept string, res *Response) (media.ContentType, *MediaType, error) {
	n, err := negotiate(accept, res)
	return n.contentType, n.mediaType, err
}

// negotiation is the content type chosen for an Accept header and why.
type negotiation struct {
	contentType media.ContentType
	mediaType   *MediaType
	// reason is one of the Trace reasons of a content type step
	reason string
}

// Reasons of a content type step
const (
	reasonAccept   = "accept"
	reasonNoAccept = "noAccept"
	reasonWildcard = "wildcard"
)

func negotiate(accept string, res *Response) (negotiation, error) {
	if len(res.Content) == 0 {
		return negotiation{contentType: media.Empty}, nil
	}

	ct, mt := negotiateContentType(accept, res)
	switch {
	case ct.IsEmpty():
		return negotiation{contentType: media.Empty}, newInvalidRequestErrorf(
			"none of requests content type(s) are supported: %q", accept)
	case !ct.IsPrecise():
		return negotiation{contentType: media.GetRandom(ct.String()), mediaType: mt, reason: reasonWildcard}, nil
	case accept == "" || accept == "*":
		return negotiation{contentType: ct, mediaType: mt, reason: reasonNoAccept}, nil
	}

	return negotiation{contentType: ct, mediaType: mt, reason: reasonAccept}, nil
}

// step describes the choice as a trace step
func (n negotiation) step(accept string) TraceStep {
	step := TraceStep{Kind: TraceContentType, ContentType: n.contentType.String(), Reason: n.reason, Accept: accept}
	if n.mediaType != nil {
		step.Matched = n.mediaType.ContentType.String()
	}
	return step
}

func negotiateContentType(accept string, res *Response) (media.ContentType, *MediaType) {
	if accept == "" || accept == "*" {
		accept = "*/*"
	}

	best := media.Empty
	bestSpec := media.Empty
	var bestMediaType *MediaType
	bestQ := -1.0
	for _, spec := range parseAccept(accept) {
		for _, mt := range res.Content {
			if spec.Match(mt.ContentType) {
				if bestQ > spec.Q {
					continue
				}
				if best.IsPrecise() {
					continue
				}
				if bestSpec.IsPrecise() && !spec.IsPrecise() {
					// a wildcard doesn't replace a type the client named
					continue
				}
				if !best.IsEmpty() && len(best.Parameters) > len(mt.ContentType.Parameters) {
					continue
				}
				best = mt.ContentType
				bestQ = spec.Q
				bestSpec = spec
				bestMediaType = mt
			}
		}
	}

	if best.IsEmpty() || best.IsPrecise() {
		return best, bestMediaType
	}

	// a range the client named is narrower than the one of the specification
	chosen := best
	if !bestSpec.IsAny() {
		chosen = bestSpec
	}
	switch {
	case chosen.IsAny():
		return media.Default, bestMediaType
	case chosen.IsRange() && chosen.Match(media.Default) && !bestMediaType.Schema.CanOnlyBeString():
		// A random type of application/* fits an object only by chance (the encoder writes objects
		// as JSON, XML and YAML), JSON holds every value. A string keeps the random type: its body
		// is sent as it is, JSON quotes would break a download (application/* with format binary).
		return media.Default, bestMediaType
	}

	return chosen, bestMediaType
}

func parseAccept(s string) []media.ContentType {
	var ret []media.ContentType
	for _, v := range strings.Split(s, ",") {
		ret = append(ret, media.ParseContentType(strings.TrimSpace(v)))
	}
	return ret
}
