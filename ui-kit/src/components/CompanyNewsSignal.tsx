import { useId, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { ArrowRightMIcon } from '@alfalab/icons-glyph/ArrowRightMIcon';
import './company-news-signal.css';

export type SignalLayout = 'signal' | 'brief';
export type SignalContent = {
    title: string;
    question?: string;
    source: ReactNode;
    summary?: string;
    reason?: string;
    impact?: string;
    condition?: string;
    review?: string;
};

export function CompanyNewsSignal({ layout, content, href, onOpen, action = 'Открыть разбор' }: {
    layout: SignalLayout;
    content: SignalContent;
    href?: string;
    onOpen?: () => void;
    action?: string;
}) {
    const heading = useId();
    const brief = layout === 'brief';
    const { title, question, source, summary, reason, impact, condition, review } = content;
    return <article className="company-signal" data-layout={layout} aria-labelledby={heading}>
        <div className="company-signal-lead">
            <div className="company-signal-source">{source}</div>
            <h2 id={heading}>{brief && question ? question : title}</h2>
            {brief && question && <p className="company-signal-event">{title}</p>}
            {summary && <p>{summary}</p>}
            {reason && <p className="company-signal-reason"><b>Почему в подборке</b>{reason}</p>}
            <Button view="primary" size={40} href={href} onClick={onOpen}>{action}</Button>
        </div>
        <div className="company-signal-facts">
            <div className="company-signal-impact">
                <h3>Возможное влияние</h3>
                <strong>{impact || 'Влияние пока не подтверждено'}</strong>
                {condition && <p>{condition}</p>}
            </div>
            {review && brief && <div className="company-signal-check"><h3>Что проверить</h3><p>{review}</p></div>}
        </div>
    </article>;
}

type BankNewsTileProps = {
    clarifyHref?: string;
    title: string;
    sectionLabel?: string;
    source?: ReactNode;
    context?: string;
    action: string;
    href: string;
};

export function BankNewsTile({ title, sectionLabel, source, context, action, href, clarifyHref }: BankNewsTileProps) {
    const id = useId();
    return <article className="bank-story" aria-labelledby={id + '-title'}>
        {sectionLabel && <strong className="mobile-bank-news-label">{sectionLabel}</strong>}
        {source && <span className="bank-story-source">{source}</span>}
        <h2 id={id + '-title'}>{title}</h2>
        {context && <p>{context}</p>}
        <div className="bank-story-links">
            <a className="bank-story-action" href={href} aria-labelledby={id + '-title ' + id + '-action'}>
                <span id={id + '-action'}>{action}</span><span className="bank-story-arrow" aria-hidden="true"><ArrowRightMIcon /></span>
            </a>
            {clarifyHref && <a className="bank-story-clarify" href={clarifyHref}>Уточнить</a>}
        </div>
    </article>;
}
