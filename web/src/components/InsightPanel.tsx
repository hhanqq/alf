import { ReactNode, useEffect, useId, useMemo, useRef, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Link } from '@alfalab/core-components/link';
import { Status } from '@alfalab/core-components/status';
import { Tag } from '@alfalab/core-components/tag';
import { TooltipDesktop } from '@alfalab/core-components/tooltip/desktop';
import { Typography, Text } from '@alfalab/core-components/typography';
import { ThumbUpMIcon } from '@alfalab/icons-glyph/ThumbUpMIcon';
import { ThumbDownMIcon } from '@alfalab/icons-glyph/ThumbDownMIcon';
import { ArrowsCwMIcon } from '@alfalab/icons-glyph/ArrowsCwMIcon';
import { OutsideSIcon } from '@alfalab/icons-glyph/OutsideSIcon';
import { ChevronDownSIcon } from '@alfalab/icons-glyph/ChevronDownSIcon';
import { Spinner } from '@alfalab/core-components/spinner';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { InformationCircleLineSIcon } from '@alfalab/icons-glyph/InformationCircleLineSIcon';

import { useSession } from '../App';
import { useMobileLayout } from '../use-mobile-layout';
import { api, type Claim, type ConfirmedFact, FeedItem, InsightView, NewsItem, TraceStep } from '../api';
import { FEEDBACK_REASONS, fmtDateTime, fmtDay, isWebLink, STEP_KIND } from '../format';
import { Claims, Legend, SourceChips } from './Claims';
import {interleaveOutcomes} from './outcome-order';
import { displaySourceName } from './SourceLogo';
import '../decision-scanability.css';
import {EventServiceOffer} from './promo/AnalysisOffer';
import {eventOffers} from './promo/event-offer';
import type {ClarifyGap} from './ClarifiableText';
import { InsightClarifications, type InsightClarificationsHandle } from './InsightClarifications';
import {eventMetricImpacts} from '../report-brief';
import {EventMetricImpact} from './EventMetricImpact';
import { Market } from './Market';
import { DatedBankAssessment, getInsightChecks, InsightChecks, InsightDecision, SourceMaterialMeta } from './InsightDecision';
import './analysis-progress.css';

type Panel = 'sources' | 'trace' | null;

