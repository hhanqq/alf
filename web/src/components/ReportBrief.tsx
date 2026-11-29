import {useRef} from 'react';
import type {ReportBriefData} from '../report-brief';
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

    return <article className='report-analysis'>
        <header>
            <h2>Аналитический отчёт</h2>
            <p className='report-analysis-company'>{snapshot.company}</p>
            <p className='report-analysis-meta'>{reportPeriodLabel(snapshot)} · {snapshot.role}</p>
        </header>
        {brief.sections.map(section => <section className='report-analysis-section' key={section.title}>
            <h3>{section.title}</h3>
            {section.lines.map(line => <div className='report-analysis-line' key={line.text}>
                {line.label && <span className='report-analysis-label'>{line.label}</span>}
                <p>{line.text}{line.sourceNumbers.length > 0 && <span className='report-citations'>{line.sourceNumbers.map(number =>
                    <button type='button' key={number} aria-label={`Показать источник ${number}`} onClick={() => revealSource(number)}>{number}</button>
                )}</span>}</p>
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
