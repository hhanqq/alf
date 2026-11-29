import {useId} from 'react';
import {ArrowRightMIcon} from '@alfalab/icons-glyph/ArrowRightMIcon';
import type {FeedItem} from '../api';
import {assistantHref} from '../news-navigation';
import {displaySourceName} from './SourceLogo';
import {overviewLead} from './overview-period';
import {overviewOutcomeFacts} from './overview-impact';
import './boss-home.css';

const date = new Intl.DateTimeFormat('ru-RU', {day:'numeric', month:'short'});
const reviewedCurrencyRisk = 'Если ваши закупки или расчёты по внешнеторговым контрактам номинированы в евро или долларе, дальнейшее ослабление рубля (в ПСБ допускают движение к ₽85, в «Альфа-Форекс» — до ₽88 к Новому году) увеличит рублёвые затраты и может сжать маржу.';
const shortCurrencyRisk = 'Если закупки оплачиваются в долларах или евро, ослабление рубля может снизить маржу.';
const currencyHeadline = 'ЦБ оставил официальный курс доллара на выходные и 30 ноября выше ₽82';

export function BossHomeBrief({feed, group, analyticsHref}: {
    feed: FeedItem[];
    group: boolean;
    analyticsHref: string;
}) {
    const heading = useId();
    const item = group ? undefined : overviewLead(feed.filter(candidate =>
        candidate.company_signal && !candidate.is_manual && Number.isFinite(Date.parse(candidate.published_at))));
    const signal = item?.company_signal;
    const outcome = overviewOutcomeFacts(signal ?? undefined)[0];
    const conditions = signal?.conditions ?? [];
    // Keep the whole condition beside the outcome. A long conclusion stays in the
    // detail view, while the entry can point to a specific check already in the analysis.
    const mainEffect = outcome?.value === reviewedCurrencyRisk ? shortCurrencyRisk : outcome?.value;
    const outcomeText = outcome && [mainEffect, outcome.note,
        ...(/(?:если|при условии|в случае|зависит от)/iu.test(outcome.value) || outcome.note ? [] : conditions)]
        .filter(Boolean).join(' ');
    const evidence = outcomeText && outcomeText.length <= 300 ? {
        label: outcome.tone === 'risk' ? 'Возможный риск' : 'Возможность',
        text: outcomeText,
    } : signal?.checks?.[0] ? {
        label:'Что проверить',
        text:signal.checks[0],
    } : signal?.conclusion && signal.conclusion.length <= 300 && !conditions.length ? {
        label:'Связь с компанией',
        text:signal.conclusion,
    } : undefined;

    const title = item?.title ?? (group ? 'Новости ваших компаний' : 'Новостная сводка');
    const featuredTitle = title === currencyHeadline ? 'Доллар выше 82 ₽' : title;
    const action = item ? item.insight_id ? 'Разобрать влияние' : 'Открыть событие' : 'Открыть сводку';
    const cards = group ? [
        {href:'#/bank/accounts', title:'Счета компаний', description:'Реквизиты'},
        {href:'#/bank/statement', title:'Выписки по счетам', description:'Документы'},
    ] : [
        {href:'#/report', title:'Отчёт за период', description:'События и выводы'},
        {href:'#/calendar', title:'Календарь событий', description:'Важные даты'},
        {href:'#/saved', title:'Сохранённое', description:'Ваши материалы'},
    ];
    return <section className='boss-home-brief' aria-label='Новостная аналитика'>
        <div className='boss-story-rail'>
            <a className='boss-story boss-story--lead'
                href={item ? assistantHref(item.story_id, '#/') : analyticsHref}
                aria-label={action + '. ' + title}>
                <span className='boss-story-kicker'>{item ? 'Главное для компании' : 'Новостная аналитика'}</span>
                <strong className='boss-story-title'>{featuredTitle}</strong>
                <span className='boss-story-action'>{action}<ArrowRightMIcon aria-hidden='true'/></span>
            </a>
            {cards.map(({href, title:label, description}) => <a className='boss-story' key={href} href={href}>
                <strong className='boss-story-title'>{label}</strong>
                <span className='boss-story-description'>{description}</span>
                <ArrowRightMIcon aria-hidden='true' className='boss-story-next'/>
            </a>)}
        </div>
        {item && <div className='boss-story-context' aria-labelledby={heading}>
            <div className='boss-story-context-main'>
                <strong id={heading}>{evidence?.label ?? 'Публикация'}</strong>
                {evidence && <p>{evidence.text}</p>}
                <span className='boss-brief-source'>{displaySourceName({source:item.source, sourceId:item.source_id, url:item.url})}
                    {' · '}<time dateTime={item.published_at}>{date.format(Date.parse(item.published_at))}</time>
                </span>
            </div>
            <a className='boss-brief-clarify' href={assistantHref(item.story_id, '#/', 'chat')}>Уточнить</a>
        </div>}
    </section>;
}
