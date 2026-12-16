export declare const protocols: string[];
export interface RelatedEntry {
    title: string;
    description: string;
    date?: string;
    tech?: string;
}
export type RelatedCatalog = {
    [path: string]: RelatedEntry;
};
export interface RelatedCard {
    path: string;
    title: string;
    description: string;
}
export type RelatedKind = 'resource' | 'protocol' | 'other';
export interface RelatedPage {
    path: string;
    kind: RelatedKind;
    tech?: string;
    related?: string[];
}
export declare function normalizeDocPath(path: string): string;
export declare function relatedKind(source: string, meta: DocMeta): {
    kind: RelatedKind;
    tech?: string;
};
export declare function protocolEntryPath(nav: DocConfig, tech: string): string | undefined;
export declare function navPaths(nav: DocConfig): string[];
export declare function unknownRelatedPaths(related: string[], knownPaths: string[]): string[];
export declare function selectRelated(page: RelatedPage, catalog: RelatedCatalog, entryOf: (tech: string) => string | undefined): RelatedCard[];
export declare function relatedCardsOf(entry: DocEntry, meta: DocMeta, nav: DocConfig, catalog: RelatedCatalog): RelatedCard[];
