import type { RouteLocationNormalizedLoaded } from "vue-router";
export declare function useFileResolver(): {
    resolve: (config: DocConfig, route: RouteLocationNormalizedLoaded) => DocEntry | undefined;
    getBreadcrumb: (config: DocConfig, route: RouteLocationNormalizedLoaded) => DocEntry[] | undefined;
    getEntryBySource: (config: DocConfig, source: string) => DocEntry | undefined;
};
