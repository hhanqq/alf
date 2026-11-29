import { useEffect, useState } from 'react';
import {sourceContentLabel} from "./source-content";
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { SourceLogo } from './SourceLogo';
import './response-sources.css';

import {getResponseSourceDocuments, type ResponseSource} from './source-documents';
export {getResponseSourceDocuments};
export type {ResponseSource, ResponseSourceDocument} from './source-documents';

const previewCount = 3;

const fmtDay = (value: string) => {
    const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
    return match ? new Date(+match[1], +match[2] - 1, +match[3]).toLocaleDateString('ru-RU', {day:'numeric',month:'long',year:'numeric'}) : value;
};
const isWebLink = (url?: string) => /^https?:\/\//.test(url ?? '');

export const sourcePanelId = (storyId: number, turnIndex: number) => `assistant-source-panel-${storyId}-${turnIndex}`;

/** One pill per document; keep every referenced excerpt inside its disclosure. */
export function ResponseSources({ sources, activeRef, onSelect, panelId, order }: {
    sources: Record<string, ResponseSource>;
    activeRef: string | null;
    onSelect: (ref: string | null) => void;
    panelId: string;
    order?: string[];
}) {
    const documents = getResponseSourceDocuments(sources, order);
    const selected = documents.find(group => group.refs.includes(activeRef ?? ''));
    const [expanded, setExpanded] = useState(false);
    const selectedInOverflow = selected !== undefined && documents.indexOf(selected) >= previewCount;
    // A citation in the answer can select a document beyond the initial three.
    useEffect(() => {
        if (selectedInOverflow) setExpanded(true);
    }, [selectedInOverflow]);
    const showAll = expanded || selectedInOverflow;
    const visibleDocuments = showAll ? documents : documents.slice(0, previewCount);

    if (!documents.length) return null;
    return <section className='assistant-response-sources' aria-label='Источники ответа'>
        <h3>Источники ответа</h3>
        <div className='assistant-source-pills' id={`${panelId}-list`}>
            {visibleDocuments.map(({ ref, source }, index) => <button
                type='button' className='assistant-source-pill' key={ref}
                id={`${panelId}-pill-${index}`} aria-label={source.title}
                title={source.title} aria-expanded={selected?.ref === ref}
                aria-controls={selected ? panelId : undefined} onClick={() => onSelect(selected?.ref === ref ? null : ref)}>
                <span className='assistant-source-number' aria-hidden='true'>{index + 1}</span>
                <span aria-hidden='true'><SourceLogo source={['analytics', 'forecast'].includes(source.kind) ? 'Альфа-Банк' : source.title} url={source.url} size={18}/></span>
                <span className='assistant-source-title'>{source.title}</span>
            </button>)}
            {documents.length > previewCount && <button type='button' className='assistant-source-more'
                aria-controls={`${panelId}-list`} aria-expanded={showAll}
                onClick={() => {
                    if (showAll && selectedInOverflow) onSelect(null);
                    setExpanded(!showAll);
                }}>
                {showAll ? 'Свернуть' : `Ещё ${documents.length - previewCount}`}
            </button>}
        </div>
        {selected && <div className='assistant-source-preview' id={panelId} role='region' tabIndex={-1}
            aria-labelledby={`${panelId}-pill-${documents.indexOf(selected)}`}>
            <header><h4>{selected.source.title}</h4><button type='button' aria-label='Закрыть источник' onClick={() => {
                document.getElementById(`${panelId}-pill-${documents.indexOf(selected)}`)?.focus();
                onSelect(null);
            }}><CrossMIcon aria-hidden='true'/></button></header>
            {selected.source.date?.trim() && <time dateTime={selected.source.date}>{fmtDay(selected.source.date)}</time>}
            {selected.excerpts.map((source, index) => <div className='assistant-source-excerpt' key={index}>
                {source.page && <span>Страница {source.page}</span>}
                {source.text?.trim() && sourceContentLabel(source) && <span data-content-scope={source.content_scope}>{sourceContentLabel(source)}</span>}
                {source.text?.trim() && <p className={source.kind === 'news' ? 'assistant-source-article' : undefined} tabIndex={source.kind === 'news' ? 0 : undefined}>{source.text}</p>}
            </div>)}
            {selected.excerpts.some(source => source.stale) && <p className='assistant-source-note'>Материал может быть устаревшим — проверьте дату и условия применимости.</p>}
            {isWebLink(selected.source.url) && <a href={selected.source.url} target='_blank' rel='noopener noreferrer'>Открыть источник ↗</a>}
        </div>}
    </section>;
}
