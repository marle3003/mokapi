import { spawn, type ChildProcess } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const demoConfigsDir = fileURLToPath(new URL('./demo-configs', import.meta.url))

// How the System view of the demo shows how Mokapi was started: the config file demo-configs/mokapi.yaml and a value of it that an
// environment variable replaces. The CI sets the same two variables for the container, in .github/actions/publish-website/action.yml.
const startupEnv = {
  MOKAPI_CONFIG_FILE: fileURLToPath(new URL('./demo-configs/mokapi.yaml', import.meta.url)),
  MOKAPI_EVENT_STORE_DEFAULT_SIZE: '500',
}

let proc: ChildProcess | undefined

type StartOptions = {
  /** the Mokapi binary, `mokapi` from the PATH by default */
  bin?: string
  /** no Mokapi output in the terminal */
  quiet?: boolean
  /** extra time after the start, e.g. to get a useful memory usage metric */
  warmUpMs?: number
  /** extra Mokapi configuration, e.g. `MOKAPI_API_PLAYGROUND: 'true'` */
  env?: Record<string, string>
}

// Starts Mokapi with the demo configs and waits until all demo services are listed. Spawns the
// binary itself (not `go run`), so SIGTERM reaches the process that holds the ports.
export async function startMokapi({ bin = 'mokapi', quiet = false, warmUpMs = 0, env: extraEnv = {} }: StartOptions = {}) {
  // MOKAPI_* variables are Mokapi configuration, so MOKAPI_BIN must not reach the process
  const env = { ...process.env, ...startupEnv, ...extraEnv }
  delete env.MOKAPI_BIN
  proc = spawn(bin, ['./'], { cwd: demoConfigsDir, stdio: quiet ? 'ignore' : 'inherit', env })

  await waitForMokapi()
  // the scripts run a moment after their config is listed, and a request before that isn't handled by them
  await sleep(SCRIPT_START_MS + warmUpMs)
}

// Polls instead of sleeping a fixed time.
async function waitUntil(what: string, isReady: () => Promise<boolean>, timeoutMs = 60_000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      if (await isReady()) return
    } catch {
      // not listening yet
    }
    await sleep(250)
  }
  throw new Error(`${what} not ready after ${timeoutMs / 1000} s`)
}

export const waitForUrl = (url: string) => waitUntil(url, async () => (await fetch(url)).ok)

// The API answers before the configs are loaded, so wait until all demo services are listed.
// Keep the number in sync with the services defined in demo-configs/ (Petstore, Kafka orders,
// MQTT, WebSocket chat, mail, LDAP).
const DEMO_SERVICE_COUNT = 6
const SCRIPT_START_MS = 1000
const waitForMokapi = () => waitUntil('Mokapi demo services', async () => {
  const services = await (await fetch('http://localhost:8080/api/services')).json()
  if (services.length < DEMO_SERVICE_COUNT) return false
  // webhook.ts sends the webhooks of drive-http.ts, a request before it ran sends none
  const configs: { url: string }[] = await (await fetch('http://localhost:8080/api/configs')).json()
  return configs.some((c) => c.url.endsWith('/webhook.ts'))
})

// Safe to call when Mokapi was never started or is already stopped.
export function stopMokapi() {
    if (proc && !proc.killed) {
        console.log('🛑 Stopping Mokapi...')
        proc.kill('SIGTERM')
    }
}

function sleep(ms: number) {
  return new Promise((resolve) => {
    setTimeout(resolve, ms);
  });
}