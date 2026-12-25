// The status code as the key of its button and of the schema it shows.
export function statusKey(response: { statusCode: number | string }): string {
    return String(response.statusCode)
}

// The responses of an operation as their buttons are listed: status codes ascending, the others
// (default, 4XX) after them in the order of the specification.
export function orderedResponses(responses: HttpResponse[] | undefined): HttpResponse[] {
    return [...responses ?? []].sort((r1, r2) => {
        const named1 = typeof r1.statusCode === 'string'
        const named2 = typeof r2.statusCode === 'string'
        if (named1 || named2) {
            return Number(named1) - Number(named2)
        }
        return Number(r1.statusCode) - Number(r2.statusCode)
    })
}

// What the user picked (a content type, a status code) is kept as its key, because the operation
// is loaded again and its objects are new then. The first item is shown until the user picks one
// and when the picked one is gone.
export function pickByKey<T>(items: T[] | undefined, key: (item: T) => string, picked: string | undefined): T | undefined {
    return items?.find(item => key(item) === picked) ?? items?.[0]
}
