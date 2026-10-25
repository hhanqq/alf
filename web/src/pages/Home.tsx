import { useEffect, useMemo, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Text } from '@alfalab/core-components/typography';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { DocumentCheckmarkMIcon } from '@alfalab/icons-glyph/DocumentCheckmarkMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { ArrowsCwMIcon } from '@alfalab/icons-glyph/ArrowsCwMIcon';
import { useSession } from '../App';
import { api, FeedItem, InsightView } from '../api';
import { Market } from '../components/Market';
import { CountBadge } from '../components/CountBadge';
import { SourceLogo } from '../components/SourceLogo';
import { ActivityChart, CoverageGauge, type ActivityDay } from '../design-system/business-widgets';
import { capitalize, EVENT_TYPES, fmtDateTime, fmtNum } from '../format';
import { UpcomingCalendarEntry } from './Calendar';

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
export function Home() {
    const { me, feed, savedIds, toggleSaved, reloadFeed, notify }=useSession();
    const [tab,setTab]=useState('summary');const [busy,setBusy]=useState(false);
    const [insights,setInsights]=useState<Record<number,InsightView>>({});
    const top=feed[0];const readyItems=useMemo(()=>feed.filter(item=>item.insight_id),[feed]);
    const ready=readyItems.length;const fresh=feed.length-ready;
    const recent=useMemo(()=>[...feed].sort((a,b)=>Date.parse(b.published_at)-Date.parse(a.published_at)).slice(0,4),[feed]);
    const themes=useMemo(()=>Array.from(new Set(feed.map(item=>item.event_type))).map(type=>({type,items:feed.filter(item=>item.event_type===type)})).slice(0,4),[feed]);
    const days=useMemo(()=>activityDays(feed),[feed]);
    useEffect(()=>{
        let current=true;
        // Read existing analyses only. Opening the dashboard never starts generation.
        setInsights({});
        void Promise.allSettled(readyItems.slice(0,3).map(async item=>[item.story_id,await api.insight(item.insight_id!)] as const)).then(results=>{
            if(current)setInsights(Object.fromEntries(results.flatMap(result=>result.status==='fulfilled'?[result.value]:[])));
        });
        return()=>{current=false;};
    },[readyItems]);
    const refresh=async()=>{setBusy(true);try{await reloadFeed();notify('Подборка обновлена');}catch(error){notify('Не удалось обновить подборку',(error as Error).message);}finally{setBusy(false);}};
    return <div className='u5-home u5-home-v2'>
        <header className='u5-welcome'><div><h1 tabIndex={-1}>Обзор бизнеса</h1><span className='u5-company-context'>{me.company}</span></div></header>
        <div className='u5-quick-actions'>
            <Button view='secondary' size={40} href='#/news' leftAddons={<NavigationNewsMIcon/>}>Найти событие</Button>
            <Button view='secondary' size={40} href='#/report' leftAddons={<DocumentCheckmarkMIcon/>}>Собрать отчёт</Button>
            <Button view='secondary' size={40} loading={busy} onClick={refresh} leftAddons={<ArrowsCwMIcon/>}>Обновить</Button>
        </div>
        <div className='u5-overview-layout'><div className='u5-overview-main'>
            <div className='u5-first-row'>
                <section className='u5-featured'>
                    <div className='u5-featured-body'>
                        <div className='u5-card-heading'><h2>Главное сегодня</h2><span className='u5-feature-selection'>Из вашей подборки</span></div>
                        {top?<><div className='u5-feature-story'><div className='u5-publisher-line'><SourceLogo source={top.source} sourceId={top.source_id} url={top.url} size={30}/><span>{top.source}<time>{fmtDateTime(top.published_at)}</time></span></div><a className='u5-feature-title' href={`#/news/${top.story_id}`}>{top.title}</a>{top.summary&&top.summary!==top.title&&<p className='u5-feature-summary'>{top.summary.length>230?`${top.summary.slice(0,230).replace(/\s+\S*$/,'')}…`:top.summary}</p>}<div className='u5-feature-reason'><span>Связь с компанией</span><p>{whyLine(top)}</p></div></div><div className='u5-feature-actions'><Button className='u5-primary' view='primary' size={40} href={`#/news/${top.story_id}`}>{top.insight_id?'Открыть разбор':'Разобрать с AI'}</Button><button className='u5-text-button' aria-pressed={savedIds.includes(top.story_id)} onClick={()=>toggleSaved(top.story_id)}><BookOpenCheckMIcon/>{savedIds.includes(top.story_id)?'Сохранено':'Сохранить'}</button></div></>:<div className='u5-empty'><h3>Пока нет событий</h3><p>Обновите подборку или проверьте профиль компании.</p></div>}
                    </div>
                </section>
                <section className='u5-card u5-work-card'><h2>Моя подборка</h2><div className='u5-work-rows'><a href='#/news?filter=new'><span>Без разбора</span><CountBadge value={fresh}/></a><a href='#/news?filter=ready'><span>Готовые разборы</span><CountBadge value={ready}/></a><a href='#/saved'><span>Сохранённое</span><CountBadge value={savedIds.length}/></a></div><a className='u5-mini-report' href='#/report'><strong>Итоги<br/>за период</strong><span>Собрать отчёт <ChevronRightMIcon/></span><img src='/assets/ui5/report-object.png' alt='' width='140' height='140'/></a></section>
            </div>
            <div className='u5-section-tabs' role='tablist' aria-label='Обзор бизнеса'>{[['summary','Для компании'],['market','Рынок'],['payments','Контрагенты']].map(([id,title])=><button key={id} id={`overview-tab-${id}`} role='tab' aria-controls={`overview-${id}`} tabIndex={tab===id?0:-1} aria-selected={tab===id} onClick={()=>setTab(id)} onKeyDown={event=>{const tabs=['summary','market','payments'];const index=tabs.indexOf(tab);const next=event.key==='ArrowRight'?(index+1)%3:event.key==='ArrowLeft'?(index+2)%3:event.key==='Home'?0:event.key==='End'?2:null;if(next!==null){event.preventDefault();setTab(tabs[next]);document.getElementById(`overview-tab-${tabs[next]}`)?.focus();}}}>{title}</button>)}</div>
            <div role='tabpanel' id={`overview-${tab}`} aria-labelledby={`overview-tab-${tab}`} tabIndex={0}>
            {tab==='summary'&&<>
                {readyItems.length>0&&<section className='u5-card u5-ready-brief'><div className='u5-card-heading'><h2>Из готовых разборов</h2><a href='#/news?filter=ready'>Все разборы <ChevronRightMIcon/></a></div>{readyItems.slice(0,3).map(item=>{const insight=insights[item.story_id]?.insight;const claim=insight?.why_it_matters[0];const check=insight?.limitations.find(text=>!/(заглушк|генеративн|rules-stub)/i.test(text));const profileSummary=claim&&item.relevance.matched.some(factor=>factor.reasons.some(reason=>claim.text===reason||claim.text===`${factor.title}: ${reason}`));return <a className='u5-brief-row' href={`#/news/${item.story_id}`} key={item.story_id}><span className='u5-brief-topic'>{EVENT_TYPES[item.event_type]??'Событие'}</span><strong>{item.title}</strong>{claim&&!profileSummary&&<span className='u5-brief-insight'>{claim.text}</span>}{claim&&<span className='u5-brief-origin'>{insight?.model?.includes('rules-stub')?'Демо-разбор по правилам':claim.kind==='model'?'Вывод AI':claim.kind==='alfa_analytics'?'Материал банка':'Из источника'}</span>}{check&&<span className='u5-brief-condition'>Проверить: {check}</span>}<ChevronRightMIcon/></a>;})}</section>}
                <section className='u5-card u5-business-topics'><div className='u5-card-heading'><h2>Темы вашей компании</h2><a href='#/news' aria-label='Все темы'><ChevronRightMIcon/></a></div><div className='u5-topic-grid'>{themes.map(({type,items},index)=><a key={type} className={`u5-topic-panel u5-topic-panel--${index%3}`} href={`#/news?topic=${encodeURIComponent(type)}`}><div><h3>{EVENT_TYPES[type]??'Другие события'}</h3><span className='u5-count'>{items.length}</span></div><p>{items[0].title}</p><span className='u5-topic-link'>Открыть тему <ChevronRightMIcon/></span></a>)}</div>{!themes.length&&<p>Темы появятся вместе с подборкой.</p>}</section>
                <details className='u5-activity-details'><summary>Как менялась подборка</summary><div className='u5-chart-row'><CoverageGauge ready={ready} total={feed.length} saved={savedIds.length}/><ActivityChart days={days}/></div></details>
            </>}
            {tab==='market'&&<section className='u5-card'><Market currencies={[]}/><p className='u5-caption'>Рыночные показатели. Условия ваших договоров могут отличаться.</p></section>}
            {tab==='payments'&&<Payments/>}
            </div>
            <details className='u5-selection-details'><summary>О подборке</summary><dl className='u5-selection-facts'><div><dt>Охват</dt><dd>До 100 событий по профилю {me.company_id}.</dd></div><div><dt>Порядок</dt><dd>Оценка значимости сервиса, не вероятность ущерба.</dd></div><div><dt>Данные</dt><dd>Обезличенное демо. Синтетические новости отмечены отдельно.</dd></div></dl></details>
        </div><aside className='u5-right-feed'><UpcomingCalendarEntry/><div className='u5-card-heading'><h2>Последние события</h2><a href='#/news' aria-label='Все события'><ChevronRightMIcon/></a></div><div className='u5-feed-rows'>{recent.map(item=><a href={`#/news/${item.story_id}`} key={item.story_id}><div><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={30}/><span>{item.source}<time>{fmtDateTime(item.published_at)}</time></span></div><h3>{item.title}</h3>{item.insight_id&&<span className='u5-feed-state'>Разбор готов <ChevronRightMIcon/></span>}</a>)}</div><a className='u5-all-events' href='#/news'>Вся подборка <ChevronRightMIcon/></a></aside></div>
    </div>;
}
function Payments() {
    const {profile}=useSession();const f=profile.features;
    const rows=[...f.payment_recipients.slice(0,4).map(item=>({...item,direction:'Получатель',sign:'−'})),...f.payment_senders.slice(0,3).map(item=>({...item,direction:'Отправитель',sign:'+'}))];
    return <section className='u5-card u5-counterparties'><h2>Контрагенты по платежам</h2><p className='u5-caption'>Суммы из данных кейса · период не указан</p>{rows.map(item=><div key={item.id+item.sign}><span><strong>{item.direction} {item.id}</strong><small>{item.okved_name??'Отрасль не указана'}</small></span><b>{item.sign} {fmtNum(item.amount_rub)} ₽</b></div>)}{!rows.length&&<p>В профиле нет данных о платежах.</p>}</section>;
}
