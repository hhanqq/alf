import {useId, useLayoutEffect, useRef, useState} from 'react';
import {KeyFacts} from './KeyFacts';
import {overviewOutcomeFacts} from './overview-impact';
import type {signalEvidence} from './signal-evidence';

const PREVIEW_LINES = 7;

function ImpactPreview({value,condition,href}:{value:string;condition?:string;href:string}) {
    const preview = useRef<HTMLSpanElement>(null);
    const [overflow,setOverflow] = useState(false);

    useLayoutEffect(()=>{
        const element = preview.current;
        if(!element)return;
        const measure=()=>{
            if(!element.isConnected)return;
            const lineHeight = parseFloat(getComputedStyle(element).lineHeight);
            setOverflow(element.scrollHeight > PREVIEW_LINES * lineHeight + 1);
        };
        measure();
        const observer = new ResizeObserver(measure);
        observer.observe(element);
        void document.fonts.ready.then(measure);
        return ()=>observer.disconnect();
    },[value,condition]);

    return <>
        <span ref={preview} className="home-impact-effect" data-continued={overflow||undefined}>
            {value}{condition && <span className="home-impact-effect-condition">{condition}</span>}
        </span>
        {overflow && <a className="home-impact-full" href={href}>Весь вывод</a>}
    </>;
}

export function OverviewCompanyImpact({evidence, note, href}: {
    evidence: ReturnType<typeof signalEvidence>;
    note?: string;
    href: string;
}) {
    const heading = useId();
    const facts = overviewOutcomeFacts(evidence, true).map(({label, tone, value, note: condition}) => ({
        label, tone, value: <ImpactPreview value={value} condition={condition} href={href}/>,    }));
    const checks = [...new Set(evidence.review?.map(check => check.trim()).filter(Boolean))];
    const lastNote = note || (!checks.length ? evidence.condition : undefined)
        || (!checks.length && !facts.length && !evidence.conclusion ? 'Влияние пока не подтверждено.' : undefined);
    return <section className="home-priority-impact" aria-labelledby={heading}>
        <h3 id={heading}>Влияние на компанию</h3>
        {evidence.conclusion && <p className="home-priority-impact-note">{evidence.conclusion}</p>}
        {facts.length > 0 && <KeyFacts facts={facts} label="Влияние по оценке сервиса"/>}
        {evidence.condition && (checks.length > 0 || note) && <p className="home-priority-impact-note">{evidence.condition}</p>}
        {checks.length > 0 && <div className="home-priority-impact-note home-impact-checks">
            <h4>Что проверить</h4>
            <ul>{checks.map(check => <li key={check}>{check}</li>)}</ul>
        </div>}
        {lastNote && <p className="home-priority-impact-note">{lastNote}</p>}
    </section>;
}
