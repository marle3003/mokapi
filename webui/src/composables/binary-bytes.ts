// Sizes of memory with 1024, the unit of a container limit: `512Mi` is 512 MB. The memory of a container, the heap and the
// event stores are written with it, so that one heap has one number everywhere. `usePrettyBytes` keeps 1000 for files and bodies.
const KB = 1024
const MB = KB * KB
const GB = MB * KB

// A unit starts where the number below would be written as 1024 (or 1000 KB as 1.0 MB), so no unit reads 1024.
export function formatBinaryBytes(bytes: number): string {
  if (bytes >= 1023.5 * MB) {
    return `${(bytes / GB).toFixed(1)} GB`
  }
  if (bytes >= 10 * MB) {
    return `${Math.round(bytes / MB)} MB`
  }
  if (bytes >= 999.5 * KB) {
    return `${(bytes / MB).toFixed(1)} MB`
  }
  if (bytes >= 1023.5) {
    return `${Math.round(bytes / KB)} KB`
  }
  return `${Math.round(bytes)} B`
}
