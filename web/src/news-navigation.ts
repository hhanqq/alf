import type {BackdropFilter} from './components/NewsBackdrop';

export function newsBackdropHref(filter: BackdropFilter = 'all'): string {
    return `#/news?backdrop=${filter}`;
}

export function parseNewsBackdropFilter(query: string): BackdropFilter | undefined {
    const filter = new URLSearchParams(query).get('backdrop');
    if (filter === 'all' || filter === 'risk' || filter === 'opportunity' || filter === 'unknown') return filter;
}

/** Only the bank home and in-app news collections may be used as the return destination. */
export function newsReturnTo(value?:string|null):string|undefined {
    if (value === "#/") return value;
    return value&&value.length<=4096&&/^#\/(?:news|saved)(?:\?[^#]*)?$/.test(value)?value:undefined;
}
export function assistantHref(storyId?:number,returnTo?:string,view?:'chat'):string {
    const origin=newsReturnTo(returnTo),path=`#/assistant${storyId!==undefined?`/${storyId}`:''}`;
    const params = new URLSearchParams();
    if (view && storyId !== undefined) params.set('view', view);
    if (origin) params.set('returnTo', origin);
    return params.size ? `${path}?${params}` : path;
}

/** Keep the originating news list when switching assistant conversations. */
export function assistantChatHref(options: {chat?: number; select?: 'story'; returnTo?: string} = {}): string {
    const params = new URLSearchParams();
    if (options.chat !== undefined) params.set('chat', String(options.chat));
    if (options.select) params.set('select', options.select);
    const origin = newsReturnTo(options.returnTo);
    if (origin) params.set('returnTo', origin);
    return params.size ? `#/assistant?${params}` : '#/assistant';
}
