package mokapi

import (
	"context"
	"fmt"
	"mokapi/api"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/asyncApi"
	"mokapi/config/dynamic/mail"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/feature"
	"mokapi/health"
	"mokapi/mcp"
	"mokapi/pkg/cli"
	"mokapi/pkg/cmd/mokapi/flags"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/directory"
	mail2 "mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/providers/swagger"
	"mokapi/runtime"
	"mokapi/safe"
	"mokapi/schema/json/generator"
	"mokapi/server"
	"mokapi/server/cert"
	"mokapi/version"
	"strings"

	log "github.com/sirupsen/logrus"
)

const logo = "888b     d888          888             d8888          d8b \n8888b   d8888          888            d88888          Y8P \n88888b.d88888          888           d88P888              \n888Y88888P888  .d88b.  888  888     d88P 888 88888b.  888 \n888 Y888P 888 d88\"\"88b 888 .88P    d88P  888 888 \"88b 888 \n888  Y8P  888 888  888 888888K    d88P   888 888  888 888 \n888   \"   888 Y88..88P 888 \"88b  d8888888888 888 d88P 888 \n888       888  \"Y88P\"  888  888 d88P     888 88888P\"  888 \n        v%s by Marcel Lehmann%s 888          \n        https://mokapi.io                    888          \n                                             888   \n"

func NewCmdMokapi() *cli.Command {
	cfg := static.NewConfig()

	cmd := &cli.Command{
		Name:    "mokapi",
		Use:     "mokapi [flags] [CONFIG-URL|DIRECTORY|FILE]...",
		Short:   "Start Mokapi and serve mocked APIs",
		Long:    `Mokapi is an easy, modern and flexible API mocking tool using Go and Javascript.`,
		Config:  cfg,
		Version: version.BuildVersion,
		Run: func(cmd *cli.Command, args []string) error {
			cfg := cmd.Config.(*static.Config)
			if err := applyPositionalArgs(cmd, cfg, args); err != nil {
				return err
			}
			return runRoot(cmd, cfg)
		},
		Commands: []*cli.Command{
			NewCmdSampleData(),
		},
		EnvPrefix: "MOKAPI_",
	}

	cmd.SetConfigPath(".", "/etc/mokapi")

	flags.RegisterLogFlags(cmd)

	flags.RegisterApiFlags(cmd)
	flags.RegisterMcpFlags(cmd)
	flags.RegisterHealthFlags(cmd)

	flags.RegisterFileProvider(cmd)
	flags.RegisterHttpProvider(cmd)
	flags.RegisterGitProvider(cmd)
	flags.RegisterNpmProvider(cmd)

	flags.RegisterTlsFlags(cmd)
	flags.RegisterEventStoreFlags(cmd)
	flags.RegisterDataGeneratorFlags(cmd)

	flags.RegisterGeneralFlags(cmd)
	flags.RegisterConfigFileOptions(cmd)

	return cmd
}

func warnDeprecatedNames(cmd *cli.Command) {
	for _, d := range cmd.Flags().DeprecatedNames() {
		log.Warnf("DEPRECATED: '%s' will be removed in Mokapi 2.0, use '%s' instead", d.Name, d.Replacement)
	}
}

func runRoot(cmd *cli.Command, cfg *static.Config) error {
	versionString := version.BuildVersion

	if f := cmd.Flags().Lookup("generate-cli-skeleton"); f != nil && f.Value.IsSet() {
		writeSkeleton(f.Value.String())
		return nil
	}

	feature.Enable(cfg.Features)
	generator.SetConfig(cfg.DataGen)

	fmt.Printf(logo, version.BuildVersion, strings.Repeat(" ", 17-len(versionString)))

	s, err := createServer(cfg, newStartupReport(cmd, cfg))
	if err != nil {
		log.WithField("error", err).Error("error creating server")
	}
	// createServer applies the log options
	warnDeprecatedNames(cmd)

	go func() {
		err = s.Start()
		if err != nil {
			log.Error(err)
		}
	}()

	if ctx := cmd.Context(); ctx != nil {
		<-ctx.Done()
	}
	s.Close()
	return nil
}

