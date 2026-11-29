import { useEffect, useId, useMemo, useRef, useState, type Ref } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Input } from '@alfalab/core-components/input';
import { FilterMIcon } from '@alfalab/icons-glyph/FilterMIcon';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { useSession } from '../App';
import { SelectField } from '../components/SelectField';
import { displaySourceName, SourceLogo } from '../components/SourceLogo';
import { EVENT_TYPES, fmtDateTime } from '../format';
import { api, type FeedItem } from '../api';
import {parseBriefingRange,inBriefingRange} from '../components/HomeGreeting';
import {NewsSectionNav} from '../components/NewsSectionNav';
import {CountBadge} from '../components/CountBadge';
import {useNewsNavigation} from '../components/useNewsNavigation';
import {assistantHref,newsBackdropHref,parseNewsBackdropFilter} from '../news-navigation';
import {BACKDROP_PERIOD,NewsBackdropDetails,type BackdropFilter} from '../components/NewsBackdrop';
import {useNewsBackdrop} from '../components/useNewsBackdrop';
import {useMobileLayout} from '../use-mobile-layout';
import {savedDialogEvent} from '../components/useAssistantEvent';

function sectionFor(item:FeedItem,grouping:'topic'|'date') {
    if(grouping==='topic'){const type=EVENT_TYPES[item.event_type]?item.event_type:'other';return {id:`topic:${type}`,title:EVENT_TYPES[type]??'Другие события'};}
    const date=new Date(item.published_at);
    return Number.isFinite(date.getTime())?{id:`date:${new Intl.DateTimeFormat('sv-SE',{year:'numeric',month:'2-digit',day:'2-digit'}).format(date)}`,title:date.toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric'})}:{id:'date:unknown',title:'Дата не указана'};
}
function missingSectionTitle(id:string){
    if(id.startsWith('topic:'))return EVENT_TYPES[id.slice(6)]??'Выбранная тема';
    const date=id.startsWith('date:')?new Date(`${id.slice(5)}T12:00:00`):undefined;
    return date&&Number.isFinite(date.getTime())?date.toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric'}):'Выбранный раздел';
}

export function SavedNews() {
    const {savedIds, me} = useSession();
    const [archive, setArchive] = useState<FeedItem[]>([]);
    const [error, setError] = useState(false);
    const [loading, setLoading] = useState(savedIds.length > 0);
    const [attempt, setAttempt] = useState(0);
    useEffect(() => {
        const controller = new AbortController();
        setError(false);
        setLoading(savedIds.length > 0);
        void api.savedFeed(savedIds, controller.signal)
            .then(async items => {
                if (controller.signal.aborted) return;
                const missing = new Set(savedIds);
                for (const item of items) missing.delete(item.story_id);
                const dialogs = await Promise.allSettled(Array.from(missing, id => savedDialogEvent(id, me.role, controller.signal)));
                if (controller.signal.aborted) return;
                setArchive([...items, ...dialogs.flatMap(result => result.status === 'fulfilled' && result.value ? [result.value] : [])]);
                setError(dialogs.some(result => result.status === 'rejected'));
            })
            .catch(() => { if (!controller.signal.aborted) setError(true); })
            .finally(() => { if (!controller.signal.aborted) setLoading(false); });
        return () => controller.abort();
    }, [attempt, savedIds, me.company_id, me.role, me.mode, me.saved_at]);
    const hasSaved = archive.some(item => savedIds.includes(item.story_id));
    const status = (loading || error) ? <section className="news-load-state" role={error ? 'alert' : 'status'}>
        <p>{error ? hasSaved ? 'Не удалось загрузить часть сохранённых событий.' : 'Не удалось загрузить сохранённые события.' : 'Загружаем сохранённые события…'}</p>
        {error && <Button view="secondary" size={48} onClick={() => setAttempt(value => value + 1)}>Повторить</Button>}
    </section> : null;
    if (status && !hasSaved) return <><h1>Сохранённые события</h1>{status}</>;
    return <><News savedFeed={archive}/>{status}</>;
}

function NewsPageHeading({title,subtitle,mobile,headingRef}:{title:string;subtitle:string;mobile:boolean;headingRef?:Ref<HTMLHeadingElement>}) {
    return <header className='u5-page-heading'><div><h1 ref={headingRef} tabIndex={headingRef?-1:undefined}>{title}</h1><p>{subtitle}</p></div>{mobile ? <details className="mobile-news-more"><summary>Действия<ChevronRightMIcon aria-hidden="true"/></summary><div><a href="#/subscriptions">Подписки</a><a href="#/report">Отчёт за период</a></div></details> : <div className='sub-actions'><Button view='secondary' size={40} href='#/subscriptions'>Подписки</Button><Button view='secondary' size={40} href='#/report'>Отчёт за период</Button></div>}</header>;
}

function BackdropNews({filter}:{filter:BackdropFilter}) {
    const {me}=useSession();
    const mobile=useMobileLayout();
    const heading=useRef<HTMLHeadingElement>(null);
    const scope=`news-backdrop:${me.id}:${me.company_id}:${me.role}`;
    const {value,refresh}=useNewsBackdrop(scope,'news');
    useEffect(()=>{heading.current?.focus({preventScroll:true});},[]);
    return <div className='u5-news-page'>
        <NewsPageHeading title='События для бизнеса' subtitle={BACKDROP_PERIOD} mobile={mobile} headingRef={heading}/>
        <div className='u5-news-controls' aria-label='Активные фильтры' role='group'>
            <Button view='secondary' size={40} href='#/news' rightAddons={<CrossMIcon aria-hidden='true'/>}
                aria-label='Сбросить фильтр «Новостной фон»'>Новостной фон</Button>
        </div>
        <NewsBackdropDetails value={value} filter={filter}
            onFilter={next=>{window.location.hash=newsBackdropHref(next);}}
            onRetry={refresh} returnTo={newsBackdropHref(filter)}/>
    </div>;
}

type NewsProps = {initialFilter?:string;initialTopic?:string;savedFeed?:FeedItem[];briefingQuery?:string};

export function News(props:NewsProps) {
    const filter=props.savedFeed===undefined?parseNewsBackdropFilter(props.briefingQuery??''):undefined;
    return filter?<BackdropNews filter={filter}/>:<NewsFeed {...props}/>;
}

function NewsFeed({initialFilter='all',initialTopic='all',savedFeed,briefingQuery=''}:NewsProps) {
    const {me,visibleFeed,savedIds,toggleSaved}=useSession();
    const mobile = useMobileLayout();
    const savedOnly=savedFeed!==undefined, feed=savedFeed??visibleFeed;
    const periodCaption = 'Публикации за последние 7 дней';
    const searchId=useId(),resultsTitleId=useId();
    const resultsTitle=useRef<HTMLHeadingElement>(null),resultsList=useRef<HTMLDivElement>(null);
    const [filtersOpen,setFiltersOpen]=useState(false);
    const briefingContext=useMemo(()=>parseBriefingRange(briefingQuery),[briefingQuery]);
    const defaultBriefing=useMemo(()=>{const end=new Date(),start=new Date(end);start.setHours(0,0,0,0);return {kind:'today' as const,startAt:start.getTime()-1,endAt:end.getTime()};},[]);
    const personalRange=briefingContext??defaultBriefing;
    const [personalOnly,setPersonalOnly]=useState(()=>Boolean(briefingContext)&&new URLSearchParams(briefingQuery).get('view')!=='all');
    const briefingRange=personalOnly?personalRange:undefined;
    const briefingTitle=personalRange.kind==='overnight'?'Новости за ночь':personalRange.kind==='returning'?'Новое с прошлого визита':'Новости за сегодня';
    const scope=`alfa-ui5:news-navigation:v1:${me.id}:${me.company_id}:${me.role}:${savedOnly?'saved':'news'}:${new URLSearchParams(briefingQuery).toString()||'all'}`;
    const {navigation,change}=useNewsNavigation(scope,initialFilter,initialTopic);
    const [filter,setFilter]=useState(navigation.filter),[query,setQuery]=useState(navigation.query),[period,setPeriod]=useState(navigation.period),[topic,setTopic]=useState(navigation.topic);
    const {grouping,limit}=navigation;
    useEffect(()=>{if(navigation.filter!==filter||navigation.query!==query||navigation.period!==period||navigation.topic!==topic)change({filter,query,period,topic});},[filter,query,period,topic,navigation.scope]);
    const filtersId=useId();
    const activeFilters=Number(filter!=='all')+Number(savedOnly&&period!=='all')+Number(topic!=='all')+Number(Boolean(briefingRange));
    const resetFilters=()=>{setQuery('');setTopic('all');setPeriod('all');setFilter('all');setPersonalOnly(false);change({section:'all',limit:8});};
    const topics=Array.from(new Set(feed.map(item=>item.event_type)));
    const savedEmpty=savedOnly&&!feed.some(item=>savedIds.includes(item.story_id));
    const candidates=useMemo(()=>[...new Map(feed.map(item=>[item.story_id,item])).values()].filter(item=>(!briefingRange||inBriefingRange(item,briefingRange))&&(!savedOnly||savedIds.includes(item.story_id))&&(topic==='all'||item.event_type===topic)),[feed,savedIds,savedOnly,topic,briefingRange]);
    const visible=useMemo(()=>candidates.filter(item=>{
        const timestamp=Date.parse(item.published_at);const limit=period==='week'?7:30;
        return (filter==='all'||(filter==='ready'?Boolean(item.insight_id):!item.insight_id)) && (`${item.title} ${item.summary} ${item.source} ${EVENT_TYPES[item.event_type]??''}`.toLocaleLowerCase('ru').includes(query.trim().toLocaleLowerCase('ru'))) && (!savedOnly||period==='all'||(timestamp<=Date.now()&&timestamp>=Date.now()-limit*86400000));
    }),[candidates,filter,query,period,savedOnly]);
    const groups=useMemo(()=>{
        const entries=new Map<string,{id:string;title:string;items:FeedItem[]}>(),matches=new Set(visible.map(item=>item.story_id));
        const ordered=grouping==='date'?[...candidates].sort((a,b)=>(Date.parse(b.published_at)||0)-(Date.parse(a.published_at)||0)):candidates;
        for(const item of ordered){const section=sectionFor(item,grouping);if(!entries.has(section.id))entries.set(section.id,{...section,items:[]});if(matches.has(item.story_id))entries.get(section.id)!.items.push(item);}
        return [...entries.values()];
    },[candidates,visible,grouping]);
    const active=navigation.section==='all'?undefined:groups.find(group=>group.id===navigation.section)??{id:navigation.section,title:missingSectionTitle(navigation.section),items:[] as FeedItem[]};
    const sections=groups.filter(group=>group.items.length||group.id===active?.id).map(group=>({id:group.id,title:group.title,count:group.items.length}));
    if(active&&!sections.some(section=>section.id===active.id))sections.push({id:active.id,title:active.title,count:0});
    const selectedItems=active?active.items:grouping==='date'?[...visible].sort((a,b)=>(Date.parse(b.published_at)||0)-(Date.parse(a.published_at)||0)):visible;
    const returnParams=new URLSearchParams(briefingQuery);
    returnParams.set('briefing',personalRange.kind);returnParams.set('from',String(personalRange.startAt));returnParams.set('to',String(personalRange.endAt));
    if(personalOnly)returnParams.delete('view');else returnParams.set('view','all');
    const returnTo=savedOnly?'#/saved':`#/news?${returnParams}`;
    const rememberReturn=()=>{if(savedOnly)return;const returnScope=`alfa-ui5:news-navigation:v1:${me.id}:${me.company_id}:${me.role}:news:${returnParams}`;try{sessionStorage.setItem(returnScope,JSON.stringify({...navigation,scope:returnScope,filter,query,period,topic}));}catch{/* Optional return context. */}};
    const chooseSection=(id:string)=>{
        change({section:id,limit:8});
        requestAnimationFrame(()=>{const title=resultsTitle.current;title?.focus({preventScroll:true});if(title&&(title.getBoundingClientRect().top<100||title.getBoundingClientRect().top>window.innerHeight-120))title.scrollIntoView({block:'start'});});
    };
    const showMore=()=>{change({limit:Math.min(104,limit+8)});requestAnimationFrame(()=>resultsList.current?.querySelectorAll<HTMLAnchorElement>('.u5-news-title')[limit]?.focus({preventScroll:true}));};
    return <div className='u5-news-page'>
        <NewsPageHeading mobile={mobile} title={savedOnly?'Сохранённые события':mobile?'События':'События для бизнеса'}
            subtitle={savedOnly?'События сохранены на этом устройстве':mobile?periodCaption:'Новости за последние 7 дней'}/>
        <section className='u5-news-controls' aria-label='Поиск и фильтры событий'>
            <div className='u5-news-controls-row'>
                <div className='u5-news-controls-left'>
                    <Button view='secondary' size={40} leftAddons={<FilterMIcon/>} aria-expanded={filtersOpen} aria-controls={filtersId} onClick={()=>setFiltersOpen(value=>!value)}>Фильтры{activeFilters>0&&<span className='u5-news-filter-count'>{activeFilters}</span>}</Button>
                    <label className='u5-news-grouping'><span className='u5-news-grouping-caption'>Разделы</span><SelectField aria-label='Группировать события' value={grouping} onChange={event=>change({grouping:event.target.value==='date'?'date':'topic',section:'all',limit:8})}><option value='topic'>По темам</option><option value='date'>По датам</option></SelectField></label>
                </div>
                <div className='u5-news-search'><label className='sr-only' htmlFor={searchId}>Поиск по событиям</label><Input id={searchId} size={40} block placeholder='Событие, тема или источник' value={query} onChange={(_,payload)=>{setQuery(payload.value);change({section:'all',limit:8});}} leftAddons={<MagnifierMIcon/>}/></div>
            </div>
            <div id={filtersId} className='u5-news-filter-panel' hidden={!filtersOpen}>
                {!savedOnly&&<label><span>Подборка</span><SelectField surface='white' aria-label='Подборка событий' value={personalOnly?'personal':'all'} onChange={event=>{
                    if(event.target.value==='backdrop'){window.location.hash=newsBackdropHref();return;}
                    setPersonalOnly(event.target.value==='personal');setPeriod('all');change({section:'all',limit:8});
                }}><option value='all'>Вся подборка</option><option value='personal'>Новости для вас</option><option value='backdrop'>Новостной фон</option></SelectField></label>}
                <label><span>Статус разбора</span><SelectField surface='white' aria-label='Статус разбора' value={filter} onChange={event=>setFilter(event.target.value)}><option value='all'>Все</option><option value='new'>Без разбора</option><option value='ready'>Готовые разборы</option></SelectField></label>
                {briefingRange?<label><span>Период публикаций</span><SelectField surface='white' aria-label='Период публикаций' value='briefing' disabled><option value='briefing'>{briefingTitle}</option></SelectField></label>:savedOnly&&<label><span>Период публикаций</span><SelectField surface='white' aria-label='Период публикаций' value={period} onChange={event=>setPeriod(event.target.value)}><option value='all'>Весь доступный период</option><option value='week'>За 7 дней</option><option value='month'>За 30 дней</option></SelectField></label>}
                <label><span>Тема события</span><SelectField surface='white' aria-label='Тема события' value={topic} onChange={event=>{setTopic(event.target.value);change({section:'all',limit:8});}}><option value='all'>Все темы</option>{topics.map(type=><option key={type} value={type}>{EVENT_TYPES[type]??type}</option>)}</SelectField></label>
                {!savedOnly&&<p className='u5-news-selection-note'>{briefingRange?`Публикации с ${fmtDateTime(new Date(briefingRange.startAt+1).toISOString())} по ${fmtDateTime(new Date(briefingRange.endAt).toISOString())}`:periodCaption}</p>}
                <Button size={40} view='text' disabled={!activeFilters&&!query} onClick={resetFilters}>Сбросить фильтры</Button>
            </div>
        </section>
        <div className='news-explorer'>
            <NewsSectionNav sections={sections} value={active?.id??'all'} onChange={chooseSection} label={grouping==='topic'?'Темы':'Даты'} allLabel={grouping==='topic'?'Все события':'Все даты'}/>
            {(visible.length>0||active)&&<section className='u5-news-group news-explorer-panel' aria-labelledby={resultsTitleId}>
                <header><h2 ref={resultsTitle} id={resultsTitleId} tabIndex={-1}>{active?.title??(query.trim()?'Результаты поиска':'Все события')}</h2>{active&&<CountBadge value={selectedItems.length}/>}<span className='news-explorer-order'>{grouping==='date'?'Сначала новые':'По значимости'}</span></header>
                <div ref={resultsList}>{selectedItems.slice(0,limit).map(item=><article key={item.story_id} className='u5-news-row'>
                    <SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={mobile ? 20 : 32}/><div className='u5-news-row-content'><div className='u5-news-meta'><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})}</span><time dateTime={Number.isFinite(Date.parse(item.published_at))?item.published_at:undefined}>{item.is_manual?'Добавлено ':''}{Number.isFinite(Date.parse(item.published_at))?fmtDateTime(item.published_at):'Дата не указана'}</time>{item.insight_id&&<span className='u5-ready'>Разбор готов</span>}</div><a className='u5-news-title' onClick={rememberReturn} href={assistantHref(item.story_id,returnTo)}>{item.title}</a><div className='news-event-context'>{!active&&<span>{EVENT_TYPES[item.event_type]??'Другие события'}</span>}{item.sources>1&&<span>{item.sources} публикаций в сюжете</span>}
                        <a className='news-clarify-link' onClick={rememberReturn} href={assistantHref(item.story_id,returnTo,'chat')}
                        aria-label={`Уточнить: ${item.title}`}>Уточнить</a>
                    </div></div><div className='u5-news-row-actions'><button className='u5-save-icon' aria-label={savedIds.includes(item.story_id)?'Убрать из сохранённого':'Сохранить событие'} aria-pressed={savedIds.includes(item.story_id)} onClick={()=>toggleSaved(item.story_id)}><BookOpenCheckMIcon/></button>{!mobile && <a onClick={rememberReturn} href={assistantHref(item.story_id,returnTo)} aria-label={`${item.insight_id?'Открыть разбор':'Разобрать'}: ${item.title}`}><span>{item.insight_id?'Открыть':'Разобрать'}</span><ChevronRightMIcon/></a>}</div>
                </article>)}</div>
                {!selectedItems.length&&<div className='news-section-empty'><h3>{savedOnly?'В этом разделе нет сохранённых событий':'В этом разделе нет подходящих событий'}</h3><p>{visible.length?'В других разделах есть результаты с выбранными фильтрами.':savedOnly?'Других сохранённых событий с этими условиями нет.':'Других событий с этими условиями нет.'}</p><Button size={40} view='secondary' onClick={()=>chooseSection('all')}>Показать все разделы</Button></div>}
                {selectedItems.length>limit&&<div className='news-explorer-more'><Button view='secondary' size={40} onClick={showMore}>Показать ещё {Math.min(8,selectedItems.length-limit)}</Button></div>}
            </section>}
        {!visible.length&&!active&&<section className='u5-empty'>{savedOnly && <img src='/assets/ui5/compass-object.png' alt='' width='125' height='125'/>}<h2>{savedEmpty?'Здесь будет важное для вас':'Событий с такими условиями нет'}</h2><p>{savedEmpty?'Сохраняйте события, чтобы вернуться к ним позже.':'Попробуйте другой период, тему или поисковый запрос.'}</p>{savedEmpty?<Button view='secondary' size={40} href='#/news'>Перейти к событиям</Button>:<Button view='secondary' size={40} onClick={resetFilters}>Сбросить фильтры</Button>}</section>}
        </div>
    </div>;
}
