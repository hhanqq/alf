import {AnalysisOffer} from './promo/AnalysisOffer';
import type {CollectionTurn} from '../api';
import {CitedAnswer} from './CitedAnswer';
import {prepareChatSources} from './chat-answer-sources';
import {ResponseSources} from './ResponseSources';

export const collectionSections=[['summary','Главный вывод'],['connections','Как связаны события'],['risks','Риски'],['opportunities','Возможности'],['actions','Что стоит проверить']] as const;
export function CollectionAnswer({turn,panelId,activeSource,onSource,structured=true}:{turn:CollectionTurn;panelId:string;activeSource:string|null;onSource:(ref:string|null)=>void;structured?:boolean}) {
    if(!turn.response)return null;
    const response=turn.response;
    const sections=collectionSections.filter(([key])=>response[key]?.length);
    // Use the same global reference order for every block and the source pills.
    const allClaims=response.claims??[];
    const {sources,order}=prepareChatSources(turn.question,turn.sources??{},response.answer,allClaims);
    const shown=new Set(sections.flatMap(([key])=>response[key].map(claim=>claim.text)));
    const conditions=structured?allClaims.filter(claim=>!shown.has(claim.text)):[];
    const render=(text:string)=><CitedAnswer showHeadings={!structured} text={text} claims={allClaims} sources={sources} panelId={panelId} onSource={onSource} sourceOrder={order}/>;
    return <div className='collection-answer'>
        {structured&&sections.length?sections.map(([key,label])=><section className={`collection-answer-section collection-answer-section--${key}`} key={key}><h3>{label}</h3>{response[key].map((claim,index)=><div key={index}>{render(`${claim.text} ${(claim.sources??[]).map(ref=>`[${ref}]`).join(' ')}`)}</div>)}</section>):render(response.answer)}
        {(conditions.length>0||Boolean(response.limitations?.length))&&<details className='collection-answer-limitations'><summary>Условия и ограничения</summary><ul>{conditions.map((claim,index)=><li key={`claim:${index}`}>{render(`${claim.text} ${(claim.sources??[]).map(ref=>`[${ref}]`).join(' ')}`)}</li>)}{response.limitations.map((text,index)=><li key={index}>{text}</li>)}</ul></details>}
        {structured && <AnalysisOffer claim={sections.flatMap(([key])=>response[key]).find(c=>c.paid_solution)} onSource={onSource}/>}
        {!!Object.keys(sources).length&&<ResponseSources sources={sources} order={order} activeRef={activeSource} panelId={panelId} onSelect={onSource}/>}
    </div>;
}
