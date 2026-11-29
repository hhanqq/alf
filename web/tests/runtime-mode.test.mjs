import test from 'node:test';
import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
import {stripTypeScriptTypes} from 'node:module';
import {canGenerate,modeCacheKey,requiresLiveMode,assertLiveMode} from '../src/runtime-mode.ts';

test('Model work requires an authenticated live session',()=>{
 for(const me of [null,undefined,{}, {mode:'saved'}]){assert.equal(canGenerate(me),false);assert.throws(()=>assertLiveMode(me),{name:'ModeUnavailableError'});}
 assert.equal(canGenerate({mode:'live'}),true);
 assert.equal(canGenerate({id:1}),true);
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
 const source=(await readFile(new URL('../src/api.ts',import.meta.url),'utf8')).replace("from './runtime-mode.ts'",`from '${new URL('../src/runtime-mode.ts',import.meta.url).href}'`);
 const js=stripTypeScriptTypes(source,{mode:'strip'});
 return import(`data:text/javascript;base64,${Buffer.from(js+'\n// '+Math.random()).toString('base64')}`);
}
test('The API client migrates a saved session once before loading live data',async()=>{
 const original=globalThis.fetch,calls=[];
 let user={id:1,company_id:'C1',role:'cfo',mode:'saved',saved_at:'2026-10-26T10:00:00Z'};
 globalThis.fetch=async(path,options={})=>{
  calls.push({path,options});
  if(path==='/api/session/mode')user={id:user.id,company_id:user.company_id,role:user.role,mode:'live'};
  return Response.json(path==='/api/me'||path==='/api/session/mode'?user:{});
 };
 try{
  const {api,runInsight}=await apiClient();
  await assert.rejects(api.prepareHome({}),{name:'ModeUnavailableError'});
  await assert.rejects(runInsight(7,false,()=>{}),{name:'ModeUnavailableError'});
  assert.equal(calls.length,0);
  assert.deepEqual(await Promise.all([api.me(),api.me()]),[user,user]);
  assert.deepEqual(calls.map(call=>call.path),['/api/me','/api/me','/api/session/mode']);
  const migration=calls.at(-1).options;
  assert.equal(migration.method,'POST');
  assert.deepEqual(JSON.parse(migration.body),{mode:'live'});
  assert.equal(migration.headers.get('X-Alfa-Mode'),'saved');
  assert.equal(migration.headers.get('X-Alfa-Saved-At'),'2026-10-26T10:00:00Z');
  await api.me();
  await api.feed();
  await api.prepareHome({});
  assert.equal(calls.filter(call=>call.path==='/api/session/mode').length,1);
  for (const {options} of calls.slice(-2)) {
   assert.equal(options.headers.get('X-Alfa-Mode'),'live');
   assert.equal(options.headers.has('X-Alfa-Saved-At'),false);
  }
 }finally{globalThis.fetch=original;}
});

test('A public viewer stays in the read-only snapshot when the session is restored', async t => {
 const user = {id:2, company_id:'C1', role:'cfo', mode:'saved', saved_at:'2026-11-29T10:00:00Z', viewer:true};
 const calls=[];
 t.mock.method(globalThis,'fetch',async path=>{
  calls.push(path);
  return Response.json(path==='/api/me'?user:{excerpts:[],matched:false});
 });
 const {api}=await apiClient();
 assert.deepEqual(await api.me(),user);
 await api.publicChat('Что произошло?');
 assert.deepEqual(calls,['/api/me','/api/public/chat']);
});
