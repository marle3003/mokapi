package static

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/config/tls"
	"net/url"
	"path"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Log              MokApiLog         `json:"log" yaml:"log"`
	ConfigFile       string            `json:"-" yaml:"-" flag:"config-file" expose:"plain"`
	Providers        Providers         `json:"providers" yaml:"providers"`
	Api              Api               `json:"api" yaml:"api"`
	Health           Health            `json:"health" yaml:"health"`
	Mcp              Mcp               `json:"mcp" yaml:"mcp"`
	RootCaCert       tls.FileOrContent `json:"rootCaCert" yaml:"rootCaCert" name:"root-ca-cert" expose:"material"`
	RootCaKey        tls.FileOrContent `json:"rootCaKey" yaml:"rootCaKey" name:"root-ca-key" expose:"material"`
	Configs          Configs           `json:"configs" yaml:"configs" explode:"config" expose:"count"`
	Help             bool              `json:"-" yaml:"-" aliases:"h" expose:"plain"`
	GenerateSkeleton any               `json:"-" yaml:"-" flag:"generate-cli-skeleton" expose:"plain"`
	Features         []string          `json:"-" yaml:"-" explode:"feature" expose:"plain"`
	Version          bool              `json:"-" yaml:"-" aliases:"v" expose:"plain"`
	Event            Event             `json:"event" yaml:"event"`
	Certificates     CertificateStore  `json:"certificates" yaml:"certificates"`
	DataGen          DataGen           `json:"data-gen" yaml:"data-gen" name:"data-gen"`
	JavaScript       JavaScript        `json:"javascript" yaml:"javascript"`
	Args             []string          `json:"args" yaml:"-" aliases:"args" expose:"path"` // positional arguments
}

// CertificateDir is the directory that a path starting with ./ in a static certificate is relative to.
func (c *Config) CertificateDir() string {
	return path.Dir(c.ConfigFile)
}

func NewConfig() *Config {
	cfg := &Config{}
	cfg.Log = MokApiLog{Level: "info", Format: "text"}

	cfg.Api.Port = 8080
	cfg.Api.Dashboard = true
	cfg.Api.Search.Enabled = true
	cfg.Api.Search.NumIndexWorker = 2
	cfg.Api.Cors.Origins = []string{"*"}

	cfg.Health.Enabled = true
	cfg.Health.Port = 8080
	cfg.Health.Path = "/health"

	cfg.Mcp = Mcp{
		Server: McpServer{
			Enabled: true,
			Port:    8080,
			Path:    "/mcp",
		},
	}

	cfg.Providers.File.SkipPrefix = []string{"_"}
	cfg.Event.Store = map[string]Store{"default": {Size: defaultEventStoreSize, StreamSize: defaultEventStoreStreamSize}}
	cfg.DataGen.OptionalProperties = "0.85"
	return cfg
}

type MokApiLog struct {
	Level  string `expose:"plain"`
	Format string `expose:"plain"`
}

type Providers struct {
	File FileProvider
	Git  GitProvider
	Http HttpProvider
	Npm  NpmProvider
}

type Api struct {
	Port      int    `expose:"plain"`
	Path      string `expose:"plain"`
	Base      string `expose:"plain"`
	Dashboard bool   `expose:"plain"`
	// Playground enables running scripts from the dashboard. They run with the rights of the Mokapi process.
	Playground bool `expose:"plain"`
	Search     Search
	Cors       Cors
}

// Cors restricts which web pages may use the API server from a browser.
type Cors struct {
	// Origins lists the allowed origins as scheme://host[:port]. "*" allows all.
	Origins []string `expose:"plain"`
}

type Search struct {
	Enabled        bool   `expose:"plain"`
	IndexPath      string `yaml:"indexPath" json:"indexPath" flag:"index-path" expose:"plain"`
	InMemory       bool   `yaml:"inMemory" json:"inMemory" flag:"in-memory" expose:"plain"`
	NumIndexWorker int    `yaml:"-" json:"-" expose:"plain"`
}

type FileProvider struct {
	// Filenames are the positional arguments that are not a URL, so a value that looks like one has to be masked
	Filenames   []string     `aliases:"filename" explode:"filename" expose:"path"`
	Directories []FileConfig `aliases:"directory" explode:"directory" expose:"plain"`
	SkipPrefix  []string     `yaml:"skipPrefix" json:"skipPrefix" flag:"skip-prefix" expose:"plain"`
	Include     []string     `expose:"plain"`
	Exclude     []string     `expose:"plain"`
}

type FileConfig struct {
	Path    string   `expose:"plain"`
	Include []string `expose:"plain"`
	Exclude []string `expose:"plain"`
}

