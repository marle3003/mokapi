import { describe, expect, it } from 'vitest'
import { maskedParts, replacedFrom, setValueCount, startupGroups } from './startup-values'

const set = (key: string, source: StartupSource, rest: Partial<StartupValue> = {}): StartupValue => ({ key, value: 'x', source, ...rest })

describe('startupGroups', () => {
  it('has the groups in the order CLI flags, Arguments, Environment variables, Config file, whatever the order of the values', () => {
    const report: StartupReport = {
      configFile: '/etc/mokapi/mokapi.yaml',
      values: [set('a', 'file'), set('b', 'env'), set('c', 'arg'), set('d', 'cli')],
    }

    expect(startupGroups(report).map(group => [group.title, group.values.map(v => v.key)])).toEqual([
      ['CLI flags', ['d']], ['Arguments', ['c']], ['Environment variables', ['b']], ['Config file', ['a']],
    ])
  })

  it('keeps an empty group and says why it is empty, because that is what the user looks for', () => {
    const groups = startupGroups({ searched: ['/app/mokapi.yaml'], values: [] })

    expect(groups.map(group => [group.title, group.empty])).toEqual([
      ['CLI flags', 'No flag was set.'],
      ['Arguments', 'No config was passed as an argument.'],
      ['Environment variables', 'No variable starting with MOKAPI_ was used.'],
    ])
  })

  it('leaves the group of the config file out if there is none, and keeps it if the file sets nothing', () => {
    expect(startupGroups({ searched: ['/app/mokapi.yaml'], values: [set('a', 'cli')] }).map(g => g.title)).not.toContain('Config file')

    const withFile = startupGroups({ configFile: '/etc/mokapi/mokapi.yaml', values: [] })
    expect(withFile[withFile.length - 1]).toMatchObject({ title: 'Config file', empty: 'The config file sets no value.' })
  })

  it('names the column of the flag and of the variable, and has none for the others', () => {
    const groups = startupGroups({ configFile: '/m.yaml', values: [] })

    expect(groups.map(group => group.nameColumn)).toEqual(['Flag', undefined, 'Variable', undefined])
  })

  it('keeps the order of the values in a group, the backend sorted them by key', () => {
    const groups = startupGroups({ values: [set('b', 'env'), set('a', 'env')] })

    expect(groups.find(group => group.title === 'Environment variables')!.values.map(v => v.key)).toEqual(['b', 'a'])
  })
})

describe('setValueCount', () => {
  it('counts the values that were set and not the defaults', () => {
    expect(setValueCount({ values: [set('a', 'cli'), set('b', 'default'), set('c', 'file'), set('d', 'default')] })).toBe(2)
    expect(setValueCount({ values: [set('b', 'default')] })).toBe(0)
  })
})

describe('maskedParts', () => {
  it('splits a value at the mask, so that the mask can be written for a screen reader', () => {
    expect(maskedParts('https://github.com/acme/api.git?ref=••••••')).toEqual([
      { text: 'https://github.com/acme/api.git?ref=' }, { text: '••••••', masked: true },
    ])
    expect(maskedParts('••••••')).toEqual([{ text: '••••••', masked: true }])
    expect(maskedParts('a=••••••&b=••••••')).toEqual([
      { text: 'a=' }, { text: '••••••', masked: true }, { text: '&b=' }, { text: '••••••', masked: true },
    ])
  })

  it('leaves a value without a mask as it is', () => {
    expect(maskedParts('1 inline config, 2.4 KB')).toEqual([{ text: '1 inline config, 2.4 KB' }])
    expect(maskedParts('')).toEqual([])
  })
})

describe('replacedFrom', () => {
  it('says where a replaced value came from, with the name of the flag or the variable', () => {
    expect(replacedFrom({ source: 'file', value: '1' })).toBe('the config file')
    expect(replacedFrom({ source: 'env', name: 'MOKAPI_LOG_LEVEL', value: '1' })).toBe('MOKAPI_LOG_LEVEL')
    expect(replacedFrom({ source: 'env', value: '1' })).toBe('the environment')
    expect(replacedFrom({ source: 'cli', name: '--log-level', value: '1' })).toBe('--log-level')
    expect(replacedFrom({ source: 'cli', value: '1' })).toBe('the command line')
    expect(replacedFrom({ source: 'arg', value: '1' })).toBe('an argument')
  })
})
