import { Button } from '@alfalab/core-components/button';
import { ChevronDownSIcon } from '@alfalab/icons-glyph/ChevronDownSIcon';
import { OutsideSIcon } from '@alfalab/icons-glyph/OutsideSIcon';
import { displaySourceName, getSourceBrand, SourceLogo, type SourceLogoProps } from './SourceLogo';
import './research-candidate-card.css';

const verdictLabels = {
    match: 'Совпадает с описанием',
    related: 'Связанный материал',
    unrelated: 'Другое событие',
} as const;

type ResearchCandidateProps = Pick<SourceLogoProps, 'source' | 'sourceId'> & {
    url: string;
    title: string;
    publishedAt?: { value: string; label: string };
    verdict?: keyof typeof verdictLabels;
    reason?: string;
    excerpt?: string;
    partial?: boolean;
    busy?: boolean;
    disabled?: boolean;
    actionLabel?: string;
    onChoose: () => void;
};

function getWebHref(url: string) {
    try {
        const parsed = new URL(url);
        if (parsed.protocol === 'https:' || parsed.protocol === 'http:') return parsed.href;
    } catch { /* Unknown links have no external action. */ }
    return undefined;
}

export function ResearchCandidateCard({
    source, sourceId, url, title, publishedAt, verdict, reason, excerpt, partial, busy, disabled,
    actionLabel = 'Разобрать публикацию', onChoose,
}: ResearchCandidateProps) {
    const publisher = { source, sourceId, url };
    const brand = getSourceBrand(publisher);
    const label = displaySourceName(publisher);
    const domainLabel = label.toLowerCase().replace(/^www\./, '');
    const publisherName = 'domains' in brand && brand.domains.includes(domainLabel) ? brand.name : label;
    const href = getWebHref(url);

    return <article className='assistant-research-candidate'>
        <header className='assistant-research-candidate-header'>
            <div className='assistant-research-source'>
                <span aria-hidden='true'><SourceLogo {...publisher} size={32}/></span>
                <div className='assistant-research-source-copy'>
                    <strong>{publisherName}</strong>
                    {publishedAt && <time dateTime={publishedAt.value}>{publishedAt.label}</time>}
                </div>
            </div>
            {verdict && <span className='assistant-research-verdict' data-verdict={verdict}>{verdictLabels[verdict]}</span>}
        </header>
        <div className='assistant-research-candidate-copy'>
            <h3>{title}</h3>
            {reason && <p>{reason}</p>}
            {partial && <p className='assistant-research-candidate-note'>Для разбора доступен фрагмент публикации.</p>}
            {excerpt && <details className='assistant-research-candidate-excerpt'>
                <summary><ChevronDownSIcon aria-hidden='true'/>Фрагмент источника</summary>
                <p>{excerpt}</p>
            </details>}
        </div>
        <footer className='assistant-research-candidate-actions'>
            <Button size={40} view='primary' loading={busy} disabled={disabled || verdict === 'unrelated' || (!!verdict && !href)} onClick={onChoose}>{actionLabel}</Button>
            {href && <Button size={40} view='secondary' href={href} target='_blank' rel='noopener noreferrer' rightAddons={<OutsideSIcon aria-hidden='true'/>}>Открыть источник</Button>}
        </footer>
    </article>;
}
