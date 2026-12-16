import type { Plugin } from 'vite';
import { type RelatedCatalog } from './src/composables/related-links.ts';
export declare function resourceDates(sources: string[], docsRoot: string): Record<string, string>;
export declare function relatedCatalog(files: {
    source: string;
    text: string;
}[], nav: DocConfig): RelatedCatalog;
export declare function docsIndex(isDashboard: boolean): Plugin;
