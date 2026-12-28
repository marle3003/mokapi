// A number with its noun in the right form: `1 path`, `1,200 paths`.
export function countOf(count: number, noun: string, plural = `${noun}s`): string {
  return `${count.toLocaleString('en')} ${count === 1 ? noun : plural}`
}
