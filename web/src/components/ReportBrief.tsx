import { useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { briefReportMetrics, paginateBrief, reportEffectText, type ReportBriefData, type ReportBriefItem, type ReportSourceLink } from '../report-brief';
import { reportDate } from '../report-utils';

export type ReportBriefInput = {
    company: string;
    role: string;
    from: string;
    to: string;
};

const effectTitles = { risk: 'Риск', opportunity: 'Возможность', impact: 'Возможное влияние' };
const densities = ['full', 'compact'] as const;
type Density = (typeof densities)[number];
type PrintLayout = { density: Density; pages: number[][] };

const textLimits = { full: 620, compact: 430 };
const shortLabel = (text: string, limit: number) => text.length > limit ? text.slice(0, limit).trimEnd() + '…' : text;

export function ReportBrief({ snapshot, brief }: { snapshot: ReportBriefInput; brief: ReportBriefData }) {
    const { entries, summary, selectedCount } = brief;
    const measure = useRef<HTMLDivElement>(null);
    const [layout, setLayout] = useState<PrintLayout>();

    useLayoutEffect(() => {
        const node = measure.current;
        if (!node) return;
        let active = true;
        const calculate = () => {
            if (!active) return;
            const pageHeight = node.querySelector('.report-brief-page-capacity')!.getBoundingClientRect().height;
            const drafts = densities.map(density => {
                const sheet = node.querySelector(`[data-density="${density}"]`)!;
                const height = (selector: string) => sheet.querySelector(selector)!.getBoundingClientRect().height;
                const rows = Array.from(sheet.querySelectorAll('.report-brief-event'), row => row.getBoundingClientRect().height);
                return { density, pages: paginateBrief(rows, pageHeight, height('.report-brief-heading'), height('.report-brief-running')) };
            });
            const [full, compact] = drafts;
            const selected = [full, compact].find(draft => draft.pages.length <= 10)
                ?? [full, compact].find(draft => draft.pages.length <= 12)
                ?? [full, compact].find(draft => draft.pages.length <= 14)
                ?? compact;
            setLayout({ density: selected.density, pages: selected.pages.slice(0, 14) });
        };
        calculate();
        void document.fonts.ready.then(calculate);
        return () => { active = false; };
    }, [brief]);

    const included = layout ? layout.pages.flatMap(indices => indices.map(index => entries[index])) : entries;
    const heading = <BriefHeading snapshot={snapshot} entries={included} selectedCount={selectedCount} summary={summary} />;
    const measurementHeading = <BriefHeading snapshot={snapshot} entries={entries} selectedCount={selectedCount} summary={summary} />;
    const running = <div className='report-brief-running'>Аналитика за период</div>;
    return <>
        <div className='report-brief report-brief-preview'>
            {heading}
            {included.map(entry => <BriefEvent key={entry.item.story_id} entry={entry} density={layout?.density ?? 'full'} />)}
        </div>
        {createPortal(<div id='analytics-report-print'>
            <div className='report-brief-measure' ref={measure} aria-hidden='true'>
                <div className='report-brief-page-capacity' />
                {densities.map(density => <div className='report-brief' data-density={density} key={density}>
                    {measurementHeading}
                    {running}
                    {entries.map(entry => <BriefEvent key={entry.item.story_id} entry={entry} density={density} />)}
                </div>)}
            </div>
            <div className='report-brief-pages'>
                {layout?.pages.map((indices, index) => <section className='report-brief report-brief-sheet' key={index}>
                    {index === 0 ? heading : running}
                    {indices.map(index => <BriefEvent key={entries[index].item.story_id} entry={entries[index]} density={layout.density} />)}
                </section>)}
            </div>
        </div>, document.body)}
    </>;
}

function BriefHeading({ snapshot, entries, selectedCount, summary }: {
    snapshot: ReportBriefInput; entries: ReportBriefItem[]; selectedCount: number; summary?: ReportBriefData['summary'];
}) {
    const metrics = briefReportMetrics(entries);
    return <header className='report-brief-heading'>
        <h2>Аналитика за период</h2>
        <p><strong>{shortLabel(snapshot.company, 210)}</strong>{snapshot.role && <> · {shortLabel(snapshot.role, 90)}</>}</p>
        <p>{reportDate(snapshot.from)} — {reportDate(snapshot.to)} · UTC</p>
        {entries.length > 0 && <p className='report-brief-meta'>В отчёте {entries.length} из {selectedCount} выбранных событий</p>}
        {metrics.length > 0 && <p><strong>Затронутые показатели</strong> · {metrics.join(', ')}</p>}
        {summary && <>
            <p><strong>Общий вывод по выбранным событиям</strong> · {summary.text}</p>
            <BriefLinks links={summary.links} />
        </>}
    </header>;
}

function BriefEvent({ entry, density }: { entry: ReportBriefItem; density: Density }) {
    const { item, facts, relevance, effects, check, condition, links } = entry;
    const date = /^\d{4}-\d{2}-\d{2}/.test(item.published_at) ? reportDate(item.published_at) : undefined;
    return <section className='report-brief-event'>
        <h3>{shortLabel(item.title, 220)}</h3>
        {date && <p className='report-brief-meta'>{date}</p>}
        {facts.length > 0 && <p><strong>Что изменилось</strong> · {(density === 'full' ? facts : facts.slice(0, 1)).join(' ')}</p>}
        {relevance && <p><strong>Почему важно для компании</strong> · {relevance}</p>}
        {effects.map(effect => {
            const { text, shortened } = reportEffectText(effect, textLimits[density]);
            return <p className='report-brief-effect' key={effect.text}>
                <strong>{effectTitles[effect.kind]}{effect.metric && <> · {effect.metric}</>}</strong>
                {text && <> — {text}</>}
                {shortened && <> · <a href={new URL(`#/assistant/${item.story_id}`, window.location.href).href}>Подробности в разборе</a></>}
            </p>;
        })}
        {condition && <p><strong>Что ещё неизвестно</strong> · {condition}</p>}
        {check && <p><strong>Что проверить</strong> · {check}</p>}
        <BriefLinks links={links} />
    </section>;
}

function BriefLinks({ links }: { links: ReportSourceLink[] }) {
    return links.length > 0 ? <p className='report-brief-sources'>
        {links.map(link => <a href={link.url} title={link.title} key={link.url}>{shortLabel(link.title, 56)}</a>)}
    </p> : null;
}
