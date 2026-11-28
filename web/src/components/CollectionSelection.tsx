import {useId,useMemo,useState} from 'react';
import {Checkbox} from '@alfalab/core-components/checkbox';
import {Input} from '@alfalab/core-components/input';
import {MagnifierMIcon} from '@alfalab/icons-glyph/MagnifierMIcon';
import type {FeedItem} from '../api';
import {fmtDateTime} from '../format';
import {displaySourceName,SourceLogo} from './SourceLogo';
import '../collection.css';

/** The same explicit selection is used by reports and the assistant. Search never changes it. */
export function CollectionSelection({items,value,onChange,disabled=false,title='Выберите события'}:{items:FeedItem[];value:number[];onChange:(ids:number[])=>void;disabled?:boolean;title?:string}) {
    const [query,setQuery]=useState('');const id=useId();
    const visible=useMemo(()=>items.filter(item=>`${item.title} ${item.source}`.toLocaleLowerCase('ru').includes(query.trim().toLocaleLowerCase('ru'))),[items,query]);
    const selected=new Set(value),all=visible.length>0&&visible.every(item=>selected.has(item.story_id));
    const toggle=(storyId:number)=>onChange(selected.has(storyId)?value.filter(id=>id!==storyId):[...value,storyId]);
    return <section className='collection-selection' aria-labelledby={id}>
        <header><h2 id={id}>{title}</h2><span className='collection-selection-count' role='status'>Выбрано {value.filter(id=>items.some(item=>item.story_id===id)).length} из {items.length}</span></header>
        <label className='sr-only' htmlFor={`${id}-query`}>Поиск в списке событий</label>
        <div className='collection-selection-tools'><Input block size={40} id={`${id}-query`} placeholder='Найти в списке' value={query} onChange={(_,payload)=>setQuery(payload.value)} leftAddons={<MagnifierMIcon/>}/><Checkbox disabled={disabled||!visible.length} label={query?'Все найденные':'Выбрать все'} checked={all} indeterminate={!all&&visible.some(item=>selected.has(item.story_id))} onChange={(_,payload)=>onChange(payload.checked?[...new Set([...value,...visible.map(item=>item.story_id)])]:value.filter(id=>!visible.some(item=>item.story_id===id)))}/></div>
        <div className='collection-selection-list' role='group' aria-label='События для общего разбора'>
            {visible.map(item=><div className='collection-selection-row' key={item.story_id}><Checkbox disabled={disabled} checked={selected.has(item.story_id)} label={item.title} onChange={()=>toggle(item.story_id)}/><div className='collection-selection-meta'><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={18}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})} · {fmtDateTime(item.published_at)}</span>{item.insight_id&&<span className='u5-ready'>Разбор готов</span>}</div></div>)}
            {!visible.length&&<p className='collection-empty'>{query?'В списке нет совпадений. Попробуйте другой запрос.':'Нет доступных событий. Измените период или откройте подборку новостей.'}</p>}
        </div>
    </section>;
}
