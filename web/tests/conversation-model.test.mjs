import test from 'node:test';
import assert from 'node:assert/strict';
import {newClientId} from '../src/components/client-id.ts';
import {followupQuestions,mergeMessages,toTurns} from '../src/components/conversation-model.ts';

const message=(id,author,extra={})=>({id,author,text:`m${id}`,status:'done',reply_to:null,created_at:'2026-10-26T10:00:00Z',...extra});

test('a polled page replaces messages by id and keeps earlier pages in server order',()=>{
    const earlier=[message(1,'user'),message(2,'assistant',{reply_to:1})];
    const latest=[message(3,'user'),message(4,'assistant',{reply_to:3,status:'pending',text:''})];
    const polled=[message(3,'user'),message(4,'assistant',{reply_to:3,text:'готово'})];
    const merged=mergeMessages(mergeMessages(latest,earlier),polled);
    assert.deepEqual(merged.map(item=>item.id),[1,2,3,4]);
    assert.equal(merged[3].status,'done');assert.equal(merged[3].text,'готово');
});
test('turns pair questions with their answers, keep a question without an answer and skip orphan answers',()=>{
    const turns=toTurns([message(2,'assistant',{reply_to:1}),message(3,'user'),message(4,'assistant',{reply_to:3,status:'error'}),message(5,'user')]);
    assert.deepEqual(turns.map(turn=>[turn.id,turn.answer?.id]),[[3,4],[5,undefined]]);
    assert.equal(turns[0].answer.status,'error');
});
test('client ids are unique and fit the server limit',()=>{
    const ids=new Set(Array.from({length:50},newClientId));
    assert.equal(ids.size,50);
    for(const id of ids)assert.ok(id.length<=64);
});

test('general chat suggests a user action for an old assistant-authored request and preserves genuine questions',()=>{
    const legacy='Назовите 2–3 компании, которые вы считаете прямыми конкурентами, и я соберу по ним события за последние 30 дней.';
    const action='Хочу указать конкурентов для поиска событий';
    const question='Назовите конкурентов, упомянутых в этой новости.';
    const options=[legacy,action,question,'Какие события важны для нашей компании?'];
    assert.deepEqual(followupQuestions(options,true),[action,question,options[3]]);
    assert.deepEqual(followupQuestions(options,false),options.slice(0,3));
    assert.equal(options[0],legacy);
});
