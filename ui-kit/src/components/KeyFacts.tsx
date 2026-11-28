import type { ReactNode } from 'react';
import './key-facts.css';

export type KeyFact = { label: string; value: ReactNode; note?: ReactNode; emphasis?: boolean; tone?: 'risk' | 'opportunity' };

/** An editorial summary, not automatic truncation. Qualifications stay beside the fact. */
export function KeyFacts({ facts, label = 'Главное' }: { facts: KeyFact[]; label?: string }) {
    return <dl className='u5-key-facts' aria-label={label}>
        {facts.map(fact => <div key={fact.label} data-tone={fact.tone} className={fact.emphasis ? 'u5-key-fact is-emphasized' : 'u5-key-fact'}>
            <dt>{fact.label}</dt><dd>{fact.value}</dd>{fact.note && <dd className='u5-key-fact-note'>{fact.note}</dd>}
        </div>)}
    </dl>;
}
