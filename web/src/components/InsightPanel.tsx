import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Collapse } from '@alfalab/core-components/collapse';
import { Gap } from '@alfalab/core-components/gap';
import { Link } from '@alfalab/core-components/link';
import { Plate } from '@alfalab/core-components/plate';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
import { Select } from '@alfalab/core-components/select';
import { Spinner } from '@alfalab/core-components/spinner';
import { Status } from '@alfalab/core-components/status';
import { Typography, Text } from '@alfalab/core-components/typography';
import { ThumbUpMIcon } from '@alfalab/icons-glyph/ThumbUpMIcon';
import { ThumbDownMIcon } from '@alfalab/icons-glyph/ThumbDownMIcon';
import { ArrowsCwMIcon } from '@alfalab/icons-glyph/ArrowsCwMIcon';
import { OutsideSIcon } from '@alfalab/icons-glyph/OutsideSIcon';
import { CheckmarkCircleSIcon } from '@alfalab/icons-glyph/CheckmarkCircleSIcon';
import { InformationCircleMIcon } from '@alfalab/icons-glyph/InformationCircleMIcon';

import { useSession } from '../App';
import { AgentStep, api, FeedItem, InsightView, NewsItem, runInsight, TraceStep } from '../api';
import { EVENT_TYPES, FEEDBACK_REASONS, fmtDateTime, fmtDay, fmtNum, isWebLink, PRODUCTS, STEP_KIND } from '../format';
import { Chat } from './Chat';
import { Claims, Legend } from './Claims';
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

    if (error) {
        return (
            <section className='card'>
                <Text view='primary-medium' color='negative' tag='p'>
                    {error}
                </Text>
                <Gap size={12} />
                <Button view='secondary' size={40} onClick={() => run(false)}>
                    Повторить
                </Button>
            </section>
        );
    }
    if (!view) return <Progress title={item.title} steps={steps} running={running} />;
    return <InsightBody view={view} item={item} onRegenerate={() => run(true)} />;
}

function Progress({ title, steps, running }: { title: string; steps: AgentStep[]; running: boolean }) {
    return (
        <section className='card' aria-live='polite'>
            <Typography.Title tag='h2' view='small' font='system'>
                {title}
            </Typography.Title>
            <Gap size={8} />
            <Text view='primary-medium' color='secondary' tag='p' defaultMargins={false}>
                Готовим разбор для вашей компании: агент собирает данные и проверяет выводы.
            </Text>
            <Gap size={16} />
            <ol className='progress-steps'>
                {steps.map((s) => (
                    <li key={s.seq}>
                        <CheckmarkCircleSIcon color='var(--color-light-text-positive)' style={{ marginTop: 3 }} />
                        <Text view='primary-small'>
                            <b>{s.title}</b>
                            {s.detail ? `: ${s.detail}` : ''}
                        </Text>
                    </li>
                ))}
                {running && (
                    <li>
                        <Spinner preset={16} visible={true} />
                        <Text view='primary-small' color='secondary'>
                            {steps.length ? 'Работаем' : 'Запускаем анализ'}
                        </Text>
                    </li>
                )}
            </ol>
        </section>
    );
}

