package openapi

import (
	"fmt"
	"maps"
	"mokapi/export/bruno"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/encoding"
	"mokapi/schema/json/generator"
	"mokapi/version"
	"slices"
	"strings"

	log "github.com/sirupsen/logrus"
)

type FolderArrangement int

const (
	TagsFolderArrangement FolderArrangement = iota
	PathFolderArrangement
)

type HttpItemName int

const (
	SummaryHttpItemName HttpItemName = iota
	PathHttpItemName
)

type BrunoExportOptions struct {
	FolderArrangement FolderArrangement
	HttpItemName      HttpItemName
	BaseUrl           string
}

func (c *Config) ExportBruno(opt BrunoExportOptions) (bruno.Collection, error) {
	e := bruno.Collection{
		Version: new(version.New("1.0.0")),
		Info: bruno.Info{
			Name:    c.Info.Name,
			Summary: c.Info.Summary,
			Version: c.Info.Version,
		},
		Bundled: true,
	}
	if c.Info.Contact != nil {
		e.Info.Authors = append(e.Info.Authors, bruno.Author{
			Name:  c.Info.Contact.Name,
			Email: c.Info.Contact.Email,
			Url:   c.Info.Contact.Url,
		})
	}

	var servers []bruno.Server
	for _, server := range c.Servers {
		u, err := bruno.ResolveURL(server.Url, opt.BaseUrl, "http")
		if err != nil {
			log.Debugf("failed to parse url %s: %s", server.Url, err)
			continue
		}
		servers = append(servers, bruno.Server{
			PreferredName: server.Description,
			Description:   server.Description,
			BaseUrl:       u,
		})
	}
	e.SetServers(servers)

	if c.Paths != nil && c.Paths.Len() > 0 {
		var items []any
		switch opt.FolderArrangement {
		case PathFolderArrangement:
			items = groupByPath(c.Paths, opt)
		default:
			items = groupByTag(c.Paths, tagsByName(c.Tags), opt)
		}

		if len(items) > 0 {
			e.Items = items
		}
	}

	return e, nil
}

type BrunoHttpItemNameFunc func(op *Operation, opt BrunoExportOptions) string

func buildItems(operations []*Operation, seq int, opt BrunoExportOptions, getItemName BrunoHttpItemNameFunc) []any {
	var items []any

	for _, o := range operations {
		pi := o.Path
		path := pi.Path
		method := o.Method

		name := fmt.Sprintf("%s %s", method, getItemName(o, opt))
		item := bruno.HttpItem{
			Info: &bruno.HttpInfo{
				Name:        name,
				Description: getBrunoItemDescription(o),
				Type:        "http",
				Sequence:    seq,
			},
			Http: &bruno.HttpDetail{
				Method:  method,
				Url:     "{{baseUrl}}" + path,
				Headers: nil,
				Params:  nil,
				Body:    nil,
			},
		}

		reqPath := strings.Split(path, "/")
		for i, seg := range reqPath {
			reqPath[i] = strings.Trim(seg, "{}")
		}

		params := append(pi.Parameters, o.Parameters...)
		buildParams(item.Http, params, reqPath)

		if o.RequestBody != nil && o.RequestBody.Value != nil {
			rb := o.RequestBody.Value
			var result []bruno.HttpRequestBodyVariant

			keys := slices.Collect(maps.Keys(rb.Content))
			slices.SortFunc(keys, func(a, b string) int {
				return strings.Compare(a, b)
			})

			for _, key := range keys {
				mt := rb.Content[key]
				typeName := "text"
				ct := media.ParseContentType(key)
				if ct.Subtype == "json" {
					typeName = "json"
				}
				if ct.Subtype == "xml" {
					typeName = "xml"
				}

				var b []byte
				s := schema.ConvertToJsonSchema(mt.Schema)
				v, err := generator.New(&generator.Request{Path: reqPath, Schema: s})
				if err != nil {
					log.Debugf("failed to create random data for body at %s %s: %v", method, reqPath, err)
				} else {
					b, err = encoding.NewEncoder(s).Write(v, ct)
				}

				result = append(result, bruno.HttpRequestBodyVariant{
					Title: key,
					Body: bruno.HttpRequestBodyRaw{
						Type: typeName,
						Data: string(b),
					},
				})
				if len(result) == 1 && rb.IsRequired() {
					result[0].Selected = true
				}
			}

			if len(result) > 1 {
				item.Http.Body = &bruno.HttpRequestBody{
					Variant: result,
				}
			} else if len(result) == 1 {
				item.Http.Body = &bruno.HttpRequestBody{
					Body: &result[0].Body,
				}
			}
		}

		items = append(items, item)
		seq++
	}
	return items
}

func getBrunoItemName(op *Operation, opt BrunoExportOptions) string {
	switch opt.HttpItemName {
	case PathHttpItemName:
		return op.Path.Path
	default:
		if s := strings.TrimSpace(op.Summary); s != "" {
			return s
		}
		if op.OperationId != "" {
			return op.OperationId
		}
		if s := strings.TrimSpace(op.Path.Summary); s != "" {
			return s
		}
		return op.Path.Path
	}
}

func getBrunoItemDescription(op *Operation) string {
	if op.Description != "" {
		return op.Description
	}
	return op.Path.Description
}
