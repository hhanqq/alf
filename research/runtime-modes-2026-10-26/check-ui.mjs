import {createRequire} from 'node:module';import {writeFile} from 'node:fs/promises';
const {chromium,expect}=createRequire(process.cwd()+'/prototype/alf-git/ui-kit/package.json')('@playwright/test');
const dir=process.cwd()+'/research/runtime-modes-2026-10-26';const report={passed:false,cases:[],errors:[]};const browser=await chromium.launch({channel:'chrome',headless:true});
try{
 const context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'});let authorized=false;const mutations=[];
 let me={id:777,login:'fixture',display_name:'Эксперт',role:'chief_accountant',role_title:'Главный бухгалтер',company_id:'U_9250',company:'Строительство',region:'Москва',role_selected:true,mode:'saved',saved_at:new Date().toISOString()};
 let item={published_at:new Date().toISOString(),source:'Источник проверки',source_id:'fixture',url:'https://example.org/article',score:1,relevance:{reasons:[],matched:[]},factors:[],event_type:'regulation',sources:1,story_id:999701,news_id:999702,title:'Изменился порядок проверки работ',summary:'Заказчик может поручить проверку независимой организации.',insight_id:42,assessment:null};
 const view={id:42,story_id:item.story_id,created_at:new Date().toISOString(),news:{id:item.news_id,title:item.title,summary:item.summary,source:item.source,url:item.url,published_at:item.published_at},insight:{headline:item.title,what_happened:[{text:item.summary,kind:'fact',sources:['news:999702']}],why_it_matters:[],risks:[],opportunities:[],actions:[],bank_view:[],confidence:.8,limitations:[],model:'provider-model',prompt_version:'current'},validation:{claims:1,dropped:0,problems:[]},sources:{'news:999702':{ref:'news:999702',kind:'news',title:item.title,text:item.summary,url:item.url,date:item.published_at}},trace:[],feedback:null};
 const feature={company_id:'U_9250',okved_code:'42.99',okved_name:'Строительство',okved_section:'F',okved_section_name:'Строительство',region:'Москва',products:[],fts_countries:[],assumed_currencies:[],payment_recipients:[],payment_senders:[],group_size:0,linked_companies:0,revenue_rub:1};
 await context.route('**/api/**',route=>{
  const req=route.request(),path=new URL(req.url()).pathname,method=req.method();const reply=(data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
  if(method==='POST'){mutations.push({path,mode:me.mode});if(path==='/api/session'){const data=req.postDataJSON();me.mode=data.mode;authorized=true;return reply(me);}if(path==='/api/session/mode'){me={...me,mode:req.postDataJSON().mode,saved_at:new Date().toISOString()};return reply(me);}if(path==='/api/home/prepare')return reply({status:'done',total:1,completed:1,failed:0,pending:0,story_ids:[item.story_id],failed_story_ids:[]});if(me.mode==='live'&&path.endsWith('/insight'))return reply({error:'Модель недоступна'},503);report.errors.push('Unexpected POST '+path+' in '+me.mode);return reply({error:'Unexpected call'},500);}
  if(path==='/api/me')return authorized?reply(me):reply({error:'Нужно войти'},401);
  if(path==='/api/session/roles')return reply({roles:[{id:'chief_accountant',title:'Главный бухгалтер',description:'Налоги и отчётность'}],selected:'chief_accountant'});
  if(path==='/api/session/companies')return reply([{id:'U_9250',title:'Строительство',selected:true}]);
  if(path==='/api/profile')return reply({company_id:'U_9250',text:'Строительство',features:feature,exposures:[]});
  if(path==='/api/feed')return reply([item]);
  if(path==='/api/backdrop')return reply({period_hours:24,from:new Date().toISOString(),to:new Date().toISOString(),total:0,assessed:0,unknown:0,risks:0,opportunities:0,preparing:0,failed:0,tone:'unknown',label:'Пока нет оценок',entries:[]});
  if(path==='/api/insights/42')return reply(view);
  if(path.startsWith('/api/market/'))return reply({market:{points:[]}});
  if(path.endsWith('/preview'))return reply({status:'missing',news_id:item.news_id});
  return reply([]);
 });
 const page=await context.newPage();page.on('pageerror',error=>report.errors.push(error.stack??error.message));await page.goto('http://127.0.0.1:4173/');
 await expect(page.getByRole('heading',{name:'Как открыть кабинет?',exact:true})).toBeVisible();
 const savedChoice=page.locator('.workspace-mode-option').filter({hasText:'Готовые данные'});await expect(savedChoice).toHaveAttribute('aria-pressed','true');
 for(const width of [1440,390,320]){await page.setViewportSize({width,height:1000});expect(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth)).toBe(false);await page.screenshot({path:dir+`/login-${width}.png`,fullPage:true});}
 await page.getByLabel('Пароль',{exact:true}).fill('fixture-password');await page.getByRole('button',{name:'Войти',exact:true}).click();await expect(page.locator('.workspace-mode-control')).toHaveText('Готовые данные');
 await expect(page.locator('.bank-home')).not.toContainText('2 524 550');await expect(page.locator('.bank-home')).toContainText('Банковские данные не подключены');
 await page.setViewportSize({width:1440,height:1000});await page.goto('http://127.0.0.1:4173/#/analytics');await expect(page.locator('.news-card-preview')).toHaveText(item.summary);await expect(page.getByText('Готовим краткий пересказ',{exact:true})).toHaveCount(0);
 expect(mutations.filter(m=>m.mode==='saved'&&!['/api/session','/api/session/mode'].includes(m.path))).toHaveLength(0);
 await page.goto(`http://127.0.0.1:4173/#/assistant/${item.story_id}`);await expect(page.getByRole('region',{name:'Разбор и переписка'})).toContainText(item.summary);await expect(page.getByPlaceholder('Что хотите узнать об этом событии?')).toBeDisabled();
 await page.screenshot({path:dir+'/saved-analysis-1440.png',fullPage:true});report.cases.push({startupTwoChoices:true,savedDefault:true,noFakeBalances:true,savedRssImmediate:true,readyAnalysisReadable:true,newQuestionDisabled:true,savedZeroGenerationRequests:true});
 item={...item,insight_id:null};await page.reload();await expect(page.getByRole('heading',{name:'Разбор ещё не сохранён'})).toBeVisible();await expect(page.getByRole('region',{name:'Разбор и переписка'})).toContainText(item.summary);expect(mutations.filter(m=>m.mode==='saved'&&!['/api/session','/api/session/mode'].includes(m.path))).toHaveLength(0);report.cases.push({uncachedEventHonest:true,noSilentGeneration:true});
 await page.locator('.workspace-mode-control').click();await expect(page.getByRole('heading',{name:'Как открыть кабинет?',exact:true})).toBeVisible();await page.locator('.workspace-mode-option').filter({hasText:'Живой сбор'}).click();await expect(page.locator('.workspace-mode-control')).toHaveText('Живой сбор');report.cases.push({modeSwitchPersistsOnServer:true});
 await page.reload();await expect(page.locator('.workspace-mode-control')).toHaveText('Живой сбор');report.cases.push({modeAfterReload:true});report.passed=!report.errors.length;
}catch(error){report.error=error.stack??String(error);for(const page of browser.contexts().flatMap(c=>c.pages())){await page.screenshot({path:dir+'/failure.png',fullPage:true}).catch(()=>{});report.body=(await page.locator('body').innerText()).slice(0,4500);}}finally{await browser.close();await writeFile(dir+'/ui-verification.json',JSON.stringify(report,null,2)+'\n');}
console.log(JSON.stringify(report));if(!report.passed)process.exitCode=1;
