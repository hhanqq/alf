import {assistantHref} from '../news-navigation';
import {useId, type ReactNode} from 'react';
import {ButtonMobile} from '@alfalab/core-components/button/mobile';
import {BookOpenCheckMIcon} from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import {ChevronDownMIcon} from '@alfalab/icons-glyph/ChevronDownMIcon';
import {ChevronRightMIcon} from '@alfalab/icons-glyph/ChevronRightMIcon';
import {FactoryMIcon} from '@alfalab/icons-glyph/FactoryMIcon';
import {ScalesMIcon} from '@alfalab/icons-glyph/ScalesMIcon';
import {BarChartMIcon} from '@alfalab/icons-glyph/BarChartMIcon';
import {DocumentLineMIcon} from '@alfalab/icons-glyph/DocumentLineMIcon';
import {WorldBanknoteMIcon} from '@alfalab/icons-glyph/WorldBanknoteMIcon';
import {BriefcaseLineMIcon} from '@alfalab/icons-glyph/BriefcaseLineMIcon';
import {UsersGroupMIcon} from '@alfalab/icons-glyph/UsersGroupMIcon';
import type {FeedItem, Source} from '../api';
import {EVENT_TYPES, fmtDateTime} from '../format';
import {overviewImpactCopy} from './overview-impact';
import {NewsSelectionReason} from './NewsSelectionReason';
import {displaySourceName, SourceLogo} from './SourceLogo';
import type {signalEvidence} from './signal-evidence';

type LeadProps = {
    item: FeedItem;
    briefingTitle: string;
    periodAction: ReactNode;
    evidence: ReturnType<typeof signalEvidence>;
    sources?: Record<string, Source>;
    saved: boolean;
    onSave: () => void;
};

function publicationLinks(item: FeedItem, sources?: Record<string, Source>) {
    const publications = new Map<string, string>();
    if (/^https?:\/\//i.test(item.url)) publications.set(item.url, item.title);
    for (const source of item.company_signal?.publications ?? []) {
        if (/^https?:\/\//i.test(source.url)) publications.set(source.url, source.title);
    }
    for (const source of Object.values(sources ?? {})) {
        if (source.kind === 'news' && source.url && /^https?:\/\//i.test(source.url) && !publications.has(source.url)) {
            publications.set(source.url, source.title);
        }
    }
    return [...publications.entries()];
}

export function MobileNewsLead({item, evidence, briefingTitle, periodAction, sources, saved, onSave}: LeadProps) {
    const heading = useId();
    const publisher = displaySourceName({source: item.source, sourceId: item.source_id, url: item.url});
    const publications = publicationLinks(item, sources);
    const effect = evidence.risk ?? evidence.opportunity;
    const wording = effect && overviewImpactCopy(evidence.risk ? 'risk' : 'opportunity', effect);
    const effectLabel = evidence.risk ? 'Возможный риск · оценка сервиса' : 'Возможность · оценка сервиса';
    const condition = evidence.condition;
    return <article className="mobile-news-lead mk-panel" data-accent="lavender" aria-labelledby={heading}>
        <div className="mk-panel-body">
            <div className="mobile-lead-label"><strong aria-live="polite" aria-atomic="true">{briefingTitle}</strong><NewsSelectionReason reason={evidence.reason} quotes={evidence.quotes}/></div>
            <h2 id={heading}>{item.title}</h2>
            <div className="mobile-lead-byline">
                <SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={22}/>
                <span>{publisher}</span><time dateTime={item.published_at}>{fmtDateTime(item.published_at)}</time>
            </div>
            <section className="mobile-lead-effect" aria-label="Влияние на компанию">
                <h3>{effect ? effectLabel : 'Влияние на компанию · оценка сервиса'}</h3>
                {evidence.conclusion && <p>{evidence.conclusion}</p>}
                {wording && <p>{wording.value}{wording.note && <> {wording.note}</>}</p>}
                {evidence.risk && evidence.opportunity && <p>Возможность: {evidence.opportunity}</p>}
                {condition && <p className="mobile-lead-condition">{condition}</p>}
                {evidence.review && <p className="mobile-lead-condition"><strong>Что проверить. </strong>{evidence.review}</p>}
            </section>
            <div className="mobile-lead-actions mk-actions">
                {periodAction}
                <ButtonMobile className="mk-button mk-button--primary" labelClassName="mk-button-label" view="primary" size={48} href={'#/assistant/' + item.story_id}>
                    {item.insight_id ? 'Разбор события' : 'Открыть событие'}
                </ButtonMobile>
                <ButtonMobile className="mk-button mk-button--secondary" view="secondary" size={48}
                    href={assistantHref(item.story_id, undefined, 'chat')}>Уточнить</ButtonMobile>
                <ButtonMobile className="mk-button mk-button--secondary" labelClassName="mk-button-label" view="secondary" size={48}
                    onClick={onSave} aria-pressed={saved}
                    leftAddons={<BookOpenCheckMIcon aria-hidden="true"/>}>{saved ? 'Сохранено' : 'Сохранить'}</ButtonMobile>
            </div>
        </div>
        {publications.length > 0 && <details className="mobile-lead-sources">
            <summary>Источники · {publications.length}<ChevronDownMIcon aria-hidden="true"/></summary>
            <ul>{publications.map(([url, title]) => <li key={url}>
                <a href={url} target="_blank" rel="noreferrer">{title}<ChevronRightMIcon aria-hidden="true"/></a>
            </li>)}</ul>
        </details>}
    </article>;
}

const topicArt: Record<string, ReactNode> = {
    monetary_policy: <img src="/assets/ui5/market-rate-object.webp" alt="" width="82" height="60" />,
    regulation: <ScalesMIcon />, tariffs: <ScalesMIcon />, tax: <DocumentLineMIcon />,
    prices: <BarChartMIcon />, commodity_prices: <BarChartMIcon />, markets: <BarChartMIcon />, demand: <BarChartMIcon />,
    trade: <WorldBanknoteMIcon />, fx: <WorldBanknoteMIcon />, budget: <WorldBanknoteMIcon />,
    industry: <FactoryMIcon />, corporate: <BriefcaseLineMIcon />, labor: <UsersGroupMIcon />,
};

export function MobileNewsTopics({feed}: {feed: FeedItem[]}) {
    const topics = new Map<string, number>();
    for (const item of new Map(feed.map(entry => [entry.story_id, entry])).values()) {
        if (Object.hasOwn(EVENT_TYPES, item.event_type)) topics.set(item.event_type, (topics.get(item.event_type) ?? 0) + 1);
    }
    const top = [...topics.entries()].sort((a, b) => b[1] - a[1]).slice(0, 4);
    if (!top.length) return null;
    const tones = ['sky', 'mint', 'lavender', 'ink'];
    return <section className="mobile-news-topics">
        <header><h2>Темы подборки</h2><a href="#/news">Все события<ChevronRightMIcon aria-hidden="true"/></a></header>
        <ul className="mk-topics">{top.map(([topic, count], index) => <li key={topic}>
            <a className="mk-topic mobile-topic-tile" data-tone={tones[index]} href={'#/news?topic=' + encodeURIComponent(topic)}>
                <strong>{EVENT_TYPES[topic]}</strong><span className="mk-topic-caption">Событий · {count}</span>
                <span className="mk-topic-art" aria-hidden="true">{topicArt[topic] ?? <DocumentLineMIcon />}</span>
            </a>
        </li>)}</ul>
    </section>;
}
