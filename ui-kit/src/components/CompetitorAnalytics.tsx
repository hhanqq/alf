import { Button } from '@alfalab/core-components/button';
import { useState } from 'react';
import './competitor-analytics.css';

type Publication = {named_company?:boolean; id:number; title:string; source:string; url:string; published:string; summary:string};
export type CompetitorOverview = {
    from:string;
    to:string;
    companies:{name:string; since:string; publications:number; sources:number; personal_news_ids?:number[]; latest:Publication[]}[];
};

const date = new Intl.DateTimeFormat('ru-RU', {day:'numeric', month:'short', year:'numeric'});
const quantity = new Intl.PluralRules('ru');
function publications(n:number) {
    const form = quantity.select(n);
    return n + ' ' + (form === 'one' ? 'публикация' : form === 'few' ? 'публикации' : 'публикаций');
}

export type CompetitorBrief = {
    storyId?:number; company:string; title:string; source:string; published:string; url:string;
    risk?:string; opportunity?:string; basis?:string; condition?:string; action?:string;
};

const roleChecks:Record<string,string> = {
    cfo:'Проверьте, затрагивает ли событие цены или затраты в вашем бюджете.',
    ceo:'Проверьте, пересекаются ли ваши клиенты или рынки с упомянутыми в новости.',
    owner:'Проверьте, влияет ли событие на ваши цены или удержание клиентов.',
    procurement_head:'Сверьте условия из новости с ценами и сроками ваших поставщиков.',
    logistics_head:'Проверьте, затронуты ли ваши маршруты или тарифы перевозчиков.',
    commercial_director:'Сравните предложение конкурента с условиями для ваших клиентов.',
    treasurer:'Проверьте, затрагивает ли событие сроки или суммы ваших платежей.',
    chief_accountant:'Проверьте, относятся ли описанные условия к операциям вашей компании.',
};

const rubles = new Intl.NumberFormat('ru-RU',{style:'currency',currency:'RUB',minimumFractionDigits:0,maximumFractionDigits:2});
function scenarioNumber(value:string) {
    const normalized = value.trim().replace(/[ \u00a0\u202f]/g,'').replace(',', '.');
    return /^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/.test(normalized) ? Number(normalized) : NaN;
}

function MoneyScenario() {
    const [base,setBase] = useState('');
    const [change,setChange] = useState('');
    const amount = scenarioNumber(base), percent = scenarioNumber(change);
    const delta = amount * percent / 100;
    const valid = amount > 0 && percent >= -100 && Number.isFinite(delta);
    return <details className="competitor-scenario"><summary>Посчитать в рублях</summary>
        <p>Введите затронутые расходы или выручку за один период и своё допущение об изменении.</p>
        <div className="competitor-inputs">
            <label>Сумма за период, ₽<input inputMode="decimal" value={base} onChange={e=>setBase(e.target.value)}/></label>
            <label>Изменение, %<input inputMode="text" value={change} onChange={e=>setChange(e.target.value)}/></label>
        </div>
        <output role="status">{valid ? 'Изменение суммы за период: ' + (delta > 0 ? '+' : '') + rubles.format(delta) :
            base && change ? 'Введите положительную сумму и изменение от −100%.' : 'Результат появится после ввода суммы и процента.'}</output>
    </details>;
}

type BriefActions = {saved?:boolean; onSave?:(id:number)=>void; detailHref?:(id:number)=>string};
function DecisionBrief({brief,role,context,saved,onSave,detailHref}: BriefActions & {brief:CompetitorBrief;role:string;context?:string}) {
    const storyId = brief.storyId;
    const hasDirection = Boolean(brief.risk || brief.opportunity);
    const safeUrl = /^https?:\/\//i.test(brief.url) ? brief.url : undefined;
    const article = safeUrl ? <a href={safeUrl} target="_blank" rel="noreferrer">{brief.title}</a> : brief.title;
    return <section className="competitor-card competitor-brief" aria-label="Главное о конкурентах">
        <div className="competitor-brief-context"><b>{hasDirection ? 'Главное о конкурентах' : 'Что проверить'}</b>{context && <span>{context}</span>}</div>
        {brief.risk && <div className="competitor-consequence" data-kind="risk"><small>Возможный риск</small><h3>{brief.risk}</h3></div>}
        {brief.opportunity && <div className="competitor-consequence" data-kind="opportunity"><small>Возможность</small><h3>{brief.opportunity}</h3></div>}
        {!hasDirection && <><h3>{brief.title}</h3><p>{brief.condition ?? roleChecks[role] ?? 'Сверьте условия из новости с вашими договорами и планами продаж.'}</p></>}
        {hasDirection && brief.condition && <p>{brief.condition}</p>}
        {brief.action && <p className="competitor-action-hint">{brief.action}</p>}
        {hasDirection && <p className="competitor-event">{article}</p>}
        <small>{brief.company} · {brief.source} · <time dateTime={brief.published}>{date.format(new Date(brief.published))}</time></small>
        {brief.basis && <details className="competitor-basis"><summary>Связь с компанией</summary><p>{brief.basis}</p></details>}
        <div className="competitor-actions">
            {storyId && detailHref && <a className="competitor-primary" href={detailHref(storyId)}>Разобрать влияние</a>}
            {!storyId && safeUrl && <a className="competitor-primary" href={safeUrl} target="_blank" rel="noreferrer">Проверить в источнике</a>}
            {storyId && onSave && <button type="button" aria-pressed={Boolean(saved)} onClick={()=>onSave(storyId)}>{saved?'Сохранено':'Сохранить событие'}</button>}
        </div>
        <MoneyScenario/>
    </section>;
}