export function EventAnalysis({ view, item, onRegenerate, busy, partial=false, pending=false, stage='' }: { view: InsightView; item: FeedItem; onRegenerate: () => void; busy: boolean;partial?:boolean;pending?:boolean;stage?:string }) {
    const mobile = useMobileLayout();
    const {me, profile} = useSession();
    const [savedContext, setSavedContext] = useState<{id: number; facts: ConfirmedFact[]}>();
    const [feedback, setFeedback] = useState<{id: number; rating: number | null; reason: string}>();
    const currentFeedback = feedback?.id === view.id ? feedback : {rating: view.feedback, reason: view.feedback_reason};
    const clarificationForm = useRef<InsightClarificationsHandle>(null);
    const clarifyGap: ClarifyGap | undefined = partial || pending ? undefined : (gap, trigger) =>
        clarificationForm.current?.openGap(gap, trigger);
    const checks = partial ? [] : getInsightChecks(view, item);
    const clarifications = <InsightClarifications ref={clarificationForm} key={view.id} view={view} checks={checks} busy={busy} onRegenerate={onRegenerate}
        facts={savedContext?.id === view.id ? savedContext.facts : view.current_context ?? []}
        onSave={facts => setSavedContext({id:view.id,facts})} marked={currentFeedback.reason === 'not_relevant'}
        onMark={()=>setFeedback({id:view.id,rating:-1,reason:'not_relevant'})}/>;
    const ins = view.insight;
    const localContext = savedContext?.id === view.id ? savedContext.facts : view.current_context ?? [];
    const quick = view.applied_context?.length ? undefined : item.assessment;
    const offers = !partial && !pending && currentFeedback.reason !== 'not_relevant'
        ? eventOffers({...view,current_context:localContext},quick) : undefined;
    const metricImpacts = useMemo(() => !partial && currentFeedback.reason !== 'not_relevant' && profile.company_id === me.company_id
        ? eventMetricImpacts(item, view, profile) : [], [partial, currentFeedback.reason, profile, me.company_id, item, view]);
    const sources = useMemo(() => {
        const merged = {...view.sources};
        for (const row of metricImpacts) for (const source of row.evidence) merged[source.ref] ??= source;
        return merged;
    }, [view.sources, metricImpacts]);
    const viewWithMetricSources = useMemo(() => ({...view, sources}), [view, sources]);
    const analysisOrigin = partial ? 'Факты из публикации'
        : ins.model?.includes('rules-stub') ? 'Разбор по шаблону · требует проверки' : 'Оценка сервиса';
    const [panel, setPanel] = useState<Panel>(null);
    const [flash, setFlash] = useState<number | null>(null);
    const sourceTrigger = useRef<HTMLElement | null>(null);
    const analysis = useRef<HTMLElement | null>(null);
    const rememberSourceTrigger = (n?: number) => {
        const active = document.activeElement;
        sourceTrigger.current = active instanceof HTMLElement && active !== document.body && active !== document.documentElement
            ? active : typeof n === 'number' ? analysis.current?.querySelector<HTMLElement>(`button[aria-label="Источник ${n}"]`) ?? null : null;
    };
    const closeSources = () => {
        setPanel(null); setFlash(null);
        window.requestAnimationFrame(() => {
            const target = sourceTrigger.current?.isConnected ? sourceTrigger.current : analysis.current?.querySelector<HTMLElement>('h2');
            target?.focus({preventScroll:!mobile});
        });
    };

    // Сноски нумеруются в порядке первого упоминания; неподтверждённые источники не показываются.
    const order = useMemo(() => {
        const refs: string[] = [];
        const outcomes = interleaveOutcomes(ins.risks, ins.opportunities).map(item => item.claim);
        const add = (ref: string) => {
            if (sources[ref] && !refs.includes(ref)) refs.push(ref);
        };
        ins.what_happened.forEach(claim => claim.sources.forEach(add));
        metricImpacts.forEach(row => row.evidence.forEach(source => add(source.ref)));
        for (const block of [outcomes, ins.why_it_matters, ins.actions, ins.bank_view]) {
            block.forEach(claim => claim.sources.forEach(add));
        }
        for (const factor of item.relevance.matched) {
            if (view.sources[factor.ref] && !refs.includes(factor.ref)) refs.push(factor.ref);
        }
        return refs;
    }, [ins, sources, metricImpacts, item.relevance.matched]);
    const cite = (ref: string) => {
        const i = order.indexOf(ref);
        return i < 0 ? null : i + 1;
    };
    const onCite = (n: number) => {
        rememberSourceTrigger(n);
        setPanel('sources');
        setFlash(n);
        window.setTimeout(() => {
            const destination = analysis.current?.querySelector<HTMLElement>('.decision-source-panel');
            destination?.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
            destination?.focus({preventScroll:true});
        }, 50);
        window.setTimeout(() => setFlash(null), 1800);
    };
    const toggle = (p: Panel) => {
        if (p === 'sources' && panel !== 'sources') rememberSourceTrigger();
        setPanel((cur) => (cur === p ? null : p));
    };
    const renderOffer = (claim: Claim) => {
        const match = offers?.get(claim);
        return match && <EventServiceOffer match={match} onSource={ref => {
            const n = cite(ref);
            if (n !== null) onCite(n);
        }}/>;
    };

    return (
        <>
            <section ref={analysis} className='event-analysis u5-detail-page' aria-label='Разбор события' data-state={partial?'partial':pending?'refreshing':'ready'}>
                {mobile && order.length > 0 && <button type='button' className='reading-source-strip' onClick={() => onCite(1)}>
                    <span>Основания разбора · {order.length}</span><ChevronDownSIcon aria-hidden='true' />
                </button>}
                <div className='event-analysis-heading'>
                    <h2 tabIndex={-1}>Разбор события</h2>
                    {mobile && !partial ? <AnalysisLegend origin={analysisOrigin} /> : <span>{analysisOrigin}</span>}
                </div>
                <InsightDecision view={view} item={item} cite={cite} onCite={onCite} onClarify={clarifyGap} renderAfter={renderOffer} visibleSections={partial?1:3} compact={mobile}
                    metricImpact={metricImpacts.length > 0 && <EventMetricImpact rows={metricImpacts}
                        publishedAt={view.news.published_at} cite={cite} onCite={onCite} onClarify={clarifyGap} />} />
                {mobile && !partial && <><InsightChecks checks={checks} onClarify={clarifyGap} compact />
                    {clarifications}</>}
                {!partial&&<div className='decision-action-block'>
                    <AnswerSection title='Что стоит проверить'>
                        <Claims claims={ins.actions} cite={cite} onCite={onCite} onClarify={clarifyGap} renderAfter={renderOffer} emptyText={quick?.relation_status==='confirmed' && quick.uncertainty==='conditions_unknown' && quick.missing_conditions?.length
                                ? 'Уточните: '+quick.missing_conditions.join(' · ') : 'Действия пока не предложены.'} />
                    </AnswerSection>
                </div>}
                {pending&&partial&&<div className='event-analysis-progress' role='status'><span aria-hidden='true'><Spinner visible preset={24}/></span><span>{stage||'Готовим аналитическую часть…'}</span></div>}
                {partial&&panel==='sources'&&<SourceList order={order} view={viewWithMetricSources} flash={flash} onClose={closeSources}/>}
                {!partial&&<>{ins.headline && <p className='event-analysis-headline'>{ins.headline}</p>}
                <DatedBankAssessment view={view} cite={cite} onCite={onCite} compact={mobile} />
                {!mobile && <><InsightChecks checks={checks} onClarify={clarifyGap} />
                    {clarifications}</>}
                <div className='decision-source-entry'><h3>Основания разбора</h3><SourceChips order={order} sources={sources} onOpen={onCite} /></div>
                {panel === 'sources' && <SourceList order={order} view={viewWithMetricSources} flash={flash} onClose={closeSources} />}
                <details className='event-analysis-details'><summary>Материалы и ход работы</summary>
                    <NewsLinks news={view.news} item={item} storyId={view.story_id} />
                    <details className='u5-disclosure'><summary>Рыночный контекст</summary><Market relevance={item.relevance} currencies={[]} /></details>
                    {!mobile && <>
                        <details className='u5-disclosure'><summary>Как читать разбор</summary><Legend /></details>
                        <p className='event-analysis-note'>Выводы сервиса не являются позицией банка или инвестиционной рекомендацией.</p>
                    </>}
                </details>
                <AnswerActions
                    key={view.id}
                    insightId={view.id}
                    initial={currentFeedback.rating}
                    onFeedback={(rating,reason)=>setFeedback({id:view.id,rating,reason})}
                    onRegenerate={onRegenerate}
                    busy={busy}
                    refreshing={pending}
                    panel={panel}
                    onToggle={toggle}
                    sourcesCount={order.length}
                    stepsCount={view.trace.length}
                />
                {panel === 'trace' && <Trace steps={view.trace} />}
                </>}
            </section>
        </>
    );
}

