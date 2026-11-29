import {assistantHref} from '../news-navigation';
import { useSession } from '../App';
import {useMobileLayout} from '../use-mobile-layout';
import { fmtDateTime } from '../format';
import { BankNewsTile, CompanyNewsSignal, type SignalLayout } from './CompanyNewsSignal';
import { displaySourceName, SourceLogo } from './SourceLogo';
import { signalEvidence } from './signal-evidence';
import { rateSignalExample as example } from './company-signal-example';

export function BankNewsSignal({ group, analyticsHref }: { group: boolean; analyticsHref: string }) {
    const { feed } = useSession();
    const mobile = useMobileLayout();
    const item = group ? undefined : feed[0];
    if (!item) return <BankNewsTile href={analyticsHref} sectionLabel={mobile ? 'Новостная аналитика' : undefined}
        title={group ? 'Новости ваших компаний' : 'В подборке пока нет событий'}
        action={group ? 'Открыть общую подборку' : 'Перейти к аналитике'} />;

    const evidence = signalEvidence(item);
    const publisher = displaySourceName({ source: item.source, sourceId: item.source_id, url: item.url });
    const context = evidence.unconfirmed
        ? evidence.condition ?? 'Связь с компанией пока не подтверждена.'
        : evidence.reason ?? evidence.condition;
    const effect = evidence.risk || evidence.opportunity;
    const mobileContext = effect ? [effect, evidence.condition].filter(Boolean).join(' ') : context;
    return <BankNewsTile key={item.story_id} sectionLabel={mobile ? 'Новостная аналитика' : undefined} title={item.title} context={mobile ? mobileContext : context}
        href={assistantHref(item.story_id)} clarifyHref={assistantHref(item.story_id,'#/','chat')}
        action={item.insight_id ? 'Открыть разбор' : 'Открыть событие'}
        source={<>
            <SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={22} />
            <span>{publisher}</span>
            <time dateTime={item.published_at}>· {fmtDateTime(item.published_at)}</time>
        </>} />;
}

// Explicit example routes keep the fixture out of real portfolios and feeds.
export function BankSignalExample({ layout, detail }: { layout: SignalLayout; detail: boolean }) {
    const entryHref = '#/?example=rate&layout=' + layout;
    const detailHref = '#/bank/signal-example?layout=' + layout;
    if (!detail) return <CompanyNewsSignal layout={layout} href={detailHref} content={{
        ...example,
        source: 'Пример UI-кита · Оптовая торговля топливом · 11 сентября 2026',
        summary: example.forecast,
    }} />;
    return <section className="bank-home bank-signal-example">
        <header className="bank-home-heading"><h1>Разбор события</h1><p>Пример UI-кита · {example.company} · Финансовый директор</p></header>
        <article className="bank-example-analysis">
            <a href={entryHref}>К сводке</a>
            <h2>{example.title}</h2>
            <p>Позиция Альфа-Банка · 11 сентября 2026</p><strong>{example.forecast}</strong>
            <h3>Возможное влияние · оценка сервиса</h3><p>{example.impact}. {example.condition}</p>
            <h3>Что проверить</h3><p>{example.review}.</p>
            <details><summary>Основание и источник</summary>
                <p>Аналитика Альфа-Банка, 11 сентября 2026 года, стр. 1. ЦБ сохранил ключевую ставку на уровне 14%. Банк пересмотрел свой прогноз на конец года с 13,5 до 14%.</p>
                <a href={'#/bank-material/' + example.document}>Открыть материал банка</a>
            </details>
        </article>
    </section>;
}
