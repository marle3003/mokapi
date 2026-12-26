interface SearchItem {
    type: string
    domain?: string
    title: string
    description?: string
    fragments: string[]
    params: { [name: string]: string }
    time?: string
}

interface SearchFacet {
    value: string
    count: number
}