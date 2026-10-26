import test from 'node:test';
import assert from 'node:assert/strict';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {backdropValue} from '../src/components/useNewsBackdrop';
import {NewsBackdrop,NewsBackdropDetails,backdropCompanyCaption} from '../src/components/NewsBackdrop';
import type {BackdropEntry,BackdropView} from '../src/api';

type Example={tone:BackdropEntry['tone'];relation_status?:BackdropEntry['relation_status'];state?:BackdropEntry['state']};
function snapshot(items:Example[]):BackdropView {
    const entries=items.map(({tone,relation_status,state},index)=>({story_id:index+1,news_id:index+1,title:`Событие ${index+1}`,published_at:'2026-10-26T01:00:00Z',insight_id:null,state:state??(tone==='unknown'?'insufficient':'ready'),relation_status,tone,reason:tone==='unknown'?'Неизвестен ассортимент компании.':'Подтверждённая связь.',uncertainty:tone==='unknown'&&relation_status==='confirmed'?'conditions_unknown':tone==='unknown'&&relation_status==='unconfirmed'?'relation_unconfirmed':'',missing_conditions:tone==='unknown'&&relation_status==='confirmed'?['Использует ли компания оборудование из перечня?']:[],risks:tone==='risk'||tone==='mixed'?['Риск']:[],opportunities:tone==='opportunity'||tone==='mixed'?['Возможность']:[],evidence_sources:[]})) as BackdropEntry[];
    return {period_hours:24,from:'2026-10-25T02:00:00Z',to:'2026-10-26T02:00:00Z',total:entries.length,assessed:items.filter(e=>e.tone!=='unknown').length,unknown:items.filter(e=>e.tone==='unknown').length,risks:entries.filter(e=>e.risks.length).length,opportunities:entries.filter(e=>e.opportunities.length).length,preparing:entries.filter(e=>e.state==='preparing').length,failed:entries.filter(e=>e.state==='failed').length,tone:'unknown',label:'Недостаточно данных',entries};
}
const known=(tone:Example['tone']):Example=>({tone,relation_status:'confirmed'});
const unknown=(relation_status:Example['relation_status']):Example=>({tone:'unknown',relation_status});
const screenshot=()=>snapshot([...Array.from({length:7},()=>known('mixed')),known('risk'),...Array.from({length:4},()=>unknown('confirmed')),...Array.from({length:5},()=>unknown('unconfirmed')),...Array.from({length:4},()=>unknown('unchecked'))]);
const html=(value:ReturnType<typeof backdropValue>)=>renderToStaticMarkup(createElement(NewsBackdrop,{value,activeFilter:null,onSelect:()=>{}}));
const details=(value:ReturnType<typeof backdropValue>,filter:'all'|'unknown'|'risk'|'opportunity'='all')=>renderToStaticMarkup(createElement(NewsBackdropDetails,{value,filter,onFilter:()=>{},onClose:()=>{}}));

test('original 8 assessed of 21: only 12 confirmed relations form the mixed backdrop',()=>{
    const source=screenshot(),before=JSON.stringify(source),value=backdropValue(source,false);
    assert.equal(value.tone,'mixed');assert.equal(value.label,'Смешанный фон');
    assert.equal(value.total,21);assert.equal(value.entries.length,21);assert.equal(value.assessed,8);assert.equal(value.checked,21);
    assert.equal(value.related,12);assert.equal(value.needsClarification,4);assert.equal(value.unconfirmed,5);assert.equal(value.unchecked,4);
    assert.equal(value.risks,8);assert.equal(value.opportunities,7);assert.equal(value.unknown,13);
    assert.match(html(value),/По 12 событиям для компании/);assert.doesNotMatch(html(value),/Без оценки|8 из 21|13|Недостаточно данных/);
    assert.equal(JSON.stringify(source),before);
    assert.equal((details(value).match(/<li><div class="news-backdrop-event">/g)||[]).length,12);
    assert.doesNotMatch(details(value),/>Событие (?:13|14|15|16|17|18|19|20|21)</);
    const clarification=details(value,'unknown');
    assert.equal((clarification.match(/Неизвестен ассортимент компании/g)||[]).length,4);
    assert.equal((clarification.match(/Использует ли компания оборудование из перечня/g)||[]).length,4);
});

test('old API: evidenced known tones are compatible, unknown remains unchecked',()=>{
    const value=backdropValue(snapshot([{tone:'risk'},...Array.from({length:20},()=>({tone:'unknown' as const}))]),false);
    assert.equal(value.tone,'risk');assert.equal(value.related,1);assert.equal(value.unchecked,20);assert.equal(value.unconfirmed,0);assert.equal(value.needsClarification,0);
    assert.match(html(value),/По 1 событию для компании/);assert.doesNotMatch(html(value),/Без оценки|Уточнить влияние|>20</);
    assert.doesNotMatch(details(value),/>Событие 2</);
    for(const tone of ['opportunity','mixed'] as const)assert.equal(backdropValue(snapshot([{tone}]),false).related,1);
});

