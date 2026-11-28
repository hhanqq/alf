import { useSession } from '../App';
import { type Counterparty } from '../api';
import { capitalize, fmtNum, PRODUCT_TITLES } from '../format';
import '../profile-report.css';
import '../secondary-scanability.css';

export function CompanyProfile() {
    const { me, profile } = useSession();
    const f = profile.features;
    return <div className='u5-profile utility-page'>
        <header className='u5-detail-heading'><h1>Профиль компании</h1><p>Данные, по которым подбираем события для вас</p></header>
        <section className='u5-company-card' aria-label='Компания'>
            <div className='u5-company-identity'>
                <span className='u5-company-monogram' aria-hidden='true'>{me.company_id.replace('U_', '')}</span>
                <div><h2>{f.okved_name || me.company}</h2><p>{[me.company_id, f.region || me.region, f.okved_code && `ОКВЭД ${f.okved_code}`].filter(Boolean).join(' · ')}</p></div>
            </div>
            <dl className='u5-company-facts'>
                <div><dt>Выручка</dt><dd>{f.revenue_rub > 0 ? `${fmtNum(f.revenue_rub / 1e9)} млрд ₽` : 'Нет данных'}</dd><small>Выгрузка банка · период не указан</small></div>
                <div><dt>Внешняя торговля · ФТС</dt><dd>{f.fts_countries.length ? f.fts_countries.map(countryName).join(', ') : 'Нет данных'}</dd></div>
                <div><dt>Группа компаний</dt><dd>{f.group_size > 1 ? `${f.group_size} компаний` : 'Не указана'}</dd>{f.linked_companies > 0 && <small>Связей через физлиц: {f.linked_companies}</small>}</div>
            </dl>
            <div className='u5-company-products'><h3>Продукты банка</h3><div>{f.products.length ? f.products.map(product => <span key={product}>{PRODUCT_TITLES[product] ?? product}</span>) : <p>В выгрузке не указаны</p>}</div></div>
        </section>
        <section className='u5-profile-panel'><div className='u5-panel-title'><h2>Что учитываем в подборке</h2><a href='#/news'>К событиям <span aria-hidden='true'>→</span></a></div>
            {profile.exposures.length ? <div className='u5-profile-factors'>{profile.exposures.map(exposure => <details key={exposure.factor}><summary>{capitalize(exposure.title)}</summary><ul>{[...new Set(exposure.reasons)].map(reason => <li key={reason}>{reason}</li>)}</ul></details>)}</div> : <p className='u5-detail-muted'>Пока недостаточно данных для персонального отбора.</p>}
        </section>
        <div className='u5-profile-payments'><Counterparties title='Кому платит компания' list={f.payment_recipients} /><Counterparties title='От кого получает платежи' list={f.payment_senders} /></div>
        <details className='u5-data-details'><summary>О данных компании</summary><dl className='u5-reference-facts'>
            <div><dt>Источник</dt><dd>Обезличенная выгрузка банка: деятельность, продукты, связи и платежи.</dd></div>
            <div><dt>Что неизвестно</dt><dd>Период выручки и платежей. Платёжная связь не подтверждает поставку; страна торговли — валюту расчётов.</dd></div>
            {f.assumed_currencies.length > 0 && <div><dt>Предполагаемые валюты</dt><dd>{f.assumed_currencies.join(', ')} — допущение по странам, не подтверждённые валюты компании.</dd></div>}
            <div><dt>Как используется</dt><dd>Факторы связывают события с профилем. Они не измеряют риск или возможный ущерб.</dd></div>
        </dl></details>
    </div>;
}

function Counterparties({ title, list }: { title: string; list: Counterparty[] }) {
    return <section className='u5-profile-panel'><h2>{title}</h2>{!list.length ? <p className='u5-detail-muted'>В выгрузке нет платежей</p> : <><p className='u5-detail-muted u5-payments-note'>Доля в платежах · период не указан</p><CounterpartyRows list={list.slice(0, 3)} />{list.length > 3 && <details className='u5-more-counterparties'><summary>Ещё {list.length - 3}</summary><CounterpartyRows list={list.slice(3)} /></details>}</>}</section>;
}
function CounterpartyRows({ list }: { list: Counterparty[] }) {
    return <ul className='u5-counterparty-rows'>{list.map(counterparty => <li key={counterparty.id}><div><strong>{counterparty.id}</strong><span>{counterparty.okved_name || 'Вид деятельности не указан'}</span></div><b>{fmtNum(counterparty.share * 100)}%</b></li>)}</ul>;
}

function countryName(value: string): string {
    if (['США', 'ОАЭ', 'КНР', 'РФ'].includes(value.toUpperCase())) return value.toUpperCase();
    return value.toLocaleLowerCase('ru').replace(/(^|[\s-])([а-яёa-z])/gu, (_, separator: string, letter: string) => separator + letter.toLocaleUpperCase('ru'));
}
