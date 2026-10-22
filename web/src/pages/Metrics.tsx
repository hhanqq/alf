import { useEffect, useState } from 'react';

import { Gap } from '@alfalab/core-components/gap';
import { Spinner } from '@alfalab/core-components/spinner';
import { Typography, Text } from '@alfalab/core-components/typography';

import { api, Metrics as MetricsData } from '../api';
import { FEEDBACK_REASONS, fmtNum } from '../format';

const STATUS_TITLE: Record<string, string> = {
    new: 'в очереди',
    matched: 'в лентах',
    skipped: 'отсеяно',
    failed: 'ошибки',
};

export function Metrics() {
    const [m, setM] = useState<MetricsData | null>(null);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        api.metrics()
            .then(setM)
            .catch((e: Error) => setError(e.message));
    }, []);

    if (error) {
        return (
            <Text view='primary-medium' color='negative'>
                {error}
            </Text>
        );
    }
    if (!m) return <Spinner preset={24} visible={true} />;

    const total = Object.values(m.news_by_status).reduce((a, b) => a + b, 0);
    const ins = m.insights;
    const cards: [string, string, string][] = [
        [
            'Новостей обработано',
            fmtNum(total),
            Object.entries(m.news_by_status)
                .map(([k, v]) => `${STATUS_TITLE[k] ?? k}: ${v}`)
                .join(', '),
        ],
        ['Разборов подготовлено', fmtNum(ins.total), `неудачных запусков: ${ins.failed_runs}`],
        ['Утверждений с источниками', `${Math.round(ins.grounded_share * 100)}%`, `${ins.claims} всего, отброшено ${ins.dropped_claims}`],
        ['Без позиции банка', fmtNum(ins.without_bank_view), 'разборов, где не нашлось материалов банка'],
        ['Средняя уверенность', `${Math.round(ins.avg_confidence * 100)}%`, `в среднем ${fmtNum(ins.avg_agent_steps)} шагов агента`],
        ['Оценки пользователей', `${m.feedback.likes} / ${m.feedback.dislikes}`, 'полезно / нет'],
        ['Расход на модели сегодня', `${fmtNum(m.llm_spent_today_rub)} ₽`, 'лимит команды 500 ₽ в день'],
        ['Источники с ошибками', fmtNum(m.sources_with_errors), 'ленты, не ответившие при последнем опросе'],
    ];
    const reasons = Object.entries(m.dislike_reasons);

    return (
        <>
            <Typography.Title tag='h1' view='medium' font='system'>
                Качество сервиса
            </Typography.Title>
            <Gap size={8} />
            <Text view='primary-medium' color='secondary' tag='p' defaultMargins={false} style={{ maxWidth: '78ch' }}>
                Мониторинг для команды: работа конвейера новостей, обоснованность разборов, обратная связь пользователей и
                расход на модели.
            </Text>
            <Gap size={24} />
            <div className='metrics'>
                {cards.map(([title, value, note]) => (
                    <div className='card' key={title}>
                        <Text view='primary-small' color='secondary' tag='div'>
                            {title}
                        </Text>
                        <Gap size={8} />
                        <Typography.Title tag='div' view='medium' font='system'>
                            {value}
                        </Typography.Title>
                        <Gap size={4} />
                        <Text view='primary-small' color='secondary' tag='div'>
                            {note}
                        </Text>
                    </div>
                ))}
            </div>
            {reasons.length > 0 && (
                <>
                    <Gap size={24} />
                    <section className='card'>
                        <Typography.Title tag='h2' view='xsmall' font='system'>
                            Почему разборы не понравились
                        </Typography.Title>
                        <Gap size={8} />
                        {reasons.map(([k, v]) => (
                            <div key={k} className='list-row' style={{ display: 'flex', justifyContent: 'space-between', padding: 'var(--gap-10) 0' }}>
                                <Text view='primary-medium'>{FEEDBACK_REASONS.find((r) => r.value === k)?.title ?? (k || 'без причины')}</Text>
                                <Text view='primary-medium' weight='bold'>
                                    {v}
                                </Text>
                            </div>
                        ))}
                    </section>
                </>
            )}
        </>
    );
}
