/** Alternate reading order, without pairing consequences or changing their priority within a category. */
export function interleaveOutcomes<T>(risks:readonly T[],opportunities:readonly T[]) {
    const result:{kind:'risk'|'opportunity';claim:T}[]=[];
    for(let index=0;index<Math.max(risks.length,opportunities.length);index++){
        if(index<risks.length)result.push({kind:'risk',claim:risks[index]});
        if(index<opportunities.length)result.push({kind:'opportunity',claim:opportunities[index]});
    }
    return result;
}
