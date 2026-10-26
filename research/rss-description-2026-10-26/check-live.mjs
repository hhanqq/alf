import {createRequire} from 'node:module';import {writeFile} from 'node:fs/promises';import {execFileSync} from 'node:child_process';
const {chromium,expect}=createRequire(process.cwd()+'/prototype/alf-git/ui-kit/package.json')('@playwright/test');
const dir=process.cwd()+'/research/rss-description-2026-10-26';const report={passed:false,startedAt:new Date().toISOString()};
const runs=()=>Number(execFileSync('docker',['exec','alfa-prototype-20261024-postgres-1','psql','-U','alf','-d','alf','-Atc',"select count(*) from agent_runs where kind='preview' and news_id=84995"],{encoding:'utf8'}).trim());
const browser=await chromium.launch({channel:'chrome',headless:true});
try{
 const context=await browser.newContext({reducedMotion:'reduce',viewport:{width:1440,height:1000}}),req=context.request;
 expect((await req.post('http://localhost:8080/api/session',{data:{login:'infra',password:'alfa-demo-2026'},timeout:60000})).ok()).toBe(true);
 expect((await req.post('http://localhost:8080/api/session/role',{data:{role:'chief_accountant'},timeout:60000})).ok()).toBe(true);
 const before=runs(),start=performance.now();const response=await req.get('http://localhost:8080/api/stories/1268/preview',{timeout:60000});
 const value=await response.json();expect(response.ok()).toBe(true);expect(value.status).toBe('ready');expect(value.origin).toBe('rss');expect(value.version).toBe('rss-description-v1');expect(value.summary).toContain('Заказчик вправе');
 report.api={status:value.status,origin:value.origin,version:value.version,chars:Array.from(value.summary).length,elapsedMs:Math.round(performance.now()-start)};
 const post=await req.post('http://localhost:8080/api/stories/1268/preview',{data:{retry:true},timeout:60000});expect(post.ok()).toBe(true);expect((await post.json()).summary).toBe(value.summary);
 const lead=await(await req.get('http://localhost:8080/api/feed?story_id=1268&limit=1',{timeout:60000})).json();expect(lead[0].news_id).toBe(value.news_id);
 let previewRequests=0;context.on('request',request=>{if(/\/api\/stories\/\d+\/preview/.test(new URL(request.url()).pathname))previewRequests++;});
 // Keep the selected real publication visible and avoid unrelated background assessments.
 await context.route('**/api/feed?*',route=>route.fulfill({contentType:'application/json',body:JSON.stringify(lead)}));
 await context.route('**/api/home/prepare',route=>route.fulfill({contentType:'application/json',body:JSON.stringify({status:'done',total:0,completed:0,failed:0,pending:0,story_ids:[],failed_story_ids:[]})}));
 const page=await context.newPage();await page.goto('http://localhost:8080/#/analytics');
 await expect(page.locator('.news-card-preview>p')).toContainText('Заказчик вправе',{timeout:60000});
 expect(previewRequests).toBe(0);await expect(page.getByText('Готовим краткий пересказ',{exact:true})).toHaveCount(0);
 await page.locator('.home-priority').screenshot({path:dir+'/live-rss-1440.png'});
 await page.reload();await expect(page.locator('.news-card-preview>p')).toContainText('Заказчик вправе',{timeout:60000});expect(previewRequests).toBe(0);
 report.previewRunsBefore=before;report.previewRunsAfter=runs();expect(report.previewRunsAfter).toBe(before);report.frontendPreviewRequests=previewRequests;report.rssImmediate=true;report.retryNoModel=true;report.passed=true;
}catch(error){report.error=error.stack??String(error);}finally{await browser.close();report.finishedAt=new Date().toISOString();await writeFile(dir+'/live-verification.json',JSON.stringify(report,null,2)+'\n');}
console.log(JSON.stringify(report));if(!report.passed)process.exitCode=1;
