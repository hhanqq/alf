import test from 'node:test';
import assert from 'node:assert/strict';
import {importantNewsNotifications,isUnreadNotification,mergeCenterNotifications,notificationScope,notificationVersion,parseReadNotifications,safeNotificationHref,validCenterNotification} from '../src/notification-center-model.ts';

const item=(overrides={})=>({id:'insight:7:ready',kind:'insight',status:'ready',title:'Разбор готов',description:'Изменение условий поставок',occurred_at:'2026-10-26T11:00:00Z',href:'#/assistant/7',...overrides});
test('Only existing internal destinations can be opened, never external or malformed URLs',()=>{
 for(const href of ['#/assistant/7','#/assistant?collection=2','#/report?prepared=report-abc-123','#/report?prepared=report-abc&collection=2','#/calendar/cbr-key-rate'])assert.equal(safeNotificationHref(href),true,href);
 for(const href of ['https://example.org','#/assistant/-1','#/assistant?collection=2&url=evil','#/report?prepared=..%2Fevil','javascript:alert(1)','#/report?prepared=a?url=bad','#/calendar/<script>'])assert.equal(safeNotificationHref(href),false,href);
 assert.equal(validCenterNotification(item()),true);assert.equal(validCenterNotification(item({occurred_at:'invalid'})),false);
});
test('Read preparation cannot hide a later completed result; context includes role, mode and snapshot',()=>{
 const pending=item({status:'preparing'}),read=new Set([notificationVersion(pending)]);
 assert.equal(isUnreadNotification(pending,read),false);assert.equal(isUnreadNotification(item(),read),true);
 read.add(notificationVersion(item()));assert.equal(isUnreadNotification(item(),read),false);
 const me={id:1,company_id:'C1',role:'cfo',mode:'saved',saved_at:'2026-10-26T11:00:00Z'};
 for(const changed of [{id:2},{company_id:'C2'},{role:'ceo'},{mode:'live'},{saved_at:'2026-10-25T11:00:00Z'}])assert.notEqual(notificationScope(me),notificationScope({...me,...changed}));
 assert.equal(parseReadNotifications('invalid').size,0);assert.deepEqual([...parseReadNotifications('[null,"a",5,"a"]')],['a']);
});
test('Important news needs a ready confirmed relation and actual risk/opportunity evidence',()=>{
 const entry={story_id:7,news_id:17,title:'Проверенная новость',published_at:'2026-10-26T11:00:00Z',insight_id:1,state:'ready',relation_status:'confirmed',tone:'risk',risks:['Возможный рост затрат'],opportunities:[]};
 assert.equal(importantNewsNotifications([entry]).length,1);
 for(const changed of [{relation_status:'unconfirmed'},{relation_status:undefined},{state:'preparing'},{tone:'unknown'},{risks:[]}])assert.equal(importantNewsNotifications([{...entry,...changed}]).length,0);
 assert.equal(importantNewsNotifications(Array.from({length:10},(_,i)=>({...entry,news_id:i+1}))).length,3);
});
test('Merge is bounded, sorted and stable across polls; bad records cannot become unread items',()=>{
 const older=item({occurred_at:'2026-10-25T11:00:00Z'}),newer=item();
 const merged=mergeCenterNotifications([older],[newer,item({id:'answer:8',href:'https://example.org'})]);
 assert.equal(merged.length,1);assert.deepEqual(merged[0],newer);
 assert.equal(mergeCenterNotifications(Array.from({length:90},(_,i)=>item({id:`job:${i}`}))).length,50);
});
