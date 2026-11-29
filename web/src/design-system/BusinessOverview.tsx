import { useId, useState, type ReactNode } from 'react';
import './competitor-analytics.css';

const sections = [
    ['summary', 'Для компании'],
    ['market', 'Рынок'],
    ['payments', 'Контрагенты'],
    ['competitors', 'Конкуренты'],
] as const;
type Section = typeof sections[number][0];

export function BusinessOverview({panels, initial = 'summary'}: {
    panels: Record<Section, ReactNode>;
    initial?: Section;
}) {
    const [selected, setSelected] = useState<Section>(initial);
    const id = useId();
    return <>
        <div className="u5-section-tabs business-overview-tabs" role="tablist" aria-label="Обзор бизнеса">
            {sections.map(([key, title], index) => <button type="button" key={key} id={id + key}
                role="tab" aria-selected={selected === key} aria-controls={id + 'panel'}
                tabIndex={selected === key ? 0 : -1} onClick={() => setSelected(key)}
                onKeyDown={event => {
                    const last = sections.length - 1;
                    const positions: Record<string, number> = {
                        ArrowLeft: (index + last) % sections.length,
                        ArrowRight: (index + 1) % sections.length,
                        Home: 0, End: last,
                    };
                    const next = positions[event.key];
                    if (next === undefined) return;
                    event.preventDefault();
                    const target = sections[next][0];
                    setSelected(target);
                    document.getElementById(id + target)?.focus();
                }}>{title}</button>)}
        </div>
        <div className="home-overview-panel" id={id + 'panel'} role="tabpanel" aria-labelledby={id + selected} tabIndex={0}>
            {panels[selected]}
        </div>
    </>;
}
