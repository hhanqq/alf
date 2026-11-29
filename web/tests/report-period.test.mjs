import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {stripTypeScriptTypes} from 'node:module';

const file = new URL('../src/report-brief.ts', import.meta.url);
const source = (await readFile(file, 'utf8'))
    .replace("'./report-reviewed-cases'", JSON.stringify(new URL('./report-reviewed-cases.ts', file).href))
    .replace("'./report-company-metrics'", JSON.stringify(new URL('./report-company-metrics.ts', file).href))
    .replace("'./report-utils'", JSON.stringify(new URL('./report-utils.ts', file).href))
    .replace("'./components/overview-impact'", JSON.stringify(new URL('./components/overview-impact.ts', file).href));
const {buildReportBrief, eventMetricImpacts, hasReportContent} = await import('data:text/javascript;base64,' + Buffer.from(stripTypeScriptTypes(source)).toString('base64'));

function assessmentItem(id = 1, risk = 'Рост цен сырья повышает стоимость закупок.') {
    const news = 'news:' + id;
    const feature = 'feature:okved';
    const sources = {
        [news]: {ref:news, kind:'news', title:'Отраслевые цены', text:'Цены выросли на 10%.', url:'https://example.ru/prices'},
        [feature]: {ref:feature, kind:'feature', title:'Вид деятельности', text:'Оптовые закупки сырья'},
    };
    const claim = text => ({text, kind:'model', sources:[news, feature]});
    return {
        story_id:id, news_id:id, insight_id:100 + id, title:'Заголовок из ленты',
        company_signal:{risk}, assessment:{model:'analyst', relation_status:'confirmed', uncertainty:'',
            risks:[claim(risk)], opportunities:[], sources, relation_basis:[claim('Компания закупает сырьё.')]},
    };
}

const lines = report => report.sections.flatMap(s => s.lines);

test('Groups by business metric, merges repeated claims and sources, and retains different conditions', () => {
    const first = assessmentItem();
    first.company_signal.conditions = ['При очередном пересмотре цены.'];
    const same = assessmentItem(2, first.company_signal.risk.toUpperCase());
    same.company_signal.conditions = first.company_signal.conditions;
    const other = assessmentItem(3);
    other.company_signal.conditions = ['При заключении нового договора.'];
    const report = buildReportBrief([first, same, first, other], {});
    assert.deepEqual(report.sections.map(s => s.title), ['Стоимость закупок']);
    assert.equal(lines(report).length, 2);
    assert.deepEqual(lines(report).map(line => line.conditions), [first.company_signal.conditions, other.company_signal.conditions]);
    assert.deepEqual(lines(report)[0].sourceNumbers, [1,2]);
    assert.equal(report.sources.length, 2);
    assert(!JSON.stringify(report).includes(first.title));
});

test('Unsupported numbers, missing citations, unconfirmed effects and unknown prerequisites do not appear as company outcomes', () => {
    const number = assessmentItem(1, 'Расходы выросли на 82%.');
    const missing = assessmentItem(2);
    delete missing.assessment.sources['news:2'];
    const unknown = assessmentItem(3);
    unknown.company_signal.conditions = ['Не знаем, в какой валюте договор.'];
    const unconfirmed = assessmentItem(4);
    unconfirmed.assessment.relation_status = 'unconfirmed';
    const empty = {story_id:9, news_id:9, title:'Без разбора', company_signal:null};
    assert.deepEqual(buildReportBrief([number, missing, unknown, unconfirmed, empty], {}), {sections:[], sources:[]});
});

test('A confirmed relation and its specific check survive conditions_unknown without asserting an effect', () => {
    const item = assessmentItem();
    const check = 'Тип ставки по договору';
    const basis = item.assessment.relation_basis[0].text;
    item.company_signal = {risk:'Расходы выросли.', conclusion:basis, checks:[check, 'Не уверены в валюте.']};
    item.assessment.uncertainty = 'conditions_unknown';
    item.assessment.missing_conditions = [check];
    const report = buildReportBrief([item], {});
    assert.deepEqual(lines(report).map(l=>l.text), [basis,check]);
    assert(lines(report).every(l=>l.sourceNumbers.length === 2));
});

