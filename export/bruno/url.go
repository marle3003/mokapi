package bruno

import (
	"fmt"
	"net"
	"net/url"
	"path"
	"strings"
)

// ResolveURL completes a server URL with the base URL when the server has no hostname
// (e.g. ":8080" or "/api"). A port of the server is kept. Without a base URL, rawURL is returned as is.
func ResolveURL(rawURL, baseUrl, defaultScheme string) (string, error) {
	if baseUrl == "" {
		return rawURL, nil
	}

	base, err := parseBaseUrl(baseUrl)
	if err != nil {
		return "", fmt.Errorf("invalid baseUrl: %w", err)
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	if u.Hostname() == "" {
		if port := u.Port(); port != "" {
			u.Host = net.JoinHostPort(base.Hostname(), port)
		} else {
			u.Host = base.Host
		}
		u.Path = path.Join(base.Path, u.Path)
	}

	if u.Scheme == "" {
		u.Scheme = defaultScheme
	}

	s := strings.TrimSuffix(u.String(), "/")

	return s, nil
}

func parseBaseUrl(baseUrl string) (*url.URL, error) {
	if !strings.Contains(baseUrl, "://") {
		baseUrl = "http://" + baseUrl
	}

	u, err := url.Parse(baseUrl)
	if err != nil {
		return nil, fmt.Errorf("invalid base url %q: %w", baseUrl, err)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("invalid base url %q: no hostname", baseUrl)
	}
	return u, nil
}
