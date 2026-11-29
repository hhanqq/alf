import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {stripTypeScriptTypes} from 'node:module';

const file = new URL('../src/report-brief.ts', import.meta.url);
const source = (await readFile(file, 'utf8'))
    .replace("'./report-utils'", JSON.stringify(new URL('./report-utils.ts', file).href))
    .replace("'./components/overview-impact'", JSON.stringify(new URL('./components/overview-impact.ts', file).href));
const {buildReportBrief} = await import('data:text/javascript;base64,' + Buffer.from(stripTypeScriptTypes(source)).toString('base64'));

test('All selected stories survive missing analyses, empty signals and duplicates, in selection order', () => {
    const items = Array.from({length:32}, (_, i) => ({
        story_id:i+1, insight_id:i+1, source:'Источник', company_signal:null,
    }));
    items[0].company_signal = {risk:'Расходы могут вырасти.',conditions:['При покупке валюты.'], checks:['Сверьте договор.']};
    const {entries} = buildReportBrief([...items,items[0]], {}, undefined, [2]);
    assert.deepEqual(entries.map(e=>e.item.story_id), items.map(i=>i.story_id));
    assert.deepEqual(entries[0].conditions, items[0].company_signal.conditions);
    assert.equal(entries[0].conclusions[0].text, items[0].company_signal.risk);
    assert.equal(entries[1].status, 'Сохранённый разбор не загрузился.');
    assert.equal(entries[2].status, 'Влияние на компанию пока не подтверждено.');
});

test('A saved check and its condition stay visible without inventing an effect from an older analysis', () => {
    const item={story_id:1,insight_id:7,source:'РБК',company_signal:{checks:['Проверьте договор.'],conditions:['Валюта расчёта неизвестна.']},
        assessment:{relation_basis:[],uncertainty:'conditions_unknown',sources:{},risks:[],opportunities:[]}};
    const claim={text:'Необоснованный риск',sources:['news:1'],kind:'model'};
    const insights={1:{id:7,story_id:1,insight:{model:'analyst',risks:[claim],limitations:[]},sources:{'news:1':{title:'Новость'}}}};
    const row=buildReportBrief([item],insights).entries[0];
    assert.deepEqual(row.conclusions,[]);
    assert.deepEqual(row.checks,item.company_signal.checks);
    assert(!row.details.some(c=>c.text===claim.text));
});

test('All supported synthesis claims retain source references',()=>{
    const claims=['Первый вывод','Второй вывод'].map(text=>({text,sources:['news:1']}));
    const result=buildReportBrief([],{}, {response:{summary:claims},sources:{'news:1':{title:'Публикация'}}});
    assert.deepEqual(result.summary.map(c=>c.text),claims.map(c=>c.text));
    assert.deepEqual(result.summary[1].refs,['news:1']);
});
