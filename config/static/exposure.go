package static

import (
	"fmt"
	"mokapi/config/tls"
	"net/url"
	"reflect"
	"regexp"
	"strings"
)

// Masked is shown instead of a value that can't be shown.
const Masked = "••••••"

// Class tells what of the value of a field may leave Mokapi, e.g. in the response of the dashboard API.
// Every field that holds a value has one, in its tag expose. The API answers every origin, so the masking is the
// only protection of a secret and a value without a class is masked.
type Class string

const (
	// ClassPlain is shown as it is.
	ClassPlain Class = "plain"
	// ClassPath is a file, directory or package. It is shown as it is, but a URL in it is masked like a ClassUrl.
	ClassPath Class = "path"
	// ClassUrl is shown without user, password, the values of the query and the fragment.
	// A value that is not a URL with a scheme is masked.
	ClassUrl Class = "url"
	// ClassMaterial is the path of a file, or the content of a key or certificate. The content is masked, also
	// of a certificate because it may contain the private key.
	ClassMaterial Class = "material"
	// ClassCount shows the number and size of an inline config.
	ClassCount Class = "count"
)

// optionConfigDir is an option of ClassMaterial: a path starting with ./ is relative to the directory of the config file.
const optionConfigDir = "config-dir"

// ClassOf returns the class of a field. It is false if the field has none or an unknown one.
func ClassOf(field reflect.StructField) (Class, bool) {
	class, _, ok := classAndOptions(field)
	return class, ok
}

func classAndOptions(field reflect.StructField) (Class, []string, bool) {
	tag, _ := field.Tag.Lookup("expose")
	parts := strings.Split(tag, ",")
	switch class := Class(parts[0]); class {
	case ClassPlain, ClassPath, ClassUrl, ClassMaterial, ClassCount:
		return class, parts[1:], true
	}
	return "", nil, false
}

// Exposed is what may be shown of a value. Secret tells that something was masked.
type Exposed struct {
	Value  string
	Secret bool
}

// Exposure masks values of the config. The unmasked value must not be passed on.
type Exposure struct {
	// certificateDir is where Mokapi looks for the files of static certificates
	certificateDir string
}

func NewExposure(cfg *Config) Exposure {
	return Exposure{certificateDir: cfg.CertificateDir()}
}

// Expose returns what to show of the raw value of a field. A field without a class, e.g. the zero value, masks it.
func (e Exposure) Expose(field reflect.StructField, raw string) Exposed {
	if raw == "" {
		return Exposed{}
	}

	class, options, ok := classAndOptions(field)
	if !ok {
		return Exposed{Value: Masked, Secret: true}
	}

	var shown string
	switch class {
	case ClassPlain:
		shown = raw
	case ClassPath:
		shown = maskReference(raw, true)
	case ClassUrl:
		shown = maskReference(raw, false)
	case ClassMaterial:
		shown = e.maskMaterial(raw, options)
	case ClassCount:
		return Exposed{Value: describeInlineConfig(raw), Secret: true}
	}
	return Exposed{Value: shown, Secret: shown != raw}
}

// ExposeFileReference is Expose for a value like file:///key.pem of a flag or environment variable. The binder replaced it by the
// content of the file at path, so the value is a path. It reads the file without the directory of the config file.
func (e Exposure) ExposeFileReference(field reflect.StructField, raw, path string) Exposed {
	if class, _, ok := classAndOptions(field); ok && class == ClassMaterial {
		if _, exists := tls.FileOrContent(path).ExistingPath(""); exists {
			return Exposed{Value: raw}
		}
		return Exposed{Value: Masked, Secret: true}
	}
	return e.Expose(field, raw)
}

// maskMaterial shows a path of a file that exists, checked as Mokapi does when it reads it. Anything else is content.
func (e Exposure) maskMaterial(raw string, options []string) string {
	dir := ""
	for _, o := range options {
		if o == optionConfigDir {
			dir = e.certificateDir
		}
	}
	if _, ok := tls.FileOrContent(raw).ExistingPath(dir); ok {
		return raw
	}
	return Masked
}

