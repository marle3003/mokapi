package flags

import "mokapi/pkg/cli"

func RegisterEventStoreFlags(cmd *cli.Command) {
	cmd.Flags().Group("Events Store")
	cmd.Flags().Int("event-store-default-size", 100, eventStoreDefaultSize)
	cmd.Flags().Int("event-store-default-stream-size", 1000, eventStoreDefaultStreamSize)
	cmd.Flags().String("event-store", "", eventStore)
	cmd.Flags().DynamicInt("event-store-<name>-size", eventStoreName)
	cmd.Flags().DynamicInt("event-store-<name>-stream-size", eventStoreStreamSizeName)
}

var eventStoreDefaultSize = cli.FlagDoc{
	Short: "Default maximum number of stored events per API",
	Long: `Defines the default maximum number of events stored per API.
When the limit is reached, older events are discarded. This helps control memory usage while still allowing recent events to be inspected.`,
	Examples: []cli.Example{
		{
			Codes: []cli.Code{
				{Title: "CLI", Source: "--event-store-default-size 500"},
				{Title: "Env", Source: "MOKAPI_EVENT_STORE_DEFAULT_SIZE=500"},
				{Title: "File", Source: "event:\n  store:\n    default:\n      size: 500", Language: "yaml"},
			},
		},
	},
}

var eventStoreDefaultStreamSize = cli.FlagDoc{
	Short: "Default maximum number of stored HTTP stream messages per path",
	Long: `Defines the default maximum number of stream messages (server-sent events, JSON lines) stored per HTTP path.
When the limit is reached, the oldest message of that path is discarded, whichever stream it belongs to. Each message is kept up to 1 MiB.`,
	Examples: []cli.Example{
		{
			Codes: []cli.Code{
				{Title: "CLI", Source: "--event-store-default-stream-size 2000"},
				{Title: "Env", Source: "MOKAPI_EVENT_STORE_DEFAULT_STREAM_SIZE=2000"},
				{Title: "File", Source: "event:\n  store:\n    default:\n      streamSize: 2000", Language: "yaml"},
			},
		},
	},
}

var eventStore = cli.FlagDoc{
	Short: "Configure event store using shorthand syntax",
	Long: `Configures the event store using a shorthand syntax.
The event store keeps track of events produced by mocked APIs, allowing them to be inspected via the API server or web dashboard.`,
	Examples: []cli.Example{
		{
			Codes: []cli.Code{
				{Title: "CLI", Source: "--event-store foo={\"size\":250}"},
				{Title: "Env", Source: "MOKAPI_EVENT_STORE=foo={\"size\":250}"},
				{Title: "File", Source: "event:\n  store:\n    foo:\n      size: 250", Language: "yaml"},
			},
		},
	},
}

var eventStoreName = cli.FlagDoc{
	Short: "Sets event store size for a specific API",
	Long: `Configures the event store.
The event store keeps track of events produced by mocked APIs, allowing them to be inspected via the API server or web dashboard.`,
	Examples: []cli.Example{
		{
			Codes: []cli.Code{
				{Title: "CLI", Source: "--event-store-foo-size 500"},
				{Title: "Env", Source: "MOKAPI_EVENT_STORE_FOO_SIZE=500"},
				{Title: "File", Source: "event:\n  store:\n    foo:\n      size: 500", Language: "yaml"},
			},
		},
	},
}

var eventStoreStreamSizeName = cli.FlagDoc{
	Short: "Sets stream message store size for a specific API",
	Long: `Configures how many HTTP stream messages are stored per path of an API.
Without it, the default stream size applies to the API.`,
	Examples: []cli.Example{
		{
			Codes: []cli.Code{
				{Title: "CLI", Source: "--event-store-foo-stream-size 5000"},
				{Title: "Env", Source: "MOKAPI_EVENT_STORE_FOO_STREAM_SIZE=5000"},
				{Title: "File", Source: "event:\n  store:\n    foo:\n      streamSize: 5000", Language: "yaml"},
			},
		},
	},
}