function AnalysisLegend({ origin }: { origin: string }) {
    const [open, setOpen] = useState(false);
    const hintId = useId();

    useEffect(() => {
        if (!open) return;
        const dismiss = (event: KeyboardEvent) => {
            if (event.key !== 'Escape') return;
            event.preventDefault();
            event.stopPropagation();
            setOpen(false);
        };
        document.addEventListener('keydown', dismiss, true);
        return () => document.removeEventListener('keydown', dismiss, true);
    }, [open]);

    return <TooltipDesktop
        open={open}
        onOpen={() => setOpen(true)}
        onClose={() => setOpen(false)}
        onOpenDelay={120}
        position='bottom-end'
        fallbackPlacements={['top-end', 'bottom-start']}
        offset={[0, 6]}
        targetTag='span'
        withTransition={false}
        contentClassName='event-analysis-legend-popup'
        content={<div id={hintId} role='tooltip'>
            <strong>Как читать разбор</strong>
            <Legend />
            <p>Позиция банка относится к указанному материалу. Выводы AI не являются инвестиционной рекомендацией.</p>
        </div>}
    >
        <button type='button' className='event-analysis-legend-trigger'
            aria-label={`${origin}. Как читать разбор`} aria-expanded={open} aria-describedby={open ? hintId : undefined}
            onClick={() => setOpen(true)}
        >
            <span>{origin}</span><InformationCircleLineSIcon aria-hidden='true' />
        </button>
    </TooltipDesktop>;
}

