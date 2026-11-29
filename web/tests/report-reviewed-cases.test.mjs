import test from 'node:test';
import assert from 'node:assert/strict';
import {reviewedCaseImpacts} from '../src/report-reviewed-cases.ts';

const company = (okved_code, data = {}) => ({
    company_id:'A', features:{company_id:'A', okved_code, okved_name:'Деятельность компании', ...data},
});
const fuel = company('46.71.2', {fts_countries:['ЛАТВИЯ']});
const usd = {
    news_id:42, story_id:2,
    url:'https://rbc.ru/quote/27/11/2026/6b09722bd08ea766c332d03a',
    published_at:'2026-11-27T15:12:51Z',
    title:'ЦБ оставил официальный курс доллара на выходные и 30 ноября выше ₽82',
    summary:'Официальные курсы доллара и евро используются в том числе для расчетов по контрактам на срочном рынке Московской биржи',
};
const quote = {
    news_id:777, story_id:111, url:'https://1prime.ru/20261127/stavka-875633278.html',
    published_at:'2026-11-27T11:44:30Z', title:'Ставка RUONIA 26 ноября снизилась до 13,99%', summary:'',
};
function assessed(item) {
    const ref = 'news:' + item.news_id;
    return {...item, assessment:{
        relation_status:'confirmed', uncertainty:'conditions_unknown', model:'analyst',
        sources:{
            [ref]:{ref,kind:'news',title:item.title,url:item.url},
            'feature:exposure':{ref:'feature:exposure',kind:'feature',text:'В профиле есть кредит.'},
        },
        relation_basis:[{news_quote:item.title,sources:[ref,'feature:exposure']}],
    }};
}

test('A reviewed source and a matching profile support only a conditional payment scenario', () => {
    const [impact] = reviewedCaseImpacts({...usd,news_id:9876,story_id:9999},fuel);
    assert.equal(impact.status,'conditional');
    assert.equal(impact.benchmark,'usd_rub');
    assert.equal(impact.metric,'Рублёвая сумма платежей и поступлений по долларовым договорам');
    assert.deepEqual(impact.evidence.map(s=>s.ref), ['news:9876','feature:okved','feature:fts_countries']);
    assert.match(impact.condition,/направление платежа, валюту/);
    assert.deepEqual(reviewedCaseImpacts(usd, company('46.38',{fts_countries:['ЛАТВИЯ']})),[]);
    assert.deepEqual(reviewedCaseImpacts(usd, company('46.71.2',{assumed_currencies:['USD']})),[]);
    assert.deepEqual(reviewedCaseImpacts(usd, {...fuel,company_id:'B'}),[]);
    assert.deepEqual(reviewedCaseImpacts(usd),[]);
});

test('The Hormuz report supports conditional freight and margin checks for a fuel wholesaler', () => {
    const item = assessed({
        news_id:244375, story_id:2829,
        url:'https://www.rbc.ru/rbcfreenews/6b0b684f0155b8c7f1472f9f',
        published_at:'2026-11-29T00:05:33Z',
        title:'ВМС Ирана сообщили о подрыве танкера на мине у Ормузского пролива',
        summary:'Один из трех танкеров, вошедших в запретную зону к востоку от Ормузского пролива, подорвался на морской мине и загорелся.',
    });
    const rows = reviewedCaseImpacts(item,fuel);
    assert.deepEqual(rows.map(row=>row.metric), ['Расходы на фрахт и страхование','Валовая маржа по поставкам топлива']);
    assert(rows.every(row=>row.status === 'conditional' && !row.comparison && !row.benchmark));
    assert.match(rows[0].mechanism,/Если партия топлива идёт через Ормузский пролив/);
    assert.match(rows[1].condition,/возможность пересмотреть цену продажи/);
    assert.deepEqual(reviewedCaseImpacts(item,company('45.31.1')),[]);
    assert.deepEqual(reviewedCaseImpacts({...item,summary:item.title},fuel),[]);
    assert.deepEqual(reviewedCaseImpacts({...item,assessment:{...item.assessment, relation_status:'unconfirmed'}},fuel),[]);
});

test('Matching IDs cannot substitute for the selected publication and its reviewed evidence', () => {
    for (const patch of [{title:usd.title + ' — опровержение'}, {published_at:'2026-12-27'}, {summary:''}, {url:usd.url + '1'}, {is_manual:true}]) {
        assert.deepEqual(reviewedCaseImpacts({...usd,...patch},fuel),[]);
    }
    for (const patch of [{relation_status:'unconfirmed'}, {model:'rules-stub'}, {uncertainty:'evidence_unavailable'}, {relation_basis:[]}, {sources:{}}]) {
        const item = assessed(usd);
        assert.deepEqual(reviewedCaseImpacts({...item,assessment:{...item.assessment,...patch}},fuel),[]);
    }
});

test('A headline-only overnight fixing needs a verified news quote, profile evidence and a credit product', () => {
    const construction = company('42.99',{products:['loan']});
    const checked = assessed(quote);
    const [row] = reviewedCaseImpacts(checked,construction);
    assert.equal(row.metric,'Процентные расходы по кредитам');
    assert.equal(row.benchmark,undefined);
    assert.deepEqual(reviewedCaseImpacts(quote,construction),[]);
    assert.deepEqual(reviewedCaseImpacts(checked,company('42.99',{products:['leasing']})),[]);
    checked.assessment.relation_basis[0].news_quote = 'Обзор экономики.';
    assert.deepEqual(reviewedCaseImpacts(checked,construction),[]);
});

test('The same import story leads to distinct order and revenue checks without transferring a market percentage', () => {
    const item = {
        news_id:1, story_id:1, url:'http://gruzovoy.ru/news/industry/3447_eksport_kitaiskih_gryzovikov_v_rossiu_v_oktyabre_sokratilsya_na_225.html',
        published_at:'2026-11-23', title:'Экспорт китайских грузовиков в Россию в октябре сократился на 22,5%',
        summary:'Однако по итогам десяти месяцев этот показатель значительно вырос по сравнению с аналогичным периодом 2025-го',
    };
    const rows = reviewedCaseImpacts(item,company('45.31.1'));
    assert.deepEqual(rows.map(row=>row.unit),['заказы','₽']);
    assert.match(rows[1].condition,/объёмы отгрузки и цены/);
    assert(rows.every(row=>row.status === 'conditional' && !row.mechanism.includes('%')));
});
