import type {ReportComparison} from '../report-brief';
import {benchmarkCaption, comparisonBars, reportBenchmarkLabels} from '../report-metric-display';
import {MarketChart, type Series} from './MarketIndicators';
import './company-metric-figures.css';

export function MetricComparison({comparison}: {comparison: ReportComparison}) {
    return <figure className='report-benchmark report-comparison'>
        <figcaption><strong>{comparison.title}</strong> · {comparison.unit}</figcaption>
        <ul className='report-comparison-values'>
            {comparisonBars(comparison).map(point => <li key={point.label}>
                <div><span>{point.label}</span><strong>{point.value}</strong></div>
                {comparison.values.length > 1 && <span className='report-comparison-track' aria-hidden='true'>
                    <span style={{width:point.share * 100 + '%'}}/>
                </span>}
            </li>)}
        </ul>
        {comparison.note && <p>{comparison.note}</p>}
        <p className='report-comparison-sources'>{comparison.sources.map(source =>
            <a key={source.url} href={source.url} target='_blank' rel='noreferrer'>{source.title}</a>
        )}</p>
    </figure>;
}

export function MetricBenchmark({series}: {series:Series}) {
    const title = reportBenchmarkLabels[series.id];
    return <figure className='report-benchmark'>
        <figcaption><strong>{title}</strong> · Рыночный ориентир</figcaption>
        {series.points.length > 1 && <MarketChart title={title} unit={series.id === 'key_rate' ? '%' : '₽'} points={series.points}/>}
        <p>{benchmarkCaption(series.points)} · <a href='https://www.cbr.ru/' target='_blank' rel='noreferrer'>Банк России</a></p>
    </figure>;
}
