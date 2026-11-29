import {useId} from 'react';
import {Button} from '@alfalab/core-components/button';
import {CompanyNewsSignal, type SignalLayout} from './CompanyNewsSignal';
import {rateSignalExample as example} from './company-signal-example';
import artwork from './bank-analytics-signal.webp';
import './bank-analytics-promo.css';

export function BankAnalyticsPromo({analyticsHref, mobile = false}: {analyticsHref: string; mobile?: boolean}) {
    const heading = useId();
    return <article className={`bank-story bank-analytics-promo${mobile ? ' bank-analytics-promo--mobile' : ''}`} aria-labelledby={heading}>
        <h2 id={heading}>Какие новости важны для вашего бизнеса?</h2>
        <p>Узнайте, что может повлиять на вашу компанию и что стоит проверить.</p>
        <div className='bank-analytics-promo-footer'>
            <Button className='bank-analytics-promo-cta' view='secondary' size={40} href={analyticsHref}>{mobile ? 'Перейти в новостную аналитику' : 'Открыть сводку'}</Button>
        </div>
        {!mobile && <img className='bank-analytics-promo-art' src={artwork} width={520} height={472} alt=''/>}
    </article>;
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