export function CompetitorAnalytics({overview, settingsHref, brief, role = '', context, ...actions}: BriefActions & {
    overview:CompetitorOverview; settingsHref?:string; brief?:CompetitorBrief; role?:string; context?:string;
}) {
    const [selection,setSelection] = useState('');
    const {companies} = overview;
    const active = companies.find(item => item.name === selection) ?? companies[0];
    // Unassessed publications remain attributed to the subscription, never to a projected loss.
    let lead = brief;
    if (!lead) {
        for (const company of companies) {
            const article = company.latest.find(item => item.named_company);
            if (article && (!lead || Date.parse(article.published) > Date.parse(lead.published))) {
                lead = {...article,company:company.name};
            }
        }
    }
    const maximum = Math.max(1,...companies.map(item => item.publications));
    return <section className="competitor-overview" aria-label="Аналитика по конкурентам">
        <header className="competitor-heading">
            <div><h2>Аналитика по конкурентам</h2>
                <p>Последние 7 суток · {date.formatRange(new Date(overview.from), new Date(overview.to))}</p></div>
            {settingsHref && <Button className="competitor-settings" view="primary" size={48} href={settingsHref}>
                Настроить подписки
            </Button>}
        </header>
        {lead && <DecisionBrief key={lead.storyId ?? lead.url + lead.title} brief={lead} context={context} role={role} {...actions}/>}
        {!lead && active && companies.some(company => company.publications > 0) &&
            <p>Есть совпадения по подпискам. В доступных материалах пока нет подтверждённого события для персональной выжимки.</p>}
        {!active ? <section className="competitor-card"><h3>Пока нет конкурентов для сравнения</h3>
            <p>Добавьте компанию в подписках. Здесь появятся публикации с её упоминанием.</p></section> :
            <details className="competitor-comparison" open={!lead || undefined}>
                <summary>Сравнить упоминания <span>{companies.length}</span></summary>
                <div className="competitor-grid">
                <section className="competitor-card"><h3>Упоминания в СМИ</h3>
                    <p>Публикации по отслеживаемым названиям и фразам.</p>
                    <div className="competitor-list">{companies.map(company =>
                        <button type="button" key={company.name} aria-pressed={active.name === company.name}
                            onClick={() => setSelection(company.name)}>
                            <span>{company.name}</span><strong>{company.publications}</strong>
                            <i aria-hidden="true"><i style={{width:100 * company.publications / maximum + '%'}}/></i>
                        </button>)}</div>
                    <small>Сбор начинается с даты подписки. Одна публикация может упоминать несколько компаний.</small>
                </section>
                <section className="competitor-card" aria-label={'Публикации о компании ' + active.name}>
                    <h3>{active.name}</h3><p>{publications(active.publications)} · Источников: {active.sources}</p>
                    {active.latest.length > 0 ? <>
                        <h4>Последние публикации</h4>
                        <ul className="competitor-news">{active.latest.map(article => <li key={article.id}>
                            <small>{article.source} · <time dateTime={article.published}>{date.format(new Date(article.published))}</time></small>
                            {/^https?:\/\//i.test(article.url) ? <a href={article.url} target="_blank" rel="noreferrer">{article.title}</a> : <strong>{article.title}</strong>}
                            {article.summary && <p>{article.summary}</p>}
                        </li>)}</ul>
                        {active.publications > active.latest.length && <small>Показаны последние {active.latest.length} из {active.publications}.</small>}
                    </> : <p className="competitor-empty">За этот период упоминаний в отслеживаемых источниках пока нет.</p>}
                    <small className="competitor-since">Подписка с {date.format(new Date(active.since))}</small>
                </section>
                </div>
            </details>}
    </section>;
}
