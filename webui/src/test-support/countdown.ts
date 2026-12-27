import { vi } from 'vitest'

// The countdowns of the jobs read the clock and tick every second. Only the clock and its interval are faked, so the rest
// of the test runs as usual.
export async function withClock<T>(test: () => Promise<T>) {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
  try {
    return await test()
  } finally {
    vi.useRealTimers()
  }
}

// `in 1h 2min 3s` in seconds, also at the end of `2026-11-16 12:00:00 (in 1h 2min 3s)`
export function countdownSeconds(text: string | undefined) {
  const [, hours = '0', minutes = '0', seconds] = /in (?:(\d+)h )?(?:(\d+)min )?(\d+)s\)?$/.exec(text ?? '')!
  return Number(hours) * 3600 + Number(minutes) * 60 + Number(seconds)
}