test('Checks archived period observations, guards story/version and keeps business actions explicitly conditional', () => {
    const item = assessmentItem();
    const sources = item.assessment.sources;
    sources['news:1'].text = 'Стоимость поставок выросла на 10%.';
    delete item.assessment;
    item.company_signal = null;
    const fact = {text:'Стоимость поставок выросла на 10%.',kind:'fact',sources:['news:1']};
    const company = {text:'Показатель важен для оптовых закупок.', kind:'model', sources:['news:1','feature:okved']};
    const action = {...company, text:'Если вы закупаете сырьё, сравните цены поставщиков.'};
    const view = {id:item.insight_id, story_id:1, created_at:'2026-11-20', sources,
        insight:{model:'analyst',why_it_matters:[company],what_happened:[fact, fact, {...fact, text:'Стоимость поставок выросла на 99%.'}],
            risks:[{...company, text:'Расходы компании выросли на 10%.'}], actions:[action],limitations:['Не знаем валюту.']}};
    const result = buildReportBrief([item], {1:view});
    assert.deepEqual(lines(result).map(l=>l.text), [fact.text, sources['feature:okved'].text, action.text]);
    for (const stale of [{...view,id:400}, {...view,story_id:2}, {...view, insight:{...view.insight,model:'fallback'}}]) {
        assert.equal(buildReportBrief([item], {1:stale}).sections.length, 0);
    }
    assert.equal(buildReportBrief([{...item, insight_updated_at:'2026-11-21'}], {1:view}).sections.length, 0);
    assert.equal(buildReportBrief([item], {1:{...view, insight:{...view.insight,why_it_matters:[]}}}).sections.length, 0);
});

test('Collection synthesis uses resolved evidence, shares claims and excludes raw answers and service notes', () => {
    const item = assessmentItem();
    const summary = item.assessment.risks[0];
    const turn = {status:'done', response:{summary:[summary, {...summary, text:'Недостаточно данных о контрактах.'}],
        connections:[{...summary,sources:['news:404']}], answer:'Непроверенный ответ', limitations:['Часть утверждений исключена при проверке источников.']},sources:item.assessment.sources};
    const result = buildReportBrief([item], {}, turn);
    assert.deepEqual(lines(result).map(line=>line.text), [summary.text]);
    assert.deepEqual(lines(result)[0].sourceNumbers, [1,2]);
    assert.equal(result.sections[0].title, 'Выводы за период');
});

test('Skips unanalysed stories before applying the cap to the twelve priority analyses', () => {
    const items = Array.from({length:18}, (_, n) => assessmentItem(n+1, 'Оценка ' + String.fromCharCode(1040+n)));
    items[0].company_signal = null;
    const result = buildReportBrief(items, {});
    assert.deepEqual(lines(result).map(l => l.text), items.slice(1,13).map(i => i.company_signal.risk));
});

test('Preserves material synthesis conditions and suppresses the conclusion if a qualification is unresolved', () => {
    const item = assessmentItem();
    const claim = item.assessment.risks[0];
    const sources = item.assessment.sources;
    const turn = {status:'done', sources, response:{summary:[claim],limitations:['Только при плавающей ставке.','Только при плавающей ставке.']}};
    assert.deepEqual(lines(buildReportBrief([],{},turn))[0].conditions,['Только при плавающей ставке.']);
    turn.response.limitations = ['Неизвестна ставка по договору.'];
    assert.deepEqual(buildReportBrief([],{},turn), {sections:[], sources:[]});
});

test('Profile documents with the same title and different statements retain distinct inspectable evidence', () => {
    const first = assessmentItem();
    const second = assessmentItem(2, 'Стоимость закупок сырья меняется при пересмотре договора.');
    second.assessment.sources['feature:okved'].text = 'Производство материалов';
    const report = buildReportBrief([first, second], {});
    assert.deepEqual(report.sources.filter(s=>!s.url).map(s=>s.detail), ['Оптовые закупки сырья','Производство материалов']);
    assert.deepEqual(lines(report).map(l=>l.sourceNumbers), [[1,2],[1,3]]);
});