function AnswerSection({ title, children }: { title: string; children: ReactNode }) {
    return (
        <section className='answer-section'>
            <Typography.Title tag='h3' view='xsmall' font='styrene'>
                {title}
            </Typography.Title>
            <Gap size={12} />
            {children}
        </section>
    );
}

function NewsLinks({ news, item, storyId }: { news: NewsItem; item: FeedItem; storyId: number }) {
    const [publications, setPublications] = useState<NewsItem[] | null>(null);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const load = async () => {
        if (loading || publications) return;
        setLoading(true); setError(null);
        try { setPublications((await api.story(storyId)).news); }
        catch { setError('Не удалось загрузить публикации.'); }
        finally { setLoading(false); }
    };
    return <>
        {isWebLink(news.url) ? <Link href={news.url} target='_blank' rel='noopener noreferrer' rightAddons={<OutsideSIcon />}>Первоисточник</Link> : <Text view='primary-small' color='secondary'>Внешняя ссылка не передана</Text>}
        {item.sources > 1 && <details className='decision-publications' onToggle={event => {if (event.currentTarget.open) void load();}}>
            <summary>Публикации сюжета · {item.sources}</summary>
            {loading && <p role='status'>Загружаем публикации…</p>}
            {error && <div role='alert'><p>{error}</p><Button size={32} view='secondary' onClick={() => void load()}>Повторить загрузку</Button></div>}
            {publications && <ul className='publications'>{publications.map(publication => <li key={publication.id}>
                {isWebLink(publication.url) ? <Link href={publication.url} target='_blank' rel='noopener noreferrer'>{publication.title}</Link> : <Text view='primary-small'>{publication.title}</Text>}
                <Text view='primary-small' color='secondary'>{displaySourceName({source:publication.source,url:publication.url})} · {fmtDateTime(publication.published_at)}</Text>
            </li>)}</ul>}
        </details>}
    </>;
}

