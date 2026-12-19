import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'

// The date of the last commit that changed the file, so a fresh checkout or build doesn't make
// every page look modified. Files Git doesn't know (uncommitted, no repository) use the mtime.
export function lastModified(file) {
  return (commitDate(file) ?? fs.statSync(file).mtime).toISOString()
}

function commitDate(file) {
  try {
    const date = execFileSync('git', ['log', '-1', '--format=%cI', '--', path.basename(file)], {
      cwd: path.dirname(path.resolve(file)),
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim()
    return date ? new Date(date) : undefined
  } catch {
    return undefined
  }
}
