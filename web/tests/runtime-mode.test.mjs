import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {stripTypeScriptTypes} from 'node:module';
import {canGenerate,modeCacheKey,requiresLiveMode,assertLiveMode} from '../src/runtime-mode.ts';

test('Unknown and saved modes fail closed; only explicit live permits model work',()=>{
 for(const me of [null,undefined,{}, {mode:'saved'}]){assert.equal(canGenerate(me),false);assert.throws(()=>assertLiveMode(me),{name:'ModeUnavailableError'});}
 assert.equal(canGenerate({mode:'live'}),true);
 assert.notEqual(modeCacheKey({mode:'live'}),modeCacheKey({mode:'saved'}));
 assert.notEqual(modeCacheKey({mode:'saved',saved_at:'2026-10-26T10:00:00Z'}),modeCacheKey({mode:'saved',saved_at:'2026-10-26T11:00:00Z'}));
});
test('Every model/source POST is guarded; cached reads, local snapshots and feedback remain available',()=>{
 for(const path of ['/api/home/prepare','/api/stories/7/preview','/api/stories/7/insight?refresh=1','/api/insights/7/chat','/api/analytics/docs/bank-reference/chat','/api/news/research','/api/news/research/7/select','/api/collections/7/messages','/api/conversations/7/messages','/api/manual-events']){
  assert.equal(requiresLiveMode(path,'POST'),true,path);assert.equal(requiresLiveMode(path,'GET'),false,path);
 }
 for(const path of ['/api/session','/api/session/mode','/api/session/company','/api/session/role','/api/collections','/api/conversations','/api/insights/7/feedback'])assert.equal(requiresLiveMode(path,'POST'),false,path);
});

// Exercise the real API client with mocked fetch. Rewrite only its local runtime import
// so Node can execute the browser TypeScript module without a development server.
async function apiClient(){
 const source=(await readFile(new URL('../src/api.ts',import.meta.url),'utf8')).replace("from './runtime-mode'",`from '${new URL('../src/runtime-mode.ts',import.meta.url).href}'`);
 const js=stripTypeScriptTypes(source,{mode:'strip'});
 return import(`data:text/javascript;base64,${Buffer.from(js+'\n// '+Math.random()).toString('base64')}`);
}
test('Saved/unknown API paths never reach fetch; ready GETs and explicit mode switching work',async()=>{
 const original=globalThis.fetch,calls=[];
 let user={id:1,company_id:'C1',role:'cfo',mode:'saved',saved_at:'2026-10-26T10:00:00Z'};
 globalThis.fetch=async(path,options={})=>{calls.push({path,options});return new Response(JSON.stringify(path==='/api/me'||path==='/api/session/mode'?user:{}),{status:200,headers:{'Content-Type':'application/json'}});};
 try{
  const {api,runInsight}=await apiClient();
  await assert.rejects(api.prepareHome({}),{name:'ModeUnavailableError'});
  await assert.rejects(runInsight(7,false,()=>{}),{name:'ModeUnavailableError'});
  assert.equal(calls.length,0);
  await api.me();calls.length=0;
  const blocked=[()=>api.bankMaterialChat('bank-reference','Вопрос',[]),()=>api.prepareHome({}),()=>api.prepareCardPreview(7),()=>api.researchNews({query:'Ставка Банка России',request_id:'test'}),()=>api.selectResearchNews(7,{candidate:0}),()=>api.askCollection(7,'Вопрос','id'),()=>api.createManualEvent({text:'Событие',request_id:'id'})];
  if(api.askConversation)blocked.push(()=>api.askConversation(7,'Вопрос','id'));
  if(api.chat)blocked.push(()=>api.chat(7,'Вопрос',[]));
  for(const action of blocked)await assert.rejects(action(),{name:'ModeUnavailableError'});
  assert.equal(calls.length,0);
  await api.recommendedBankMaterial();await api.bankMaterial('bank-reference');await api.feed();await api.insight(7);await api.profile();await api.market('key_rate');await api.cardPreview(7);await api.collection(7);
  assert.ok(calls.every(call=>!call.options.method||call.options.method==='GET'));
  assert.ok(calls.every(call=>call.options.headers.get('X-Alfa-Mode')==='saved'&&call.options.headers.get('X-Alfa-Saved-At')===user.saved_at));
  await api.feedback(7,1,'');await api.createCollection([7],'Подборка','id');
  user={...user,mode:'live',saved_at:undefined};await api.sessionMode('live');
  await api.prepareHome({});
  assert.equal(calls.at(-1).options.headers.get('X-Alfa-Mode'),'live');assert.equal(calls.at(-1).options.headers.has('X-Alfa-Saved-At'),false);
 }finally{globalThis.fetch=original;}
});
