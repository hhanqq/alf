/** Only in-app news collections may be used as the return destination. */
export function newsReturnTo(value?:string|null):string|undefined {
    return value&&value.length<=4096&&/^#\/(?:news|saved)(?:\?[^#]*)?$/.test(value)?value:undefined;
}
export function assistantHref(storyId?:number,returnTo?:string):string {
    const origin=newsReturnTo(returnTo),path=`#/assistant${storyId!==undefined?`/${storyId}`:''}`;
    return origin?`${path}?${new URLSearchParams({returnTo:origin})}`:path;
}