type GitProvider struct {
	Urls         []string `explode:"url" expose:"url"`
	PullInterval string   `yaml:"pullInterval" json:"pullInterval" name:"pull-interval" expose:"plain"`
	TempDir      string   `yaml:"tempDir" json:"tempDir" name:"temp-dir" expose:"plain"`

	Repositories []GitRepo `explode:"repository"`
}

type GitRepo struct {
	Url string `expose:"url"`
	// Specifies an allow list of files to include in mokapi
	Files []string `explode:"file" expose:"plain"`
	// Specifies an array of filenames pr pattern to include in mokapi
	Include      []string `expose:"plain"`
	Auth         *GitAuth
	PullInterval string `yaml:"pullInterval" name:"pull-interval" expose:"plain"`
}

type GitAuth struct {
	GitHub *GitHubAuth `yaml:"gitHub,github"`
}

type GitHubAuth struct {
	AppId          int64             `yaml:"appId" expose:"plain"`
	InstallationId int64             `yaml:"installationId" expose:"plain"`
	PrivateKey     tls.FileOrContent `yaml:"privateKey" expose:"material"`
}

type HttpProvider struct {
	Urls          []string          `explode:"url" expose:"url"`
	PollInterval  string            `yaml:"pollInterval" name:"poll-interval" expose:"plain"`
	PollTimeout   string            `yaml:"pollTimeout" name:"poll-timeout" expose:"plain"`
	Proxy         string            `expose:"url"`
	TlsSkipVerify bool              `yaml:"tlsSkipVerify" flag:"tls-skip-verify" expose:"plain"`
	Ca            tls.FileOrContent `yaml:"ca" expose:"material"`
}

type NpmProvider struct {
	GlobalFolders []string     `yaml:"globalFolders" name:"global-folders" explode:"global-folder" expose:"plain"`
	Packages      []NpmPackage `explode:"package"`
}

type NpmPackage struct {
	// Name is a package name, or the positional argument npm://...
	Name string `expose:"path"`
	// Specifies an allow list of files to include in mokapi
	Files []string `explode:"file" expose:"plain"`
	// Specifies an array of filenames pr pattern to include in mokapi
	Include []string `expose:"plain"`
}

const (
	defaultEventStoreSize       = 100
	defaultEventStoreStreamSize = 1000
)

type Event struct {
	Store map[string]Store
}

type Store struct {
	// Size is the maximum number of events per API and per path
	Size int64 `expose:"plain"`
	// StreamSize is the maximum number of HTTP stream messages kept per path
	StreamSize int64 `yaml:"streamSize" json:"streamSize" name:"stream-size" expose:"plain"`
}

// SizeOrigin tells where the size of an event store comes from.
type SizeOrigin string

const (
	// SizeFromApi is the entry of the API itself
	SizeFromApi SizeOrigin = "api"
	// SizeFromDefault is the entry "default"
	SizeFromDefault SizeOrigin = "default"
	// SizeFromBuiltIn is the value that is built in, no entry sets it
	SizeFromBuiltIn SizeOrigin = "builtin"
)

// SizeOf returns the event store size of an API: its own entry, else the default entry, else the
// built-in value.
func (e Event) SizeOf(api string) int64 {
	size, _ := e.sizeOf(api, sizeField, defaultEventStoreSize)
	return size
}

// SizeOriginOf tells where SizeOf gets its value for the API from.
func (e Event) SizeOriginOf(api string) SizeOrigin {
	_, origin := e.sizeOf(api, sizeField, defaultEventStoreSize)
	return origin
}

// StreamSizeOf returns the stream message store size of an API, resolved like SizeOf.
func (e Event) StreamSizeOf(api string) int64 {
	size, _ := e.sizeOf(api, streamSizeField, defaultEventStoreStreamSize)
	return size
}

func sizeField(s Store) int64       { return s.Size }
func streamSizeField(s Store) int64 { return s.StreamSize }

// sizeOf resolves each field of a store entry on its own, so an entry that sets only one of them
// takes the other from the default entry. A value of 0 or less counts as not set.
func (e Event) sizeOf(api string, field func(Store) int64, builtIn int64) (int64, SizeOrigin) {
	// the entry "default" is the default, not an entry of an API
	if api != "default" {
		if v := field(e.Store[api]); v > 0 {
			return v, SizeFromApi
		}
	}
	if v := field(e.Store["default"]); v > 0 {
		return v, SizeFromDefault
	}
	return builtIn, SizeFromBuiltIn
}

type Configs []string

type CertificateStore struct {
	Static []Certificate
}

type Certificate struct {
	Cert tls.FileOrContent `yaml:"cert" json:"cert" expose:"material,config-dir"`
	Key  tls.FileOrContent `yaml:"key" json:"key" expose:"material,config-dir"`
}

type DataGen struct {
	OptionalProperties string `yaml:"optionalProperties" json:"optionalProperties" name:"optional-properties" expose:"plain"`
}

