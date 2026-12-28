import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { text } from '@/test-support/dom-queries'
import { systemConfig } from '@/test-support/system-dashboard-api'
import StartupValues from './StartupValues.vue'

const mounted: VueWrapper[] = []

const last = <T>(items: T[]) => items[items.length - 1]

function mountValues(report: StartupReport = systemConfig('values')) {
  const wrapper = mount(StartupValues, { props: { report }, attachTo: document.body })
  mounted.push(wrapper)
  const groupTitles = () => wrapper.findAll('h3').map(h => text(h.element))
  // the section of a group by its title, the title starts with it and is followed by the number of values
  const group = (title: string) => wrapper.findAll('section').find(section => text(section.get('h3').element)!.startsWith(title))!
  const rows = (title: string) => group(title).findAll('tbody tr')
  const row = (title: string, key: string) => rows(title).find(r => text(r.get('td code').element) === key)!
  const defaultsSwitch = () => wrapper.get<HTMLInputElement>('input[role="switch"]')
  const file = () => wrapper.get('.startup-file')
  return { wrapper, groupTitles, group, rows, row, defaultsSwitch, file }
}

afterEach(() => {
  mounted.splice(0).forEach(w => w.unmount())
  vi.unstubAllGlobals()
})

describe('StartupValues', () => {
  describe('groups', () => {
    it('has CLI flags, Arguments, Environment variables and Config file in this order, the defaults are not there yet', () => {
      const { groupTitles } = mountValues()

      expect(groupTitles()).toEqual(['CLI flags 3', 'Arguments 2', 'Environment variables 6', 'Config file 7'])
    })

    it('has key and value in each group, and the flag or the variable in a column of its own', () => {
      const { group } = mountValues()

      expect(group('CLI flags').findAll('th').map(th => th.text())).toEqual(['Key', 'Value', 'Flag'])
      expect(group('Environment variables').findAll('th').map(th => th.text())).toEqual(['Key', 'Value', 'Variable'])
      expect(group('Arguments').findAll('th').map(th => th.text())).toEqual(['Key', 'Value'])
      expect(group('Config file').findAll('th').map(th => th.text())).toEqual(['Key', 'Value'])
    })

    it('lists the values of a group with the name of the flag or the variable', () => {
      const { row } = mountValues()

      expect(text(row('Environment variables', 'log.format').element)).toContain('MOKAPI_LOG_FORMAT')
      expect(text(row('CLI flags', 'log.level').element)).toContain('--log-level')
    })

    it('puts the name of the flag or the variable below the key too, for a narrow view that has no column for it', () => {
      const { row } = mountValues()

      expect(text(row('Environment variables', 'log.format').get('td .startup-name-below').element)).toBe('MOKAPI_LOG_FORMAT')
    })

    it('keeps an empty group with its text', () => {
      const { group, wrapper } = mountValues(systemConfig('nothingSet'))

      expect(text(group('CLI flags').get('p').element)).toBe('No flag was set.')
      expect(text(group('Arguments').get('p').element)).toBe('No config was passed as an argument.')
      expect(text(group('Environment variables').get('p').element)).toBe('No variable starting with MOKAPI_ was used.')
      expect(wrapper.findAll('table')).toHaveLength(0)
    })

    it('leaves the group of the config file out if Mokapi found none, and keeps the other groups', () => {
      const { groupTitles } = mountValues(systemConfig('noConfigFile'))

      expect(groupTitles()).toEqual(['CLI flags 3', 'Arguments 2', 'Environment variables 6'])
    })

    it('keeps the group of the config file if the file sets no value', () => {
      const { group } = mountValues({ configFile: '/etc/mokapi/mokapi.yaml', values: [] })

      expect(text(group('Config file').get('p').element)).toBe('The config file sets no value.')
    })
  })

  describe('the config file', () => {
    it('shows its path', () => {
      const { file } = mountValues()

      expect(text(file().element)).toContain('/etc/mokapi/mokapi.yaml')
    })

    it('says that none was found and shows where Mokapi looked', () => {
      const { file } = mountValues(systemConfig('noConfigFile'))

      expect(text(file().element)).toContain('No config file found.')
      expect(file().findAll('code').map(code => code.text())).toEqual([
        '/app/mokapi.yaml', '/app/mokapi.yml', '/app/mokapi.json', '/etc/mokapi/mokapi.yaml', '/etc/mokapi/mokapi.yml', '/etc/mokapi/mokapi.json',
      ])
    })

    it('has no copy button without a file', () => {
      const { file } = mountValues(systemConfig('noConfigFile'))

      expect(file().find('button').exists()).toBe(false)
    })

    describe('copy button', () => {
      it('has a name, and puts the path on the clipboard and says so', async () => {
        const writeText = vi.fn().mockResolvedValue(undefined)
        vi.stubGlobal('navigator', { clipboard: { writeText } })
        const { file } = mountValues()
        const button = file().get('button')
        expect(button.attributes('aria-label')).toBe('Copy path')

        await button.trigger('click')
        await flushPromises()

        expect(writeText).toHaveBeenCalledWith('/etc/mokapi/mokapi.yaml')
        expect(text(file().element)).toContain('Copied')
        expect(file().get('[aria-live="polite"]').text()).toBe('Copied to the clipboard')
      })

      it('selects the path and says so where the page has no clipboard (http in a pod)', async () => {
        vi.stubGlobal('navigator', { clipboard: undefined })
        const { file } = mountValues()

        await file().get('button').trigger('click')
        await flushPromises()

        expect(window.getSelection()!.toString()).toBe('/etc/mokapi/mokapi.yaml')
        expect(text(file().element)).toContain('Press Ctrl+C')
        expect(file().get('[aria-live="polite"]').text()).toBe('Selected. Press Ctrl+C, or Cmd+C on a Mac, to copy.')
      })
    })
  })

  describe('the number of values and the defaults', () => {
    it('counts the values that were set, without the defaults', () => {
      const { wrapper } = mountValues()

      expect(text(wrapper.get('.startup-tools').element)).toContain('18 values set')
    })

    it('says 1 value set for one', () => {
      const { wrapper } = mountValues({ configFile: '/m.yaml', values: [{ key: 'api.port', value: '80', source: 'file' }] })

      expect(text(wrapper.get('.startup-tools').element)).toContain('1 value set')
    })

    it('says that Mokapi runs with its defaults if nothing was set', () => {
      const { wrapper } = mountValues(systemConfig('nothingSet'))

      expect(text(wrapper.get('.startup-tools').element)).toContain('No value was set, Mokapi runs with its defaults.')
    })

    it('hides the defaults, and shows them as the last group with the switch', async () => {
      const { defaultsSwitch, groupTitles, group } = mountValues()
      expect(defaultsSwitch().element.checked).toBe(false)
      expect(defaultsSwitch().attributes('id')).toBeTruthy()

      await defaultsSwitch().setValue(true)

      expect(last(groupTitles())).toBe('Defaults 9')
      expect(group('Defaults').findAll('th').map(th => th.text())).toEqual(['Key', 'Value'])
      expect(group('Defaults').findAll('tbody tr')[0]!.findAll('td').map(td => td.text())).toEqual(['api.dashboard', 'true'])

      await defaultsSwitch().setValue(false)
      expect(last(groupTitles())).toBe('Config file 7')
    })

    it('has a label for the switch that names what it shows', () => {
      const { wrapper, defaultsSwitch } = mountValues()

      expect(text(wrapper.get(`label[for="${defaultsSwitch().attributes('id')}"]`).element)).toBe('Show defaults')
    })

    it('shows the defaults of a Mokapi that was started without anything', async () => {
      const { defaultsSwitch, groupTitles } = mountValues(systemConfig('nothingSet'))

      await defaultsSwitch().setValue(true)

      expect(groupTitles()).toEqual(['CLI flags', 'Arguments', 'Environment variables', 'Defaults 9'])
    })
  })

  describe('replaced values', () => {
    it('stands below the value that won, with the source of each', () => {
      const { row } = mountValues()

      expect(text(row('Environment variables', 'event.store.default.size').get('.startup-replaced').element)).toBe('replaces 100 from the config file')
      expect(text(row('CLI flags', 'log.level').get('.startup-replaced').element))
        .toBe('replaces warn from MOKAPI_LOG_LEVEL, info from the config file')
    })

    it('has no line for a value that replaced nothing', () => {
      const { row } = mountValues()

      expect(row('Environment variables', 'log.format').find('.startup-replaced').exists()).toBe(false)
    })

    it('reads a replaced secret as hidden', () => {
      const { row } = mountValues()

      const replaced = row('Environment variables', 'rootCaKey').get('.startup-replaced')
      expect(text(replaced.element)).toBe('replaces •••••• hidden by Mokapi from the config file')
      expect(replaced.get('.visually-hidden').text()).toBe('hidden by Mokapi')
    })

    it('says that a replaced value was empty', () => {
      const { row } = mountValues({
        values: [{ key: 'log.level', value: 'debug', source: 'cli', name: '--log-level', replaces: [{ source: 'env', name: 'MOKAPI_LOG_LEVEL', value: '' }] }],
      })

      expect(text(row('CLI flags', 'log.level').get('.startup-replaced').element)).toBe('replaces empty from MOKAPI_LOG_LEVEL')
    })

    it('shows a replaced list of URLs that arrives fully masked as one hidden value', () => {
      const { row } = mountValues({
        values: [{
          key: 'providers.http.urls[0]', value: 'https://specs.example.com/a.json?token=••••••', secret: true, source: 'cli', name: '--providers-http-url',
          replaces: [{ source: 'env', name: 'MOKAPI_PROVIDERS_HTTP_URLS', value: '••••••' }],
        }],
      })

      expect(text(row('CLI flags', 'providers.http.urls[0]').get('.startup-replaced').element))
        .toBe('replaces •••••• hidden by Mokapi from MOKAPI_PROVIDERS_HTTP_URLS')
    })
  })

  describe('values', () => {
    it('shows a value of an empty text as empty, it did arrive', () => {
      const { row } = mountValues()

      expect(text(row('Environment variables', 'api.search.indexPath').get('td:nth-child(2)').element)).toBe('empty')
    })

    it('has a name for a masked value that a screen reader reads, while the bullets are for the eyes', () => {
      const { row } = mountValues()

      const value = row('Config file', 'certificates.static[0].key').get('td:nth-child(2)')
      expect(value.get('[aria-hidden="true"]').text()).toBe('••••••')
      expect(value.get('.visually-hidden').text()).toBe('hidden by Mokapi')
      expect(value.get('.startup-masked').attributes('title')).toBe('Hidden by Mokapi')
    })

    it('hides only the masked part of a URL', () => {
      const { row } = mountValues()

      const value = row('Config file', 'providers.git.repositories[0].url').get('td:nth-child(2)')
      expect(text(value.element)).toBe('https://github.com/acme/api-specs.git?ref=•••••• hidden by Mokapi')
      expect(value.findAll('.startup-masked')).toHaveLength(1)
    })

    it('leaves the path of a key that exists as it is', () => {
      const { row } = mountValues()

      const value = row('Config file', 'providers.git.repositories[0].auth.github.privateKey').get('td:nth-child(2)')
      expect(text(value.element)).toBe('/run/secrets/github-app.pem')
      expect(value.find('.startup-masked').exists()).toBe(false)
    })

    it('says that an inline config is hidden, because the count is all that Mokapi shows of it', () => {
      const { row } = mountValues({
        values: [{ key: 'configs[0]', value: '1 inline config, 2.3 KB', secret: true, source: 'cli', name: '--config' }],
      })

      const value = row('CLI flags', 'configs[0]').get('td:nth-child(2)')
      expect(text(value.element)).toBe('1 inline config, 2.3 KB hidden by Mokapi')
      expect(value.find('.startup-masked').exists()).toBe(false)
    })

    it('shows a value that is not a secret as it is, without a note', () => {
      const { row } = mountValues()

      expect(text(row('Config file', 'api.port').get('td:nth-child(2)').element)).toBe('8090')
    })

    it('shows a very long value and key in full, they wrap', () => {
      const key = `providers.git.repositories[0].${'x'.repeat(120)}`
      const value = `https://example.com/${'a'.repeat(300)}`
      const { row } = mountValues({ configFile: '/m.yaml', values: [{ key, value, source: 'file' }] })

      expect(text(row('Config file', key).get('td:nth-child(2)').element)).toBe(value)
    })
  })
})