func describeInlineConfig(raw string) string {
	size := len(raw)
	switch {
	case size < 1<<10:
		return fmt.Sprintf("1 inline config, %d bytes", size)
	case size < 1<<20:
		return fmt.Sprintf("1 inline config, %.1f KB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("1 inline config, %.1f MB", float64(size)/(1<<20))
	}
}

// itemSeparators separate the items of a list that is given as one value
var itemSeparators = regexp.MustCompile(`[\s,]+`)

// urlStart is the start of an absolute URL
var urlStart = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// maskReference masks a value that is one URL, or for a name also one or several names. Text that is cut at a
// comma or space can cut a user or password apart, so a URL is never split: a value with a URL is masked as a
// whole unless it is exactly one URL at its start without whitespace. A value with several URLs is masked as a whole.
func maskReference(raw string, bare bool) string {
	switch strings.Count(raw, "://") {
	case 0:
		if bare {
			return maskNames(raw)
		}
		return maskUrl(raw, false)
	case 1:
		if urlStart.MatchString(raw) && !strings.ContainsAny(raw, " \t\r\n") {
			return maskUrl(raw, bare)
		}
	}
	return Masked
}

// maskNames shows names of files or packages, or a list of them, as they are. If one item isn't a name, e.g. user:pw@proxy,
// the whole value is masked, because the separator could have cut a secret apart.
func maskNames(raw string) string {
	for _, item := range itemSeparators.Split(raw, -1) {
		if maskUrl(item, true) != item {
			return Masked
		}
	}
	return raw
}

// queryName is the name of a query parameter. Anything else could be a secret, then the whole query is masked.
var queryName = regexp.MustCompile(`^[A-Za-z0-9_.\[\]%-]+$`)

// maskUrl removes what is secret from a URL: user, password, the values of the query and the fragment.
// A value that is not a URL with a scheme is masked. With bare set, a file name or package name without
// scheme, host, user, query and fragment is not a URL but a name, and is shown as it is.
func maskUrl(item string, bare bool) string {
	if item == "" {
		return ""
	}

	u, err := url.Parse(item)
	if err != nil {
		return Masked
	}

	if u.Scheme == "" {
		if bare && u.Host == "" && !hasSecretParts(u) {
			return item
		}
		return Masked
	}
	// the part after the scheme is not split up, so there is no telling where a user or password is
	if u.Opaque != "" {
		if bare && isWindowsPath(u) {
			return item
		}
		return Masked
	}

	// a @ after the authority means the URL was cut at a / ? or # of a password, so host and path are not what they seem
	if strings.Contains(u.EscapedPath()+u.RawQuery+u.EscapedFragment(), "@") {
		return Masked
	}
	if !hasSecretParts(u) {
		return item
	}
	u.User = nil
	u.Fragment, u.RawFragment = "", ""
	u.RawQuery = maskQuery(u.RawQuery)
	u.ForceQuery = false
	return u.String()
}

// hasSecretParts is true for a URL with a user, a query or a fragment.
func hasSecretParts(u *url.URL) bool {
	return u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != ""
}

// isWindowsPath is true for C:\dir\file: the drive is the scheme and the rest is not split up.
func isWindowsPath(u *url.URL) bool {
	return len(u.Scheme) == 1 && strings.HasPrefix(u.Opaque, `\`)
}

// maskQuery keeps the names of the parameters and masks their values.
func maskQuery(query string) string {
	if query == "" {
		return ""
	}
	params := strings.Split(query, "&")
	for i, param := range params {
		name, _, found := strings.Cut(param, "=")
		if !found || !queryName.MatchString(name) {
			return Masked
		}
		params[i] = name + "=" + Masked
	}
	return strings.Join(params, "&")
}
