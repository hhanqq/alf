import {getResponseSourceDocuments, type ResponseSource} from './source-documents';
import {getCitedAnswerBlocks, getAnswerSourceOrder, type CitedClaim} from './cited-answer-model';
import './cited-answer.css';
export {getAnswerSourceOrder};
export type {CitedClaim};

/** Display the generated answer verbatim; source tokens become numbered references. */
export function CitedAnswer({text, claims=[], sources, panelId, onSource, sourceOrder}: {
    text: string;
    sourceOrder?: string[];
    claims?: CitedClaim[];
    sources: Record<string, ResponseSource>;
    panelId: string;
    onSource: (ref:string)=>void;
}) {
    const blocks=getCitedAnswerBlocks(text,claims);
    if(!text.trim())return <div className='assistant-cited-answer'><p className='assistant-answer-evidence-note'>Модель не вернула текст ответа. Попробуйте повторить вопрос.</p></div>;
    const documents=getResponseSourceDocuments(sources,sourceOrder??getAnswerSourceOrder(text,claims));
    const numbers=new Map(documents.flatMap((document,index)=>document.refs.map(ref=>[ref,index+1] as const)));
    return <div className='assistant-cited-answer'><p>{blocks.map((segments,blockIndex)=><span className='assistant-answer-block' key={blockIndex}>{segments.map((segment,index)=>{
        if('text' in segment)return <span key={index}>{segment.text}</span>;
        const shown=new Set<number>();
        return <span className='assistant-answer-references' key={index}>{segment.refs.map(ref=>{
            const number=numbers.get(ref);
            if(number===undefined && sources[ref])return null;
            if(number===undefined)return <span className='assistant-answer-evidence-note' key={ref}> (источник не приложен)</span>;
            if(shown.has(number))return null;
            shown.add(number);
            return <button type='button' className='assistant-inline-citation' key={ref}
                aria-label={`Источник ${number}: ${sources[ref].title}`}
                aria-controls={panelId} title={sources[ref].title}
                onClick={()=>onSource(ref)}>[{number}]</button>;
        })}</span>;
    })}</span>)}</p></div>;
}
