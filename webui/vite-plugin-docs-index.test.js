// @vitest-environment node
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { relatedCatalog, resourceDates } from './vite-plugin-docs-index.ts'

let dir

function commit(file, date) {
  fs.mkdirSync(path.dirname(path.join(dir, file)), { recursive: true })
  fs.writeFileSync(path.join(dir, file), date)
  const env = { ...process.env, GIT_COMMITTER_DATE: date, GIT_AUTHOR_DATE: date }
  const git = ['-c', 'user.name=test', '-c', 'user.email=test@example.com']
  execFileSync('git', [...git, 'add', file], { cwd: dir })
  execFileSync('git', [...git, 'commit', '-q', '-m', file], { cwd: dir, env })
}

beforeEach(() => {
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'docs-dates-'))
  execFileSync('git', ['init', '-q'], { cwd: dir })
})

afterEach(() => {
  fs.rmSync(dir, { recursive: true, force: true })
})

describe('resourceDates', () => {
  it('maps every resource to the date of its last commit', () => {
    commit('resources/blogs/first.md', '2024-03-05T10:20:30+02:00')
    commit('resources/tutorials/second.md', '2025-01-02T03:04:05Z')

    expect(resourceDates(['resources/blogs/first.md', 'resources/tutorials/second.md'], dir)).toEqual({
      'resources/blogs/first.md': '2024-03-05T08:20:30.000Z',
      'resources/tutorials/second.md': '2025-01-02T03:04:05.000Z',
    })
  })

  it('ignores the reference docs', () => {
    commit('http/overview.md', '2024-03-05T10:20:30Z')

    expect(resourceDates(['http/overview.md'], dir)).toEqual({})
  })

  it('is empty without sources, as in the dashboard build which has no resources', () => {
    expect(resourceDates([], dir)).toEqual({})
  })
})

describe('relatedCatalog', () => {
  const nav = {
    Docs: {
      type: 'root',
      items: [
        { label: 'Kafka', source: 'kafka/overview.md', path: '/docs/kafka/overview', items: [
          { label: 'Scripting', source: 'kafka/scripting.md', path: '/docs/kafka/scripting' },
        ] },
        { label: 'LDAP', source: 'ldap/intro.md', path: '/docs/ldap/overview' },
        { label: 'Running', source: 'get-started/running.md', path: '/docs/get-started/running' },
        { label: 'Unrelated', source: 'get-started/test-data.md', path: '/docs/get-started/test-data' },
      ],
    },
    Resources: {
      type: 'root',
      items: [
        { label: 'Blog', source: 'resources/blogs/kafka.md', path: '/resources/blogs/kafka' },
        { label: 'Example', source: 'resources/examples/proxy.md', path: '/resources/examples/proxy' },
      ],
    },
  }

  function file(source, frontMatter) {
    return { source, text: `---\n${frontMatter}\n---\n# Body text that must not end up in the catalog` }
  }

  const files = [
    file('kafka/overview.md', 'title: Kafka overview\ndescription: Mock Kafka'),
    file('kafka/scripting.md', 'title: Kafka scripting\ndescription: Script Kafka'),
    file('ldap/intro.md', 'title: LDAP intro\ndescription: Mock LDAP'),
    file('get-started/running.md', 'title: Running\ndescription: Run Mokapi'),
    file('get-started/test-data.md', 'title: Test data\ndescription: Test data'),
    file('resources/blogs/kafka.md', 'title: Kafka blog\ndescription: A blog\ndate: 2025-08-18\ntech: kafka\nrelated:\n  - /docs/get-started/running'),
    file('resources/examples/proxy.md', 'title: Proxy\ndescription: An example\ntech: core'),
  ]

  it('has every resource, every curated target and the entry page of each protocol, and nothing else', () => {
    expect(relatedCatalog(files, nav)).toEqual({
      '/resources/blogs/kafka': { title: 'Kafka blog', description: 'A blog', date: '2025-08-18', tech: 'kafka' },
      '/resources/examples/proxy': { title: 'Proxy', description: 'An example', tech: 'core' },
      '/docs/get-started/running': { title: 'Running', description: 'Run Mokapi' },
      '/docs/kafka/overview': { title: 'Kafka overview', description: 'Mock Kafka' },
      '/docs/ldap/overview': { title: 'LDAP intro', description: 'Mock LDAP' },
    })
  })

  it('has no resources in the dashboard build', () => {
    const docsOnly = files.filter(({ source }) => !source.startsWith('resources/'))

    expect(Object.keys(relatedCatalog(docsOnly, nav)).sort()).toEqual(['/docs/kafka/overview', '/docs/ldap/overview'])
  })

  it('fails and names the file and the path when a curated path is not in the navigation', () => {
    const typo = file('resources/blogs/kafka.md', 'title: Kafka blog\ndescription: A blog\nrelated:\n  - /docs/kafka/scriptin')

    expect(() => relatedCatalog([...files.slice(0, -2), typo], nav))
      .toThrowError('resources/blogs/kafka.md: related path "/docs/kafka/scriptin" is not in docs/config.json')
  })

  it('accepts a curated path in another case or with a trailing slash', () => {
    const loose = file('resources/blogs/kafka.md', 'title: Kafka blog\ndescription: A blog\nrelated:\n  - /Docs/Kafka/Scripting/')

    expect(relatedCatalog([...files.slice(0, -2), loose], nav)['/docs/kafka/scripting']).toMatchObject({ title: 'Kafka scripting' })
  })
})
