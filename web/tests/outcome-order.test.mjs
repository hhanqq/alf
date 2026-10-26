import test from 'node:test';
import assert from 'node:assert/strict';
import {interleaveOutcomes} from '../src/components/outcome-order.ts';

test('The first opportunity is read after the first risk even when risks are longer',()=>{
 const risks=[{text:'Риск 1',sources:['a']},{text:'Риск 2',sources:['b']},{text:'Риск 3',sources:['c']}];
 const opportunities=[{text:'Возможность 1',sources:['d']},{text:'Возможность 2',sources:['e']}];
 const result=interleaveOutcomes(risks,opportunities);
 assert.deepEqual(result.map(item=>item.kind),['risk','opportunity','risk','opportunity','risk']);
 assert.deepEqual(result.filter(x=>x.kind==='risk').map(x=>x.claim),risks);
 assert.deepEqual(result.filter(x=>x.kind==='opportunity').map(x=>x.claim),opportunities);
 for(const original of [...risks,...opportunities])assert.equal(result.find(x=>x.claim===original)?.claim,original);
});
test('An unequal number of opportunities never drops claims, sources or conditions',()=>{
 const risk={text:'Риск при условии А',sources:['r'],kind:'fact'};
 const opportunities=Array.from({length:4},(_,i)=>({text:`Возможность ${i} при условии Б`,sources:[`o${i}`],kind:'model'}));
 const before=JSON.stringify({risk,opportunities});
 const result=interleaveOutcomes([risk],opportunities);
 assert.equal(result.length,5);
 assert.deepEqual(result.map(x=>x.claim),[risk,...opportunities]);
 assert.equal(JSON.stringify({risk,opportunities}),before);
});
test('A missing category remains empty, without placeholders or invented opposing claims',()=>{
 assert.deepEqual(interleaveOutcomes([],['возможность']),[{kind:'opportunity',claim:'возможность'}]);
 assert.deepEqual(interleaveOutcomes(['риск'],[]),[{kind:'risk',claim:'риск'}]);
 assert.deepEqual(interleaveOutcomes([],[]),[]);
});
