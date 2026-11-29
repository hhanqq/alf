import {Button} from '@alfalab/core-components/button';
import {useId,useState} from 'react';
import {rssDescriptionDisplay} from './rss-description';
import './news-card-preview.css';

export type CardPreviewStatus='missing'|'pending'|'ready'|'insufficient'|'error';
export const CARD_PREVIEW_MAX_CHARS=140;
/** A card receives a finished paraphrase; it never truncates a source excerpt. */
export function validCardPreview(text:unknown):text is string {
    return typeof text==='string'&&text.trim()===text&&text.length>0&&Array.from(text).length<=CARD_PREVIEW_MAX_CHARS&&!/\.{2,}|…|https?:\/\/|[\r\n]/u.test(text)&&/[.!?][»”"')]*$/u.test(text);
}
export function NewsCardPreview({status,summary,origin,onRetry,reason,sourceUrl}:{status:CardPreviewStatus;summary?:string;origin?:'rss'|'ai';onRetry?:()=>void;reason?:string;sourceUrl?:string}) {
    const id=useId(),[expanded,setExpanded]=useState<string>();
    let link:string|undefined;try{const url=new URL(sourceUrl??'');if(['https:','http:'].includes(url.protocol))link=url.href;}catch{}
    const actions=<span className='news-card-preview-actions'>{link&&<a href={link} target='_blank' rel='noopener noreferrer'>Открыть источник</a>}{onRetry&&<Button type='button' view='secondary' size={40} onClick={onRetry}>Повторить</Button>}</span>;
    if(status==='ready'&&origin==='rss'&&summary?.trim()){
        const {lead,expandable}=rssDescriptionDisplay(summary),open=expanded===summary;
        return <div className='home-priority-preview news-card-preview news-card-preview--rss'>
            <p id={id} hidden={!open&&!lead}>{open?summary:lead}</p>
            {expandable&&<button type='button' className='news-card-preview-more' aria-expanded={open} aria-controls={id} onClick={()=>setExpanded(open?undefined:summary)}>{open?'Свернуть описание':lead?'Читать описание целиком':'Описание источника'}</button>}
        </div>;
    }
    if(status==='ready'&&validCardPreview(summary))return <p className='home-priority-preview news-card-preview'>{summary}</p>;
    if(status==='insufficient')return <div className='home-priority-preview news-card-preview news-card-preview--status'><span>{reason==='title_only'?'Доступен только заголовок':'Краткий пересказ пока недоступен.'}</span>{actions}</div>;
    if(status==='pending'||status==='missing')return <p className='home-priority-preview news-card-preview news-card-preview--status' role='status'>Готовим краткий пересказ</p>;
    return <div className='home-priority-preview news-card-preview news-card-preview--status' role='status'><span>Краткий пересказ пока недоступен.</span>{actions}</div>;
}
