// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { withoutLocalPaths, type LocalPaths } from './local-paths.ts'

const local: LocalPaths = {
  configDirs: ['/Users/jane/mokapi/webui/scripts/dashboard-demo/demo-configs', '/private/work/demo-configs', '/data'],
  homes: ['/Users/jane', '/private/home/jane'],
  temps: ['/var/folders/ab/T', '/private/var/folders/ab/T'],
}

describe('withoutLocalPaths', () => {
  it('shows the config file as if Mokapi ran from /etc/mokapi, for the recording machine and for the container mount', () => {
    for (const dir of local.configDirs) {
      const answer = { configFile: `${dir}/mokapi.yaml`, values: [{ key: 'configFile', value: `${dir}/mokapi.yaml` }] }

      expect(withoutLocalPaths(answer, 'system_config', local))
        .toEqual({ configFile: '/etc/mokapi/mokapi.yaml', values: [{ key: 'configFile', value: '/etc/mokapi/mokapi.yaml' }] })
    }
  })

  it.each([
    ['home', '/Users/jane/.mokapi/index', '/home/mokapi/.mokapi/index'],
    ['resolved home', '/private/home/jane/index', '/home/mokapi/index'],
    ['temporary directory', '/var/folders/ab/T/mokapi/index', '/tmp/mokapi/index'],
    ['resolved temporary directory', '/private/var/folders/ab/T/mokapi/index', '/tmp/mokapi/index'],
  ])('replaces the %s', (_, path, expected) => {
    expect(withoutLocalPaths({ path }, 'system_config', local)).toEqual({ path: expected })
  })

  it('replaces the directory of the config before the home that contains it', () => {
    const answer = { searched: ['/Users/jane/mokapi/webui/scripts/dashboard-demo/demo-configs/mokapi.yaml'] }

    expect(withoutLocalPaths(answer, 'system_config', local)).toEqual({ searched: ['/etc/mokapi/mokapi.yaml'] })
  })

  it('leaves an answer without a local path as it is', () => {
    const answer = { go: { heap: 1 }, values: [{ key: 'health.path', value: '/health' }, { key: 'x', value: '/api/configs/12/data' }] }

    expect(withoutLocalPaths(answer, 'system_memory', local)).toEqual(answer)
  })

  it('leaves an address with a parameter before the name of the mount as it is', () => {
    const answer = { stores: [{ kind: 'topic', name: 'sensors/{sensorId}/data' }, { kind: 'path', name: '/pet/{petId}/data/raw' }] }

    expect(withoutLocalPaths(answer, 'system_memory', local)).toEqual(answer)
  })

  it('fails and names the answer and the path if one is left, here because the public path contains the home of the machine', () => {
    const answer = { configFile: '/etc/jane/demo-configs/mokapi.yaml' }
    const homeInEtc = { ...local, configDirs: ['/etc/jane/demo-configs'], homes: ['/etc'] }

    expect(() => withoutLocalPaths(answer, 'system_config', homeInEtc)).toThrow(/system_config.*\/etc/)
  })

  it('fails if there is no answer', () => {
    expect(() => withoutLocalPaths(undefined, 'system_memory', local)).toThrow('system_memory')
  })
})
