import { ReactNode, useCallback, useEffect, useMemo, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Link } from '@alfalab/core-components/link';
import { Spinner } from '@alfalab/core-components/spinner';
import { Status } from '@alfalab/core-components/status';
import { Tag } from '@alfalab/core-components/tag';
import { Typography, Text } from '@alfalab/core-components/typography';
import { ThumbUpMIcon } from '@alfalab/icons-glyph/ThumbUpMIcon';
import { ThumbDownMIcon } from '@alfalab/icons-glyph/ThumbDownMIcon';
import { ArrowsCwMIcon } from '@alfalab/icons-glyph/ArrowsCwMIcon';
import { OutsideSIcon } from '@alfalab/icons-glyph/OutsideSIcon';
import { CheckmarkCircleSIcon } from '@alfalab/icons-glyph/CheckmarkCircleSIcon';
import { InformationCircleSIcon } from '@alfalab/icons-glyph/InformationCircleSIcon';
import { ChevronDownSIcon } from '@alfalab/icons-glyph/ChevronDownSIcon';
import { BankMIcon } from '@alfalab/icons-glyph/BankMIcon';

import { useSession } from '../App';
import { AgentStep, api, FeedItem, InsightView, NewsItem, runInsight, TraceStep } from '../api';
import { EVENT_TYPES, FEEDBACK_REASONS, fmtDateTime, fmtDay, isWebLink, PRODUCTS, STEP_KIND } from '../format';
import { SourceLogo } from './SourceLogo';
import { AssistantConversation, conversationScope } from './AssistantConversation';
import { Claims, Legend, SourceChips } from './Claims';
import '../decision-scanability.css';
import { Market } from './Market';
import { DatedBankAssessment, InsightDecision, SourceMaterialMeta } from './InsightDecision';

