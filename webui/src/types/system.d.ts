// The answers of `GET /api/system/memory` and `GET /api/system/config`, see docs/configuration/dashboard-api.md.
// A value that Mokapi can't tell is missing, never null. Sizes are bytes.

declare interface SystemMemory {
  go: GoMemory
  // missing without a cgroup
  container?: ContainerMemory
  eventStores: EventStores
  searchIndex: SearchIndexStatus
}

declare interface GoMemory {
  heap: number
  // taken from the operating system and not given back yet
  system: number
  // GOMEMLIMIT, missing if it is not set
  memoryLimit?: number
}

declare interface ContainerMemory {
  usage: number
  // missing without a limit
  limit?: number
}

declare interface EventStores {
  default: EventStoreSize
  groups: EventStoreGroup[]
}

declare interface EventStoreSize {
  size: number
  // only HTTP groups and the default have it
  streamSize?: number
  sizeFrom: SizeFrom
}

// The entry of the API, the entry `default` or the built-in value. `key` is missing for the built-in value, `source`
// if Mokapi doesn't know who set the value at `key`, `name` is the flag or variable and only there for cli and env.
declare interface SizeFrom {
  entry: 'api' | 'default' | 'builtin'
  key?: string
  source?: StartupSource
  name?: string
}

// The type of a group is the protocol or one of the stores without an API: job, log, httpClient and other. The name of
// a group of the type log, httpClient and other is missing.
declare interface EventStoreGroup extends EventStoreSize {
  type: string
  name?: string
  stores: EventStoreUsage[]
}

// `kind` is none for the events of an API without a path or topic. `name` is missing for it.
declare interface EventStoreUsage {
  kind: 'path' | 'webhook' | 'stream' | 'topic' | 'channel' | 'job' | 'none'
  name?: string
  events: number
  max: number
  bytes: number
}

// `reason` is only there if it failed, `location` is missing for an index in memory, `documents` and `bytes` while it is
// building and after it failed (`bytes` also in memory).
declare interface SearchIndexStatus {
  state: 'off' | 'building' | 'ready' | 'failed'
  reason?: string
  location?: string
  inMemory: boolean
  documents?: number
  bytes?: number
}

declare type StartupSource = 'cli' | 'env' | 'file' | 'arg' | 'default'

declare interface StartupReport {
  // the config file that was read, missing if there was none
  configFile?: string
  // where Mokapi looked, only if it found none
  searched?: string[]
  values: StartupValue[]
}

// A value that was set. `secret` says that Mokapi masked it. `name` is the flag or the environment variable.
declare interface StartupValue {
  key: string
  value: string
  secret?: boolean
  source: StartupSource
  name?: string
  replaces?: ReplacedValue[]
}

declare interface ReplacedValue {
  source: StartupSource
  name?: string
  value: string
}
