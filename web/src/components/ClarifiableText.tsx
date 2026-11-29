import {Fragment, type ReactNode} from 'react';
import {clarificationGaps, type ClarificationGap} from './clarification-gaps';
import './insight-clarifications.css';

export type ClarifyGap = (gap: ClarificationGap, trigger: HTMLButtonElement) => void;

export function ClarifiableText({text, onClarify, allowCheck = false}: {text: string; onClarify?: ClarifyGap; allowCheck?: boolean}) {
    if (!onClarify) return text;
    const links = clarificationGaps(text, allowCheck);
    if (!links.length) return text;
    const parts: ReactNode[] = [];
    let from = 0;
    for (const {end, gap} of links) {
        parts.push(<Fragment key={gap.subject}>{text.slice(from, end)}{' '}
            <button type='button' className='inline-fact-clarify' aria-label={`Указать ${gap.label}`}
                onClick={event => onClarify(gap, event.currentTarget)}>Указать</button>
        </Fragment>);
        from = end;
    }
    return <>{parts}{text.slice(from)}</>;
}