function InsightBody({ view, item, onRegenerate }: { view: InsightView; item: FeedItem; onRegenerate: () => void }) {
    const { profile, notify } = useSession();
    const ins = view.insight;
    const sourcesRef = useRef<HTMLOListElement>(null);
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
        sourcesRef.current?.querySelector(`[data-n="${n}"]`)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
        setFlash(n);
        window.setTimeout(() => setFlash(null), 1500);
    };
    const onProduct = (product: string) =>
        notify('Заявка передана менеджеру', `${PRODUCTS[product] ?? product}: менеджер свяжется с вами (демо)`);

    const section = (title: string, node: React.ReactNode) => (
        <section>
            <Gap size={28} />
            <Typography.Title tag='h3' view='xsmall' font='system'>
                {title}
            </Typography.Title>
            <Gap size={12} />
            {node}
        </section>
    );

    return (
        <article className='card' style={{ padding: 'var(--gap-28) var(--gap-32)' }}>
            <NewsHeader news={view.news} item={item} storyId={view.story_id} />
            <Gap size={24} />
            <Typography.Title tag='h2' view='small' font='system'>
                {ins.headline}
            </Typography.Title>
            <Gap size={12} />
            <Legend />
            <Gap size={12} />
            <Plate view='attention' leftAddons={<InformationCircleMIcon />} limitContentWidth={false}>
                <Text view='primary-small'>
                    Выводы AI сформированы автоматически: это не официальная позиция Альфа-Банка и не инвестиционная
                    рекомендация. Позиция банка — только в блоке «Позиция Альфа-Банка», с датой материала.
                </Text>
            </Plate>
            {item.relevance.matched.length > 0 && (
                <>
                    <Gap size={20} />
                    <div className='why-box'>
                        <Text view='primary-medium' weight='bold' tag='div'>
                            Почему это в вашей ленте
                        </Text>
                        <Gap size={8} />
                        {item.relevance.matched.map((m) => (
                            <div className='factor-row' key={m.factor}>
                                <Text view='primary-small'>{m.title}</Text>
                                <ProgressBar value={Math.min(100, (m.weight / 1.6) * 100)} view='accent' size={4} />
                                <Text view='primary-small' color='secondary'>
                                    {fmtNum(m.weight)}
                                </Text>
                            </div>
                        ))}
                        {item.relevance.reasons.map((r) => (
                            <Text key={r} view='primary-small' color='secondary' tag='div'>
                                {r}
                            </Text>
                        ))}
                    </div>
                </>
            )}
            {section('Что произошло', <Claims claims={ins.what_happened} cite={cite} onCite={onCite} />)}
            {section('Почему это важно вашей компании', <Claims claims={ins.why_it_matters} cite={cite} onCite={onCite} />)}
            <Gap size={28} />
            <div className='two-col'>
                <section>
                    <Typography.Title tag='h3' view='xsmall' font='system'>
                        Риски
                    </Typography.Title>
                    <Gap size={12} />
                    <Claims claims={ins.risks} cite={cite} onCite={onCite} />
                </section>
                <section>
                    <Typography.Title tag='h3' view='xsmall' font='system'>
                        Возможности
                    </Typography.Title>
                    <Gap size={12} />
                    <Claims claims={ins.opportunities} cite={cite} onCite={onCite} />
                </section>
            </div>
            {section(
                'Что можно сделать',
                <Claims claims={ins.actions} cite={cite} onCite={onCite} onProduct={onProduct} />,
            )}
            {section(
                'Позиция Альфа-Банка',
                ins.bank_view.length > 0 ? (
                    <Claims claims={ins.bank_view} cite={cite} onCite={onCite} />
                ) : (
                    <Plate view='common' leftAddons={<InformationCircleMIcon />} limitContentWidth={false}>
                        <Text view='primary-medium'>
                            В материалах Альфа-Банка нет данных по теме события: разбор основан только на внешних
                            источниках и данных компании.
                        </Text>
                    </Plate>
                ),
            )}
            <Gap size={28} />
            <Market relevance={item.relevance} currencies={profile.features.assumed_currencies} />
            {section(
                'На чём основан вывод',
                <>
                    <ol className='sources' ref={sourcesRef}>
                        {order.map((ref, i) => {
                            const s = view.sources[ref];
                            const meta = [fmtDay(s.date), s.page ? `с. ${s.page}` : ''].filter(Boolean).join(', ');
                            return (
                                <li key={ref} data-n={i + 1} className={flash === i + 1 ? 'flash' : undefined}>
                                    <Text view='primary-small' weight='bold' color='secondary'>
                                        {i + 1}
                                    </Text>
                                    <div>
                                        {isWebLink(s.url) ? (
                                            <Link href={s.url} target='_blank' rel='noopener noreferrer'>
                                                {s.title}
                                            </Link>
                                        ) : (
                                            <Text view='primary-small'>{s.title}</Text>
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
                                            <Text view='primary-small' color='secondary' tag='div'>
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
                </>,
            )}
            <Gap size={28} />
            <Feedback insightId={view.id} initial={view.feedback} onRegenerate={onRegenerate} />
            <Gap size={20} />
            <Collapse collapsedLabel={`Как агент готовил разбор: ${view.trace.length} шагов`} expandedLabel='Скрыть ход работы'>
                <Trace steps={view.trace} />
            </Collapse>
            <Gap size={28} />
            <Chat insightId={view.id} />
        </article>
    );
}

function NewsHeader({ news, item, storyId }: { news: NewsItem; item: FeedItem; storyId: number }) {
    const [publications, setPublications] = useState<NewsItem[] | null>(null);
    return (
        <header>
            <Status color='blue' view='soft' uppercase={false} size={24}>
                {EVENT_TYPES[news.enrichment?.event_type ?? 'other'] ?? 'Событие'}
            </Status>
            <Gap size={12} />
            <Typography.Title tag='h1' view='small' font='system'>
                {news.title}
            </Typography.Title>
            <Gap size={8} />
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 'var(--gap-4) var(--gap-16)', alignItems: 'center' }}>
                <Text view='primary-small' color='secondary'>
                    {news.source}
                </Text>
                <Text view='primary-small' color='secondary'>
                    {fmtDateTime(news.published_at)}
                </Text>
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
            </div>
            {publications && (
                <>
                    <Gap size={12} />
                    <ul className='claims'>
                        {publications.map((n) => (
                            <li key={n.id} className='claim fact'>
                                <span className='claim-kind'>
                                    {n.source}, {fmtDateTime(n.published_at)}
                                </span>
                                {isWebLink(n.url) ? (
                                    <Link href={n.url} target='_blank' rel='noopener noreferrer'>
                                        {n.title}
                                    </Link>
                                ) : (
                                    <Text view='primary-medium'>{n.title}</Text>
                                )}
                            </li>
                        ))}
                    </ul>
                </>
            )}
        </header>
    );
}

function Feedback(props: { insightId: number; initial: number | null; onRegenerate: () => void }) {
    const { notify } = useSession();
    const [rating, setRating] = useState<number | null>(props.initial);
    const [reason, setReason] = useState(FEEDBACK_REASONS[0].value);

    const send = async (r: 1 | -1) => {
        await api.feedback(props.insightId, r, r > 0 ? 'useful' : reason);
        setRating(r);
        notify('Спасибо за оценку', 'Отзыв учтём при настройке ленты');
    };

    return (
        <div
            style={{
                display: 'flex',
                flexWrap: 'wrap',
                gap: 'var(--gap-12)',
                alignItems: 'center',
                paddingTop: 'var(--gap-20)',
                borderTop: '1px solid var(--line)',
            }}
        >
            <Text view='primary-medium'>Разбор полезен?</Text>
            <Button view='secondary' size={40} leftAddons={<ThumbUpMIcon />} disabled={rating === 1} onClick={() => send(1)}>
                Да
            </Button>
            <div style={{ width: 240 }}>
                <Select
                    size={40}
                    block={true}
                    options={FEEDBACK_REASONS.map((r) => ({ key: r.value, content: r.title }))}
                    selected={reason}
                    onChange={({ selected }) => setReason(selected?.key ?? FEEDBACK_REASONS[0].value)}
                    aria-label='Что не так'
                />
            </div>
            <Button view='secondary' size={40} leftAddons={<ThumbDownMIcon />} disabled={rating === -1} onClick={() => send(-1)}>
                Нет
            </Button>
            <span style={{ flex: 1 }} />
            <Button view='transparent' size={40} leftAddons={<ArrowsCwMIcon />} onClick={props.onRegenerate}>
                Пересобрать разбор
            </Button>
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
    );
}
