import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Text } from '@alfalab/core-components/typography';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { ArrowsCwMIcon } from '@alfalab/icons-glyph/ArrowsCwMIcon';
import { useSession } from '../App';
import { FeedItem } from '../api';
import { HomeMarket } from '../components/HomeMarket';
import {BankResearchWidget} from '../components/OverviewWidgets';
import {bankResearchExcerpt} from '../components/bank-research';
import {NewsImpact,getNewsImpact} from '../components/NewsImpact';
import {HomeGreeting,personalGreetingName} from '../components/HomeGreeting';
import {RefreshStatus} from '../components/RefreshStatus';
import {useHomeBriefing} from '../components/useHomeBriefing';
import {useHomeInsights} from '../components/useHomeInsights';
import {useHomePreparation} from '../components/useHomePreparation';
import {useNewsBackdrop} from '../components/useNewsBackdrop';
import {NewsBackdrop,NewsBackdropDetails,type BackdropFilter} from '../components/NewsBackdrop';
import { UpcomingCalendarEntry } from './Calendar';
import '../home-widgets.css';
import {NewsCardPreview} from '../components/NewsCardPreview';
import {useCardPreview} from '../components/useCardPreview';
import { displaySourceName, SourceLogo } from '../components/SourceLogo';
import { type ActivityDay } from '../design-system/business-widgets';
import { capitalize, fmtDateTime, fmtNum } from '../format';

