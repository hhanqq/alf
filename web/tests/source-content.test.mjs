import test from 'node:test';
import assert from 'node:assert/strict';
import {sourceContentLabel} from '../src/components/source-content.ts';
test('Only an available complete external article is labelled full',()=>{
 const full={kind:'news',content_scope:'full',content_status:'available',content_origin:'web'};
 assert.match(sourceContentLabel(full),/полный текст/);
 for(const changed of [{content_truncated:true},{content_status:'restricted'},{content_status:'unavailable'},{content_origin:'user'}]){
  assert.doesNotMatch(sourceContentLabel({...full,...changed}),/Доступен полный/);
 }
 assert.equal(sourceContentLabel({...full,content_scope:'unknown'}),null);
 assert.equal(sourceContentLabel({kind:'news'}),null);
 assert.equal(sourceContentLabel({...full,kind:'analytics'}),null);
});
