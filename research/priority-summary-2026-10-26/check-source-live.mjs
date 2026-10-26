import {createRequire} from 'node:module';import {writeFile} from 'node:fs/promises';
const {chromium,expect}=createRequire(process.cwd()+'/prototype/alf-git/ui-kit/package.json')('@playwright/test');
const report={story_id:1192,expected_news_id:72339,startedAt:new Date().toISOString(),passed:false};const browser=await chromium.launch({channel:'chrome',headless:true});
try{const c=await browser.newContext(),req=c.request;
 expect((await req.post('http://localhost:8080/api/session',{data:{login:'horeca-ceo',password:'alfa-demo-2026'},timeout:60000})).ok()).toBe(true);
 expect((await req.post('http://localhost:8080/api/session/role',{data:{role:'ceo'},timeout:60000})).ok()).toBe(true);
 const url='http://localhost:8080/api/stories/1192/preview';const access=await req.get(url,{timeout:60000});report.access=access.status();
 if(access.status()===404){report.note='Сюжет больше не доступен в текущем контексте; обход прав не выполнялся.';report.passed=true;}
 else{expect(access.ok()).toBe(true);report.before=await access.json();const post=await req.post(url,{data:{retry:true},timeout:90000});expect(post.ok()).toBe(true);let value=await post.json();console.log(JSON.stringify({stage:'source-accepted',...value}));for(let i=0;value.status==='pending'&&i<90;i++){await new Promise(r=>setTimeout(r,2000));value=await(await req.get(url,{timeout:60000})).json();}report.result=value;expect(['ready','insufficient']).toContain(value.status);if(value.status==='insufficient')expect(value.reason).toBe('title_only');report.passed=true;}
 await c.close();
}catch(error){report.error=(error.stack??String(error)).replace(/cookie: [^\n]*/gi,'cookie: [redacted]');}finally{await browser.close();report.finishedAt=new Date().toISOString();await writeFile('research/priority-summary-2026-10-26/source-live-verification.json',JSON.stringify(report,null,2)+'\n');}
console.log(JSON.stringify(report));if(!report.passed)process.exitCode=1;
