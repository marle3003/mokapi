package mokapi

import (
	"mokapi/api"
	"mokapi/config/static"
	"mokapi/pkg/cli"
	"reflect"
	"slices"
)

// newStartupReport tells how Mokapi was started, for GET /api/system/config. The values of the config are masked once
// here: nothing that follows sees a secret, because the API answers every origin.
func newStartupReport(cmd *cli.Command, cfg *static.Config) api.StartupReport {
	report := api.StartupReport{Values: []api.StartupValue{}}
	startup := cmd.Startup()
	if startup == nil {
		return report
	}

	report.ConfigFile = startup.ConfigFile
	report.Searched = startup.Searched
	masking := masking{startup: startup, exposure: static.NewExposure(cfg)}
	for _, v := range slices.Concat(startup.Values, startup.Defaults) {
		report.Values = append(report.Values, masking.value(v))
	}
	return report
}

type masking struct {
	startup  *cli.Startup
	exposure static.Exposure
}

func (m masking) value(v cli.StartupValue) api.StartupValue {
	field, _ := m.startup.Field(v.Key)
	shown := m.expose(field, v.Source, v.Value)
	value := api.StartupValue{
		Key:    v.KeyString(),
		Value:  shown.Value,
		Secret: shown.Secret,
		Source: v.Source.String(),
		Name:   v.Name,
	}
	for _, r := range v.Replaces {
		value.Replaces = append(value.Replaces, api.ReplacedValue{
			Source: r.Source.String(),
			Name:   r.Name,
			Value:  m.expose(field, r.Source, r.Value).Value,
		})
	}
	return value
}

// expose masks a raw value. A field that is not found, e.g. the zero value, has no class and masks it.
func (m masking) expose(field reflect.StructField, source cli.Source, raw string) static.Exposed {
	// the binder reads the file of a value from a flag or the environment, but not from the config file
	if source == cli.SourceCli || source == cli.SourceEnv {
		if path, ok := cli.FilePath(raw); ok {
			return m.exposure.ExposeFileReference(field, raw, path)
		}
	}
	return m.exposure.Expose(field, raw)
}
