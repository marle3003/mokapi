// @vitest-environment node
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { lastModified } from './sitemap-lastmod.js'

let dir

function git(...args) {
  execFileSync('git', ['-c', 'user.name=test', '-c', 'user.email=test@example.com', ...args], { cwd: dir, stdio: 'ignore' })
}

beforeEach(() => {
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sitemap-lastmod-'))
})

afterEach(() => {
  fs.rmSync(dir, { recursive: true, force: true })
})

describe('lastModified', () => {
  it('returns the date of the last commit as ISO UTC, not the mtime', () => {
    git('init', '-q')
    const file = path.join(dir, 'page.md')
    fs.writeFileSync(file, 'content')
    git('add', 'page.md')
    execFileSync('git', ['-c', 'user.name=test', '-c', 'user.email=test@example.com', 'commit', '-q', '-m', 'add page'], {
      cwd: dir,
      env: { ...process.env, GIT_COMMITTER_DATE: '2024-03-05T10:20:30+02:00', GIT_AUTHOR_DATE: '2024-03-05T10:20:30+02:00' },
    })
    fs.utimesSync(file, new Date('2030-01-01T00:00:00Z'), new Date('2030-01-01T00:00:00Z'))

    expect(lastModified(file)).toBe('2024-03-05T08:20:30.000Z')
  })

  it('returns the mtime of a file that is not committed', () => {
    git('init', '-q')
    const file = path.join(dir, 'new.md')
    fs.writeFileSync(file, 'content')
    const mtime = new Date('2025-06-07T08:09:10Z')
    fs.utimesSync(file, mtime, mtime)

    expect(lastModified(file)).toBe('2025-06-07T08:09:10.000Z')
  })

  it('returns the mtime in a folder without Git', () => {
    const file = path.join(dir, 'page.md')
    fs.writeFileSync(file, 'content')
    const mtime = new Date('2025-01-02T03:04:05Z')
    fs.utimesSync(file, mtime, mtime)

    expect(lastModified(file)).toBe('2025-01-02T03:04:05.000Z')
  })
})