/** Разбор сюжета: готовый из кэша или новый запуск агента со стримингом шагов. */
export function InsightPanel({ item }: { item: FeedItem }) {
    const { reloadFeed } = useSession();
    const [view, setView] = useState<InsightView | null>(null);
    const [steps, setSteps] = useState<AgentStep[]>([]);
    const [error, setError] = useState<string | null>(null);
    const [running, setRunning] = useState(false);

    const run = useCallback(
        async (refresh: boolean, signal?: AbortSignal) => {
            setView(null);
            setError(null);
            setSteps([]);
            setRunning(true);
            try {
                const id =
                    item.insight_id && !refresh
                        ? item.insight_id
                        : await runInsight(item.story_id, refresh, (s) => setSteps((prev) => [...prev, s]), signal);
                const v = await api.insight(id);
                if (!signal?.aborted) setView(v);
                if (!item.insight_id || refresh) reloadFeed();
            } catch (e) {
                if (!signal?.aborted) setError((e as Error).message);
            } finally {
                if (!signal?.aborted) setRunning(false);
            }
        },
        [item.story_id, item.insight_id, reloadFeed],
    );

    useEffect(() => {
        const ctl = new AbortController();
        run(false, ctl.signal);
        return () => ctl.abort();
        // Перезапуск только при смене сюжета: появление insight_id после генерации не должно запускать заново.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [item.story_id]);

    return (
        <article className='thread'>
            {view ? (
                <InsightBody view={view} item={item} onRegenerate={() => run(true)} />
            ) : (
                <>
                    <div className='card detail-reading'><StoryHeader title={item.title} source={item.source} date={item.published_at} eventType={item.event_type} />
                    {error ? (
                        <div className='answer'>
                            <div className='decision-load-error' role='alert'><h3>Не удалось подготовить разбор</h3><p>{error}</p></div>
                            <Gap size={12} />
                            <Button view='secondary' size={40} onClick={() => run(false)}>
                                Повторить разбор
                            </Button>
                        </div>
                    ) : (
                        <Progress steps={steps} running={running} />
                    )}</div>
                </>
            )}
        </article>
    );
}

/** Шапка ветки: тип события, заголовок новости и откуда она. */
function StoryHeader(props: { title: string; source: string; date: string; eventType: string; extra?: ReactNode }) {
    return (
        <header className='thread-head'>
            <Text view='primary-small' color='secondary' tag='div'>
                {EVENT_TYPES[props.eventType] ?? 'Событие'}
            </Text>
            <Gap size={4} />
            <Typography.Title tag='h2' view='small' font='styrene'>
                {props.title}
            </Typography.Title>
            <Gap size={8} />
            <div className='thread-meta'><SourceLogo source={props.source} size={28}/>
                <Text view='primary-small' color='secondary'>
                    {props.source}, {fmtDateTime(props.date)}
                </Text>
                {props.extra}
            </div>
        </header>
    );
}

/** Пока агент работает — тот же вид, что у ответа: строка «готовлю» и пройденные шаги. */
function Progress({ steps, running }: { steps: AgentStep[]; running: boolean }) {
    const latest = steps.at(-1);
    return <section className='answer decision-progress' aria-live='polite'>
        <div className='decision-progress-current'>
            <Spinner preset={24} visible={running} />
            <div><h3>Готовим разбор для компании</h3><p>{latest?.title || 'Собираем материалы события'}</p></div>
        </div>
        {!!steps.length && <details className='u5-disclosure'><summary>Этапы подготовки · {steps.length}</summary><ol className='progress-steps'>
            {steps.map(step => <li key={step.seq}><CheckmarkCircleSIcon aria-hidden='true' /><div><strong>{step.title}</strong>{step.detail && <p>{step.detail}</p>}</div></li>)}
        </ol></details>}
    </section>;
}

function AnswerAuthor() {
    return (
        <div className='answer-author'>
            <span className='answer-avatar' aria-hidden='true'>
                <BankMIcon />
            </span>
            <Text view='primary-small' weight='medium'>
                Разбор для вашей компании
            </Text>
        </div>
    );
}

type Panel = 'sources' | 'trace' | null;

function InsightBody({ view, item, onRegenerate }: { view: InsightView; item: FeedItem; onRegenerate: () => void }) {
    const { notify, me } = useSession();
    const ins = view.insight;
    const [panel, setPanel] = useState<Panel>(null);
    const [flash, setFlash] = useState<number | null>(null);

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
        setPanel('sources');
        setFlash(n);
        window.setTimeout(() => {
            document.querySelector(`.sources [data-n="${n}"]`)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        }, 50);
        window.setTimeout(() => setFlash(null), 1800);
    };
    const onProduct = (product: string) =>
        notify('Обсуждение с менеджером', `${PRODUCTS[product] ?? product}: демонстрационное действие, заявка не отправляется`);
    const toggle = (p: Panel) => setPanel((cur) => (cur === p ? null : p));

    return (
        <>
            <div className='card detail-reading'><StoryHeader
                title={view.news.title}
                source={view.news.source}
                date={view.news.published_at}
                eventType={view.news.enrichment?.event_type ?? item.event_type}
                extra={<NewsLinks news={view.news} item={item} storyId={view.story_id} />}
            />

            <section className='answer'>
                <AnswerAuthor />
                <Gap size={12} />
                <Text view='primary-large' weight='medium' tag='p' defaultMargins={false}>
                    {ins.headline}
                </Text>
                <Gap size={12} />
                <p className='answer-note'>
                    <InformationCircleSIcon />
                    <span>
                        {ins.model?.includes('rules-stub')?'Демо-разбор по правилам.':'Выводы AI.'} Не является позицией банка или инвестиционной рекомендацией.
                    </span>
                </p>

                <InsightDecision view={view} item={item} cite={cite} onCite={onCite} />
                <div className='decision-action-block'>
                    <AnswerSection title='Что можно сделать'>
                        <Claims claims={ins.actions} cite={cite} onCite={onCite} onProduct={onProduct} emptyText='Действия пока не предложены.' />
                    </AnswerSection>
                </div>
                {(ins.risks.length > 0 || ins.opportunities.length > 0) && <div className='decision-outcomes'>
                    {ins.risks.length > 0 && <AnswerSection title='Риски'><Claims claims={ins.risks} cite={cite} onCite={onCite} /></AnswerSection>}
                    {ins.opportunities.length > 0 && <AnswerSection title='Возможности'><Claims claims={ins.opportunities} cite={cite} onCite={onCite} /></AnswerSection>}
                </div>}
                <DatedBankAssessment view={view} cite={cite} onCite={onCite} />
                <div className='decision-source-entry'><h3>Основания разбора</h3><SourceChips order={order} sources={view.sources} onOpen={onCite} /></div>
                <Gap size={24} />
                <details className='u5-disclosure'><summary>Рыночный контекст</summary><Market relevance={item.relevance} currencies={[]} /></details>

                <Gap size={20} />
                <details className='u5-disclosure'><summary>Как читать разбор</summary><Legend /></details>
                <AnswerActions
                    insightId={view.id}
                    initial={view.feedback}
                    onRegenerate={onRegenerate}
                    panel={panel}
                    onToggle={toggle}
                    sourcesCount={order.length}
                    stepsCount={view.trace.length}
                />
                {panel === 'sources' && <SourceList order={order} view={view} flash={flash} />}
                {panel === 'trace' && <Trace steps={view.trace} />}
            </section>

            </div>
            <aside className='detail-assistant' aria-label='Помощник по этому событию'>
                <header><h2>Вопрос по событию</h2><p>Ответим по материалам этого разбора</p></header>
                <AssistantConversation key={`${conversationScope(me)}:${item.story_id}`} scope={conversationScope(me)} story={{...item, insight_id: view.id}} embedded />
            </aside>
        </>
    );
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
        {isWebLink(news.url) ? <Link href={news.url} target='_blank' rel='noopener noreferrer' rightAddons={<OutsideSIcon />}>Первоисточник</Link> : <Text view='primary-small' color='secondary'>Синтетическая новость для демо</Text>}
        {item.sources > 1 && <details className='decision-publications' onToggle={event => {if (event.currentTarget.open) void load();}}>
            <summary>Публикации сюжета · {item.sources}</summary>
            {loading && <p role='status'>Загружаем публикации…</p>}
            {error && <div role='alert'><p>{error}</p><Button size={32} view='secondary' onClick={() => void load()}>Повторить загрузку</Button></div>}
            {publications && <ul className='publications'>{publications.map(publication => <li key={publication.id}>
                {isWebLink(publication.url) ? <Link href={publication.url} target='_blank' rel='noopener noreferrer'>{publication.title}</Link> : <Text view='primary-small'>{publication.title}</Text>}
                <Text view='primary-small' color='secondary'>{publication.source} · {fmtDateTime(publication.published_at)}</Text>
            </li>)}</ul>}
        </details>}
    </>;
}

/** Нижняя панель ответа, как в чат-интерфейсах: оценка, пересборка и раскрытие деталей. */
function AnswerActions(props: {
    insightId: number;
    initial: number | null;
    onRegenerate: () => void;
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
                <IconButton icon={ArrowsCwMIcon} size={32} aria-label='Пересобрать разбор' onClick={props.onRegenerate} />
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

function SourceList({ order, view, flash }: { order: string[]; view: InsightView; flash: number | null }) {
    const [selected, setSelected] = useState<number | null>(flash ?? (order.length ? 1 : null));
    useEffect(() => { if (flash !== null) setSelected(flash); }, [flash]);
    const source = selected === null ? null : view.sources[order[selected - 1]];
    return <div className='answer-panel decision-source-panel'>
        {!order.length && <p className='decision-muted'>Источники в ответе не переданы.</p>}
        <div className='decision-source-tabs' aria-label='Источники разбора'>{order.map((ref,index) => <button type='button' key={ref} aria-pressed={selected === index + 1} onClick={() => setSelected(selected === index + 1 ? null : index + 1)} title={view.sources[ref].title}>
            <span>{index + 1}</span><span>{view.sources[ref].title}</span>
        </button>)}</div>
        {source && <div className='sources'><section className='decision-source-document' data-n={selected}>
            <h4>{source.title}</h4>
            <div className='decision-source-document-meta'>{source.date && <span>{fmtDay(source.date)}</span>}{source.page && <span>с. {source.page}</span>}{source.stale && <Status color='orange' view='soft' uppercase={false} size={20}>Материал устарел</Status>}</div>
            <SourceMaterialMeta source={source} />
            {source.text && <p className='source-text'>{source.text}</p>}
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
