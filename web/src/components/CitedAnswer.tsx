import {getResponseSourceDocuments, type ResponseSource} from './source-documents';
import {getAnswerSections, getAnswerSourceOrder, type CitedClaim} from './cited-answer-model';
import './cited-answer.css';
export {getAnswerSourceOrder};
export type {CitedClaim};

/** Format the saved answer and keep every numbered reference attached to its statement. */
export function CitedAnswer({text, claims = [], limitations, showHeadings = true, sources, panelId, onSource, sourceOrder}: {
    text: string;
    sourceOrder?: string[];
    claims?: CitedClaim[];
    limitations?: string[];
    showHeadings?: boolean;
    sources: Record<string, ResponseSource>;
    panelId: string;
    onSource: (ref: string) => void;
}) {
    const sections = getAnswerSections(text, claims, limitations);
    if (!sections.length) return <div className='assistant-cited-answer'><p className='assistant-answer-evidence-note'>Модель не вернула текст ответа. Попробуйте повторить вопрос.</p></div>;
    const documents = getResponseSourceDocuments(sources, sourceOrder ?? getAnswerSourceOrder(text, claims));
    const numbers = new Map(documents.flatMap((document, index) => document.refs.map(ref => [ref, index + 1] as const)));

    function renderReferences(refs: string[], index: number) {
        const shown = new Set<number>();
        const citations = refs.flatMap(ref => {
            const number = numbers.get(ref);
            if (number === undefined || shown.has(number)) return [];
            shown.add(number);
            return [<button type='button' className='assistant-inline-citation' key={ref}
                aria-label={`Источник ${number}: ${sources[ref].title}`} aria-controls={panelId} title={sources[ref].title}
                onClick={() => onSource(ref)}>[{number}]</button>];
        });
        const missing = refs.some(ref => !sources[ref]);
        return <span key={index}>
            {citations.length > 0 && <span className='assistant-answer-references'>{citations}</span>}
            {missing && <span className='assistant-answer-evidence-note'> (источник не приложен)</span>}
        </span>;
    }

    return <div className='assistant-cited-answer'>{sections.map(({heading, paragraphs}, index) =>
        <div className='assistant-answer-block' key={index}>
            {showHeadings && heading && <h3>{heading}</h3>}
            {paragraphs.map((segments, paragraph) => <p key={paragraph}>{segments.map((segment, i) => {
                if (!('text' in segment)) return renderReferences(segment.refs, i);
                let content = segment.text;
                if (i === 0) content = content.trimStart();
                if (i === segments.length - 1) content = content.trimEnd();
                return content;
            })}</p>)}
        </div>
    )}</div>;
}
