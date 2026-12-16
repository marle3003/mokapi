// @vitest-environment node
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { resourceDates } from './vite-plugin-docs-index.ts'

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