export function whyLine(item: FeedItem): string {
    const matched = item.relevance?.matched?.[0];
    if (!matched) return 'Отобрано по профилю компании';
    const reason = matched.reasons?.[0];
    if (!reason) return capitalize(matched.title);
    return reason.replace(/^основной вид деятельности:\s*/i, 'Ваша отрасль: ').replace(/^есть внешнеторговые операции по данным ФТС$/i, 'У компании есть внешнеторговые операции').replace(/\s*—\s*платежи зависят от ставки/i, ' — условия платежей стоит проверить');
}
export function CellTitle({title,subtitle}:{title:string;subtitle?:string}) {
    return <><Text view='component-primary' tag='div'>{title}</Text>{subtitle&&<Text view='primary-small' color='secondary' tag='div'>{subtitle}</Text>}</>;
}
export function activityDays(feed:FeedItem[], now=new Date()):ActivityDay[] {
    const end=new Date(Date.UTC(now.getFullYear(),now.getMonth(),now.getDate()));
    return Array.from({length:7},(_,i)=>{
        const date=new Date(end.getTime()-(6-i)*86400000);const key=date.toISOString().slice(0,10);
        const items=feed.filter(item=>item.published_at.slice(0,10)===key);
        return {date:key,label:new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'short',timeZone:'UTC'}).format(date).replace('.',''),events:items.length,ready:items.filter(item=>item.insight_id).length};
    });
}
export function Home({navigation}:{navigation?:ReactNode}) {
    const {me,profile,feed,feedUpdatedAt,savedIds,toggleSaved,reloadFeed,notify}=useSession();
    const [busy,setBusy]=useState(false),[attempt,setAttempt]=useState(0);
    const [readAttempt,setReadAttempt]=useState(0);
    const [backdropFilter,setBackdropFilter]=useState<BackdropFilter|null>(null);
    const backdropOpener=useRef<HTMLElement|null>(null);
    const [tab,setTab]=useState<'summary'|'market'|'payments'>('summary');
    const top=feed[0];
    const {now,briefing}=useHomeBriefing(me.id,me.company_id,feed);
    const recent=useMemo(()=>[...feed].sort((a,b)=>Date.parse(b.published_at)-Date.parse(a.published_at)).slice(0,4),[feed]);
    const scope=`${me.id}:${me.company_id}:${me.role}:${JSON.stringify(profile)}`;
    const {insights,loading,failedIds}=useHomeInsights(feed,now,attempt+readAttempt,scope);
    const failed=failedIds.length>0&&Object.keys(insights).length===0;
    const backdropRevision=`${attempt}:${feed.map(item=>`${item.story_id}:${item.insight_id??''}`).join(',')}`;
    const {value:backdropSnapshot,refresh:refreshBackdrop}=useNewsBackdrop(scope,backdropRevision);
    const preparation=useHomePreparation(scope,feed,attempt,async()=>{
        refreshBackdrop();
        await reloadFeed();
    });
    const preparationFailed=!!preparation.error||preparation.value?.status==='failed'||!!preparation.value?.failed;
    const preparationError=preparation.error
        ?'Не удалось проверить подготовку оценок. Нажмите «Обновить».'
        :preparation.value?.status==='failed'||preparation.value?.failed?'Часть оценок не подготовлена. Нажмите «Обновить», чтобы повторить.':undefined;
    const backdrop={...backdropSnapshot,
        ...(preparation.preparing?{preparing:true,...(!backdropSnapshot.related&&!backdropSnapshot.error?{tone:'unknown' as const,label:'Проверяем новости'}:{})}:{}),
        failed:Math.max(backdropSnapshot.failed,preparation.value?.failed??0),
        error:backdropSnapshot.error??preparationError,
        ...(!backdropSnapshot.related&&preparationError&&!backdropSnapshot.error?{label:'Оценки не готовы'}:{}),
    };
    useEffect(()=>{setBackdropFilter(null);backdropOpener.current=null;},[scope]);
    const selectBackdrop=(filter:BackdropFilter)=>{
        if(!backdropFilter)backdropOpener.current=document.activeElement as HTMLElement;
        setBackdropFilter(filter);
    };
    useEffect(()=>{
        if(backdropFilter){const heading=document.getElementById('news-backdrop-details-title');heading?.focus({preventScroll:true});heading?.scrollIntoView({block:'nearest'});}
    },[backdropFilter]);
    const closeBackdrop=()=>{setBackdropFilter(null);backdropOpener.current?.focus({preventScroll:true});};
    const materials=Object.entries(insights).flatMap(([storyId,view])=>Object.values(view.sources).filter(source=>source.kind==='analytics').map(source=>({source,storyId:Number(storyId)}))).sort((a,b)=>(b.source.date??'').localeCompare(a.source.date??''));
    const documents=[...new Map(materials.map(({source})=>[JSON.stringify([source.title,source.date??'']),source])).values()].map(source=>{
        const entries=materials.filter(entry=>entry.source.title===source.title&&entry.source.date===source.date);
        const fragments=[...new Set(entries.map(entry=>entry.source.text).filter((text):text is string=>!!text?.trim()))];
        return {source,entries,fragments,excerpt:bankResearchExcerpt(fragments)};
    });
    // Prefer the most recent available document with a self-contained quotation; never invent one from a table.
    const selected=documents.find(document=>document.excerpt)??documents[0];
    const material=selected?{id:JSON.stringify([selected.source.title,selected.source.date??'']),title:selected.source.title,date:selected.source.date?new Date(selected.source.date).toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric',timeZone:'UTC'}):'Дата оценки не указана',dateISO:selected.source.date,excerpt:selected.excerpt,fragments:selected.fragments,discussionHref:`#/assistant/${selected.entries.find(entry=>selected.excerpt&&bankResearchExcerpt([entry.source.text??''])===selected.excerpt)?.storyId??selected.entries[0].storyId}`,stale:selected.entries.some(entry=>entry.source.stale)}:undefined;


    const refresh=async()=>{if(busy)return;setBusy(true);try{await reloadFeed();setAttempt(x=>x+1);}catch(error){notify('Не удалось обновить подборку',(error as Error).message);}finally{setBusy(false);}};
    const preview=useCardPreview(scope,top,attempt);
    const topView=top&&insights[top.story_id]?.id===top.insight_id?insights[top.story_id]:undefined;
    const quick=top?.assessment;
    const quickImpact=quick?getNewsImpact({insight:quick,sources:quick.sources}):undefined;
    const initialImpact=topView?getNewsImpact(topView):quick&&quickImpact
        ?{...quickImpact,label:quick.tone==='unknown'?'Недостаточно данных':quickImpact.label,explanation:`Предварительная оценка по новости и профилю компании. ${quick.reason}`}
        :getNewsImpact(undefined,top?.insight_id?(loading?'loading':'error'):'missing');
    const topFailed=top&&preparation.value?.failed_story_ids.includes(top.story_id);
    const topPreparing=top&&!top.insight_id&&!top.assessment&&preparation.preparing&&!topFailed;
    const impact=topPreparing
        ?{...initialImpact,label:'Готовим оценку',explanation:'Готовим предварительную оценку по новости и профилю компании. Она появится автоматически.'}
        :top&&!top.insight_id&&!top.assessment&&(topFailed||preparationFailed)
            ?{...initialImpact,label:'Оценка не готова',explanation:'Не удалось подготовить или проверить оценку. Нажмите «Обновить», чтобы повторить.'}
            :initialImpact;
    return <div className='u5-home home-widgets-page'>
        <div className='home-heading-row'><HomeGreeting name={personalGreetingName(me.display_name,me.role_title)} now={now} briefing={briefing} updating={busy} showEmptyAction={false}/><div className='home-refresh-controls'><Button className='home-refresh-button' view='secondary' size={40} loading={busy} onClick={refresh} aria-label='Обновить подборку' leftAddons={<ArrowsCwMIcon/>}><span className='home-refresh-label'>Обновить</span></Button><RefreshStatus updatedAt={feedUpdatedAt}/></div></div>
        {navigation}
        <div className='home-overview-layout'><div className='home-overview-main'>
            <div className='home-lead-row'>
            <section className='home-priority overview-widget' aria-label='Главное для компании' data-impact={impact.tone}>
                <header><h2>Главное для компании</h2><span>Из вашей подборки</span></header>
                {top?<>
                    <div className='home-priority-news'>
                    <div className='home-priority-source'><SourceLogo source={top.source} sourceId={top.source_id} url={top.url} size={28}/><span>{displaySourceName({source:top.source,sourceId:top.source_id,url:top.url})}<time>{fmtDateTime(top.published_at)}</time></span></div>
                    <NewsImpact key={`${top.story_id}:${top.insight_id??'pending'}`} value={impact}/>
                    <a className='home-priority-title' href={`#/assistant/${top.story_id}`}>{top.title}</a>
                    <NewsCardPreview status={preview.value.status} summary={preview.value.summary} origin={preview.value.origin} reason={preview.value.reason} sourceUrl={top.url} onRetry={preview.retry}/>
                    </div>
                    <div className='home-priority-actions'><Button className='home-priority-open' view='primary' size={48} href={`#/assistant/${top.story_id}`}>{top.insight_id?'Открыть разбор':topPreparing?'Открыть событие':quick?'Разобрать подробно':'Разобрать с AI'}</Button><button className='u5-text-button' aria-pressed={savedIds.includes(top.story_id)} onClick={()=>toggleSaved(top.story_id)}><BookOpenCheckMIcon/>{savedIds.includes(top.story_id)?'Сохранено':'Сохранить'}</button></div>
                </>:<div className='home-widget-empty'><h3>Подборка пока пуста</h3><p>Обновите события или проверьте профиль компании.</p><a href='#/profile'>Профиль компании</a></div>}
            </section>
            <div className='home-support-column'>
                <NewsBackdrop value={backdrop} activeFilter={backdropFilter} onSelect={selectBackdrop} compact/>
                <a className='home-assistant-entry' href='#/assistant' aria-label='Помощник: задать вопрос о бизнесе'><header><h2>Помощник</h2><span className='u5-orb' aria-hidden='true'/></header><p>Обсудите новости и возможное влияние на вашу компанию.</p><span>Задать вопрос<ChevronRightMIcon/></span></a>
            </div>
            {backdropFilter&&<NewsBackdropDetails value={backdrop} filter={backdropFilter} onFilter={setBackdropFilter} onClose={closeBackdrop} onRetry={()=>{void refresh();}}/>}
            </div>
            <div className='u5-section-tabs' role='tablist' aria-label='Обзор бизнеса'>
                {([['summary','Для компании'],['market','Рынок'],['payments','Контрагенты']] as const).map(([id,title])=><button type='button' key={id} id={`overview-tab-${id}`} role='tab' aria-controls='overview-panel' tabIndex={tab===id?0:-1} aria-selected={tab===id} onClick={()=>setTab(id)} onKeyDown={event=>{
                    const tabs=['summary','market','payments'] as const;const index=tabs.indexOf(tab);
                    const next=event.key==='ArrowRight'?(index+1)%3:event.key==='ArrowLeft'?(index+2)%3:event.key==='Home'?0:event.key==='End'?2:null;
                    if(next!==null){event.preventDefault();setTab(tabs[next]);document.getElementById(`overview-tab-${tabs[next]}`)?.focus();}
                }}>{title}</button>)}
            </div>
            <div className='home-overview-panel' role='tabpanel' id='overview-panel' aria-labelledby={`overview-tab-${tab}`} tabIndex={0}>
            {tab==='market'&&<HomeMarket refreshKey={attempt}/>}
            {tab!=='payments'&&<BankResearchWidget key={material?.id??'empty'} material={material} loading={loading} failed={failed} onRetry={()=>setReadAttempt(x=>x+1)}/>}
            {tab==='payments'&&<Payments/>}
            </div>
        </div>
        <aside className='u5-right-feed home-latest-feed' aria-label='Последние события'>
            <UpcomingCalendarEntry/>
            <div className='u5-card-heading'><h2>Последние события</h2><a href='#/news' aria-label='Все события'><ChevronRightMIcon/></a></div>
            <div className='u5-feed-rows'>{recent.map(item=><a href={`#/assistant/${item.story_id}`} key={item.story_id}>
                <div><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={30}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})}<time>{fmtDateTime(item.published_at)}</time></span></div>
                <h3>{item.title}</h3>
                {item.insight_id&&<span className='u5-feed-state'>Разбор готов <ChevronRightMIcon/></span>}
            </a>)}</div>
            {!recent.length&&<p className='home-widget-empty'>События появятся после обновления подборки.</p>}
            <a className='u5-all-events' href='#/news'>Вся подборка <ChevronRightMIcon/></a>
        </aside></div>
        <details className='home-supporting home-selection'><summary>О подборке</summary><p>События отобраны по профилю компании. Их порядок — оценка значимости сервиса, не вероятность ущерба. Данные компании обезличены. Перед решением проверьте основания и условия применимости.</p></details>
    </div>;
}
function Payments() {
    const {profile}=useSession();const f=profile.features;
    const rows=[...f.payment_recipients.slice(0,4).map(item=>({...item,direction:'Получатель',sign:'−'})),...f.payment_senders.slice(0,3).map(item=>({...item,direction:'Отправитель',sign:'+'}))];
    return <section className='u5-card u5-counterparties'><h2>Контрагенты по платежам</h2><p className='u5-caption'>Суммы из данных кейса · период не указан</p>{rows.map(item=><div key={item.id+item.sign}><span><strong>{item.direction} {item.id}</strong><small>{item.okved_name??'Отрасль не указана'}</small></span><b>{item.sign} {fmtNum(item.amount_rub)} ₽</b></div>)}{!rows.length&&<p>В профиле нет данных о платежах.</p>}</section>;
}
