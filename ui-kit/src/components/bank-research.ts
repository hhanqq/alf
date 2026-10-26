/** Select a complete, standalone quotation. Never rewrite or cut a bank statement. */
export function bankResearchExcerpt(fragments:readonly string[]):string|undefined {
    const segmenter=new Intl.Segmenter('ru',{granularity:'sentence'});
    for(const fragment of fragments){
        for(const paragraph of fragment.replace(/\r\n?/g,'\n').split(/\n+/)){
            if(/\||^(?:табл(?:ица|\.)?|рис(?:унок|\.)?|источник)\s*\d*\s*[:.]/iu.test(paragraph.trim()))continue;
            for(const {segment} of segmenter.segment(paragraph)){
                const quote=segment.replace(/\s+/g,' ').trim();
                if(quote.length<50||quote.length>260||!/[.!?][»”"')]*$/u.test(quote)||/…|\.{3}/u.test(quote))continue;
                if(/^(?:[«“"]?)(?:во-первых|во-вторых|в-третьих|кроме того|однако|также|это(?=[\s,.:])|эта(?=[\s,.:])|эти(?=[\s,.:])|этот(?=[\s,.:])|таким образом|следовательно|в результате|при этом|напомним|первый(?=[\s,.:—–])|второй(?=[\s,.:—–])|третьим?(?=[\s,.:—–]))/iu.test(quote))continue;
                if(/(?:(?:^|[\s(])см\.?\s|рис(?:\.|унок)|табл(?:\.|иц)|на графике|как (?:указано|отмечено) (?:выше|ниже)|в предыдущем)/iu.test(quote))continue;
                return quote;
            }
        }
    }
    return undefined;
}
