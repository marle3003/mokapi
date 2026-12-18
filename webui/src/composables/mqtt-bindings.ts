// The REST API lists the fields of a binding in no fixed order, the dashboard shows them by name.
export function sortedEntries(fields: object | undefined): [string, unknown][] {
    return Object.entries(fields ?? {}).sort(([a], [b]) => a.localeCompare(b))
}

// Values of a binding as the dashboard shows them: schemas and other objects as compact JSON,
// fields sorted by name.
export function formatBindingValue(value: unknown): string {
    if (typeof value !== 'object' || value === null) {
        return String(value)
    }
    return JSON.stringify(value, (_, v) => (v && typeof v === 'object' && !Array.isArray(v) ? Object.fromEntries(sortedEntries(v)) : v))
}

export function formatBindings(bindings: object | undefined): string {
    return sortedEntries(bindings)
        .map(([name, value]) => `${name}: ${formatBindingValue(value)}`)
        .join(', ')
}

export function sortOperations(operations: MqttOperation[] | undefined): MqttOperation[] {
    return [...(operations ?? [])].sort((a, b) => a.name.localeCompare(b.name))
}
