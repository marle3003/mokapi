// What the Startup tab shows of `GET /api/system/config`: the values that were set, grouped by the source that won, and the
// way to read a masked value. The sources are in the order of their weight: a flag beats a variable, which beats the config file.

// The text of Mokapi for what it hid (config/static/exposure.go)
const maskedValue = '••••••'

export interface StartupGroup {
  source: Exclude<StartupSource, 'default'>
  title: string
  // what an empty group says
  empty: string
  // the column with the name of the flag or the variable, the other sources have none
  nameColumn?: 'Flag' | 'Variable'
  values: StartupValue[]
}

const groups: Omit<StartupGroup, 'values'>[] = [
  { source: 'cli', title: 'CLI flags', empty: 'No flag was set.', nameColumn: 'Flag' },
  { source: 'arg', title: 'Arguments', empty: 'No config was passed as an argument.' },
  { source: 'env', title: 'Environment variables', empty: 'No variable starting with MOKAPI_ was used.', nameColumn: 'Variable' },
  { source: 'file', title: 'Config file', empty: 'The config file sets no value.' },
]

// An empty group stays, it answers "did my variable arrive?". Without a config file there is nothing to ask of its group.
export function startupGroups(report: StartupReport): StartupGroup[] {
  return groups
    .filter(group => group.source !== 'file' || report.configFile !== undefined)
    .map(group => ({ ...group, values: report.values.filter(value => value.source === group.source) }))
}

export function setValueCount(report: StartupReport): number {
  return report.values.filter(value => value.source !== 'default').length
}

export function defaultValues(report: StartupReport): StartupValue[] {
  return report.values.filter(value => value.source === 'default')
}

export interface MaskedPart {
  text: string
  masked?: true
}

// A value with the parts that Mokapi hid, such as `https://host/spec.yaml?token=••••••`
export function maskedParts(value: string): MaskedPart[] {
  return value.split(maskedValue).flatMap((text, i, pieces): MaskedPart[] => [
    ...(text === '' ? [] : [{ text }]),
    ...(i < pieces.length - 1 ? [{ text: maskedValue, masked: true as const }] : []),
  ])
}

const replacedSources: Record<StartupSource, string> = {
  file: 'the config file',
  env: 'the environment',
  cli: 'the command line',
  arg: 'an argument',
  default: 'the default',
}

// Where a value that lost came from: the name of the flag or the variable if Mokapi knows it
export function replacedFrom(replaced: ReplacedValue): string {
  if (replaced.name) {
    return replaced.name
  }
  return replacedSources[replaced.source]
}