func (c *Configs) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); ok && delim != '[' {
		return fmt.Errorf("unexpected token %s; expected '['", token)
	}
	for {
		msg := json.RawMessage{}
		err = dec.Decode(&msg)
		if err != nil {
			return err
		}
		*c = append(*c, string(msg))

		token, err = dec.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok && delim == ']' {
			return nil
		}

	}
}

func (c *Config) Parse() error {
	if err := c.Api.Cors.parse(); err != nil {
		return err
	}
	for _, arg := range c.Args {
		u, err := url.Parse(arg)
		if err != nil {
			return err
		}
		switch u.Scheme {
		case "http", "https":
			c.Providers.Http.Urls = append(c.Providers.Http.Urls, u.String())
		case "git+https", "git+http":
			c.Providers.Git.Urls = append(c.Providers.Git.Urls, strings.TrimPrefix(u.String(), "git+"))
		case "npm":
			c.Providers.Npm.Packages = append(c.Providers.Npm.Packages, NpmPackage{Name: u.String()})
		case "":
			c.Providers.File.Filenames = append(c.Providers.File.Filenames, arg)
		default:
			if u.Opaque != "" {
				c.Providers.File.Filenames = append(c.Providers.File.Filenames, arg)
			} else {
				return fmt.Errorf("positional argument is not supported: %v", arg)
			}
		}
	}
	return nil
}

// parse removes a trailing slash from each origin and rejects entries that are not of the
// form scheme://host[:port]. A browser sends exactly this form in the Origin header.
func (c *Cors) parse() error {
	origins := make([]string, 0, len(c.Origins))
	for _, origin := range c.Origins {
		normalized := strings.TrimSuffix(origin, "/")
		if normalized != "*" && !isOrigin(normalized) {
			return fmt.Errorf("invalid api cors origin '%v': expected scheme://host[:port]", origin)
		}
		origins = append(origins, normalized)
	}
	c.Origins = origins
	return nil
}

func isOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	// a host with '*' or ',' would only match by accident, e.g. "a, b" in an environment variable
	return strings.EqualFold(s, u.Scheme+"://"+u.Host) && !strings.ContainsAny(u.Host, "*,")
}

func (d *DataGen) OptionalPropertiesProbability() float64 {
	defaultValue := 0.85

	if d.OptionalProperties == "" {
		return defaultValue
	}

	switch strings.ToLower(d.OptionalProperties) {
	case "always":
		return 1.0
	case "never":
		return 0.0
	case "often":
		return 0.85
	case "sometimes":
		return 0.5
	case "rarely":
		return 0.15
	}
	f, err := strconv.ParseFloat(d.OptionalProperties, 64)
	if err != nil {
		log.Warnf("Invalid data generator optional properties value '%v': using %v", d.OptionalProperties, defaultValue)
		return defaultValue
	}
	return f
}

func (fc *FileConfig) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		fc.Path = value.Value
		return nil
	}
	type alias FileConfig
	tmp := alias(*fc)
	err := value.Decode(&tmp)
	if err != nil {
		return err
	}
	*fc = FileConfig(tmp)
	return nil
}

func (fc *FileConfig) UnmarshalJSON(b []byte) error {
	switch b[0] {
	case '"':
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		fc.Path = s
		return nil
	case '{':
		dec := json.NewDecoder(bytes.NewReader(b))
		type alias FileConfig
		tmp := alias(*fc)
		err := dec.Decode(&tmp)
		if err != nil {
			return err
		}
		*fc = FileConfig(tmp)
		return nil
	default:
		return fmt.Errorf("unexpected JSON type: %s", string(b))
	}
}

func (fc *FileConfig) Set(v any) error {
	switch x := v.(type) {
	case string:
		fc.Path = x
		return nil
	}
	return fmt.Errorf("expected string, got %T", v)
}

type Health struct {
	Enabled bool   `yaml:"enabled" json:"enabled" expose:"plain"`
	Path    string `yaml:"path" json:"path" expose:"plain"`
	Port    int    `yaml:"port" json:"port" expose:"plain"`
	Log     bool   `yaml:"log" json:"log" expose:"plain"`
}

type Mcp struct {
	Server McpServer `yaml:"server" json:"server"`
}

type McpServer struct {
	Enabled bool   `yaml:"enabled" json:"enabled" expose:"plain"`
	Path    string `yaml:"path" json:"path" expose:"plain"`
	Port    int    `yaml:"port" json:"port" expose:"plain"`
}

type JavaScript struct {
	Modules JavaScriptModules `yaml:"modules" json:"modules"`
}

type JavaScriptModules struct {
	// Aliases map an import path to a module, which can be a URL
	Aliases map[string]string `yaml:"aliases" json:"aliases" expose:"path"`
}
