package server_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/runtime"
	"mokapi/server"
	"mokapi/try"
	"testing"

	"github.com/stretchr/testify/require"
)

// A patch file that only changes the info of a service (no server, no channel) must be merged
// into the running service with the same title, for every AsyncAPI protocol.
type asyncApiManager interface {
	UpdateConfig(e dynamic.ConfigEvent)
	Stop()
}

type asyncApiProtocol struct {
	name     string
	manager  func(app *runtime.App) asyncApiManager
	snapshot func(app *runtime.App) (*asyncapi3.Config, []*dynamic.Config) // nil if the service doesn't exist
}

var asyncApiProtocols = []asyncApiProtocol{
	{
		name:    "kafka",
		manager: func(app *runtime.App) asyncApiManager { return server.NewKafkaManager(nil, app) },
		snapshot: func(app *runtime.App) (*asyncapi3.Config, []*dynamic.Config) {
			if info := app.Kafka.Get("foo"); info != nil {
				return info.Snapshot()
			}
			return nil, nil
		},
	},
	{
		name:    "mqtt",
		manager: func(app *runtime.App) asyncApiManager { return server.NewMqttManager(nil, app) },
		snapshot: func(app *runtime.App) (*asyncapi3.Config, []*dynamic.Config) {
			if info := app.Mqtt.Get("foo"); info != nil {
				return info.Snapshot()
			}
			return nil, nil
		},
	},
	{
		name:    "ws",
		manager: func(app *runtime.App) asyncApiManager { return server.NewWebsocketManager(nil, app) },
		snapshot: func(app *runtime.App) (*asyncapi3.Config, []*dynamic.Config) {
			if info := app.Websocket.Get("foo"); info != nil {
				return info.Snapshot()
			}
			return nil, nil
		},
	},
}

func forEachAsyncApiProtocol(t *testing.T, test func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int)) {
	for _, p := range asyncApiProtocols {
		t.Run(p.name, func(t *testing.T) {
			app := runtime.New(&static.Config{}, &dynamictest.Reader{})
			m := p.manager(app)
			defer m.Stop()

			port := try.GetFreePort()
			test(t, p, m, app, baseEvent("a.yml", p, port), port)
		})
	}
}

func baseEvent(file string, p asyncApiProtocol, port int) dynamic.ConfigEvent {
	return mergedFileEvent(file, asyncapi3test.NewConfig(
		asyncapi3test.WithTitle("foo"),
		asyncapi3test.WithServer("broker", p.name, fmt.Sprintf("127.0.0.1:%d", port)),
	))
}

func infoPatchEvent(description string) dynamic.ConfigEvent {
	return infoPatchEventOf("z-patch.yml", description)
}

func infoPatchEventOf(file, description string) dynamic.ConfigEvent {
	return mergedFileEvent(file, asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", description, "")))
}

func TestAsyncApiManager_InfoPatchIsMerged(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		m.UpdateConfig(base)
		m.UpdateConfig(infoPatchEvent("patched"))

		cfg, files := p.snapshot(app)
		require.Equal(t, "patched", cfg.Info.Description)
		require.Len(t, files, 2)
		requirePortOpen(t, port)
	})
}

func TestAsyncApiManager_ReloadedInfoPatchIsMerged(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		m.UpdateConfig(base)
		m.UpdateConfig(infoPatchEvent("first"))
		m.UpdateConfig(infoPatchEvent("second"))

		cfg, files := p.snapshot(app)
		require.Equal(t, "second", cfg.Info.Description)
		require.Len(t, files, 2)
		requirePortOpen(t, port)
	})
}

func TestAsyncApiManager_DeleteInfoPatchKeepsServiceRunning(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		m.UpdateConfig(base)
		patch := infoPatchEvent("patched")
		m.UpdateConfig(patch)

		patch.Event = dynamic.Delete
		m.UpdateConfig(patch)

		cfg, files := p.snapshot(app)
		require.Empty(t, cfg.Info.Description)
		require.Len(t, files, 1)
		requirePortOpen(t, port)
	})
}

// Providers deliver files concurrently, so a patch that sorts after its base file can reach the
// manager first. It waits for the base file and is merged when the service is created.
func TestAsyncApiManager_InfoPatchArrivingBeforeBaseIsMerged(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		m.UpdateConfig(infoPatchEvent("patched"))
		cfg, _ := p.snapshot(app)
		require.Nil(t, cfg, "a patch without server does not create a service")

		m.UpdateConfig(base)

		cfg, files := p.snapshot(app)
		require.Equal(t, "patched", cfg.Info.Description)
		require.Len(t, files, 2)
		requirePortOpen(t, port)
	})
}

func TestAsyncApiManager_InfoPatchChangedBeforeBaseArrivesUsesLatestContent(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		m.UpdateConfig(infoPatchEvent("first"))
		m.UpdateConfig(infoPatchEvent("second"))

		m.UpdateConfig(base)

		cfg, files := p.snapshot(app)
		require.Equal(t, "second", cfg.Info.Description)
		require.Len(t, files, 2)
	})
}

func TestAsyncApiManager_InfoPatchDeletedBeforeBaseArrivesIsNotMerged(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		patch := infoPatchEvent("patched")
		m.UpdateConfig(patch)
		patch.Event = dynamic.Delete
		m.UpdateConfig(patch)

		m.UpdateConfig(base)

		cfg, files := p.snapshot(app)
		require.Empty(t, cfg.Info.Description)
		require.Len(t, files, 1)
	})
}

// Patches are applied in file name order, so a patch that sorts before its base file is ignored
// (the user has to rename it), whatever the arrival order.
func TestAsyncApiManager_InfoPatchSortingBeforeBaseIsIgnored(t *testing.T) {
	arrivals := map[string]func(m asyncApiManager, patch, base dynamic.ConfigEvent){
		"patch arrives first": func(m asyncApiManager, patch, base dynamic.ConfigEvent) {
			m.UpdateConfig(patch)
			m.UpdateConfig(base)
		},
		"base arrives first": func(m asyncApiManager, patch, base dynamic.ConfigEvent) {
			m.UpdateConfig(base)
			m.UpdateConfig(patch)
		},
	}
	for name, arrive := range arrivals {
		t.Run(name, func(t *testing.T) {
			forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, _ dynamic.ConfigEvent, port int) {
				arrive(m, infoPatchEventOf("a-patch.yml", "patched"), baseEvent("z-base.yml", p, port))

				cfg, files := p.snapshot(app)
				require.Empty(t, cfg.Info.Description)
				require.Len(t, files, 1)
				requirePortOpen(t, port)
			})
		})
	}
}

// Without a startable file the service stops, as it does when its only file is deleted. The
// info patch is no reason to keep the broker running.
func TestAsyncApiManager_BaseThatLosesItsServerStopsTheService(t *testing.T) {
	forEachAsyncApiProtocol(t, func(t *testing.T, p asyncApiProtocol, m asyncApiManager, app *runtime.App, base dynamic.ConfigEvent, port int) {
		m.UpdateConfig(base)
		m.UpdateConfig(infoPatchEvent("patched"))
		requirePortOpen(t, port)

		m.UpdateConfig(infoPatchEventOf("a.yml", "no server anymore"))

		requirePortClosed(t, port)
	})
}
