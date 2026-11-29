import {useRef} from 'react';
import type {ReportBriefData} from '../report-brief';
import {MetricBenchmark, MetricComparison} from './CompanyMetricFigures';
import {benchmarksForEvent, comparisonsForEvent, groupMetricImpacts, visibleBenchmarks} from '../report-metric-display';
import type {ReportSnapshot} from '../report-snapshot';
import {reportDate, reportDay, reportPeriodLabel} from '../report-utils';

export function ReportBrief({snapshot, brief}: {snapshot: ReportSnapshot; brief: ReportBriefData}) {
    const sourceList = useRef<HTMLDetailsElement>(null);
    function revealSource(number: number) {
        const list = sourceList.current;
        if (!list) return;
        list.open = true;
        const row = list.querySelector<HTMLElement>(`[data-source-number="${number}"]`);
        row?.focus({preventScroll: true});
        row?.scrollIntoView({block: 'center'});
    }

    function citations(numbers: number[]) {
        return <span className='report-citations'>{numbers.map(number =>
            <button type='button' key={number} aria-label={`Показать источник ${number}`} onClick={() => revealSource(number)}>{number}</button>
        )}</span>;
    }
    const groups = groupMetricImpacts(brief.metricImpacts);
    const benchmarks = visibleBenchmarks(brief.metricImpacts, snapshot);
    return <article className='report-analysis'>
        <header>
            <h2>Аналитический отчёт</h2>
            <p className='report-analysis-company'>{snapshot.company}</p>
            <p className='report-analysis-meta'>{reportPeriodLabel(snapshot)} · {snapshot.role}</p>
        </header>
        <section className='report-analysis-section report-metrics'>
            <h3>Влияние на показатели компании</h3>
            {groups.length === 0 && <p className='report-analysis-condition'>В выбранных материалах недостаточно данных, чтобы связать событие с конкретным показателем компании.</p>}
            {groups.map(([event, rows]) => <div className='report-metric-event' key={event}>
                <h4>{event}</h4>
                <div className='report-metric-grid'>{rows.map((row, index) => <div key={index} className='home-market-indicator report-metric-card'>
                    <p className='report-metric-status'>{row.status === 'conditional' ? 'Сценарий для проверки' : 'Возможное влияние'}</p>
                    <h5>{row.metric} <span>· {row.unit}</span></h5>
                    <p>{row.mechanism}{citations(row.sourceNumbers)}</p>
                    {row.condition && <p className='report-metric-condition'><strong>Что проверить</strong> {row.condition}</p>}
                </div>)}</div>
                {comparisonsForEvent(rows).map(comparison => <MetricComparison key={comparison.title} comparison={comparison}/>)}
                {benchmarksForEvent(event, brief.metricImpacts, benchmarks).map(series => <MetricBenchmark key={series.id} series={series}/>)}
            </div>)}
        </section>
        {brief.sections.map(section => <section className='report-analysis-section' key={section.title}>
            <h3>{section.title}</h3>
            {section.lines.map(line => <div className='report-analysis-line' key={JSON.stringify([line.text, line.conditions])}>
                {line.label && <span className='report-analysis-label'>{line.label}</span>}
                <p>{line.text}{citations(line.sourceNumbers)}</p>
                {line.conditions.map(condition => <p key={condition} className='report-analysis-condition'>{condition}</p>)}
            </div>)}
        </section>)}
        {brief.sources.length > 0 && <details className='report-evidence' ref={sourceList}>
            <summary>Источники · {brief.sources.length}</summary>
            <ol>{brief.sources.map((source, i) => <li key={i} data-source-number={i + 1} tabIndex={-1}>
                {source.url ? <a href={source.url} target='_blank' rel='noreferrer'>{source.title}</a> : <strong>{source.title}</strong>}
                {source.date && <span> · {reportDay(source.date) ? reportDate(source.date) : source.date}</span>}
                {source.detail && <p>{source.detail}</p>}
            </li>)}</ol>
        </details>}
    </article>;
}
