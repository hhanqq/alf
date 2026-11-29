export type CitedClaim = {text: string; kind: 'fact' | 'alfa_analytics' | 'model'; sources: string[]};
export type AnswerSegment = {text: string} | {refs: string[]};
const REFERENCE = /\[([a-z][a-z0-9_-]*:[^\]\r\n]+)\]/gi;

/** Preserve the model's answer; never compose prose from its audit claims. */
export function getCitedAnswerSegments(text: string, claims: CitedClaim[] = []): AnswerSegment[] {
    if(!Array.isArray(claims))claims=[];
    const explicit = [...text.matchAll(REFERENCE)];
    if (explicit.length) {
        const segments: AnswerSegment[]=[];
        let cursor=0;
        for (const match of explicit) {
            const between=text.slice(cursor,match.index);
            const last=segments[segments.length-1];
            // Whitespace between citation tokens is presentation, not model prose.
            if(between&&!(last&&'refs' in last&&/^\s+$/.test(between)))segments.push({text:between});
            const refs=match[1].split(/[,;\s]+/).filter(Boolean);
            const previous=segments[segments.length-1];
            if(previous&&'refs' in previous)previous.refs=[...new Set([...previous.refs,...refs])];
            else segments.push({refs:[...new Set(refs)]});
            cursor=match.index!+match[0].length;
        }
        if(cursor<text.length)segments.push({text:text.slice(cursor)});
        return segments;
    }
    // Legacy answers: annotate only literally matching claims. A paraphrase is not evidence alignment.
    const matches:{start:number;end:number;refs:string[]}[]=[];
    for(const claim of claims) {
        const exact=claim.text.trim();
        if(!exact||!claim.sources.length)continue;
        const start=text.indexOf(exact);
        if(start>=0){
            let end=start+exact.length;
            // Keep a sentence-final period inserted by the chat service before its citation.
            if (!/[.!?…]$/u.test(exact) && text[end] === '.' && (end + 1 === text.length || /\s/u.test(text[end + 1]))) end++;
            const same=matches.find(match=>match.start===start&&match.end===end);
            if(same)same.refs=[...new Set([...same.refs,...claim.sources])];
            else matches.push({start,end,refs:claim.sources});
        }
    }
    matches.sort((a,b)=>a.start-b.start||b.end-a.end);
    const segments:AnswerSegment[]=[];
    let cursor=0;
    for(const match of matches) {
        if(match.start<cursor)continue;
        segments.push({text:text.slice(cursor,match.end)},{refs:[...new Set(match.refs)]});
        cursor=match.end;
    }
    if(cursor<text.length)segments.push({text:text.slice(cursor)});
    return segments.length?segments:[{text}];
}

export const getAnswerSourceOrder = (text:string,claims:CitedClaim[]=[]) =>
    getCitedAnswerSegments(text,claims).flatMap(segment=>'refs' in segment?segment.refs:[]);

/** Presentation boundaries only: preserve every word, separator and citation. */
export function getCitedAnswerBlocks(text:string,claims:CitedClaim[]=[]):AnswerSegment[][] {
    if(!text.trim())return [];
    const blocks:AnswerSegment[][]=[];
    let current:AnswerSegment[]=[],length=0;
    const flush=()=>{if(current.length)blocks.push(current);current=[];length=0;};
    for(const segment of getCitedAnswerSegments(text,claims)) {
        if('refs' in segment){current.push(segment);continue;}
        for(const part of segment.text.split(/(\n[\t ]*\n+|(?<=[.!?…])[\t ]+(?=[А-ЯЁA-Z«„]))/u)) {
            if(!part)continue;
            if(/\n[\t ]*\n/u.test(part)||(/^[\t ]+$/u.test(part)&&length>=280))flush();
            const last=current.at(-1);
            if(last&&'text' in last)last.text+=part;
            else current.push({text:part});
            length+=part.length;
        }
    }
    flush();
    return blocks;
}

export type AnswerSection = {heading?: string; paragraphs: AnswerSegment[][]};

const claimHeadings: Record<CitedClaim['kind'], string> = {
    fact: 'Что известно',
    alfa_analytics: 'Оценка Альфа-Банка',
    model: 'Вывод помощника',
};

/** Apply a claim's label only when the saved answer contains that exact claim in sequence. */
export function getAnswerSections(text: string, claims: CitedClaim[] = [], limitations: string[] = []): AnswerSection[] {
    let body = text.trim();
    const notes = Array.isArray(limitations) ? limitations.map(note => note.trim()).filter(Boolean) : [];
    const suffix = notes.length ? [notes.join(' '), notes.join('\n\n')].find(value => body.endsWith('\n\n' + value)) : undefined;
    if (suffix) body = body.slice(0, -suffix.length).trimEnd();
    const sections: AnswerSection[] = [];
    let remaining = body;
    for (const claim of Array.isArray(claims) ? claims : []) {
        const exact = claim.text.trim();
        if (!exact || !remaining.startsWith(exact) || !claimHeadings[claim.kind]) break;
        // The chat service may append a period to a claim before joining the answer.
        const end = exact.length + Number(remaining[exact.length] === '.');
        if (end < remaining.length && !/^\s/u.test(remaining.slice(end))) break;
        const paragraph = getCitedAnswerSegments(remaining.slice(0, end), claims);
        const heading = claimHeadings[claim.kind];
        const previous = sections.at(-1);
        if (previous && previous.heading === heading) previous.paragraphs.push(paragraph);
        else sections.push({heading, paragraphs: [paragraph]});
        remaining = remaining.slice(end).trimStart();
    }
    if (remaining || !sections.length) {
        // Older free-form answers may only contain inline references. Preserve their wording and order.
        const blocks = getCitedAnswerBlocks(body, claims);
        sections.length = 0;
        if (blocks.length) sections.push({heading: 'Главное', paragraphs: blocks.slice(0, 1)});
        if (blocks.length > 1) sections.push({heading: 'Подробности', paragraphs: blocks.slice(1)});
    }
    if (sections.length > 1 && sections[0].heading === claimHeadings.model) sections[0].heading = 'Главное';
    if (suffix) sections.push({heading: 'Ограничения источников', paragraphs: notes.map(note => getCitedAnswerSegments(note))});
    if (sections.length === 1 && sections[0].paragraphs.length === 1) sections[0].heading = undefined;
    return sections;
}
