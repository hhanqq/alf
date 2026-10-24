import { ReactNode, useCallback, useEffect, useMemo, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Link } from '@alfalab/core-components/link';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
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
import { EVENT_TYPES, FEEDBACK_REASONS, fmtDateTime, fmtDay, fmtNum, isWebLink, PRODUCTS, STEP_KIND } from '../format';
import { Chat } from './Chat';
import { Claims, Legend, SourceChips } from './Claims';
import { Market } from './Market';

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
        <article className='card thread'>
            {view ? (
                <InsightBody view={view} item={item} onRegenerate={() => run(true)} />
            ) : (
                <>
                    <StoryHeader title={item.title} source={item.source} date={item.published_at} eventType={item.event_type} />
                    {error ? (
                        <div className='answer'>
                            <Text view='primary-medium' color='negative' tag='p' defaultMargins={false}>
                                {error}
                            </Text>
                            <Gap size={12} />
                            <Button view='secondary' size={40} onClick={() => run(false)}>
                                Повторить
                            </Button>
                        </div>
                    ) : (
                        <Progress steps={steps} running={running} />
                    )}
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
            <div className='thread-meta'>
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
    return (
        <section className='answer' aria-live='polite'>
            <AnswerAuthor />
            <Gap size={12} />
            <Text view='primary-large' tag='p' defaultMargins={false}>
                Готовлю разбор для вашей компании: собираю данные и проверяю выводы по источникам.
            </Text>
            <Gap size={16} />
            <ol className='progress-steps'>
                {steps.map((s) => (
                    <li key={s.seq}>
                        <CheckmarkCircleSIcon color='var(--color-light-text-positive)' style={{ marginTop: 2, flex: 'none' }} />
                        <Text view='primary-small' color='secondary'>
                            <span className='progress-step-title'>{s.title}</span>
                            {s.detail ? `: ${s.detail}` : ''}
                        </Text>
                    </li>
                ))}
                {running && (
                    <li>
                        <Spinner preset={16} visible={true} />
                        <Text view='primary-small' color='secondary'>
                            {steps.length ? 'Работаю' : 'Запускаю анализ'}
                        </Text>
                    </li>
                )}
            </ol>
        </section>
    );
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

type Panel = 'why' | 'sources' | 'trace' | null;

function InsightBody({ view, item, onRegenerate }: { view: InsightView; item: FeedItem; onRegenerate: () => void }) {
    const { profile, notify } = useSession();
    const ins = view.insight;
    const [panel, setPanel] = useState<Panel>(null);
    const [flash, setFlash] = useState<number | null>(null);

    // Сноски нумеруются в порядке первого упоминания; неподтверждённые источники не показываются.
    const order = useMemo(() => {
        const refs: string[] = [];
        for (const block of [ins.what_happened, ins.why_it_matters, ins.risks, ins.opportunities, ins.actions, ins.bank_view]) {
            for (const c of block) for (const r of c.sources) if (view.sources[r] && !refs.includes(r)) refs.push(r);
        }
        return refs;
    }, [ins, view.sources]);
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
        notify('Заявка передана менеджеру', `${PRODUCTS[product] ?? product}: менеджер свяжется с вами (демо)`);
    const toggle = (p: Panel) => setPanel((cur) => (cur === p ? null : p));

    return (
        <>
            <StoryHeader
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
                <WhyLine item={item} open={panel === 'why'} onToggle={() => toggle('why')} />
                {panel === 'why' && <WhyDetails item={item} />}
                <Gap size={12} />
                <SourceChips order={order} sources={view.sources} onOpen={onCite} />
                <Gap size={12} />
                <p className='answer-note'>
                    <InformationCircleSIcon />
                    <span>
                        Выводы AI сформированы автоматически: это не официальная позиция Альфа-Банка и не инвестиционная
                        рекомендация. Позиция банка — только в блоке «Позиция Альфа-Банка», с датой материала.
                    </span>
                </p>

                <AnswerSection title='Что произошло'>
                    <Claims claims={ins.what_happened} cite={cite} onCite={onCite} />
                </AnswerSection>
                <AnswerSection title='Почему это важно вашей компании'>
                    <Claims claims={ins.why_it_matters} cite={cite} onCite={onCite} />
                </AnswerSection>
                <AnswerSection title='Риски'>
                    <Claims claims={ins.risks} cite={cite} onCite={onCite} />
                </AnswerSection>
                <AnswerSection title='Возможности'>
                    <Claims claims={ins.opportunities} cite={cite} onCite={onCite} />
                </AnswerSection>
                <AnswerSection title='Что можно сделать'>
                    <Claims claims={ins.actions} cite={cite} onCite={onCite} onProduct={onProduct} />
                </AnswerSection>
                <AnswerSection title='Позиция Альфа-Банка'>
                    {ins.bank_view.length > 0 ? (
                        <Claims claims={ins.bank_view} cite={cite} onCite={onCite} />
                    ) : (
                        <p className='answer-note'>
                            <InformationCircleSIcon />
                            <span>
                                В материалах Альфа-Банка нет данных по теме события: разбор основан только на внешних
                                источниках и данных компании.
                            </span>
                        </p>
                    )}
                </AnswerSection>
                <Gap size={24} />
                <Market relevance={item.relevance} currencies={profile.features.assumed_currencies} />

                <Gap size={20} />
                <Legend />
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

            <Chat insightId={view.id} />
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

/** Почему событие в ленте — одной строкой, детали по клику. */
function WhyLine({ item, open, onToggle }: { item: FeedItem; open: boolean; onToggle: () => void }) {
    const factors = item.relevance.matched.slice(0, 3).map((m) => m.title);
    if (!factors.length) return null;
    return (
        <button type='button' className='why-line' aria-expanded={open} onClick={onToggle}>
            <span>
                В вашей ленте, потому что затрагивает: <b>{factors.join(', ')}</b>
            </span>
            <ChevronDownSIcon className={open ? 'rotated' : undefined} />
        </button>
    );
}

function WhyDetails({ item }: { item: FeedItem }) {
    return (
        <div className='answer-panel'>
            {item.relevance.matched.map((m) => (
                <div className='factor-row' key={m.factor}>
                    <Text view='primary-small'>{m.title}</Text>
                    <ProgressBar value={Math.min(100, (m.weight / 1.6) * 100)} view='accent' size={4} />
                    <Text view='primary-small' color='secondary'>
                        {fmtNum(m.weight)}
                    </Text>
                </div>
            ))}
            <Gap size={8} />
            {item.relevance.reasons.map((r) => (
                <Text key={r} view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                    {r}
                </Text>
            ))}
        </div>
    );
}

function NewsLinks({ news, item, storyId }: { news: NewsItem; item: FeedItem; storyId: number }) {
    const [publications, setPublications] = useState<NewsItem[] | null>(null);
    return (
        <>
            {isWebLink(news.url) ? (
                <Link href={news.url} target='_blank' rel='noopener noreferrer' rightAddons={<OutsideSIcon />}>
                    Первоисточник
                </Link>
            ) : (
                <Text view='primary-small' color='secondary'>
                    синтетическая новость для демо
                </Text>
            )}
            {item.sources > 1 && !publications && (
                <Link pseudo={true} onClick={() => api.story(storyId).then((s) => setPublications(s.news))}>
                    Все публикации сюжета ({item.sources})
                </Link>
            )}
            {publications && (
                <ul className='publications'>
                    {publications.map((n) => (
                        <li key={n.id}>
                            {isWebLink(n.url) ? (
                                <Link href={n.url} target='_blank' rel='noopener noreferrer'>
                                    {n.title}
                                </Link>
                            ) : (
                                <Text view='primary-small'>{n.title}</Text>
                            )}
                            <Text view='primary-small' color='secondary'>
                                {' '}
                                {n.source}, {fmtDateTime(n.published_at)}
                            </Text>
                        </li>
                    ))}
                </ul>
            )}
        </>
    );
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

    const send = async (r: 1 | -1, reason: string) => {
        await api.feedback(props.insightId, r, reason);
        setRating(r);
        setAskReason(false);
        notify('Спасибо за оценку', 'Отзыв учтём при настройке ленты');
    };

    return (
        <>
            <div className='answer-actions'>
                <IconButton
                    icon={ThumbUpMIcon}
                    size={32}
                    aria-label='Разбор полезен'
                    aria-pressed={rating === 1}
                    className={rating === 1 ? 'is-on' : undefined}
                    onClick={() => send(1, 'useful')}
                />
                <IconButton
                    icon={ThumbDownMIcon}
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
            {askReason && (
                <div className='answer-panel'>
                    <Text view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                        Что не так с разбором?
                    </Text>
                    <Gap size={8} />
                    <div className='chips'>
                        {FEEDBACK_REASONS.map((r) => (
                            <Tag key={r.value} size={32} view='outlined' shape='rounded' onClick={() => send(-1, r.value)}>
                                {r.title}
                            </Tag>
                        ))}
                    </div>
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
    const ins = view.insight;
    return (
        <div className='answer-panel'>
            <ol className='sources'>
                {order.map((ref, i) => {
                    const s = view.sources[ref];
                    const meta = [fmtDay(s.date), s.page ? `с. ${s.page}` : ''].filter(Boolean).join(', ');
                    return (
                        <li key={ref} data-n={i + 1} className={flash === i + 1 ? 'flash' : undefined}>
                            <span className='source-n'>{i + 1}</span>
                            <div>
                                {isWebLink(s.url) ? (
                                    <Link href={s.url} target='_blank' rel='noopener noreferrer'>
                                        {s.title}
                                    </Link>
                                ) : (
                                    <Text view='primary-small' weight='medium'>
                                        {s.title}
                                    </Text>
                                )}
                                {meta && (
                                    <Text view='primary-small' color='secondary'>
                                        {' '}
                                        ({meta})
                                    </Text>
                                )}
                                {s.stale && (
                                    <>
                                        {' '}
                                        <Status color='orange' view='soft' uppercase={false} size={20}>
                                            материал устарел
                                        </Status>
                                    </>
                                )}
                                {s.text && (
                                    <Text view='primary-small' color='secondary' tag='p' defaultMargins={false} className='source-text'>
                                        {s.text}
                                    </Text>
                                )}
                            </div>
                        </li>
                    );
                })}
            </ol>
            <Gap size={12} />
            <Text view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                Полнота оснований: {Math.round(ins.confidence * 100)}% (эвристика по числу и типу источников, не
                вероятность). Проверка источников: {view.validation.claims} утверждений
                {view.validation.dropped
                    ? `, отброшено из-за отсутствующего или неподходящего источника: ${view.validation.dropped}`
                    : ', у каждого есть существующий источник подходящего типа'}
                . Смысловое соответствие текста источнику автоматически не проверяется. {ins.limitations.join(' ')}
            </Text>
        </div>
    );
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