test('confirmed unknown stays grey and its missing conditions are readable',()=>{
    const value=backdropValue(snapshot([unknown('confirmed')]),false);
    assert.equal(value.tone,'unknown');assert.equal(value.label,'Влияние уточняется');assert.equal(value.related,1);assert.equal(value.needsClarification,1);
    assert.match(html(value),/Уточнить влияние/);assert.match(details(value,'unknown'),/Что уточнить/);
    const source=snapshot([unknown('confirmed')]);source.entries[0].uncertainty='evidence_unavailable';source.entries[0].missing_conditions=[];
    assert.equal(backdropValue(source,false).needsClarification,1);assert.doesNotMatch(details(backdropValue(source,false),'unknown'),/Что уточнить/);
});

test('completed unconfirmed is distinct from unchecked and does not assert absence of risks',()=>{
    const value=backdropValue(snapshot([unknown('unconfirmed')]),false);
    assert.equal(value.label,'Пока нет значимых событий');assert.equal(value.related,0);assert.equal(value.unconfirmed,1);
    assert.match(html(value),/Связь событий с компанией не подтверждена/);assert.match(html(value),/не означает отсутствия рисков/);
    assert.doesNotMatch(html(value),/Без оценки|Уточнить влияние/);assert.doesNotMatch(details(value),/>Событие 1</);
    const legacy=backdropValue(snapshot([{tone:'unknown'}]),false);
    assert.equal(legacy.label,'Связь ещё не проверена');assert.match(html(legacy),/Для вашей компании/);assert.doesNotMatch(html(legacy),/По 0|Пока нет значимых событий/);assert.equal(legacy.unchecked,1);assert.equal(legacy.unconfirmed,0);assert.match(html(legacy),/ещё не проверена/);assert.doesNotMatch(html(legacy),/Связь событий с компанией не подтверждена/);
});

test('mixed unchecked and unconfirmed explains both without exposing a rejected-news count',()=>{
    const value=backdropValue(snapshot([unknown('unconfirmed'),unknown('unchecked')]),false);
    assert.match(html(value),/для проверенных событий/);assert.match(html(value),/Часть новостей ещё не проверена/);
    assert.doesNotMatch(html(value),/По 2|Без оценки/);
});

test('explicit non-confirmed statuses are never overridden by a known tone or legacy counters',()=>{
    const source=snapshot([{tone:'risk',relation_status:'unconfirmed'},{tone:'mixed',relation_status:'unchecked'}]);source.related=99;source.needs_clarification=99;
    const value=backdropValue(source,false);
    assert.equal(value.related,0);assert.equal(value.assessed,0);assert.equal(value.risks,0);assert.equal(value.opportunities,0);assert.equal(value.tone,'unknown');
    assert.doesNotMatch(details(value),/>Событие/);
});

test('pending does not erase ready results and never looks like a completed empty slice',()=>{
    const value=backdropValue(screenshot(),true);assert.equal(value.tone,'mixed');assert.match(html(value),/Обновляем новостной фон/);assert.equal(value.related,12);
    const source=snapshot([known('risk'),{tone:'unknown',relation_status:'unchecked',state:'preparing'}]);
    assert.equal(backdropValue(source,false).tone,'risk');assert.match(html(backdropValue(source,false)),/Готовые результаты уже можно открыть/);
    const pending=backdropValue(snapshot([{tone:'unknown',state:'preparing'}]),false);
    assert.equal(pending.label,'Проверяем новости');assert.doesNotMatch(html(pending),/Пока нет значимых событий/);
    assert.match(details(pending),/Проверяем связь/);
    assert.equal(backdropValue(undefined,true).label,'Загружаем фон');
});

test('network error preserves ready influence and is explicit with and without a snapshot',()=>{
    const message='Не удалось обновить фон. Показан предыдущий срез.',failed=backdropValue(screenshot(),false,message);
    assert.equal(failed.tone,'mixed');assert.equal(failed.assessed,8);assert.match(html(failed),/Не удалось обновить фон/);assert.match(html(failed),/role="alert"/);
    const unavailable=backdropValue(undefined,false,'Не удалось загрузить новостной фон. Повторите загрузку.');
    assert.equal(unavailable.label,'Фон недоступен');assert.doesNotMatch(html(unavailable),/Пока нет значимых событий/);assert.match(details(unavailable),/Повторите загрузку/);
});

test('failed preparation is explicit, while confirmed results retain their tone',()=>{
    const value=backdropValue(snapshot([known('risk'),{tone:'unknown',state:'failed'}]),false);
    assert.equal(value.tone,'risk');assert.equal(value.failed,1);assert.match(html(value),/Часть оценок не подготовлена/);
    const failed=backdropValue(snapshot([{tone:'unknown',state:'failed'}]),false);
    assert.equal(failed.label,'Оценки не готовы');assert.doesNotMatch(html(failed),/Пока нет значимых событий/);
});

test('finished empty slice and Russian event declension are accurate',()=>{
    const value=backdropValue(snapshot([]),false);assert.equal(value.label,'Пока нет значимых событий');assert.match(html(value),/нет публикаций за последние 24 часа/);
    assert.equal(backdropCompanyCaption(0),'Для вашей компании');
    for(const count of [2,5,11,12,14,22,111])assert.equal(backdropCompanyCaption(count),`По ${count} событиям для компании`);
    for(const count of [1,21,101])assert.equal(backdropCompanyCaption(count),`По ${count} событию для компании`);
});
