import test from 'node:test';
import assert from 'node:assert/strict';
import {api,runInsight} from '../src/api.ts';
import {partialInsight} from '../src/components/analysis-progress-model.ts';
const source={ref:'news:7',kind:'news',title:'Публикация',text:'Полная формулировка с условием.'};
const section={story_id:224,section:'what_happened',claims:[{kind:'fact',text:'Полная формулировка с условием.',sources:['news:7']}],sources:{'news:7':source}};
const story={story_id:224,news_id:7,title:'Событие',summary:'Описание',source:'Издатель',url:'https://example.org',published_at:'2026-10-25'};
const sse=(event,data)=>new TextEncoder().encode(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`);

test.before(async () => {
    const originalFetch = globalThis.fetch;
    try {
        globalThis.fetch = async () => Response.json({id:1,company_id:'C1',role:'cfo',mode:'live'});
        await api.me();
    } finally {
        globalThis.fetch = originalFetch;
    }
});

test('partial view contains only received facts, preserves sources and has no persisted id',()=>{
    const view=partialInsight(story,section);
    assert.equal(view.id,0);assert.equal(view.insight.model,'pending');
    assert.deepEqual(view.insight.what_happened,section.claims);
    for(const field of ['why_it_matters','risks','opportunities','actions','bank_view'])assert.deepEqual(view.insight[field],[]);
    assert.deepEqual(view.sources,section.sources);
});
test('manual events, a different story and foreign refs cannot create a factual partial view',()=>{
    assert.equal(partialInsight({...story,is_manual:true},section),null);
    assert.equal(partialInsight(story,{...section,story_id:225}),null);
    assert.equal(partialInsight(story,{...section,claims:[{...section.claims[0],sources:['news:8']}]}),null);
    assert.equal(partialInsight(story,{...section,claims:[{...section.claims[0],kind:'model'}]}),null);
    assert.equal(partialInsight(story,{...section,sources:{'news:7':{...source,ref:'news:8'}}}),null);
});
test('a section is delivered while the SSE stream and final result are still pending',async t=>{
    let ctl;const stream=new ReadableStream({start(controller){ctl=controller;}});
    t.mock.method(globalThis,'fetch',async()=>new Response(stream));
    const received=[];let complete=false;
    const result=runInsight(224,false,()=>{},undefined,value=>received.push(value)).then(id=>{complete=true;return id;});
    const bytes=sse('section',section),split=bytes.findIndex(byte=>byte>=0xc0)+1;ctl.enqueue(bytes.slice(0,split));ctl.enqueue(bytes.slice(split));
    await new Promise(resolve=>setImmediate(resolve));
    assert.equal(received.length,1);assert.equal(complete,false);
    ctl.enqueue(sse('done',{insight_id:91,cached:false}));ctl.close();
    assert.equal(await result,91);
});
test('cached done does not manufacture sections or a loading sequence',async t=>{
    t.mock.method(globalThis,'fetch',async()=>new Response(sse('done',{insight_id:91,cached:true})));
    let count=0;assert.equal(await runInsight(224,false,()=>{},undefined,()=>count++),91);assert.equal(count,0);
});
test('an error after facts preserves the delivered section and rejects completion',async t=>{
    const body=new ReadableStream({start(controller){controller.enqueue(sse('section',section));controller.enqueue(sse('error',{message:'Модель недоступна'}));controller.close();}});
    t.mock.method(globalThis,'fetch',async()=>new Response(body));const ready=[];
    await assert.rejects(runInsight(224,false,()=>{},undefined,event=>ready.push(event)),/Модель недоступна/);
    assert.equal(ready.length,1);assert.ok(partialInsight(story,ready[0]));
});
test('a section from another story is rejected before it can reach the UI',async t=>{
    t.mock.method(globalThis,'fetch',async()=>new Response(sse('section',{...section,story_id:225})));
    let count=0;await assert.rejects(runInsight(224,false,()=>{},undefined,()=>count++),/другому событию/);assert.equal(count,0);
});