/** Нижняя панель ответа, как в чат-интерфейсах: оценка, пересборка и раскрытие деталей. */
function AnswerActions(props: {
    insightId: number;
    initial: number | null;
    onFeedback: (rating: number | null, reason: string) => void;
    onRegenerate: () => void;
    busy: boolean;
    refreshing: boolean;
    panel: Panel;
    onToggle: (p: Panel) => void;
    sourcesCount: number;
    stepsCount: number;
}) {
    const actionSize = useMobileLayout() ? 48 : 32;
    const [rating, setRating] = useState<number | null>(props.initial);
    const [askReason, setAskReason] = useState(false);
    const [feedbackError, setFeedbackError] = useState<string | null>(null);
    const confirmed = useRef(props.initial);
    const queued = useRef<{rating: 1 | -1 | 0; reason: string} | null>(null);
    const sending = useRef(false);
    const mounted = useRef(false);

    useEffect(() => {
        mounted.current = true;
        return () => { mounted.current = false; };
    }, []);
    useEffect(() => {
        if (sending.current) return;
        confirmed.current = props.initial;
        setRating(props.initial);
    }, [props.initial]);

    const send = async (r: 1 | -1 | 0, reason = '') => {
        queued.current = {rating:r,reason};
        setRating(r || null);
        setAskReason(false);
        setFeedbackError(null);
        if (sending.current) return;
        // Serialize writes so a quick second click cannot be overwritten by the first response.
        sending.current = true;
        while (queued.current) {
            const update = queued.current;
            queued.current = null;
            try {
                await api.feedback(props.insightId, update.rating, update.reason);
                confirmed.current = update.rating || null;
                if (mounted.current) props.onFeedback(confirmed.current, update.reason);
            } catch (error) {
                if (mounted.current && !queued.current) {
                    setRating(confirmed.current);
                    setFeedbackError(error instanceof Error ? error.message : 'Не удалось сохранить отзыв');
                }
            }
        }
        sending.current = false;
    };

    return (
        <>
            <div className='answer-actions'>
                <div className='answer-actions-group' role='group' aria-label='Действия с разбором'>
                    <IconButton icon={ThumbUpMIcon} size={actionSize} aria-label='Разбор полезен'
                        aria-pressed={rating === 1} className={rating === 1 ? 'is-on' : undefined}
                        onClick={() => void (rating === 1 ? send(0) : send(1, 'useful'))}/>
                    <IconButton icon={ThumbDownMIcon} size={actionSize} aria-label='Разбор не помог'
                        aria-pressed={rating === -1} className={rating === -1 ? 'is-on' : undefined}
                        onClick={() => { if (rating === -1) void send(0); else setAskReason(value => !value); }}/>
                    <IconButton className='answer-regenerate' icon={ArrowsCwMIcon} size={actionSize}
                        aria-label={props.refreshing ? 'Пересобираем разбор' : 'Пересобрать разбор'}
                        aria-busy={props.refreshing} disabled={props.busy} onClick={props.onRegenerate}/>
                </div>
                <div className='answer-actions-group' role='group' aria-label='Детали разбора'>
                    <PanelButton label={`Источники: ${props.sourcesCount}`} on={props.panel === 'sources'} onClick={() => props.onToggle('sources')} />
                    <PanelButton label={`Ход работы: ${props.stepsCount}`} on={props.panel === 'trace'} onClick={() => props.onToggle('trace')} />
                </div>
            </div>
            {props.refreshing && <span className='sr-only' role='status'>Пересобираем разбор…</span>}
            {feedbackError && <p className='decision-feedback-error' role='alert'>Отзыв не сохранён: {feedbackError}. Попробуйте отправить его ещё раз.</p>}
            {askReason && (
                <div className='answer-panel'>
                    <Text view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                        Что можно улучшить? Причину можно не указывать.
                    </Text>
                    <Gap size={8} />
                    <div className='chips'>
                        {FEEDBACK_REASONS.map((r) => (
                            <Tag key={r.value} size={32} view='outlined' shape='rounded' onClick={() => void send(-1, r.value)}>
                                {r.title}
                            </Tag>
                        ))}
                    </div>
                    <Gap size={12} />
                    <Button view='secondary' size={32} onClick={() => void send(-1)}>Отправить без причины</Button>
                </div>
            )}
        </>
    );
}

function PanelButton({ label, on, onClick }: { label: string; on: boolean; onClick: () => void }) {
    return (
        <Button
            view={on ? 'secondary' : 'transparent'}
            size={32}
            onClick={onClick}
            aria-expanded={on}
            rightAddons={<ChevronDownSIcon className={on ? 'rotated' : undefined} />}
        >
            {label}
        </Button>
    );
}

