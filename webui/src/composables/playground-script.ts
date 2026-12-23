const scheme = 'playground:'

// Mokapi reports the file of a playground script as `playground:///orders.ts` (config/dynamic
// ConfigInfo.Path), the dashboard shows it as `playground:/orders.ts`.
export function isPlaygroundScript(fileOrUrl: string | undefined): boolean {
    return !!fileOrUrl?.startsWith(scheme)
}

export function formatScriptName(fileOrUrl: string): string {
    return isPlaygroundScript(fileOrUrl) ? fileOrUrl.replace(`${scheme}///`, `${scheme}/`) : fileOrUrl
}
