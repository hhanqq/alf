import { useEffect, useId, useMemo, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Input } from '@alfalab/core-components/input';
import { FilterMIcon } from '@alfalab/icons-glyph/FilterMIcon';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { useSession } from '../App';
import { SelectField } from '../components/SelectField';
import { InsightPanel } from '../components/InsightPanel';
import { SourceLogo } from '../components/SourceLogo';
import { EVENT_TYPES, fmtDateTime } from '../format';
import { FeedItem } from '../api';

export function News({storyId,initialFilter='all',initialTopic='all',savedOnly=false}:{storyId?:number;initialFilter?:string;initialTopic?:string;savedOnly?:boolean}) {
    const {feed,savedIds,toggleSaved}=useSession();
    const [filter,setFilter]=useState(initialFilter);const [query,setQuery]=useState('');const [period,setPeriod]=useState('all');const [topic,setTopic]=useState(initialTopic);const [grouping,setGrouping]=useState('topic');const [expanded,setExpanded]=useState<Record<string,boolean>>({});const searchId=useId();
    useEffect(()=>{setFilter(initialFilter);},[initialFilter]);
    useEffect(()=>{setTopic(initialTopic);},[initialTopic]);
    const [filtersOpen,setFiltersOpen]=useState(false);
    const filtersId=useId();
    const activeFilters=Number(filter!=='all')+Number(period!=='all')+Number(topic!=='all');
    const resetFilters=()=>{setQuery('');setTopic('all');setPeriod('all');setFilter('all');};
    const selected=feed.find(item=>item.story_id===storyId);
    const topics=Array.from(new Set(feed.map(item=>item.event_type)));
    const savedEmpty=savedOnly&&!feed.some(item=>savedIds.includes(item.story_id));
    const visible=useMemo(()=>feed.filter(item=>{
        const timestamp=Date.parse(item.published_at);const limit=period==='week'?7:30;
        return (!savedOnly||savedIds.includes(item.story_id)) && (filter==='all'||(filter==='ready'?Boolean(item.insight_id):!item.insight_id)) && (topic==='all'||item.event_type===topic) && (`${item.title} ${item.summary} ${item.source}`.toLocaleLowerCase('ru').includes(query.toLocaleLowerCase('ru'))) && (period==='all'||(timestamp<=Date.now()&&timestamp>=Date.now()-limit*86400000));
    }),[feed,savedIds,savedOnly,filter,query,period,topic]);
    const groups=useMemo(()=>{
        const entries=new Map<string,FeedItem[]>();
        const ordered=grouping==='date'?[...visible].sort((a,b)=>Date.parse(b.published_at)-Date.parse(a.published_at)):visible;
        for(const item of ordered){const key=grouping==='date'?new Date(item.published_at).toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric'}):(EVENT_TYPES[item.event_type]??'Другие события');entries.set(key,[...(entries.get(key)??[]),item]);}
        return [...entries];
    },[visible,grouping]);
    if(storyId){
        if(!selected)return <div className='u5-empty'><h1>Событие недоступно</h1><p>Его нет в текущей подборке этой компании.</p><Button size={40} href='#/news' view='secondary'>К событиям</Button></div>;
        return <div className='u5-detail-page'><div className='u5-detail-toolbar'><a href='#/news'>← Все события</a><div><button className='u5-text-button' aria-pressed={savedIds.includes(storyId)} onClick={()=>toggleSaved(storyId)}><BookOpenCheckMIcon/>{savedIds.includes(storyId)?'Сохранено':'Сохранить'}</button><button className='u5-text-button u5-event-question-jump' onClick={() => { const input = document.querySelector<HTMLInputElement>('.detail-assistant input'); input?.scrollIntoView({block:'center'}); input?.focus({preventScroll:true}); }}>Задать вопрос</button></div></div><InsightPanel key={storyId} item={selected}/></div>;
    }
    return <div className='u5-news-page'>
        <header className='u5-page-heading'><div><h1>{savedOnly?'Сохранённые события':'События для бизнеса'}</h1><p>{savedOnly?'Ваша подборка на этом устройстве':'Новости, отобранные для вашей компании'}</p></div><Button view='secondary' size={40} href='#/report'>Отчёт за период</Button></header>
        <section className='u5-news-controls' aria-label='Поиск и фильтры событий'>
            <div className='u5-news-controls-row'>
                <div className='u5-news-controls-left'>
                    <Button view='secondary' size={40} leftAddons={<FilterMIcon/>} aria-expanded={filtersOpen} aria-controls={filtersId} onClick={()=>setFiltersOpen(value=>!value)}>Фильтры{activeFilters>0&&<span className='u5-news-filter-count'>{activeFilters}</span>}</Button>
                    <label className='u5-news-grouping'>Группировать <SelectField aria-label='Группировать события' value={grouping} onChange={event=>setGrouping(event.target.value)}><option value='topic'>По темам</option><option value='date'>По дате</option></SelectField></label>
                </div>
                <div className='u5-news-search'><label className='sr-only' htmlFor={searchId}>Поиск по событиям</label><Input id={searchId} size={40} block placeholder='Событие, тема или источник' value={query} onChange={(_,payload)=>setQuery(payload.value)} leftAddons={<MagnifierMIcon/>}/></div>
            </div>
            <div id={filtersId} className='u5-news-filter-panel' hidden={!filtersOpen}>
                <label><span>Статус разбора</span><SelectField surface='white' aria-label='Статус разбора' value={filter} onChange={event=>setFilter(event.target.value)}><option value='all'>Все</option><option value='new'>Без разбора</option><option value='ready'>Готовые разборы</option></SelectField></label>
                <label><span>Период публикаций</span><SelectField surface='white' aria-label='Период публикаций' value={period} onChange={event=>setPeriod(event.target.value)}><option value='all'>Вся подборка</option><option value='week'>За 7 дней</option><option value='month'>За 30 дней</option></SelectField></label>
                <label><span>Тема события</span><SelectField surface='white' aria-label='Тема события' value={topic} onChange={event=>setTopic(event.target.value)}><option value='all'>Все темы</option>{topics.map(type=><option key={type} value={type}>{EVENT_TYPES[type]??type}</option>)}</SelectField></label>
                {(activeFilters>0||query)&&<Button size={40} view='text' onClick={resetFilters}>Сбросить фильтры</Button>}
            </div>
        </section>
        <div className='u5-news-results-summary'><output className='u5-news-selection-count' aria-live='polite' aria-atomic='true'><strong>{visible.length}</strong><span>в подборке</span></output></div>
        <div className='u5-news-groups'>{groups.map(([name,items])=><section className='u5-news-group' key={name} aria-label={name}><header><h2>{name}</h2><span className='u5-count'>{items.length}</span></header><div>{(expanded[name]?items:items.slice(0,4)).map(item=><article key={item.story_id} className='u5-news-row'>
            <SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={36}/><div className='u5-news-row-content'><div className='u5-news-meta'><span>{item.source}</span><time>{fmtDateTime(item.published_at)}</time>{item.insight_id&&<span className='u5-ready'>Разбор готов</span>}</div><a className='u5-news-title' href={`#/news/${item.story_id}`}>{item.title}</a>{item.sources>1&&<span className='u5-story-count'>{item.sources} публикаций в сюжете</span>}</div><div className='u5-news-row-actions'><button className='u5-save-icon' aria-label={savedIds.includes(item.story_id)?'Убрать из сохранённого':'Сохранить событие'} aria-pressed={savedIds.includes(item.story_id)} onClick={()=>toggleSaved(item.story_id)}><BookOpenCheckMIcon/></button><a href={`#/news/${item.story_id}`} aria-label={`${item.insight_id?'Открыть разбор':'Разобрать'}: ${item.title}`}><span>{item.insight_id?'Открыть':'Разобрать'}</span><ChevronRightMIcon/></a></div>
        </article>)}</div>{items.length>4&&<button className='u5-group-more' aria-expanded={Boolean(expanded[name])} onClick={()=>setExpanded(previous=>({...previous,[name]:!previous[name]}))}>{expanded[name]?'Свернуть':`Ещё ${items.length-4}`}</button>}</section>)}</div>
        {!visible.length&&<section className='u5-empty'><img src='/assets/ui5/compass-object.png' alt='' width='125' height='125'/><h2>{savedEmpty?'Здесь будет важное для вас':'Событий с такими условиями нет'}</h2><p>{savedEmpty?'Сохраняйте события, чтобы вернуться к ним позже.':'Попробуйте другой период, тему или поисковый запрос.'}</p>{savedEmpty?<Button view='secondary' size={40} href='#/news'>Перейти к событиям</Button>:<Button view='secondary' size={40} onClick={resetFilters}>Сбросить фильтры</Button>}</section>}
    </div>;
}
