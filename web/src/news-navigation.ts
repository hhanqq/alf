/** Only in-app news collections may be used as the return destination. */
export function newsReturnTo(value?:string|null):string|undefined {
    return value&&value.length<=4096&&/^#\/(?:news|saved)(?:\?[^#]*)?$/.test(value)?value:undefined;
}
export function assistantHref(storyId?:number,returnTo?:string):string {
    const origin=newsReturnTo(returnTo),path=`#/assistant${storyId!==undefined?`/${storyId}`:''}`;
    return origin?`${path}?${new URLSearchParams({returnTo:origin})}`:path;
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
