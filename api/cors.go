package api

import (
	"fmt"
	"mokapi/config/static"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

// corsPolicy decides which web pages may use the API server from a browser. CORS headers alone
// don't stop a simple request (e.g. a text/plain POST) from running, so a request from a
// foreign origin is rejected before any handler runs.
type corsPolicy struct {
	origins  []string
	allowAll bool
}

func newCorsPolicy(cfg static.Cors) corsPolicy {
	return corsPolicy{
		origins:  cfg.Origins,
		allowAll: slices.Contains(cfg.Origins, "*"),
	}
}

// guard rejects a request from an origin that is not allowed with 403 and reports whether
// the request may proceed.
func (p corsPolicy) guard(w http.ResponseWriter, r *http.Request) bool {
	if p.allowAll {
		return true
	}
	// the answer depends on the Origin header, so caches must not share it between origins
	w.Header().Set("Vary", "Origin")
	if p.allows(r) {
		return true
	}
	origin := r.Header.Get("Origin")
	log.Infof("API request rejected: origin %v is not allowed", origin)
	http.Error(w, fmt.Sprintf("origin %v is not allowed", origin), http.StatusForbidden)
	return false
}

func (p corsPolicy) allows(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || p.isListed(origin) {
		return true
	}
	// The API server never runs TLS, so the dashboard's own origin always has the scheme http.
	return strings.EqualFold(origin, "http://"+r.Host)
}

func (p corsPolicy) isListed(origin string) bool {
	return slices.ContainsFunc(p.origins, func(o string) bool { return strings.EqualFold(o, origin) })
}

// allowOrigin sets Access-Control-Allow-Origin for a request that passed guard.
func (p corsPolicy) allowOrigin(w http.ResponseWriter, origin string) {
	switch {
	case p.allowAll:
		w.Header().Set("Access-Control-Allow-Origin", "*")
	case origin != "":
		w.Header().Set("Access-Control-Allow-Origin", origin)
	}
}

// allowPlayground decides whether a request may run code in Mokapi. Unlike the rest of the API,
// the playground ignores "*": the request must come without an Origin header, from the origin of
// the API server or from a listed origin (allows, which never matches "*"), and it must address
// the API server as localhost, a loopback address or the host of a listed origin. The Host check
// stops DNS rebinding, where a foreign page is its own "same origin" on the address of the API server.
func (p corsPolicy) allowPlayground(r *http.Request) error {
	if !p.allows(r) {
		return fmt.Errorf("origin %v is not allowed to use the playground, add it to api.cors.origins", r.Header.Get("Origin"))
	}
	if !p.isLocalOrListedHost(r.Host) {
		return fmt.Errorf("host %v is not allowed to use the playground, add its origin to api.cors.origins", r.Host)
	}
	return nil
}

func (p corsPolicy) isLocalOrListedHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
	}
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return slices.ContainsFunc(p.origins, func(o string) bool {
		u, err := url.Parse(o)
		return err == nil && strings.EqualFold(u.Hostname(), host)
	})
}
