import {createRequire} from 'node:module';import {writeFile} from 'node:fs/promises';
const {chromium,expect}=createRequire(process.cwd()+'/prototype/alf-git/ui-kit/package.json')('@playwright/test');
const dir=process.cwd()+'/research/priority-summary-2026-10-26';const report={startedAt:new Date().toISOString(),passed:false};
const browser=await chromium.launch({channel:'chrome',headless:true});
try{
 const context=await browser.newContext({reducedMotion:'reduce',viewport:{width:1440,height:1000}}),req=context.request;
 expect((await req.post('http://localhost:8080/api/session',{data:{login:'infra',password:'alfa-demo-2026'},timeout:60000})).ok()).toBe(true);
 expect((await req.post('http://localhost:8080/api/session/role',{data:{role:'chief_accountant'},timeout:60000})).ok()).toBe(true);
 const url='http://localhost:8080/api/stories/1268/preview';
 let response=await req.get(url,{timeout:60000}),value=await response.json();expect(response.ok()).toBe(true);
 report.before=value;
 const post=await req.post(url,{data:{retry:value.status==='error'||value.status==='insufficient'},timeout:90000});expect(post.ok()).toBe(true);value=await post.json();
 console.log(JSON.stringify({stage:'accepted',...value}));
 for(let i=0;value.status==='pending'&&i<100;i++){await new Promise(r=>setTimeout(r,2000));value=await(await req.get(url,{timeout:60000})).json();}
 report.generated=value;expect(value.status).toBe('ready');expect(Array.from(value.summary).length).toBeLessThanOrEqual(140);expect(/[.…]{2,}|…/.test(value.summary)).toBe(false);expect(/[.!?][»”"')]*$/.test(value.summary)).toBe(true);
 const repeated=await(await req.post(url,{data:{},timeout:60000})).json();expect(repeated.summary).toBe(value.summary);report.cached=true;
 // Preview itself is real; isolate unrelated home preparations from this bounded UI test.
 await context.route('**/api/home/prepare',route=>route.fulfill({contentType:'application/json',body:JSON.stringify({status:'done',total:0,completed:0,failed:0,pending:0,story_ids:[],failed_story_ids:[]})}));
 const lead=await(await req.get('http://localhost:8080/api/feed?story_id=1268&limit=1',{timeout:60000})).json();expect(lead[0].news_id).toBe(value.news_id);
 await context.route('**/api/feed?*',route=>route.fulfill({contentType:'application/json',body:JSON.stringify(lead)}));
 const page=await context.newPage();await page.goto('http://localhost:8080/#/analytics');await expect(page.locator('.news-card-preview')).toHaveText(value.summary,{timeout:60000});
 await page.locator('.home-priority').screenshot({path:dir+'/live-card-1440.png'});report.chars=Array.from(value.summary).length;report.passed=true;
}catch(error){report.error=(error.stack??String(error)).replace(/cookie: [^\n]*/gi,'cookie: [redacted]');}finally{await browser.close();report.finishedAt=new Date().toISOString();await writeFile(dir+'/live-verification.json',JSON.stringify(report,null,2)+'\n');}
console.log(JSON.stringify(report));if(!report.passed)process.exitCode=1;
