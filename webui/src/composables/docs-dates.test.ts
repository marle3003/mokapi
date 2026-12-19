// @vitest-environment node
import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { parseMetadata } from './markdown-text'

// Blogs and tutorials are articles in the structured data, which needs the publication day.
const docsDir = path.resolve(__dirname, '../../../docs')
const articleDirs = ['resources/blogs', 'resources/tutorials']
const dateFormat = /^\d{4}-\d{2}-\d{2}$/

function articleFiles(): string[] {
  return articleDirs.flatMap((dir) =>
    fs
      .readdirSync(path.join(docsDir, dir))
      .filter((name) => name.endsWith('.md'))
      .map((name) => path.join(docsDir, dir, name)),
  )
}

// js-yaml turns an unquoted date into a Date at UTC midnight
function isoDay(date: unknown): string | undefined {
  if (date instanceof Date) {
    return date.toISOString().substring(0, 10)
  }
  return typeof date === 'string' ? date : undefined
}

function dateProblem(file: string, today = new Date()): string | undefined {
  const name = path.relative(docsDir, file)
  const raw = parseMetadata(fs.readFileSync(file, 'utf8')).date
  if (raw === undefined) {
    return `${name}: date is missing`
  }
  const day = isoDay(raw)
  if (!day || !dateFormat.test(day) || Number.isNaN(Date.parse(day))) {
    return `${name}: date ${String(raw)} is not in YYYY-MM-DD format`
  }
  if (day > today.toISOString().substring(0, 10)) {
    return `${name}: date ${day} is in the future`
  }
  return undefined
}

describe('blog and tutorial dates', () => {
  it('finds the articles', () => {
    expect(articleFiles().length).toBeGreaterThan(0)
  })

  it.each(articleFiles().map((file) => [path.relative(docsDir, file), file]))(
    '%s has a publication date',
    (_name, file) => {
      expect(dateProblem(file)).toBeUndefined()
    },
  )

  it('reads an unquoted date from the front matter as a day', () => {
    const meta = parseMetadata('---\ntitle: x\ndate: 2025-06-25\n---\n')
    expect(isoDay(meta.date)).toBe('2025-06-25')
  })
})
