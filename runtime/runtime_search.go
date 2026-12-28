package runtime

import (
	"mokapi/config/dynamic"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/runtime/search"
	"path/filepath"
	"strings"
)

type config struct {
	Type          string `json:"type"`
	Discriminator string `json:"discriminator"`
	Provider      string `json:"provider"`
	Name          string `json:"name"`
	Id            string `json:"id"`
	Data          string `json:"data"`
	Source        string `json:"source"`
}

// index adds a used file to the search index, or updates its entry after a load. The caller holds
// a.m, so a removed file can't be added again.
func (a *App) index(f *dynamic.Config) {
	if !a.cfg.Api.Search.Enabled {
		return
	}
	state := f.LoadState()
	key := f.Info.Key()
	if state == nil || a.indexed[key] == state {
		return
	}
	a.indexed[key] = state

	data := config{
		Type:          "config",
		Discriminator: "config",
		Provider:      state.Info.Provider,
		Name:          state.Info.Path(),
		Id:            key,
		Data:          string(state.Raw),
	}

	switch f.Data().(type) {
	case *openapi.Config:
		data.Source = "OpenAPI"
	case *asyncapi3.Config:
		data.Source = "AsyncAPI"
	case *directory.Config:
		data.Source = "LDAP"
	case *mail.Config:
		data.Source = "Mail"
	default:
		ext := filepath.Ext(state.Info.Path())
		switch ext {
		case ".js", ".ts":
			data.Source = "JavaScript"
		case ".ldif":
			data.Source = "LDIF"
		}
	}

	a.searchIndex.Add(key, data)
}

// unindex removes a file from the search index. The caller holds a.m.
func (a *App) unindex(key string) {
	if _, ok := a.indexed[key]; ok {
		delete(a.indexed, key)
		a.searchIndex.Delete(key)
	}
}

func getConfigSearchResult(fields map[string]string, _ []string) (search.ResultItem, error) {
	return search.ResultItem{
		Type:   "Config",
		Domain: strings.ToUpper(fields["provider"]),
		Title:  fields["name"],
		Params: map[string]string{
			"type":   "config",
			"id":     fields["id"],
			"source": fields["source"],
		},
	}, nil
}

func BuildDescription(max int, values ...string) string {
	seen := map[string]bool{}
	var parts []string

	for _, v := range values {
		v = normalize(v)

		if v == "" || seen[v] {
			continue
		}

		seen[v] = true
		parts = append(parts, v)
	}

	return truncateWords(strings.Join(parts, " "), max)
}

func truncateWords(s string, max int) string {
	if len(s) <= max {
		return s
	}

	words := strings.Fields(s)
	var result strings.Builder
	for _, w := range words {
		next := w
		if result.Len() > 0 {
			next = " " + w
		}

		if result.Len()+len(next) > max {
			break
		}
		result.WriteString(next)
	}

	r := result.String()
	if r != s {
		r += "..."
	}
	return r
}

func normalize(s string) string {
	s = strings.TrimSpace(s)

	// Replace line breaks/tabs with spaces
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")

	// Collapse multiple spaces
	s = strings.Join(strings.Fields(s), " ")

	return s
}
