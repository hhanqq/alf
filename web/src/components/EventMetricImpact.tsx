import {useEffect, useId, useState} from 'react';
import {api} from '../api';
import type {ReportMetricCandidate} from '../report-brief';
import {comparisonsForEvent, periodPoints} from '../report-metric-display';
import {reportDay} from '../report-utils';
import {ClarifiableText, type ClarifyGap} from './ClarifiableText';
import type {CiteFn} from './Claims';
import {MetricBenchmark, MetricComparison} from './CompanyMetricFigures';
import type {Indicator, Series} from './MarketIndicators';
import './event-metric-impact.css';

export function EventMetricImpact({rows, publishedAt, cite, onCite, onClarify}: {
    rows: ReportMetricCandidate[];
    publishedAt: string;
    cite: CiteFn;
    onCite: (n: number) => void;
    onClarify?: ClarifyGap;
}) {
    const id = useId();
    const indicators = [...new Set(rows.flatMap(row => row.benchmark ? [row.benchmark] : []))];
    return <section className='event-metric-impact' aria-labelledby={id}>
        <h3 id={id}>Влияние на показатели компании</h3>
        <ul className='event-metric-rows'>{rows.map(row => {
            const references = [...new Set(row.evidence.map(source => cite(source.ref)).filter(n => n !== null))];
            return <li key={JSON.stringify([row.metric, row.mechanism, row.condition])}>
                <h4>{row.metric} <span>· {row.unit}</span></h4>
                <p><ClarifiableText text={row.mechanism} onClarify={onClarify}/>{references.map(n => <button className='cite' type='button' key={n}
                    aria-label={`Источник ${n}`} onClick={() => onCite(n)}>{n}</button>)}</p>
                {row.condition && <p className='event-metric-condition'><strong>Что проверить.</strong> <ClarifiableText text={row.condition} onClarify={onClarify} allowCheck/></p>}
            </li>;
        })}</ul>
        {comparisonsForEvent(rows).map(comparison => <MetricComparison key={comparison.title} comparison={comparison}/>)}
        {indicators.map(indicator => <EventBenchmark key={indicator + publishedAt} indicator={indicator} publishedAt={publishedAt}/>)}
    </section>;
}

function EventBenchmark({indicator, publishedAt}: {indicator: Indicator; publishedAt:string}) {
    const [series, setSeries] = useState<Series>();
    useEffect(() => {
        const end = reportDay(publishedAt);
        if (!end) return;
        const start = new Date(Date.parse(end) - 29 * 86400000).toISOString().slice(0, 10);
        const controller = new AbortController();
        void api.market(indicator, 365, controller.signal).then(({market}) => {
            if (controller.signal.aborted || market.indicator !== indicator) return;
            const points = periodPoints(market.points, start, end);
            if (points.length) setSeries({id:indicator, points});
        }).catch(() => { /* The qualitative impact stays available when the chart has no data. */ });
        return () => controller.abort();
    }, [indicator, publishedAt]);

    return series ? <MetricBenchmark series={series}/> : null;
}
