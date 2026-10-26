/** Use publisher text immediately; a repeated headline is not a description. */
export function usefulRssDescription(title:string,summary:string|undefined):string|undefined {
    const heading=title.replace(/\s+/gu,' ').trim();
    let text=(summary??'').replace(/\s+/gu,' ').trim();
    if(heading&&text.toLocaleLowerCase('ru').startsWith(heading.toLocaleLowerCase('ru'))){
        const tail=text.slice(heading.length);
        if(!tail||/^[\s:;,.!?—–-]/u.test(tail))text=tail.replace(/^[\s:;,.!?—–-]+/u,'');
    }
    const comparable=(value:string)=>value.toLocaleLowerCase('ru').replace(/[^\p{L}\p{N}]/gu,'');
    return text&&comparable(text)&&comparable(text)!==comparable(heading)?text:undefined;
}

/** Keep whole publisher sentences in the card, with the original available on request. */
export function rssDescriptionDisplay(text:string,limit=180):{lead:string;expandable:boolean} {
    if(Array.from(text).length<=limit&&!/\.{2,}|…/u.test(text))return {lead:text,expandable:false};
    const sentences=new Intl.Segmenter('ru',{granularity:'sentence'}).segment(text);
    let lead='';
    for(const {segment} of sentences){
        const sentence=segment.trim();
        if(!/[.!?][»”"')\]]*$/u.test(sentence)||/\.{2,}|…/u.test(sentence))break;
        const next=lead?`${lead} ${sentence}`:sentence;
        if(Array.from(next).length>limit)break;
        lead=next;
    }
    return {lead,expandable:true};
}