func createServer(cfg *static.Config, startup api.StartupReport) (*server.Server, error) {
	pool := safe.NewPool(context.Background())

	watcher := server.NewConfigWatcher(cfg)
	app := runtime.New(cfg, watcher)
	app.EnableLogHook()
	watcher.AddProvider(dynamic.PlaygroundProvider, app.Playground)

	scriptEngine := engine.New(watcher, app, cfg, true)
	app.Engine = scriptEngine
	certStore, err := cert.NewStore(cfg)
	if err != nil {
		return nil, err
	}
	http := server.NewHttpManager(scriptEngine, certStore, app)

	apiHandler := api.New(app, cfg.Api, api.WithStartupReport(startup))
	if urls, err := api.BuildUrl(cfg.Api); err == nil {
		for _, u := range urls {
			err = http.AddInternalService("api", u, apiHandler)
			if err != nil {
				return nil, err
			}
		}
	} else {
		return nil, err
	}
	if cfg.Health.Enabled {
		if u, err := health.BuildUrl(cfg.Health); err == nil {
			if cfg.Api.Port == cfg.Health.Port {
				apiHandler.RegisterHealthHandler(u.Path, health.New(cfg.Health))
			} else {
				err = http.AddInternalService("health", u, health.New(cfg.Health))
				if err != nil {
					return nil, err
				}
			}
		} else {
			return nil, err
		}
	}
	if cfg.Mcp.Server.Enabled {
		if u, err := mcp.BuildUrl(cfg.Mcp.Server); err == nil {
			if cfg.Api.Port == cfg.Mcp.Server.Port {
				apiHandler.RegisterMcpHandler(u.Path, mcp.NewServer(app))
			} else {
				err = http.AddInternalService("mcp", u, mcp.NewServer(app))
				if err != nil {
					return nil, err
				}
			}
			log.Infof("MCP server runs on binding :%d on path %s", cfg.Mcp.Server.Port, cfg.Mcp.Server.Path)
		}
	}

	kafka := server.NewKafkaManager(scriptEngine, app)
	mqtt := server.NewMqttManager(scriptEngine, app)
	websocket := server.NewWebsocketManager(scriptEngine, app)
	mailManager := server.NewMailManager(app, scriptEngine, certStore)
	ldap := server.NewLdapDirectoryManager(scriptEngine, certStore, app)

	watcher.AddListener(func(e dynamic.ConfigEvent) {
		kafka.UpdateConfig(e)
		mqtt.UpdateConfig(e)
		websocket.UpdateConfig(e)
		http.Update(e)
		mailManager.UpdateConfig(e)
		ldap.UpdateConfig(e)
		if err := scriptEngine.AddScript(e); err != nil {
			log.Error(err)
		}
		app.UpdateConfig(e)
		reportMockability(e)
	})
	// only the App gets files that failed to load, services and scripts must not see them
	watcher.AddLoadErrorListener(app.UpdateConfig)

	return server.NewServer(pool, app, watcher, kafka, http, mailManager, ldap, mqtt, websocket, scriptEngine), nil
}

var lastMockability = map[string]string{}

func reportMockability(e dynamic.ConfigEvent) {
	key := e.Config.Info.Key()
	if e.Event == dynamic.Delete {
		delete(lastMockability, key)
		return
	}
	m, ok := e.Config.Data().(dynamic.Mockable)
	if !ok {
		return
	}
	r := m.Mockability()

	// Only report when there is a change; otherwise, every reload will repeat the notification.
	if lastMockability[key] == r.Reason {
		return
	}
	lastMockability[key] = r.Reason

	name := e.Config.Info.Path()
	switch r.Level {
	case dynamic.MockabilityInfo:
		log.Infof("%s: %s", name, r.Reason)
	case dynamic.MockabilityWarn:
		log.Warnf("%s: %s", name, r.Reason)
	}
}

func init() {
	registerDynamicTypes()
}

func registerDynamicTypes() {
	dynamic.Register("openapi", func(v version.Version) bool {
		return true
	}, &openapi.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool {
		return v.Major == 2
	}, &asyncApi.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool {
		return v.Major == 3
	}, &asyncapi3.Config{})
	dynamic.Register("swagger", func(v version.Version) bool {
		return true
	}, &swagger.Config{})
	dynamic.Register("ldap", isFormatVersion, &directory.Config{})
	dynamic.Register("smtp", isFormatVersion, &mail.Config{})
	dynamic.Register("mail", isFormatVersion, &mail2.Config{})
}

// isFormatVersion reports whether v is the version of Mokapi's own file formats. ldap, smtp and mail
// are also common names in data files, e.g. for an email address, a host or a port.
func isFormatVersion(v version.Version) bool {
	return v.IsSupported(version.New("1.0"))
}

// argumentLists are the lists of the config that Parse adds positional arguments to
var argumentLists = []struct {
	key []string
	// fields are the segments below an item, the list of an npm package holds structs
	fields []string
	items  func(cfg *static.Config) []string
}{
	{key: []string{"providers", "file", "filenames"}, items: func(cfg *static.Config) []string { return cfg.Providers.File.Filenames }},
	{key: []string{"providers", "http", "urls"}, items: func(cfg *static.Config) []string { return cfg.Providers.Http.Urls }},
	{key: []string{"providers", "git", "urls"}, items: func(cfg *static.Config) []string { return cfg.Providers.Git.Urls }},
	{key: []string{"providers", "npm", "packages"}, fields: []string{"name"}, items: func(cfg *static.Config) []string {
		var names []string
		for _, p := range cfg.Providers.Npm.Packages {
			names = append(names, p.Name)
		}
		return names
	}},
}

// applyPositionalArgs adds the arguments to the config and notes the ones that were added in the startup of the command.
func applyPositionalArgs(cmd *cli.Command, cfg *static.Config, args []string) error {
	cfg.Args = args
	added := make([]int, len(argumentLists))
	for i, list := range argumentLists {
		added[i] = len(list.items(cfg))
	}

	err := cfg.Parse()
	if err != nil {
		return fmt.Errorf("parse config failed: %w", err)
	}

	if startup := cmd.Startup(); startup != nil {
		for i, list := range argumentLists {
			for _, item := range list.items(cfg)[added[i]:] {
				startup.AddArgument(list.key, item, list.fields...)
			}
		}
	}
	return nil
}
