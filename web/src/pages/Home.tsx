import {overviewPeriod} from '../components/overview-period';
import {loadReportInsights, type ReportSnapshot} from '../report-snapshot';
import {rememberPreparedReport, reportNotificationScope} from '../report-notifications';
import {assistantHref} from '../news-navigation';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Text } from '@alfalab/core-components/typography';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { useSession } from '../App';
import { FeedItem } from '../api';
import { BusinessOverview } from '../design-system/BusinessOverview';
import { CompetitorOverviewPanel } from '../components/CompetitorOverviewPanel';
import { HomeMarket } from '../components/HomeMarket';
import {BankResearchWidget} from '../components/OverviewWidgets';
import {bankMaterialWidget} from '../components/bank-material-model';
import {useRecommendedBankMaterial} from '../components/useRecommendedBankMaterial';
import {MobileNewsLead, MobileNewsTopics} from '../components/MobileNewsLead';
import {useMobileLayout} from '../use-mobile-layout';
import '../mobile-news.css';
import {useHomeBriefing} from '../components/useHomeBriefing';
import {useHomePreparation} from '../components/useHomePreparation';
import {useNewsBackdrop} from '../components/useNewsBackdrop';
import {NewsBackdrop,NewsBackdropDetails,type BackdropFilter} from '../components/NewsBackdrop';
import { UpcomingCalendarEntry } from './Calendar';
import '../home-widgets.css';
import {NewsSelectionReason} from '../components/NewsSelectionReason';
import {KeyFacts, type KeyFact} from '../components/KeyFacts';
import {overviewImpactCopy} from '../components/overview-impact';
import {signalEvidence} from '../components/signal-evidence';
import { PromoCard } from '../components/promo/PromoCard';
import { selectOverviewPromo } from '../components/promo/overview-promo';
import { AnalysisOffer } from '../components/promo/AnalysisOffer';
import { displaySourceName, SourceLogo } from '../components/SourceLogo';
import { type ActivityDay } from '../design-system/business-widgets';
import { fmtDateTime, fmtNum, isWebLink } from '../format';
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
    const {me,profile,feed,feedUpdatedAt,feedIsArchive,backgroundEnabled,savedIds,toggleSaved,reloadFeed,notify}=useSession();
    const [busy,setBusy]=useState(false),[attempt,setAttempt]=useState(0);
    const [bankAttempt,setBankAttempt]=useState(0);
    const [backdropFilter,setBackdropFilter]=useState<BackdropFilter|null>(null);
    const backdropOpener=useRef<HTMLElement|null>(null);
    const mobile = useMobileLayout();
    const {briefing, now}=useHomeBriefing(me,feed);
    const saved = me.mode === 'saved';
    const snapshotTime = saved && me.saved_at ? Date.parse(me.saved_at) : NaN;
    const endAt = Number.isFinite(snapshotTime) ? snapshotTime : feedUpdatedAt ?? now.getTime();
    const period = overviewPeriod(feed, briefing, endAt, saved, feedIsArchive);
    const periodItems = period.items;
    const top = periodItems.find(item => item.company_signal);
    const latest = !top && periodItems.reduce<FeedItem | undefined>((last, item) =>
        !last || Date.parse(item.published_at) > Date.parse(last.published_at) ? item : last, undefined);
    const promo = selectOverviewPromo(me, profile, top);
    const [opening,setOpening] = useState(false);
    const periodRequest = useRef<AbortController>();
    const reportScope=reportNotificationScope(me);
    useEffect(()=>{
        setOpening(false);
        return ()=>periodRequest.current?.abort();
    },[reportScope]);
    async function openPeriod() {
        if (opening || !periodItems.length) return;
        const controller = new AbortController();
        periodRequest.current = controller;
        setOpening(true);
        try {
            const items = periodItems.map(item=>({...item, company_signal:item.company_signal ?? null}));
            const windowRange=period.range;
            const loaded=await loadReportInsights(items,controller.signal);
            controller.signal.throwIfAborted();
            const preparedAt=new Date().toISOString();
            const snapshot: ReportSnapshot={key:reportScope, company:me.company, companyId:me.company_id,
                role:me.role_title, from:new Date(windowRange.startAt+1).toISOString().slice(0,10), to:new Date(windowRange.endAt).toISOString().slice(0,10),
                window:{startAt:windowRange.startAt,endAt:windowRange.endAt}, profile, profileWarning:null,
                readyOnly:false, loadedAt:feedUpdatedAt ? new Date(feedUpdatedAt).toISOString() : preparedAt, preparedAt, items, ...loaded, received:items.length,invalidDates:0};
            const id=rememberPreparedReport(reportScope,snapshot);
            window.location.hash='#/report?prepared='+encodeURIComponent(id);
        } catch(error) {
            if (!controller.signal.aborted) notify('Не удалось открыть разбор периода', (error as Error).message);
        } finally {
            if (!controller.signal.aborted) setOpening(false);
        }
    }
    const periodAction=periodItems.length>0 && <Button size={40} view="secondary" loading={opening} onClick={()=>void openPeriod()}>{period.action}</Button>;
    const briefingTitle=busy?'Обновляем подборку событий…':period.title;
    // While the overview stays open, read newly ranked stories even after preparation has finished.
    useEffect(()=>{
        if (me.mode !== 'live') return;
        let reading = false;
        const refreshIfStale = () => {
            if (reading || document.visibilityState !== 'visible' || Date.now() - (feedUpdatedAt ?? 0) < 60_000) return;
            reading = true;
            void reloadFeed().catch(() => undefined).finally(() => { reading = false; });
        };
        const timer = window.setInterval(refreshIfStale, 60_000);
        document.addEventListener('visibilitychange',refreshIfStale);
        window.addEventListener('focus',refreshIfStale);
        return () => {
            window.clearInterval(timer);
            document.removeEventListener('visibilitychange',refreshIfStale);
            window.removeEventListener('focus',refreshIfStale);
        };
    },[me.mode,reloadFeed,feedUpdatedAt]);
    const BriefingHeading=mobile?'h2':'h1';
    const recent=useMemo(()=>[...feed].sort((a,b)=>Date.parse(b.published_at)-Date.parse(a.published_at)).slice(0,4),[feed]);
    const scope=`${me.id}:${me.company_id}:${me.role}:${JSON.stringify(profile)}`;
    const bank=useRecommendedBankMaterial(`${scope}:${me.mode??'unknown'}:${me.saved_at??''}`,me.company_id,me.role,attempt+bankAttempt);
    const material=useMemo(()=>bankMaterialWidget(bank.value),[bank.value]);
    const backdropRevision=`${attempt}:${feed.map(item=>`${item.story_id}:${item.insight_id??''}`).join(',')}`;
    const {value:backdropSnapshot,refresh:refreshBackdrop}=useNewsBackdrop(scope,backdropRevision);
    const preparation=useHomePreparation(scope,feed,attempt,async()=>{
        refreshBackdrop();
        await reloadFeed();
    });
    const preparationError=preparation.error
        ?'Не удалось проверить подготовку оценок.'
        :preparation.value?.status==='failed'||preparation.value?.failed?'Часть оценок пока недоступна.':undefined;
    const updateNote = saved ? 'Открыты готовые данные. Новые оценки доступны в режиме «Живой сбор».'
        : backgroundEnabled === false ? 'Фоновая обработка на паузе. Её можно включить в шапке.'
        : preparationError ?? (preparation.preparing ? 'Готовим оценки влияния на компанию.' : '');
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
    const refresh=async()=>{if(busy)return;setBusy(true);try{await reloadFeed();setAttempt(x=>x+1);}catch(error){notify('Не удалось обновить подборку',(error as Error).message);}finally{setBusy(false);}};
    const evidence=top && signalEvidence(top);
    const keyFacts: KeyFact[] = [];
    if (evidence?.risk) keyFacts.push({label:'Риск',tone:'risk',...overviewImpactCopy('risk',evidence.risk)});
    if (evidence?.opportunity) keyFacts.push({label:'Возможность',tone:'opportunity',...overviewImpactCopy('opportunity',evidence.opportunity)});
    const tone=evidence?.risk ? (evidence.opportunity ? 'mixed' : 'risk') : evidence?.opportunity ? 'opportunity' : 'unknown';
    const publisher=top && displaySourceName({source:top.source,sourceId:top.source_id,url:top.url});
    return <div className='u5-home home-widgets-page'>
        {mobile&&<div className='home-heading-row'>
            <header className='mobile-news-heading'>
                <h1 tabIndex={-1}>Новостная сводка</h1>
            </header>
        </div>}
        {navigation}
        <div className='home-overview-layout'>
            <div className='home-lead-row'>
            {mobile && top && evidence ? <>
                <MobileNewsLead key={top.story_id} item={top} evidence={evidence} briefingTitle={briefingTitle}
                    periodAction={periodAction} sources={top.assessment?.sources}
                    saved={savedIds.includes(top.story_id)} onSave={() => toggleSaved(top.story_id)} />
                <MobileNewsTopics feed={feed} />
            </> : <section className='home-priority overview-widget' aria-labelledby='home-priority-heading' data-impact={tone}>
                <header><BriefingHeading id='home-priority-heading' className='home-priority-heading' tabIndex={mobile?undefined:-1} aria-live='polite' aria-atomic='true'>{briefingTitle}</BriefingHeading></header>
                {top?<>
                    <div className='home-priority-news'>
                    <div className='home-priority-meta'>
                        <div className='home-priority-source'>
                            <SourceLogo source={top.source} sourceId={top.source_id} url={top.url} size={28}/>
                            <span>{isWebLink(top.url) ? <a href={top.url} target="_blank" rel="noreferrer">{publisher}</a> : publisher}<time>{fmtDateTime(top.published_at)}</time></span>
                        </div>
                        <NewsSelectionReason key={top.story_id} reason={evidence?.reason} quotes={evidence?.quotes}/>
                    </div>
                    <h2 className='home-priority-title'>{top.title}</h2>
                    <section className='home-priority-impact' aria-labelledby='home-priority-impact-title'>
                        <h3 id='home-priority-impact-title'>Влияние на компанию · оценка сервиса</h3>
                        {evidence?.conclusion&&<p className='home-priority-impact-note'>{evidence.conclusion}</p>}
                        {keyFacts.length>0&&<KeyFacts label='Риски и возможности по оценке сервиса' facts={keyFacts}/>}
                        {evidence?.condition&&<p className='home-priority-impact-note'>{evidence.condition}</p>}
                        {evidence?.review&&<p className='home-priority-impact-note'><strong>Что проверить. </strong>{evidence.review}</p>}
                    </section>
                    </div>
                    <div className='home-priority-actions'>
                        {periodAction}
                        <Button className='home-priority-open' view='primary' size={48} href={assistantHref(top.story_id)}>{top.insight_id?'Разбор события':top.assessment?'Разобрать подробно':'Разобрать с AI'}</Button>
                        <a className='news-clarify-link' href={assistantHref(top.story_id,undefined,'chat')}>Уточнить</a>
                        <button className='u5-text-button' aria-pressed={savedIds.includes(top.story_id)} onClick={()=>toggleSaved(top.story_id)}><BookOpenCheckMIcon/>{savedIds.includes(top.story_id)?'Сохранено' : 'Сохранить'}</button>
                    </div>
                </>:<div className='home-widget-empty'>
                    {latest ? <>
                        <time dateTime={latest.published_at}>{fmtDateTime(latest.published_at)}</time>
                        <h2 className='home-priority-title'><a href={assistantHref(latest.story_id)}>{latest.title}</a></h2>
                        <p>Влияние на компанию пока не подтверждено.</p>
                    </> : <p>В подборке за этот период пока нет публикаций.</p>}
                    {updateNote && <p>{updateNote}</p>}
                    <a href='#/news'>Открыть ленту событий</a>
                </div>}
                {!top && periodAction}
            </section>}
            <div className='home-support-column'>
                <NewsBackdrop value={backdrop} activeFilter={backdropFilter} onSelect={selectBackdrop} compact/>
                <AnalysisOffer claim={top?.product_claim} compact
                    fallback={promo && <PromoCard id={promo.id} offer={promo} compact />} />
                <a className='home-assistant-entry' href='#/assistant' aria-label='Помощник: задать вопрос о бизнесе'><div className='home-assistant-bubble'><h2>Помощник</h2><p>Что новости меняют для вашего бизнеса?</p></div><span className='home-assistant-action'>Задать вопрос <ChevronRightMIcon/></span><i className='home-assistant-orb' aria-hidden='true'>✦</i></a>
            </div>
            {backdropFilter&&<NewsBackdropDetails value={backdrop} filter={backdropFilter} onFilter={setBackdropFilter} onClose={closeBackdrop} onRetry={()=>{void refresh();}}/>}
            </div>
        <aside className='u5-right-feed home-latest-feed' aria-label='Последние события'>
            <UpcomingCalendarEntry/>
            <div className='u5-card-heading'><h2>Последние события</h2><a href='#/news' aria-label='Все события'><ChevronRightMIcon/></a></div>
            <div className='u5-feed-rows'>{recent.map(item=><article key={item.story_id}><a className='recent-event' href={assistantHref(item.story_id)}>
                <div><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={30}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})}<time>{fmtDateTime(item.published_at)}</time></span></div>
                <h3>{item.title}</h3>
                {item.insight_id&&<span className='u5-feed-state'>Разбор готов <ChevronRightMIcon/></span>}
            </a><a className='news-clarify-link' href={assistantHref(item.story_id,undefined,'chat')} aria-label={`Уточнить: ${item.title}`}>Уточнить</a></article>)}</div>
            {!recent.length&&<p className='home-widget-empty'>События появятся после обновления подборки.</p>}
            <a className='u5-all-events' href='#/news'>Вся подборка <ChevronRightMIcon/></a>
        </aside>
        <div className='home-overview-main'>
            <BusinessOverview panels={{
                summary: <BankResearchWidget key={material?.id??'empty'} material={material} loading={bank.loading} failed={Boolean(bank.error)&&!material} notice={bank.error&&material?'Не удалось обновить материал. Показан предыдущий результат.':undefined} onRetry={()=>setBankAttempt(x=>x+1)}/>,
                market: <HomeMarket refreshKey={attempt}/>,
                payments: <Payments/>,
                competitors: <CompetitorOverviewPanel refreshKey={attempt}/>,
            }}/>
        </div>
        </div>
        <details className='home-supporting home-selection'><summary>О подборке</summary><p>События отобраны по профилю компании. Их порядок — оценка значимости сервиса, не вероятность ущерба. Данные компании обезличены. Перед решением проверьте основания и условия применимости.</p></details>
    </div>;
}
function Payments() {
    const {profile}=useSession();const f=profile.features;
    const rows=[...f.payment_recipients.slice(0,4).map(item=>({...item,direction:'Получатель',sign:'−'})),...f.payment_senders.slice(0,3).map(item=>({...item,direction:'Отправитель',sign:'+'}))];
    return <section className='u5-card u5-counterparties'><h2>Контрагенты по платежам</h2><p className='u5-caption'>Суммы из данных кейса · период не указан</p>{rows.map(item=><div key={item.id+item.sign}><span><strong>{item.direction} {item.id}</strong><small>{item.okved_name??'Отрасль не указана'}</small></span><b>{item.sign} {fmtNum(item.amount_rub)} ₽</b></div>)}{!rows.length&&<p>В профиле нет данных о платежах.</p>}</section>;
}
