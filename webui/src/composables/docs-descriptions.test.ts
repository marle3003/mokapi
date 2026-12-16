// @vitest-environment node
import fs from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { parseMetadata } from './markdown-text'

// Search engines cut descriptions off at about 160 characters and ignore very short ones.
const minLength = 70
const maxLength = 160

const docsDir = path.resolve(__dirname, '../../../docs')

function markdownFiles(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const file = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      return markdownFiles(file)
    }
    return entry.name.endsWith('.md') ? [file] : []
  })
}

function descriptionProblem(file: string): string | undefined {
  const description = parseMetadata(fs.readFileSync(file, 'utf8')).description
  const name = path.relative(docsDir, file)
  if (!description) {
    return `${name}: description is missing`
  }
  const length = description.length
  if (length < minLength || length > maxLength) {
    return `${name}: description has ${length} characters, expected ${minLength}-${maxLength}`
  }
  return undefined
}

describe('docs descriptions', () => {
  it('finds the docs', () => {
    expect(markdownFiles(docsDir).length).toBeGreaterThan(0)
  })

  it.each(markdownFiles(docsDir).map((file) => [path.relative(docsDir, file), file]))(
    '%s has a description of 70-160 characters',
    (_name, file) => {
      expect(descriptionProblem(file)).toBeUndefined()
    },
  )
})
