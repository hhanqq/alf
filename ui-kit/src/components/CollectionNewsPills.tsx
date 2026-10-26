import {useEffect,useId,useState} from 'react';
import {TooltipDesktop} from '@alfalab/core-components/tooltip/desktop';
import {Button} from '@alfalab/core-components/button';
import {ChevronDownSIcon} from '@alfalab/icons-glyph/ChevronDownSIcon';
import {OutsideSIcon} from '@alfalab/icons-glyph/OutsideSIcon';
import {InformationCircleSIcon} from '@alfalab/icons-glyph/InformationCircleSIcon';
import {SourceLogo,displaySourceName} from './SourceLogo';
import './collection-news-pills.css';

export type CollectionNewsItem={story_id:number;title:string;source:string;source_id?:string;url?:string};
/** The immutable selection belongs to the first question, including pending and failed turns. */
export function CollectionNewsPills({items}:{items:readonly CollectionNewsItem[]}) {
    const [expanded,setExpanded]=useState(false),listId=useId();
    const remaining=items.length-3,scrollable=expanded&&items.length>6;
    if(!items.length)return null;
    return <section className='collection-message-news' aria-label='Новости для общего вывода'>
        <span className='collection-message-news-label'>Новости в подборке · {items.length}</span>
        <ul id={listId} className='collection-news-pills' data-scroll={scrollable||undefined} tabIndex={scrollable?0:undefined} aria-label='Состав подборки'>
            {(expanded?items:items.slice(0,3)).map(item=><li key={item.story_id}><CollectionNewsPill item={item}/></li>)}
        </ul>
        {remaining>0&&<Button className='collection-news-toggle' view='text' size={40} aria-expanded={expanded} aria-controls={listId} rightAddons={<ChevronDownSIcon aria-hidden='true'/>} onClick={()=>setExpanded(value=>!value)}>{expanded?'Свернуть':`Ещё ${remaining}`}</Button>}
    </section>;
}


function CollectionNewsPill({item}:{item:CollectionNewsItem}) {
    const [open,setOpen]=useState(false),[anchor,setAnchor]=useState<HTMLElement|null>(null),hintId=useId();
    const publisher=displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})||'Источник не указан';
    const linked=/^https?:\/\//i.test(item.url??'');
    useEffect(()=>{
        if(!open)return;
        const dismiss=(event:KeyboardEvent)=>{if(event.key==='Escape'){setOpen(false);event.stopPropagation();}};
        document.addEventListener('keydown',dismiss,true);
        return()=>document.removeEventListener('keydown',dismiss,true);
    },[open]);
    const content=<><span className='collection-news-pill-logo' aria-hidden='true'><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={16}/></span><span className='collection-news-pill-publisher'>{publisher}</span><span className='collection-news-pill-divider' aria-hidden='true'>·</span><span className='collection-news-pill-title'>{item.title}</span>{linked?<OutsideSIcon aria-hidden='true'/>:<InformationCircleSIcon aria-hidden='true'/>}</>;
    return <TooltipDesktop open={open} onOpen={()=>setOpen(true)} onClose={()=>setOpen(false)}
        onOpenDelay={140} onCloseDelay={100} position='bottom-start'
        fallbackPlacements={['top-start','bottom-end','top-end']} preventOverflow={false}
        anchor={anchor} offset={[0,6]} withTransition={false} targetTag='span'
        targetClassName='collection-news-pill-target' contentClassName='collection-news-hint-content'
        popoverClassName='collection-news-hint-popover'
        content={<div id={hintId} role='tooltip' className='collection-news-hint'><span>{publisher}</span><strong>{item.title}</strong>{!linked&&<span>Ссылка на публикацию не передана</span>}</div>}
    >{linked?<a ref={setAnchor} className='collection-news-pill' href={item.url} target='_blank' rel='noopener noreferrer' aria-label={`Открыть публикацию: ${item.title} · ${publisher}`} aria-describedby={open?hintId:undefined} onFocus={event=>{if(event.currentTarget.matches(':focus-visible'))setOpen(true);}} onBlur={()=>setOpen(false)}>{content}</a>:<button ref={setAnchor} type='button' className='collection-news-pill collection-news-pill--unavailable' aria-label={`${item.title} · ${publisher}. Ссылка на публикацию не передана`} aria-describedby={open?hintId:undefined} aria-expanded={open} onClick={()=>setOpen(true)} onFocus={event=>{if(event.currentTarget.matches(':focus-visible'))setOpen(true);}} onBlur={()=>setOpen(false)}>{content}</button>}</TooltipDesktop>;
}
