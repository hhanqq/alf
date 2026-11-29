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
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import { ExclamationCircleSIcon } from '@alfalab/icons-glyph/ExclamationCircleSIcon';
import { InformationCircleLineSIcon } from '@alfalab/icons-glyph/InformationCircleLineSIcon';

import { useSession } from '../App';
import { useMobileLayout } from '../use-mobile-layout';
import { api, type ConfirmedFact, FeedItem, InsightView, NewsItem, TraceStep } from '../api';
import { FEEDBACK_REASONS, fmtDateTime, fmtDay, isWebLink, STEP_KIND } from '../format';
import { Claims, Legend, SourceChips } from './Claims';
import {interleaveOutcomes} from './outcome-order';
import { displaySourceName } from './SourceLogo';
import '../decision-scanability.css';
import {AnalysisOffer,confirmedInsightOffer} from './promo/AnalysisOffer';
import { InsightClarifications } from './InsightClarifications';
import { Market } from './Market';
import { DatedBankAssessment, InsightChecks, InsightDecision, SourceMaterialMeta } from './InsightDecision';
import './analysis-progress.css';

type Panel = 'sources' | 'trace' | null;

export function EventAnalysis({ view, item, onRegenerate, busy, partial=false, pending=false, stage='' }: { view: InsightView; item: FeedItem; onRegenerate: () => void; busy: boolean;partial?:boolean;pending?:boolean;stage?:string }) {
    const mobile = useMobileLayout();
    const [savedContext, setSavedContext] = useState<{id: number; facts: ConfirmedFact[]}>();
    const [feedback, setFeedback] = useState<{id: number; rating: number; reason: string}>();
    const currentFeedback = feedback?.id === view.id ? feedback : {rating: view.feedback, reason: view.feedback_reason};
    const clarifications = <InsightClarifications key={view.id} view={view} busy={busy} onRegenerate={onRegenerate}
        facts={savedContext?.id === view.id ? savedContext.facts : view.current_context ?? []}
        onSave={facts => setSavedContext({id:view.id,facts})} marked={currentFeedback.reason === 'not_relevant'}
        onMark={()=>setFeedback({id:view.id,rating:-1,reason:'not_relevant'})}/>;
    const ins = view.insight;
    const localContext = savedContext?.id === view.id ? savedContext.facts : view.current_context ?? [];
    const quick = view.applied_context?.length ? undefined : item.assessment;
    const eligibleOffer = !partial && !pending && currentFeedback.reason !== 'not_relevant'
        ? confirmedInsightOffer({...view,current_context:localContext},quick) : undefined;
    const outcomes = interleaveOutcomes(ins.risks,ins.opportunities);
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
        for (const block of [ins.what_happened, ins.why_it_matters, ins.risks, ins.opportunities, ins.actions, ins.bank_view]) {
            for (const c of block) for (const r of c.sources) if (view.sources[r] && !refs.includes(r)) refs.push(r);
        }
        for (const factor of item.relevance.matched) {
            if (view.sources[factor.ref] && !refs.includes(factor.ref)) refs.push(factor.ref);
        }
        return refs;
    }, [ins, view.sources, item.relevance.matched]);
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
                <InsightDecision view={view} item={item} cite={cite} onCite={onCite} visibleSections={partial?1:3} compact={mobile} />
                {mobile && !partial && <><InsightChecks view={view} item={item} compact />
                    {clarifications}</>}
                {!partial&&<div className='decision-action-block'>
                    <AnswerSection title='Что стоит проверить'>
                        <Claims claims={ins.actions} cite={cite} onCite={onCite} emptyText={quick?.relation_status==='confirmed' && quick.uncertainty==='conditions_unknown' && quick.missing_conditions?.length
                                ? 'Уточните: '+quick.missing_conditions.join(' · ') : 'Действия пока не предложены.'} />
                    </AnswerSection>
                </div>}
                {eligibleOffer && <AnalysisOffer claim={eligibleOffer} onSource={ref=>{
                    const n=cite(ref);
                    if(n!==null)onCite(n);
                }}/>}
                {pending&&<div className='event-analysis-progress' role='status'><span aria-hidden='true'><Spinner visible preset={24}/></span><span>{stage||'Готовим аналитическую часть…'}</span></div>}
                {partial&&panel==='sources'&&<SourceList order={order} view={view} flash={flash} onClose={closeSources}/>}
                {!partial&&<><section className='event-analysis-outcomes' aria-label='Риски, возможности и оценка банка'><p className='event-analysis-headline'>{ins.headline}</p>
                {outcomes.length > 0 && <section className='decision-outcomes' aria-label='Риски и возможности'>
                    <header className='decision-outcomes-heading'>
                        <h3>Риски и возможности</h3>
                        <div className='decision-outcomes-counts'>
                            {mobile ? <>
                                <span className='decision-outcome-label' data-tone='risk'>
                                    <ExclamationCircleSIcon aria-hidden='true' /><span className='sr-only'>Риски: </span>{ins.risks.length}
                                </span>
                                <span className='decision-outcome-label' data-tone='opportunity'>
                                    <ChartLineAscMIcon aria-hidden='true' /><span className='sr-only'>Возможности: </span>{ins.opportunities.length}
                                </span>
                            </> : <><span>Риски: {ins.risks.length}</span><span>Возможности: {ins.opportunities.length}</span></>}
                        </div>
                    </header>
                    <Claims claims={outcomes.map(item=>item.claim)} cite={cite} onCite={onCite} renderLabel={index=><span className='decision-outcome-label' data-tone={outcomes[index].kind}>{outcomes[index].kind==='risk'?'Риск':'Возможность'}</span>}/>
                </section>}
                <DatedBankAssessment view={view} cite={cite} onCite={onCite} compact={mobile} />
                </section>
                {!mobile && <><InsightChecks view={view} item={item} />
                    {clarifications}</>}
                <div className='decision-source-entry'><h3>Основания разбора</h3><SourceChips order={order} sources={view.sources} onOpen={onCite} /></div>
                {panel === 'sources' && <SourceList order={order} view={view} flash={flash} onClose={closeSources} />}
                <details className='event-analysis-details'><summary>Материалы и ход работы</summary>
                    <NewsLinks news={view.news} item={item} storyId={view.story_id} />
                    <details className='u5-disclosure'><summary>Рыночный контекст</summary><Market relevance={item.relevance} currencies={[]} /></details>
                    {!mobile && <>
                        <details className='u5-disclosure'><summary>Как читать разбор</summary><Legend /></details>
                        <p className='event-analysis-note'>Выводы сервиса не являются позицией банка или инвестиционной рекомендацией.</p>
                    </>}
                </details>
                <AnswerActions
                    insightId={view.id}
                    initial={currentFeedback.rating}
                    onFeedback={(rating,reason)=>setFeedback({id:view.id,rating,reason})}
                    onRegenerate={onRegenerate}
                    busy={busy}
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
    onFeedback: (rating: number, reason: string) => void;
    onRegenerate: () => void;
    busy: boolean;
    panel: Panel;
    onToggle: (p: Panel) => void;
    sourcesCount: number;
    stepsCount: number;
}) {
    const { notify } = useSession();
    const [rating, setRating] = useState<number | null>(props.initial);
    const [askReason, setAskReason] = useState(false);
    const [saving, setSaving] = useState(false);
    const [feedbackError, setFeedbackError] = useState<string | null>(null);

    useEffect(() => {
        setRating(props.initial);
        setAskReason(false);
        setFeedbackError(null);
    }, [props.insightId, props.initial]);

    const send = async (r: 1 | -1, reason: string) => {
        if (saving) return;
        setSaving(true);
        setFeedbackError(null);
        try {
            await api.feedback(props.insightId, r, reason);
            setRating(r);
            props.onFeedback(r, reason);
            setAskReason(false);
            notify('Спасибо за оценку', 'Отзыв сохранён');
        } catch (error) {
            setFeedbackError(error instanceof Error ? error.message : 'Не удалось сохранить отзыв');
        } finally {
            setSaving(false);
        }
    };

    return (
        <>
            <div className='answer-actions'>
                <IconButton
                    icon={ThumbUpMIcon}
                    disabled={saving}
                    size={32}
                    aria-label='Разбор полезен'
                    aria-pressed={rating === 1}
                    className={rating === 1 ? 'is-on' : undefined}
                    onClick={() => send(1, 'useful')}
                />
                <IconButton
                    icon={ThumbDownMIcon}
                    disabled={saving}
                    size={32}
                    aria-label='Разбор не помог'
                    aria-pressed={rating === -1}
                    className={rating === -1 ? 'is-on' : undefined}
                    onClick={() => setAskReason((v) => !v)}
                />
                <IconButton icon={ArrowsCwMIcon} size={32} aria-label='Пересобрать разбор' disabled={props.busy} onClick={props.onRegenerate} />
                <span className='answer-actions-gap' />
                <PanelButton label={`Источники: ${props.sourcesCount}`} on={props.panel === 'sources'} onClick={() => props.onToggle('sources')} />
                <PanelButton label={`Ход работы: ${props.stepsCount}`} on={props.panel === 'trace'} onClick={() => props.onToggle('trace')} />
            </div>
            {feedbackError && <p className='decision-feedback-error' role='alert'>Отзыв не сохранён: {feedbackError}. Попробуйте отправить его ещё раз.</p>}
            {saving && <p className='decision-muted' role='status'>Сохраняем отзыв…</p>}
            {askReason && (
                <div className='answer-panel'>
                    <Text view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                        Что можно улучшить? Причину можно не указывать.
                    </Text>
                    <Gap size={8} />
                    <div className='chips'>
                        {FEEDBACK_REASONS.map((r) => (
                            <Tag key={r.value} disabled={saving} size={32} view='outlined' shape='rounded' onClick={() => send(-1, r.value)}>
                                {r.title}
                            </Tag>
                        ))}
                    </div>
                    <Gap size={12} />
                    <Button view='secondary' size={32} disabled={saving} onClick={() => send(-1, '')}>Отправить без причины</Button>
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