function SourceList({ order, view, flash, onClose }: { order: string[]; view: InsightView; flash: number | null; onClose: () => void }) {
    const [selected, setSelected] = useState<number | null>(flash ?? (order.length ? 1 : null));
    useEffect(() => { if (flash !== null) setSelected(flash); }, [flash]);
    useEffect(() => {
        const close = (event: KeyboardEvent) => {
            if (event.key === 'Escape' && !event.defaultPrevented) { event.preventDefault(); onClose(); }
        };
        window.addEventListener('keydown', close);
        return () => window.removeEventListener('keydown', close);
    }, [onClose]);
    const source = selected === null ? null : view.sources[order[selected - 1]];
    return <div className='answer-panel decision-source-panel' role='region' aria-label='Источники разбора' tabIndex={-1}>
        <div className='decision-source-panel-header'><h3>Источники</h3><button type='button' className='decision-source-close' onClick={onClose}><CrossMIcon aria-hidden='true'/><span>Закрыть источники</span></button></div>
        {!order.length && <p className='decision-muted'>Источники в ответе не переданы.</p>}
        <div className='decision-source-tabs' aria-label='Источники разбора'>{order.map((ref,index) => <button type='button' key={ref} aria-pressed={selected === index + 1} onClick={() => setSelected(selected === index + 1 ? null : index + 1)} title={view.sources[ref].title}>
            <span>{index + 1}</span><span>{view.sources[ref].title}</span>
        </button>)}</div>
        {source && <div className='sources'><section className='decision-source-document' data-n={selected}>
            <h4>{source.title}</h4>
            <div className='decision-source-document-meta'>{source.date && <span>{fmtDay(source.date)}</span>}{source.page && <span>с. {source.page}</span>}{source.stale && <Status color='orange' view='soft' uppercase={false} size={20}>Материал устарел</Status>}</div>
            <SourceMaterialMeta source={source} />
            {source.text && <p className={`source-text${source.kind==='news'?' source-text--article':''}`} tabIndex={source.kind==='news'?0:undefined}>{source.text}</p>}
            {isWebLink(source.url) && <Link href={source.url} target='_blank' rel='noopener noreferrer' rightAddons={<OutsideSIcon />}>Открыть источник</Link>}
        </section></div>}
        <p className='decision-source-verification'>Ссылка не подтверждает утверждение. Соответствие тексту и авторитетность источника автоматически не проверены.</p>
        <details className='u5-disclosure'><summary>Проверка ссылок</summary><p className='decision-muted'>Проверено наличие ссылок у {view.validation.claims} утверждений.{view.validation.dropped ? ` Исключено без подходящего источника: ${view.validation.dropped}.` : ''}</p></details>
    </div>;
}

function Trace({ steps }: { steps: TraceStep[] }) {
    const detail = (t: TraceStep) => {
        if (t.kind === 'tool') {
            const args = t.args ? Object.entries(t.args).map(([k, v]) => `${k}=${v}`).join(', ') : '';
            return [args, t.error].filter(Boolean).join('; ');
        }
        const d = t.result?.detail;
        return typeof d === 'string' ? d : d ? JSON.stringify(d) : '';
    };
    return (
        <div className='answer-panel'>
            <ol className='steps'>
                {steps.map((t, i) => (
                    <li key={`${t.seq}-${i}`}>
                        <Text view='primary-small' color='secondary'>
                            {i + 1}
                        </Text>
                        <div>
                            <Text view='primary-small' color='secondary'>
                                {STEP_KIND[t.kind] ?? t.kind}{' '}
                            </Text>
                            <Text view='primary-small' weight='medium'>
                                {t.kind === 'tool' ? t.tool : (t.result?.title ?? '')}
                            </Text>
                            {detail(t) && (
                                <Text view='primary-small' color='secondary' tag='div' style={{ overflowWrap: 'anywhere' }}>
                                    {detail(t)}
                                </Text>
                            )}
                        </div>
                        <Text view='primary-small' color='tertiary'>
                            {t.duration_ms ? `${t.duration_ms} мс` : ''}
                        </Text>
                    </li>
                ))}
            </ol>
        </div>
    );
}
