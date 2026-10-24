import { useEffect, useState } from 'react';

import { Gap } from '@alfalab/core-components/gap';
import { Spinner } from '@alfalab/core-components/spinner';
import { Typography, Text } from '@alfalab/core-components/typography';

import { SuperEllipse } from '@alfalab/core-components/icon-view/super-ellipse';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { DocumentCheckmarkMIcon } from '@alfalab/icons-glyph/DocumentCheckmarkMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { BankMIcon } from '@alfalab/icons-glyph/BankMIcon';
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import { StarMIcon } from '@alfalab/icons-glyph/StarMIcon';
import { WalletMIcon } from '@alfalab/icons-glyph/WalletMIcon';
import { LightningMIcon } from '@alfalab/icons-glyph/LightningMIcon';

import { api, Metrics as MetricsData } from '../api';
import { PageHeader } from '../components/Page';
import { FEEDBACK_REASONS, fmtNum } from '../format';

const STATUS_TITLE: Record<string, string> = {
    new: 'в очереди',
    matched: 'в лентах',
    skipped: 'отсеяно',
    failed: 'ошибки',
};

const METRIC_ICONS = [
    <NavigationNewsMIcon key='news' />,
    <DocumentCheckmarkMIcon key='insights' />,
    <BookOpenCheckMIcon key='grounded' />,
    <BankMIcon key='bank' />,
    <ChartLineAscMIcon key='confidence' />,
    <StarMIcon key='feedback' />,
    <WalletMIcon key='spent' />,
    <LightningMIcon key='sources' />,
];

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
        ['Полнота оснований, в среднем', `${Math.round(ins.avg_confidence * 100)}%`, `эвристика, не вероятность; шагов агента: ${fmtNum(ins.avg_agent_steps)}`],
        ['Оценки пользователей', `${m.feedback.likes} / ${m.feedback.dislikes}`, 'полезно / нет'],
        ['Расход на модели сегодня', `${fmtNum(m.llm_spent_today_rub)} ₽`, 'лимит команды 500 ₽ в день'],
        ['Источники с ошибками', fmtNum(m.sources_with_errors), 'ленты, не ответившие при последнем опросе'],
    ];
    const reasons = Object.entries(m.dislike_reasons);

    return (
        <>
            <PageHeader title='Качество сервиса' subtitle='Мониторинг для команды: работа конвейера новостей, обоснованность разборов, обратная связь пользователей и расход на модели.' />
            <div className='metrics'>
                {cards.map(([title, value, note], i) => (
                    <div className='card metric' key={title}>
                        <SuperEllipse size={48} backgroundColor='var(--color-light-base-bg-secondary)'>
                            {METRIC_ICONS[i]}
                        </SuperEllipse>
                        <Gap size={16} />
                        <Text view='primary-small' color='secondary' tag='div'>
                            {title}
                        </Text>
                        <Gap size={4} />
                        <Typography.Title tag='div' view='small' font='styrene'>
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
                        <Typography.Title tag='h2' view='xsmall' font='styrene'>
                            Почему разборы не понравились
                        </Typography.Title>
                        <Gap size={8} />
                        {reasons.map(([k, v]) => (
                            <div key={k} className='list-row' style={{ display: 'flex', justifyContent: 'space-between', padding: 'var(--gap-10) 0' }}>
                                <Text view='primary-medium'>{FEEDBACK_REASONS.find((r) => r.value === k)?.title ?? (k || 'без причины')}</Text>
                                <Text view='primary-medium' weight='medium'>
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
