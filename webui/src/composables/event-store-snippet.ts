// The help for the size of the event stores: what to write in the config file, on the command line and in the environment.
// Each form is one that Mokapi's config parsing takes (event_store_snippets_test.go starts every entry of
// src/test-support/event-store-snippets.json), so a form that doesn't work for the name is left out with its reason.

export interface EventStoreSnippets {
  file: string
  // the flag and the variable, missing if they don't work for the name (see leftOut)
  cli?: string
  env?: string
  // the shorthand `--event-store` and `MOKAPI_EVENT_STORE` take one entry, a second one replaces the first
  oneEntryOnly: boolean
  leftOut: { cli?: string, env?: string }
}

export function eventStoreSnippets(name: string, size: number): EventStoreSnippets {
  const file = `event:\n  store:\n    ${yamlKey(name)}:\n      size: ${size}`

  // `--event-store-<name>-size` and `MOKAPI_EVENT_STORE_<NAME>_SIZE` only match letters, and the name is lowercased
  if (/^[a-z]+$/.test(name)) {
    return { file, cli: `--event-store-${name}-size ${size}`, env: `MOKAPI_EVENT_STORE_${name.toUpperCase()}_SIZE=${size}`, oneEntryOnly: false, leftOut: {} }
  }
  if (name.includes('=')) {
    return {
      file,
      oneEntryOnly: false,
      leftOut: { cli: 'The shorthand --event-store splits at =.', env: 'The shorthand MOKAPI_EVENT_STORE splits at =.' },
    }
  }

  const entry = shellQuote(`${name}={"size": ${size}}`)
  return {
    file,
    // a flag that is followed by a text with a hyphen at the start would take it for another flag
    cli: name.startsWith('-') ? `--event-store=${entry}` : `--event-store ${entry}`,
    env: `MOKAPI_EVENT_STORE=${entry}`,
    oneEntryOnly: true,
    leftOut: {},
  }
}

// A key that is clearly a plain string stays as it is. Anything else is quoted: YAML reads `true` and `123` as a
// boolean and a number, which stops Mokapi at the start, and `a: b` or `a #b` as something else again.
const plainKey = /^[A-Za-z][A-Za-z0-9 _-]*$/
const wordsOfYaml = /^(true|false|yes|no|on|off|y|n|null)$/i

function yamlKey(name: string): string {
  const isPlain = plainKey.test(name) && !name.endsWith(' ') && !wordsOfYaml.test(name)
  // a JSON string is a YAML double-quoted string
  return isPlain ? name : JSON.stringify(name)
}

function shellQuote(text: string): string {
  return `'${text.replace(/'/g, `'\\''`)}'`
}

export type SizeProblem = 'empty' | 'not-a-whole-number' | 'below-one'

export type ParsedSize = { size: number } | { problem: SizeProblem }

// The size that the user entered. The component says what is wrong, an event store keeps a whole number of 1 or more.
export function parseSize(text: string): ParsedSize {
  const entered = text.trim()
  if (entered === '') {
    return { problem: 'empty' }
  }
  const size = Number(entered)
  if (!/^-?\d+$/.test(entered) || !Number.isSafeInteger(size)) {
    return { problem: 'not-a-whole-number' }
  }
  return size < 1 ? { problem: 'below-one' } : { size }
}
