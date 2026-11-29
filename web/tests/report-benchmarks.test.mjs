import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {stripTypeScriptTypes} from 'node:module';

const file = new URL('../src/report-metric-display.ts', import.meta.url);
const code = (await readFile(file, 'utf8')).replace("'./report-utils'", JSON.stringify(new URL('./report-utils.ts', file).href));
const {visibleBenchmarks} = await import('data:text/javascript;base64,' + Buffer.from(stripTypeScriptTypes(code)).toString('base64'));

test('Shows only dated observations for referenced benchmarks within the report', () => {
    const period = {from:'2026-11-24', to:'2026-11-26'};
    const points = [
        {date:'2026-11-26',value:81.1}, {date:'2026-11-23',value:90}, {date:'2026-11-25',value:82},
        {date:'2026-11-25',value:82.5}, {date:'2026-11-27',value:83}, {date:'unknown',value:99},
    ];
    const rows = [{benchmark:'usd_rub'}];
    const snapshot = {...period, benchmarks:[{id:'usd_rub',points},{id:'key_rate',points}]};
    assert.deepEqual(visibleBenchmarks(rows,snapshot),[{id:'usd_rub',points:[points[3],points[0]]}]);
    assert.deepEqual(visibleBenchmarks([],snapshot),[]);
    assert.deepEqual(visibleBenchmarks(rows,period),[]);
    assert.deepEqual(visibleBenchmarks(rows,{...snapshot,from:'2026-12-01',to:'2026-12-02'}),[]);
});

test('Keeps one chart per event, with percentages on a zero-to-hundred scale when they are shares', async () => {
    const {comparisonBars, comparisonsForEvent} = await import('data:text/javascript;base64,' + Buffer.from(stripTypeScriptTypes(code)).toString('base64'));
    const shares = {title:'Доля автономного пробега',unit:'%',values:[{label:'Выборка',value:66},{label:'Отдельные маршруты',value:98}]};
    assert.deepEqual(comparisonsForEvent([{comparison:shares},{comparison:shares},{}]),[shares]);
    assert.deepEqual(comparisonBars(shares).map(point=>point.share),[.66,.98]);
    const rate = {...shares,unit:'% годовых',values:[{label:'25 ноября',value:14.01},{label:'26 ноября',value:13.99}]};
    assert.equal(comparisonBars(rate)[0].share,1);
    assert.equal(comparisonBars(rate)[1].value,'13,99');
});
