import { realpathSync } from 'node:fs'
import { homedir, tmpdir } from 'node:os'
import { fileURLToPath } from 'node:url'

// The demo is public. The answers of /api/system/memory and /api/system/config come from the machine that records them and name its
// directories: the config file, the working directory, maybe the home or temporary directory. They are replaced by a path that reads like
// a normal installation, and the recording fails if one is left.

export type LocalPaths = {
  // the folder of the demo configs on this machine and, in the container of the CI, the mount `/data`, also where Mokapi works
  configDirs: string[]
  homes: string[]
  temps: string[]
}

const publicConfigDir = '/etc/mokapi'
const publicHome = '/home/mokapi'
const publicTemp = '/tmp'
const containerMount = '/data'

export function localPaths(): LocalPaths {
  const demoConfigs = fileURLToPath(new URL('./demo-configs', import.meta.url))
  return {
    configDirs: withResolved([demoConfigs, process.cwd()]).concat(containerMount),
    homes: withResolved([homedir()]),
    temps: withResolved([tmpdir()]),
  }
}

// /tmp is /private/tmp on macOS, the answer names the one that Mokapi saw
function withResolved(paths: string[]) {
  return paths.flatMap((path) => [path, realpathSync(path)])
}

const escapeRegExp = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

export function withoutLocalPaths(answer: unknown, name: string, local: LocalPaths = localPaths()): unknown {
  if (answer === undefined) {
    throw new Error(`${name}: no answer to record`)
  }

  const publicPath = new Map<string, string>([
    ...local.configDirs.map((from) => [from, publicConfigDir] as const),
    ...local.homes.map((from) => [from, publicHome] as const),
    ...local.temps.map((from) => [from, publicTemp] as const),
  ].filter(([from, to]) => from !== to))
  // the longest first: the folder of the demo configs is in the home. One pass, so a public path is not replaced again.
  const roots = [...publicPath.keys()].sort((a, b) => b.length - a.length)
  // a root only counts at the start of a path: `/data` is not in `/api/configs/12/data` or `sensors/{sensorId}/data`
  const startOfPath = new RegExp(`(?<![\\w.}-])(${roots.map(escapeRegExp).join('|')})(?![\\w.-])`, 'g')

  const json = JSON.stringify(answer).replace(startOfPath, (root) => publicPath.get(root)!)

  const left = json.match(startOfPath)
  if (left) {
    throw new Error(`${name}: the answer still contains the local path ${left[0]}`)
  }
  return JSON.parse(json)
}
