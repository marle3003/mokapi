package bruno

import (
	"fmt"
	"strings"
)

const maxEnvironmentNameLength = 45

// Server is an API server that becomes an environment of the collection.
type Server struct {
	// PreferredName is used as environment name (slugged) if not empty,
	// otherwise the name is derived from BaseUrl.
	PreferredName string
	Description   string
	BaseUrl       string
}

// SetServers adds an environment with variable baseUrl for each server. The first server is also
// the default of all requests.
func (c *Collection) SetServers(servers []Server) {
	if len(servers) == 0 {
		return
	}

	preferred := make([]string, len(servers))
	urls := make([]string, len(servers))
	for i, s := range servers {
		preferred[i] = s.PreferredName
		urls[i] = s.BaseUrl
	}
	names := EnvironmentNames(preferred, urls)

	c.Config = &Config{}
	for i, s := range servers {
		baseUrl := Variable{Name: "baseUrl", Value: s.BaseUrl}
		if i == 0 {
			c.Request = &RequestDefault{Variables: []Variable{baseUrl}}
		}
		c.Config.Environments = append(c.Config.Environments, Environment{
			Name:        names[i],
			Description: s.Description,
			Variables:   []Variable{baseUrl},
		})
	}
}

// EnvironmentNames returns a unique name for each URL. A preferred name wins, for the others
// the name is derived from the part of the URL that differs.
func EnvironmentNames(preferred []string, resolvedURLs []string) []string {
	names := make([]string, len(preferred))

	for i, p := range preferred {
		names[i] = format(p, maxEnvironmentNameLength)
	}

	// remove common prefix for the rest
	prefix := longestCommonPrefix(resolvedURLs)
	if prefix != "" {
		for i, name := range names {
			if name != "" {
				continue
			}
			trimmed := strings.TrimPrefix(resolvedURLs[i], prefix)
			names[i] = format(trimmed, maxEnvironmentNameLength)
		}
	} else {
		urls := removeScheme(resolvedURLs)
		for i, name := range names {
			if name != "" {
				continue
			}
			names[i] = format(urls[i], maxEnvironmentNameLength)
		}
	}

	return uniqueNames(names)
}

// removeScheme strips the scheme if all URLs share the same http or ws scheme.
func removeScheme(urls []string) []string {
	for _, scheme := range []string{"http", "https", "ws", "wss"} {
		if stripped := tryRemoveScheme(urls, scheme); stripped != nil {
			return stripped
		}
	}
	return urls
}

func longestCommonPrefix(strs []string) string {
	if len(strs) == 0 {
		return ""
	}

	prefix := strs[0]
	for _, s := range strs[1:] {
		for !strings.HasPrefix(s, prefix) {
			prefix = prefix[:len(prefix)-1]
			if prefix == "" {
				return ""
			}
		}

		if strings.TrimPrefix(s, prefix) == "" {
			return ""
		}

		if !strings.HasSuffix(prefix, "://") {
			prefix = strings.TrimSuffix(prefix, "/")
		}
	}

	if strings.TrimPrefix(strs[0], prefix) == "" {
		return ""
	}

	return prefix
}

func format(s string, maxLen int) string {
	if s == "" {
		return ""
	}

	if idx := strings.IndexAny(s, "\n\r"); idx != -1 {
		s = s[:idx]
	}

	s = strings.ToLower(s)
	var b strings.Builder
	skipNextDash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.':
			b.WriteRune(r)
			skipNextDash = false
		default:
			if !skipNextDash {
				b.WriteRune('-')
				skipNextDash = true
			}
		}
	}
	s = strings.Trim(b.String(), "-")

	if len(s) > maxLen {
		s = s[:maxLen]
		if idx := strings.LastIndex(s, "-"); idx > maxLen/2 {
			s = s[:idx]
		}
		s = strings.Trim(s, "-")
	}
	return s
}

func uniqueNames(names []string) []string {
	seen := map[string]int{}
	result := make([]string, len(names))
	for i, n := range names {
		if n == "" {
			n = "env"
		}
		seen[n]++
		if seen[n] == 1 {
			result[i] = n
		} else {
			result[i] = fmt.Sprintf("%s-%d", strings.TrimSuffix(n, "-"), seen[n])
		}
	}
	return result
}

func tryRemoveScheme(urls []string, scheme string) []string {
	results := make([]string, len(urls))
	prefix := scheme + "://"
	for i, u := range urls {
		if !strings.HasPrefix(u, prefix) {
			return nil
		}
		results[i] = strings.TrimPrefix(u, prefix)
	}
	return results
}
