import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { displaySourceName, SourceLogo } from './SourceLogo';
import './response-sources.css';

export interface ResponseSource {
    ref: string;
    kind: 'news' | 'analytics' | 'forecast' | 'market' | 'counterparty' | 'feature';
    title: string;
    text?: string;
    url?: string;
    date?: string;
    page?: number;
    stale?: boolean;
}
const fmtDay = (value: string) => {
    const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value);
    return match ? new Date(+match[1], +match[2] - 1, +match[3]).toLocaleDateString('ru-RU', {day:'numeric',month:'long',year:'numeric'}) : value;
};
const isWebLink = (url?: string) => /^https?:\/\//.test(url ?? '');

export const sourcePanelId = (storyId: number, turnIndex: number) => `assistant-source-panel-${storyId}-${turnIndex}`;

/** One pill per document; keep every referenced excerpt inside its disclosure. */
export function ResponseSources({ sources, activeRef, onSelect, panelId }: {
    sources: Record<string, ResponseSource>;
    activeRef: string | null;
    onSelect: (ref: string | null) => void;
    panelId: string;
}) {
    const groups = new Map<string, { ref: string; source: ResponseSource; excerpts: ResponseSource[] }>();
    for (const [ref, source] of Object.entries(sources)) {
        const key = JSON.stringify([source.title.trim(), source.url ?? '', source.date ?? '']);
        const group = groups.get(key);
        if (group) group.excerpts.push(source);
        else groups.set(key, { ref, source, excerpts: [source] });
    }
    const documents = [...groups.values()];
    const selected = documents.find(group => group.ref === activeRef || group.excerpts.some(source => source === sources[activeRef ?? '']));

    return <section className='assistant-response-sources' aria-label='Источники ответа'>
        <h3>Источники ответа</h3>
        <div className='assistant-source-pills'>
            {documents.map(({ ref, source }, index) => <button
                type='button' className='assistant-source-pill' key={ref}
                id={`${panelId}-pill-${index}`} aria-label={source.title}
                title={source.title} aria-expanded={selected?.ref === ref}
                aria-controls={selected ? panelId : undefined} onClick={() => onSelect(selected?.ref === ref ? null : ref)}>
                <span className='assistant-source-number' aria-hidden='true'>{index + 1}</span>
                <span aria-hidden='true'><SourceLogo source={['analytics', 'forecast'].includes(source.kind) ? 'Альфа-Банк' : source.title} url={source.url} size={18}/></span>
                <span className='assistant-source-title'>{source.title}</span>
            </button>)}
        </div>
        {selected && <div className='assistant-source-preview' id={panelId} role='region'
            aria-labelledby={`${panelId}-pill-${documents.indexOf(selected)}`}>
            <header><h4>{selected.source.title}</h4><button type='button' aria-label='Закрыть источник' onClick={() => {
                document.getElementById(`${panelId}-pill-${documents.indexOf(selected)}`)?.focus();
                onSelect(null);
            }}><CrossMIcon aria-hidden='true'/></button></header>
            {selected.source.date ? <time dateTime={selected.source.date}>{fmtDay(selected.source.date)}</time> : <span className='assistant-source-note'>Дата не передана</span>}
            {selected.excerpts.map((source, index) => <div className='assistant-source-excerpt' key={index}>
                {source.page && <span>Страница {source.page}</span>}
                {source.text && <p>{source.kind === 'news' ? displaySourceName({source:source.text}) : source.text}</p>}
            </div>)}
            {!selected.excerpts.some(source => source.text?.trim()) && <p className='assistant-source-note'>Фрагмент не передан. Название и ссылка сами по себе не подтверждают вывод.</p>}
            {selected.excerpts.some(source => source.stale) && <p className='assistant-source-note'>Материал может быть устаревшим — проверьте дату и условия применимости.</p>}
            {isWebLink(selected.source.url) && <a href={selected.source.url} target='_blank' rel='noopener noreferrer'>Открыть источник ↗</a>}
        </div>}
    </section>;
}
