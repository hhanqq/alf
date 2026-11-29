import {hasOverviewPreview, hasReadyAnalysis, overviewLead, overviewPeriod, OVERVIEW_WEEK, readOverviewPreferences,
    type OverviewPreferences, type OverviewPreset} from '../components/overview-period';
import {OverviewControls} from '../components/OverviewControls';
import {assistantHref,newsBackdropHref} from '../news-navigation';
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Text } from '@alfalab/core-components/typography';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { useSession } from '../App';
import { api, FeedItem } from '../api';
import {visibleFeedItems} from '../feed-visibility';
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
import {useHomeInsights} from '../components/useHomeInsights';
import {useHomePreparation} from '../components/useHomePreparation';
import {useNewsBackdrop} from '../components/useNewsBackdrop';
import {NewsBackdrop} from '../components/NewsBackdrop';
import { UpcomingCalendarEntry } from './Calendar';
import '../home-widgets.css';
import {NewsSelectionReason} from '../components/NewsSelectionReason';
import {OverviewCompanyImpact} from '../components/OverviewCompanyImpact';
import {FeedItemMenu} from '../components/FeedItemMenu';
import {overviewConditionalEffects, needsOverviewInsight, overviewImpactTone} from '../components/overview-impact';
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
    const {me,profile,feed,visibleFeed,feedVisibility,feedUpdatedAt,backgroundEnabled,savedIds,toggleSaved,reloadFeed,notify}=useSession();
    const [busy,setBusy]=useState(false),[attempt,setAttempt]=useState(0);
    const [bankAttempt,setBankAttempt]=useState(0);
    const recentHeading=useRef<HTMLHeadingElement>(null);
    const mobile = useMobileLayout();
    const preferencesKey = `alfa-ui5:overview:v1:${me.id}:${me.company_id}:${me.role}`;
    const [preferences, setPreferences] = useState(() => readOverviewPreferences(preferencesKey));
    const [preset, setPreset] = useState<OverviewPreset>(preferences.period);
    const {briefing, now, previousVisitAt}=useHomeBriefing(me,visibleFeed);
    const firstVisit = preset === 'visit' && previousVisitAt === undefined;
    const endAt = preset === 'auto' ? feedUpdatedAt ?? now.getTime() : now.getTime();
    const basePeriod = useMemo(() => overviewPeriod(visibleFeed, briefing, endAt, false, false, preset, previousVisitAt),
        [visibleFeed, briefing, endAt, preset, previousVisitAt]);
    const focus = preferences.focus;
    const hasFocus = (item: FeedItem) => focus === 'ready' || Boolean(item.company_signal?.[focus]?.trim());
    const reportPeriod = basePeriod.range.startAt < endAt - OVERVIEW_WEEK - 1 ? 'all' : 'week';
    const useReadyFallback = !firstVisit && (reportPeriod === 'all' ||
        !basePeriod.items.some(item => hasReadyAnalysis(item) && hasOverviewPreview(item) && hasFocus(item)));
    const readyKey = `${me.id}:${me.company_id}:${me.role}:${me.mode}:${me.saved_at}:${feedUpdatedAt}:${reportPeriod}`;
    const [readyFallback, setReadyFallback] = useState<{key: string; items: FeedItem[]; failed?: boolean}>();
    useEffect(() => {
        if (!useReadyFallback) return;
        const controller = new AbortController();
        void api.reportFeed(100, reportPeriod, controller.signal).then(items => {
            if (!controller.signal.aborted) setReadyFallback({key:readyKey, items:items.filter(hasReadyAnalysis)});
        }).catch(() => {
            if (!controller.signal.aborted) setReadyFallback({key:readyKey, items:[], failed:true});
        });
        return () => controller.abort();
    }, [useReadyFallback, readyKey, reportPeriod]);
    const period = useMemo(() => {
        const supplemental = useReadyFallback && readyFallback?.key === readyKey
            ? visibleFeedItems(readyFallback.items, feedVisibility.excluded) : [];
        return supplemental.length
            ? overviewPeriod([...visibleFeed, ...supplemental], briefing, endAt, false, false, preset, previousVisitAt) : basePeriod;
    }, [basePeriod, briefing, endAt, feedVisibility.excluded, readyFallback, readyKey, useReadyFallback, visibleFeed, preset, previousVisitAt]);
    const first = overviewLead(period.items, undefined, focus);
    const scope = `${me.id}:${me.company_id}:${me.role}:${JSON.stringify(profile)}`;
    const firstMatchesFocus = first && hasFocus(first);
    const overviewItems = useMemo(() => first && firstMatchesFocus && hasOverviewPreview(first)
        ? (needsOverviewInsight(first) ? [first] : [])
        : period.items.filter(item => hasReadyAnalysis(item) && needsOverviewInsight(item)).slice(0, 4),
        [first, firstMatchesFocus, period.items]);
    const {insights} = useHomeInsights(overviewItems, now, attempt, scope);
    const readPreview = (item: FeedItem) => overviewConditionalEffects(item, insights[item.story_id]);
    const top = overviewLead(period.items, item => {
        const preview = readPreview(item);
        return Boolean(preview.risk || preview.opportunity || preview.review?.length);
    }, focus, item => focus !== 'ready' && Boolean(readPreview(item)[focus]));
    const promo = selectOverviewPromo(me, profile, top);
    const eventAction = top && <Button className='home-priority-open' view='primary' size={48} href={assistantHref(top.story_id)}>
        {top.insight_id || top.assessment ? 'Открыть полный разбор' : 'Открыть событие'}
    </Button>;
    const loadingPeriod = useReadyFallback && readyFallback?.key !== readyKey && !top;
    const periodControls = <OverviewControls title={period.title} period={preset} preferences={preferences}
        loading={busy || loadingPeriod} onPeriodChange={setPreset} onSavePreferences={next=>{
            setPreferences(next);
            setPreset(next.period);
            try {localStorage.setItem(preferencesKey,JSON.stringify(next));} catch {/* The choice remains active for this visit. */}
        }}/>;
    const emptyPeriodText = firstVisit ? 'Это первый визит в сводку. Выберите другой период.'
        : !visibleFeed.length && feed.length ? 'Все события в этой подборке скрыты.'
        : readyFallback?.key === readyKey && readyFallback.failed && useReadyFallback
            ? 'Не удалось проверить готовые разборы за период.'
            : 'В подборке за этот период пока нет публикаций.';
    // While the overview stays open, read newly ranked stories even after preparation has finished.
    useEffect(()=>{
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
    const recent=useMemo(()=>[...visibleFeed].sort((a,b)=>Date.parse(b.published_at)-Date.parse(a.published_at)).slice(0,4),[visibleFeed]);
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
    const updateNote = backgroundEnabled === false ? 'Фоновая обработка на паузе. Её можно включить в шапке.'
        : preparationError ?? (preparation.preparing ? 'Готовим оценки влияния на компанию.' : '');
    const backdrop={...backdropSnapshot,
        ...(preparation.preparing?{preparing:true,...(!backdropSnapshot.related&&!backdropSnapshot.error?{tone:'unknown' as const,label:'Проверяем новости'}:{})}:{}),
        failed:Math.max(backdropSnapshot.failed,preparation.value?.failed??0),
        error:backdropSnapshot.error??preparationError,
        ...(!backdropSnapshot.related&&preparationError&&!backdropSnapshot.error?{label:'Оценки не готовы'}:{}),
    };
    const refresh=async()=>{if(busy)return;setBusy(true);try{await reloadFeed();setAttempt(x=>x+1);}catch(error){notify('Не удалось обновить подборку',(error as Error).message);}finally{setBusy(false);}};
    const evidence=top && signalEvidence(top, insights[top.story_id]);
    const tone=overviewImpactTone(evidence);
    const showUnassessedNote = !top?.insight_id && !top?.company_signal;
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
            {mobile && <div className='mobile-overview-controls'>{periodControls}</div>}
            {mobile && top && evidence ? <>
                <MobileNewsLead key={top.story_id} item={top} evidence={evidence}
                    eventAction={eventAction} note={showUnassessedNote ? updateNote : undefined} sources={top.assessment?.sources}
                    saved={savedIds.includes(top.story_id)} onSave={() => toggleSaved(top.story_id)} />
                <MobileNewsTopics feed={visibleFeed} />
            </> : <section className='home-priority overview-widget' aria-labelledby='home-priority-heading' data-impact={tone}>
                <header>
                    <BriefingHeading id='home-priority-heading' className='sr-only'>Сводка событий</BriefingHeading>
                    {!mobile && periodControls}
                </header>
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
                    {evidence && <OverviewCompanyImpact evidence={evidence} href={assistantHref(top.story_id)} note={showUnassessedNote ? updateNote : undefined}/>}
                    {showUnassessedNote && <a href='#/news'>Открыть ленту событий</a>}
                    </div>
                    <div className='home-priority-actions'>
                        {eventAction}
                        <button className='u5-text-button' aria-pressed={savedIds.includes(top.story_id)} onClick={()=>toggleSaved(top.story_id)}><BookOpenCheckMIcon/>{savedIds.includes(top.story_id)?'Сохранено' : 'Сохранить'}</button>
                    </div>
                </>:<div className='home-widget-empty'>
                    {!loadingPeriod && <p>{emptyPeriodText}</p>}
                    {updateNote && <p>{updateNote}</p>}
                    <a href='#/news'>Открыть ленту событий</a>
                </div>}
            </section>}
            <div className='home-support-column'>
                <NewsBackdrop value={backdrop} activeFilter={null}
                    onSelect={filter=>{window.location.hash=newsBackdropHref(filter);}} href={newsBackdropHref()} compact/>
                <AnalysisOffer claim={top?.product_claim} compact
                    fallback={promo && <PromoCard id={promo.id} offer={promo} compact />} />
                <a className='home-assistant-entry' href='#/assistant' aria-label='Помощник: задать вопрос о бизнесе'><div className='home-assistant-bubble'><h2>Помощник</h2><p>Что новости меняют для вашего бизнеса?</p></div><span className='home-assistant-action'>Задать вопрос <ChevronRightMIcon/></span><i className='home-assistant-orb' aria-hidden='true'>✦</i></a>
            </div>
            </div>
        <aside className='u5-right-feed home-latest-feed' aria-label='Последние события'>
            <UpcomingCalendarEntry/>
            <div className='u5-card-heading'><h2 ref={recentHeading} tabIndex={-1}>Последние события</h2><a href='#/news' aria-label='Все события'><ChevronRightMIcon/></a></div>
            <div className='u5-feed-rows'>{recent.map(item=><article key={item.story_id}><a className='recent-event' href={assistantHref(item.story_id)}>
                <div><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={30}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})}<time>{fmtDateTime(item.published_at)}</time></span></div>
                <h3>{item.title}</h3>
                {item.insight_id&&<span className='u5-feed-state'>Разбор готов <ChevronRightMIcon/></span>}
            </a><FeedItemMenu item={item} onHide={entry=>{
                feedVisibility.hide(entry);
                recentHeading.current?.focus({preventScroll:true});
            }}/></article>)}</div>
            {!recent.length&&<p className='home-widget-empty'>{feed.length ? 'Все события в этой подборке скрыты.' : 'События появятся после обновления подборки.'}</p>}
            {feedVisibility.excluded.length > 0 && <details className='recent-event-hidden'>
                <summary>Скрытые из ленты · {feedVisibility.excluded.length}</summary>
                <ul>{feedVisibility.excluded.map(entry => <li key={`${entry.kind}:${entry.key}`}>
                    <span>{entry.kind === 'source' ? `Источник · ${entry.label}` : entry.label}</span>
                    <button type='button' aria-label={`Вернуть в ленту: ${entry.label}`} onClick={()=>{
                        feedVisibility.restore(entry);
                        recentHeading.current?.focus({preventScroll:true});
                    }}>Вернуть</button>
                </li>)}</ul>
            </details>}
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
