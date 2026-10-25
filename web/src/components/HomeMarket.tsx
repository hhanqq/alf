import { useEffect, useState, useId } from 'react';
import { Button } from '@alfalab/core-components/button';
import { api, type MarketPoint } from '../api';
import './home-market.css';

import {MarketIndicators,MarketDataNote,type Indicator,type Series} from './MarketIndicators';
const MARKET_SERIES: Indicator[] = ['key_rate', 'usd_rub', 'eur_rub', 'cny_rub'];
/** Public market benchmarks. Currency exposure of the selected company is not inferred here. */
export function HomeMarket({refreshKey=0}:{refreshKey?:number}) {
    const titleId=useId();
    const [data, setData] = useState<Series[]>([]);
    const [loading, setLoading] = useState(true);
    const [attempt, setAttempt] = useState(0);
    useEffect(() => {
        let current = true;
        setLoading(true); setData([]);
        const selected = MARKET_SERIES;
        void Promise.allSettled(selected.map(id => api.market(id, 90))).then(results => {
            if (!current) return;
            setData(results.map((result, index) => ({
                id: selected[index],
                failed: result.status === 'rejected',
                points: result.status === 'fulfilled' ? cleanPoints(result.value.market.points) : [],
            })));
            setLoading(false);
        });
        return () => { current = false; };
    }, [attempt, refreshKey]);
    const incomplete = data.some(series => series.failed || !series.points.length);
    return <section className='home-market u5-card' aria-labelledby={titleId}>
        <header className='home-market-heading'><h2 id={titleId}>Показатели для бизнеса</h2></header>
        {loading ? <div className='home-market-loading' role='status'>Загружаем показатели…</div> : <MarketIndicators data={data}/>}
        {!loading && incomplete && <div className='home-market-retry'><span>{data.every(series => series.failed) ? 'Не удалось получить данные.' : data.every(series => !series.points.length) ? 'Нет данных за период.' : 'Часть данных недоступна.'}</span><Button size={32} view='text' onClick={() => setAttempt(value => value + 1)}>Повторить</Button></div>}
        <MarketDataNote data={loading?[]:data}/>
    </section>;
}

function cleanPoints(points: MarketPoint[]) {
    const byDay = new Map<string, MarketPoint>();
    for (const point of points) {
        if (Number.isFinite(point.value) && Number.isFinite(Date.parse(point.date))) byDay.set(point.date.slice(0, 10), point);
    }
    return [...byDay.values()].sort((a, b) => Date.parse(a.date) - Date.parse(b.date));
}
