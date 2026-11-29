import assert from 'node:assert/strict';
import test from 'node:test';
import {overviewPeriod} from '../src/components/overview-period.ts';

const now=Date.parse('2026-11-29T08:00:00Z');
const day=86_400_000;
const briefing={range:{startAt:now-3600_000,endAt:now},text:'С прошлого визита — 1 новое событие'};
const item=(id,age,confirmed)=>({story_id:id,published_at:new Date(now-age).toISOString(),company_signal:confirmed?{risk:'Подтверждено'}:null});
const older=item(1,day,true), fresh=item(2,5*60_000,true);
test('Repeat visit shows a confirmed weekly event, and the report covers the same period',()=>{
    const result=overviewPeriod([older],briefing,now,false,false);
    assert.deepEqual(result.items,[older]);
    assert.equal(result.title,'События за неделю');
    assert.equal(result.action,'Разбор за неделю');
    assert.ok(result.range.startAt < Date.parse(older.published_at));
});
test('A confirmed new publication keeps the visit report scoped to new stories',()=>{
    const result=overviewPeriod([older,fresh],briefing,now,false,false);
    assert.deepEqual(result.items,[fresh]);assert.equal(result.range,briefing.range);
    assert.equal(result.title,briefing.text);
});
test('Unassessed news remains readable without inventing a signal; manual, future and old news stay out',()=>{
    const recent=item(3,1000,false);
    const result=overviewPeriod([recent,recent,{...older,is_manual:true},item(4,-day,true),item(5,8*day,true)],briefing,now,false,false);
    assert.deepEqual(result.items,[recent]);assert.equal(result.items[0].company_signal,null);
});
test('Saved and archive views use their snapshot and never claim updates since a live visit',()=>{
    assert.equal(overviewPeriod([fresh],briefing,now,true,false).title,'Сохранённая подборка за неделю');
    const archived=item(5,20*day,true);
    const result=overviewPeriod([archived],briefing,now,true,true);
    assert.deepEqual(result.items,[archived]);
    assert.equal(result.title,'Готовые материалы из архива');
    assert.equal(overviewPeriod([],briefing,now,true,true).items.length,0);
});
