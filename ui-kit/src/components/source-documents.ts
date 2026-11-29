import type {NewsContentMetadata} from "./source-content";
export interface ResponseSource extends NewsContentMetadata {
    ref: string;
    kind: 'news' | 'analytics' | 'forecast' | 'market' | 'counterparty' | 'feature';
    title: string;
    text?: string;
    url?: string;
    date?: string;
    page?: number;
    stale?: boolean;
}
export type ResponseSourceDocument = {ref: string; source: ResponseSource; excerpts: ResponseSource[]; refs: string[]};

/** Repeated excerpts share a document number; distinct dates retain distinct numbers. */
export function getResponseSourceDocuments(sources: Record<string, ResponseSource>, order: string[] = []): ResponseSourceDocument[] {
    const groups = new Map<string, ResponseSourceDocument>();
    for (const ref of new Set([...order, ...Object.keys(sources)])) {
        const source = sources[ref];
        if (!source) continue;
        const key = JSON.stringify([source.title.trim(), source.url ?? '', source.date ?? '']);
        const group = groups.get(key);
        if (group) {group.excerpts.push(source); group.refs.push(ref);}
        else groups.set(key, {ref, source, excerpts:[source], refs:[ref]});
    }
    // A title alone gives the reader nothing to inspect. Keep aliases when another excerpt adds detail.
    return [...groups.values()].filter(({source, excerpts}) =>
        Boolean(source.date?.trim()) || /^https?:\/\//i.test(source.url ?? '') ||
        excerpts.some(item => Boolean(item.page) || Boolean(item.text?.trim() && item.text.trim() !== source.title.trim()))
    );
}
