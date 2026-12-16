export declare const siteUrl = "https://mokapi.io";
export declare const author: {
    '@type': string;
    name: string;
    url: string;
};
export declare const defaultImage: {
    url: string;
    alt: string;
};
export declare function absoluteImageUrl(image?: {
    url: string;
}): string;
export type JsonLdNode = {
    '@type': string;
    [property: string]: unknown;
};
type Article = {
    path: string;
    title: string;
    description: string;
    published: string | Date;
    modified: string;
    image?: {
        url: string;
        alt: string;
    };
};
type Crumb = {
    label: string;
    path?: string;
    type?: 'headline' | 'root';
};
export declare function organizationNode(): JsonLdNode;
export declare function websiteNode(): JsonLdNode;
export declare function softwareApplicationNode(version: string): JsonLdNode;
export declare function articleType(path: string): 'BlogPosting' | 'TechArticle' | undefined;
export declare function articleNode(article: Article): JsonLdNode | undefined;
export declare function toDay(date: string | Date): string;
export declare function breadcrumbNode(trail: Crumb[]): {
    '@type': 'BreadcrumbList';
    itemListElement: {
        '@type': 'ListItem';
        position: number;
        name: string;
        item: string;
    }[];
};
export declare function graph(...nodes: JsonLdNode[]): {
    '@context': string;
    '@graph': JsonLdNode[];
};
export {};
