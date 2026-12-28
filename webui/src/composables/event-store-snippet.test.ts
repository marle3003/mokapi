import { describe, expect, it } from 'vitest'
import { eventStoreSnippets, parseSize } from './event-store-snippet'
import fixture from '@/test-support/event-store-snippets.json'

// The snippets of the help are the ones that Mokapi's config parsing takes (pkg/cmd/mokapi/event_store_snippets_test.go starts
// each of them). Both tests read the same file, so a snippet can't drift from what Mokapi accepts.
type Entry = { name: string, size: number, snippets: Record<string, string>, leftOut?: Record<string, string> }

describe('eventStoreSnippets', () => {
  describe.each(fixture as Entry[])('for the API "$name"', ({ name, size, snippets, leftOut }) => {
    const result = eventStoreSnippets(name, size)

    it('has the snippet of every form that works', () => {
      expect(result.file).toBe(snippets.file)
      expect(result.cli).toBe(snippets.cli)
      expect(result.env).toBe(snippets.env)
    })

    it('leaves out the other forms with the reason', () => {
      expect(result.leftOut).toEqual(leftOut ?? {})
    })
  })

  it('has every form of the fixture, so the fixture covers what the help can show', () => {
    const forms = (fixture as Entry[]).flatMap(e => Object.keys(e.snippets))
    expect(new Set(forms)).toEqual(new Set(['file', 'cli', 'env']))
    expect((fixture as Entry[]).flatMap(e => Object.keys(e.leftOut ?? {})).sort()).toEqual(['cli', 'env'])
  })

  describe('the config file', () => {
    it.each([
      ['petstore', 'petstore'],
      ['Swagger Petstore', 'Swagger Petstore'],
      ['Chat_API-2', 'Chat_API-2'],
      // YAML would read these as a boolean, null, a number, a list, a comment, a mapping ...
      ['true', '"true"'],
      ['False', '"False"'],
      ['yes', '"yes"'],
      ['No', '"No"'],
      ['on', '"on"'],
      ['OFF', '"OFF"'],
      ['y', '"y"'],
      ['n', '"n"'],
      ['null', '"null"'],
      ['Null', '"Null"'],
      ['123', '"123"'],
      ['1.5', '"1.5"'],
      ['2nd API', '"2nd API"'],
      ['-orders', '"-orders"'],
      ['a=b', '"a=b"'],
      ['a: b', '"a: b"'],
      ['a #b', '"a #b"'],
      ['[list]', '"[list]"'],
      ['{map}', '"{map}"'],
      ['*alias', '"*alias"'],
      ['&anchor', '"&anchor"'],
      ['!tag', '"!tag"'],
      ['%dir', '"%dir"'],
      ['@at', '"@at"'],
      ['`tick', '"`tick"'],
      ['orders v1.0', '"orders v1.0"'],
      ['Orders/v2', '"Orders/v2"'],
      ['name ', '"name "'],
      ['Kunden öffentlich', '"Kunden öffentlich"'],
      ['say "hi"', '"say \\"hi\\""'],
      ['back\\slash', '"back\\\\slash"'],
      ['two\nlines', '"two\\nlines"'],
      ['', '""'],
    ])('writes the key %j as %s', (name, key) => {
      expect(eventStoreSnippets(name, 20).file).toBe(`event:\n  store:\n    ${key}:\n      size: 20`)
    })
  })

  describe('the flag and the environment variable of one entry', () => {
    it('only exist for a name of the letters a to z, in the form of the name', () => {
      const result = eventStoreSnippets('petstore', 7)

      expect(result.cli).toBe('--event-store-petstore-size 7')
      expect(result.env).toBe('MOKAPI_EVENT_STORE_PETSTORE_SIZE=7')
      expect(result.oneEntryOnly).toBe(false)
    })

    it.each(['Petstore', 'pet-store', 'pet_store', 'pet store', 'pet2', 'pétstore', ''])('use the shorthand for "%s", which takes one entry only', (name) => {
      const result = eventStoreSnippets(name, 7)

      expect(result.cli).toBe(`--event-store '${name}={"size": 7}'`)
      expect(result.env).toBe(`MOKAPI_EVENT_STORE='${name}={"size": 7}'`)
      expect(result.oneEntryOnly).toBe(true)
    })

    it('quote a single quote of the name for the shell', () => {
      const result = eventStoreSnippets("it's 'quoted'", 7)

      expect(result.cli).toBe(`--event-store 'it'\\''s '\\''quoted'\\''={"size": 7}'`)
      expect(result.env).toBe(`MOKAPI_EVENT_STORE='it'\\''s '\\''quoted'\\''={"size": 7}'`)
    })

    it('keep $, backticks and double quotes of the name, which a single quote protects', () => {
      expect(eventStoreSnippets('$HOME `id` "x"', 7).cli).toBe(`--event-store '$HOME \`id\` "x"={"size": 7}'`)
    })

    it('are written with = for a name that starts with a hyphen, otherwise the flag would take it as another flag', () => {
      const result = eventStoreSnippets('-orders', 7)

      expect(result.cli).toBe(`--event-store='-orders={"size": 7}'`)
      // an environment variable has no such problem
      expect(result.env).toBe(`MOKAPI_EVENT_STORE='-orders={"size": 7}'`)
    })

    it('are left out for a name with =, because the shorthand splits at the first =', () => {
      const result = eventStoreSnippets('a=b', 7)

      expect(result.cli).toBeUndefined()
      expect(result.env).toBeUndefined()
      expect(result.leftOut.cli).toBe('The shorthand --event-store splits at =.')
      expect(result.leftOut.env).toBe('The shorthand MOKAPI_EVENT_STORE splits at =.')
      expect(result.file).toContain('"a=b":')
    })

    it('are not left out for a name that only looks like a letter name', () => {
      expect(eventStoreSnippets('default', 7).cli).toBe('--event-store-default-size 7')
    })
  })

  it('writes the size as it is', () => {
    expect(eventStoreSnippets('petstore', 1).file).toContain('size: 1')
    expect(eventStoreSnippets('petstore', 10000000).env).toBe('MOKAPI_EVENT_STORE_PETSTORE_SIZE=10000000')
  })
})

describe('parseSize', () => {
  it.each([
    ['20', 20],
    ['1', 1],
    [' 20 ', 20],
    ['007', 7],
    ['1000000', 1000000],
  ])('takes %j as %d', (text, size) => {
    expect(parseSize(text)).toEqual({ size })
  })

  it.each([
    ['', 'empty'],
    ['   ', 'empty'],
    ['0', 'below-one'],
    ['00', 'below-one'],
    ['-1', 'below-one'],
    ['-0', 'below-one'],
    ['1.5', 'not-a-whole-number'],
    ['20.0', 'not-a-whole-number'],
    ['0.5', 'not-a-whole-number'],
    ['-1.5', 'not-a-whole-number'],
    ['abc', 'not-a-whole-number'],
    ['20 events', 'not-a-whole-number'],
    ['1e3', 'not-a-whole-number'],
    ['1,000', 'not-a-whole-number'],
    ['0x10', 'not-a-whole-number'],
    ['+5', 'not-a-whole-number'],
    ['NaN', 'not-a-whole-number'],
    ['Infinity', 'not-a-whole-number'],
    // more than a number can hold exactly
    ['99999999999999999999', 'not-a-whole-number'],
  ])('rejects %j: %s', (text, problem) => {
    expect(parseSize(text)).toEqual({ problem })
  })
})
