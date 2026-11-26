import test from 'node:test';
import assert from 'node:assert/strict';
import {automaticResearchChoice,researchErrorMessage,researchHeading,researchScopeLabel,resolveNewsResearch} from '../src/news-research.ts';

const result=(changes={})=>({research_id:7,query:'Ставка Банка России',question:'',status:'ready',search_scope:'corpus',ambiguous:false,matches:[],web_candidates:[],...changes});
const match={item:{story_id:101,title:'Ставка'},score:.9};
test('Scope comes from the actual response; before it arrives capability is unknown',()=>{
 assert.equal(researchScopeLabel(null),'Поиск публикаций');
 assert.equal(researchScopeLabel(result()),'Подключённые публикации');
 assert.equal(researchScopeLabel(result({search_scope:'web'})),'Веб-поиск и подключённые публикации');
});
test('Confirmed web result selects its saved candidate index rather than an invented story id',()=>{
 const ready=result({search_scope:'web',outcome:'confirmed',web_candidates:[{url:'https://example.com/a',verdict:'match'}]});
 assert.deepEqual(automaticResearchChoice(ready),{candidate:0});
 assert.match(researchHeading(ready).title,/Найдены/);
});
test('Confirmed corpus is selectable; ambiguous and unconfirmed results never autoselect',()=>{
 assert.deepEqual(automaticResearchChoice(result({matches:[match]})),{story_id:101});
 for(const change of [{status:'ambiguous'},{ambiguous:true},{outcome:'ambiguous'},{status:'not_confirmed'},{outcome:'not_confirmed'},{status:'error'},{status:'checking'}]){
  assert.equal(automaticResearchChoice(result({matches:[match],...change})),null);
 }
 assert.match(researchHeading(result({status:'ambiguous',matches:[match]})).title,/уточнить/);
 assert.match(researchHeading(result({status:'not_confirmed',matches:[match]})).title,/не подтверждено/);
});
test('Empty corpus results and unconfirmed events explain the outcome without opening a story',()=>{
 const empty=result({status:'not_confirmed'});
 assert.equal(researchHeading(empty).title,'Публикацию не нашли');
 assert.equal(automaticResearchChoice(empty),null);
 const filtered=result({status:'not_confirmed',outcome:'not_confirmed'});
 assert.equal(researchHeading(filtered).title,'Описанное событие не подтверждено');
 assert.equal(automaticResearchChoice(filtered),null);
});
test('Provider failure and limit remain errors rather than a claim that no publication exists',()=>{
 const failed=result({status:'error',error_reason:'search_limit'});
 assert.match(researchErrorMessage(failed),/лимит/);
 assert.equal(researchHeading(failed).title,'Поиск не завершён');
 assert.equal(researchErrorMessage(result({error_message:'Конкретная ошибка источника'})),'Конкретная ошибка источника');
 assert.match(researchErrorMessage(result({error_reason:'search_unavailable',matches:[match]})),/недоступен/);
});
test('Real pending -> checking -> ready is polled; terminal responses never poll',async()=>{
 const updates=[],reads=[],waits=[],controller=new AbortController();
 const states=[result({status:'checking'}),result({status:'ready',matches:[match]})];
 const ready=await resolveNewsResearch(result({status:'searching'}),async id=>{reads.push(id);return states.shift();},{signal:controller.signal,onUpdate:value=>updates.push(value.status),wait:async ms=>{waits.push(ms);}});
 assert.deepEqual(updates,['searching','checking','ready']);assert.deepEqual(reads,[7,7]);assert.deepEqual(waits,[1500,1500]);
 assert.equal(ready.status,'ready');
 await resolveNewsResearch(ready,async()=>assert.fail('terminal response must not poll'),{signal:controller.signal,onUpdate:()=>{},wait:async()=>assert.fail('no artificial wait')});
});
test('Unmount/abort while a GET is in flight never applies its response',async()=>{
 const controller=new AbortController(),updates=[];
 await assert.rejects(resolveNewsResearch(result({status:'searching'}),async()=>{controller.abort();return result({matches:[match]});},{signal:controller.signal,onUpdate:value=>updates.push(value.status),wait:async()=>{}}),{name:'AbortError'});
 assert.deepEqual(updates,['searching']);
});
test('Already aborted request does not update UI, poll or wait',async()=>{
 const controller=new AbortController();controller.abort();
 await assert.rejects(resolveNewsResearch(result(),async()=>assert.fail(),{signal:controller.signal,onUpdate:()=>assert.fail(),wait:async()=>assert.fail()}),{name:'AbortError'});
});
test('Polling error preserves the last server state and never silently restarts paid search',async()=>{
 const controller=new AbortController(),updates=[];
 await assert.rejects(resolveNewsResearch(result({status:'checking'}),async()=>{throw new Error('offline');},{signal:controller.signal,onUpdate:value=>updates.push(value.status),wait:async()=>{}}),/offline/);
 assert.deepEqual(updates,['checking']);
});