test('Maps each explicit effect to the publication and the same profile, retaining its qualifications', () => {
    const risk = 'Рост цен на сырьё может повысить себестоимость и снизить валовую прибыль.';
    const first = assessmentItem(3, risk);
    first.company_signal.conditions = ['Если прежняя цена продажи действует до конца квартала.'];
    const second = assessmentItem(7, risk);
    const news = second.assessment.sources['news:7'];
    news.title = 'У поставщиков меняются тарифы';
    news.url = 'https://example.ru/tariffs';
    const report = buildReportBrief([first, first, second], {});
    assert.equal(report.metricImpacts.length, 4);
    for (const item of [first, second]) {
        const source = item.assessment.sources['news:'+item.news_id];
        const impacts = report.metricImpacts.filter(row => row.event === source.title);
        assert.deepEqual(new Set(impacts.map(row => row.metric)), new Set(['Валовая прибыль','Себестоимость']));
        assert(impacts.every(row => row.mechanism === risk && row.unit === '₽' && row.condition));
        assert(impacts.every(row => row.status === (item === first ? 'conditional' : 'potential')));
        assert(impacts.every(row => row.sourceNumbers.some(n => report.sources[n-1].url === source.url)));
        assert(impacts.every(row => row.sourceNumbers.some(n => report.sources[n-1].detail === 'Оптовые закупки сырья')));
        if (item === first) assert(impacts.every(row => row.condition.includes(first.company_signal.conditions[0])));
    }
    assert.equal(hasReportContent({sections:[], sources:[], metricImpacts:report.metricImpacts}), true);
});

test('A market statistic, an unverified basis, and another firm’s earnings do not imply a client KPI change', () => {
    for (const risk of [
        'Рост цен не повысит себестоимость.',
        'Рост заказов увеличит выручку поставщика.',
        'Если выручка компании снизится, сравните продажи по кварталам.',
        'Цены выросли на 10%, что снижает валовую прибыль на 10%.',
    ]) assert.equal(buildReportBrief([assessmentItem(1,risk)],{}).metricImpacts, undefined, risk);
    const item = assessmentItem();
    delete item.assessment.model;
    assert.equal(hasReportContent(buildReportBrief([item],{})), false);
    item.assessment.model = 'analyst';
    delete item.assessment.sources['feature:okved'];
    assert.equal(hasReportContent(buildReportBrief([item],{})), false);
});


test('The completed chat can show a KPI from a verified risk even without a feed signal', () => {
    const item = assessmentItem(1);
    const {sources, risks} = item.assessment;
    delete item.assessment;
    delete item.company_signal;
    const view = {
        story_id:1, news:{id:1}, sources,
        insight:{model:'analyst', what_happened:[{text:'Цены выросли на 10%.',kind:'fact',sources:['news:1']}],
            why_it_matters:[], risks, opportunities:[]},
    };
    assert.deepEqual(eventMetricImpacts(item, view).map(row => row.metric),['Стоимость закупок']);
    const confirmed = {...item, assessment:{model:'analyst', relation_status:'confirmed', sources, risks}};
    assert.deepEqual(eventMetricImpacts(confirmed, view).map(row => row.metric),['Стоимость закупок']);
    assert.deepEqual(eventMetricImpacts({...confirmed, assessment:{...confirmed.assessment, relation_status:'unconfirmed'}}, view),[]);
    assert.deepEqual(eventMetricImpacts({...item,news_id:2}, view),[]);
    assert.deepEqual(eventMetricImpacts(item, {...view, feedback_reason:'not_relevant'}),[]);
    assert.deepEqual(eventMetricImpacts(item, {...view, sources:{'news:1':sources['news:1']}}),[]);
    assert.deepEqual(eventMetricImpacts(item, {...view, insight:{...view.insight,what_happened:[]}}),[]);
});
