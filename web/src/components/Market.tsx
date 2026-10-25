import { useEffect, useState } from 'react';

import { Gap } from '@alfalab/core-components/gap';
import { Button } from '@alfalab/core-components/button';
import { Typography, Text } from '@alfalab/core-components/typography';

import { api, MarketData, Relevance } from '../api';
import { fmtNum } from '../format';

const SERIES: Record<string, [string, string]> = {
    key_rate: ['Ключевая ставка', '%'],
    cny_rub: ['Курс юаня', '₽'],
    eur_rub: ['Курс евро', '₽'],
    usd_rub: ['Курс доллара', '₽'],
};

/** Какие ряды ЦБ показать: ставка при факторах ставки/финансов, валюта расчётов компании при валютных факторах. */
function indicators(rel: Relevance | undefined, currencies: string[]): string[] {
    const factors = (rel?.matched ?? []).map((m) => m.factor);
    const out: string[] = [];
    if (!factors.length || factors.includes('key_rate') || factors.includes('finance')) out.push('key_rate');
    const fxRelated = factors.some((f) => ['fx', 'trade_sanctions', 'oil_fuel', 'agro_food', 'metals'].includes(f));
    if (fxRelated || currencies.length) {
        if (currencies.includes('CNY')) out.push('cny_rub');
        else if (currencies.includes('EUR')) out.push('eur_rub');
        else out.push('usd_rub');
    }
    return out;
}

/** «Другой разрез»: данные Банка России рядом с прогнозом Альфа-Банка. */
export function Market({ relevance, currencies }: { relevance?: Relevance; currencies: string[] }) {
    const [data, setData] = useState<[string, MarketData][]>([]);
    const [loading, setLoading] = useState(true);
    const [failed, setFailed] = useState(false);
    const [attempt, setAttempt] = useState(0);
    const list = indicators(relevance, currencies).join(',');

    useEffect(() => {
        let alive = true;
        setLoading(true); setFailed(false); setData([]);
        Promise.all(list.split(',').filter(Boolean).map(async (ind) => [ind, await api.market(ind, 90)] as [string, MarketData]))
            .then((d) => alive && setData(d.filter(([, m]) => m.market.points.length > 0)))
            .catch(() => { if (alive) setFailed(true); })
            .finally(() => { if (alive) setLoading(false); });
        return () => {
            alive = false;
        };
    }, [list, attempt]);

    if (!list) return <div className='u5-market-state' role='status'>Для этого события рыночные показатели не выбраны.</div>;
    if (loading) return <div className='u5-market-state' role='status'>Загружаем рыночные показатели…</div>;
    if (failed) return <div className='u5-market-state' role='alert'><h3>Не удалось загрузить показатели</h3><p>Попробуйте получить данные ещё раз.</p><Button view='secondary' size={40} onClick={() => setAttempt(value => value + 1)}>Повторить загрузку</Button></div>;
    if (!data.length) return <div className='u5-market-state' role='status'><h3>Рыночных данных пока нет</h3><p>По выбранным показателям нет значений за 90 дней.</p></div>;
    return (
        <section>
            <Typography.Title tag='h3' view='xsmall' font='styrene'>
                Рынок сейчас и прогноз банка
            </Typography.Title>
            <Gap size={12} />
            <div className='market-row'>
                {data.map(([ind, d]) => {
                    const [title, unit] = SERIES[ind] ?? [ind, ''];
                    const pts = d.market.points;
                    const last = pts[pts.length - 1];
                    const forecasts = d.forecasts.filter((f) => f.period === '2026' || f.period === '2027');
                    return (
                        <div className='market-card' key={ind}>
                            <Text view='primary-small' color='secondary' tag='div'>
                                {title}, Банк России за 90 дней
                            </Text>
                            <Text view='primary-large' weight='medium' tag='div'>
                                {fmtNum(last.value)} {unit}
                            </Text>
                            <Spark values={pts.map((p) => p.value)} label={title} />
                            {forecasts.map((f) => (
                                <Text view='primary-small' tag='div' key={f.ref} style={{ color: 'var(--claim-bank)' }}>
                                    Прогноз Альфа-Банка на конец {f.period}: {fmtNum(f.value)} {unit}
                                </Text>
                            ))}
                        </div>
                    );
                })}
            </div>
        </section>
    );
}

function Spark({ values, label }: { values: number[]; label: string }) {
    const w = 260;
    const h = 64;
    const min = Math.min(...values);
    const span = Math.max(...values) - min || 1;
    const d = values
        .map((v, i) => {
            const x = (i / Math.max(1, values.length - 1)) * w;
            const y = h - 4 - ((v - min) / span) * (h - 8);
            return `${i ? 'L' : 'M'}${x.toFixed(1)},${y.toFixed(1)}`;
        })
        .join('');
    return (
        <svg className='spark' viewBox={`0 0 ${w} ${h}`} preserveAspectRatio='none' role='img' aria-label={`${label}: динамика`}>
            <path d={d} fill='none' stroke='currentColor' strokeWidth={2} vectorEffect='non-scaling-stroke' />
        </svg>
    );
}
