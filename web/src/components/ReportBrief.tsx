import {useState} from 'react';
import {createPortal} from 'react-dom';
import {Button} from '@alfalab/core-components/button';
import {AnalysisOffer,confirmedInsightOffer} from './promo/AnalysisOffer';
import type {Claim, Source} from '../api';
import type {PeriodClaim, ReportBriefData, ReportBriefItem} from '../report-brief';
import type {ReportSnapshot} from '../report-snapshot';
import {reportDate,reportWebUrl} from '../report-utils';

function ClaimLine({claim, sources}: {claim: PeriodClaim; sources: Record<string,Source>}) {
    return <p><strong>{claim.label}</strong> · {claim.text}
        {claim.refs.length>0 && <small className="period-claim-sources">{claim.refs.map(ref=>{
            const source=sources[ref];
            if (!source) return null;
            const url=reportWebUrl(source.url);
            const title=[source.title,source.date].filter(Boolean).join(' · ');
            return url ? <a key={ref} href={url} target="_blank" rel="noreferrer">{title}</a>
                : <span key={ref}>{title}{source.kind==='feature' && source.text ? ' · '+source.text : ''}</span>;
        })}</small>}
    </p>;
}

function PeriodEvent({entry,full,offer}: {entry: ReportBriefItem; full: boolean; offer?: Claim}) {
    const {item,conclusions,conditions,checks,details,sources,links,status}=entry;
    return <section className="report-brief-event" data-story-id={item.story_id}>
        <h3>{item.title}</h3>
        <p className="report-brief-meta">{reportDate(item.published_at)} · {item.source}</p>
        {conclusions.map((claim,i)=><ClaimLine key={i} claim={claim} sources={sources}/>)}
        {conditions.map((text,i)=><p key={i}><strong>Условия</strong> · {text}</p>)}
        {checks.map((text,i)=><p key={i}><strong>Что проверить</strong> · {text}</p>)}
        {status && <p className="report-brief-meta">{status}</p>}
        {full && details.filter(claim=>!conclusions.some(c=>c.text===claim.text) && !checks.includes(claim.text)).map((claim,i)=><ClaimLine key={i} claim={claim} sources={sources}/>)}
        {full && offer && <AnalysisOffer claim={offer} compact/>}
        {links.length>0 && <p className="report-brief-sources">{links.map(link=><a key={link.url} href={link.url} target="_blank" rel="noreferrer">{link.title}</a>)}</p>}
    </section>;
}

export function ReportBrief({snapshot,brief,printable}: {snapshot: ReportSnapshot; brief: ReportBriefData; printable: boolean}) {
    const [full,setFull]=useState(false);
    const period=snapshot.window
        ? reportDate(new Date(snapshot.window.startAt+1).toISOString(),true)+' — '+reportDate(new Date(snapshot.window.endAt).toISOString(),true)
        : reportDate(snapshot.from)+' — '+reportDate(snapshot.to)+' · UTC';
    const lead=brief.entries.find(entry=>entry.conclusions.length || entry.checks.length);
    const metrics = [...new Set(brief.entries.flatMap(entry=>entry.metrics))];
    const heading=<header className="report-brief-heading">
        <h2>Сводка за период</h2>
        <p>{snapshot.company} · {snapshot.role}</p><p>{period} · Событий: {brief.entries.length}</p>
        {metrics.length>0 && <p><strong>Затронутые показатели</strong> · {metrics.join(', ')}</p>}
        {brief.summary.length ? brief.summary.map((claim,i)=><ClaimLine key={i} claim={claim} sources={brief.summarySources}/>)
            : lead ? <><p><strong>Главное</strong> · {lead.conclusions[0]?.text ?? lead.checks[0]}</p>
                {lead.conditions.length>0 && <p>{lead.conditions.join(' ')}</p>}
                {lead.links.length>0 && <p className="report-brief-sources">{lead.links.map(link=><a key={link.url} href={link.url}>{link.title}</a>)}</p>}</>
            : <p>По выбранным событиям влияние на компанию пока не подтверждено.</p>}
        {brief.summaryConditions.map((note,i)=><p key={i}><strong>Ограничение</strong> · {note}</p>)}
    </header>;
    function event(entry: ReportBriefItem, expanded: boolean) {
        const view=snapshot.insights[entry.item.story_id];
        const claim=expanded && view && confirmedInsightOffer(view,entry.item.assessment);
        const linked=claim && [...entry.conclusions,...entry.details].some(line=>line.text===claim.text);
        return <PeriodEvent key={entry.item.story_id} entry={entry} full={expanded} offer={claim && (linked || entry.checks.includes(claim.text)) ? claim : undefined}/>;
    }
    return <>
        <section className="report-brief report-brief-preview">
            {heading}
            <div className="period-report-views" role="group" aria-label="Глубина разбора">
                <Button size={32} view={full?'secondary':'primary'} aria-pressed={!full} onClick={()=>setFull(false)}>Кратко</Button>
                <Button size={32} view={full?'primary':'secondary'} aria-pressed={full} onClick={()=>setFull(true)}>Полный разбор</Button>
            </div>
            {brief.entries.map(entry=>event(entry,full))}
        </section>
        {printable && createPortal(<div id="analytics-report-print"><article className="report-brief report-brief-pages">
            {heading}
            {brief.entries.map(entry=>event(entry,true))}
        </article></div>,document.body)}
    </>;
}
