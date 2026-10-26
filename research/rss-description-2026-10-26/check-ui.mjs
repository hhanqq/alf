import {createRequire} from 'node:module';import {writeFile} from 'node:fs/promises';
const {chromium,expect}=createRequire(process.cwd()+'/prototype/alf-git/ui-kit/package.json')('@playwright/test');
const folder=process.cwd()+'/research/rss-description-2026-10-26';
const report={passed:false,cases:[],errors:[]};const browser=await chromium.launch({channel:'chrome',headless:true});
try {
 const context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'});
 const summary='Заказчик может поручить проверку работ сторонней организации. Это строительный контроль, а не проектирование.';
 const raw='Заказчик вправе привлечь стороннюю организацию для проверки соответствия выполняемых строительных работ проектной документации. Такая проверка относится к строительному контролю и не является архитектурно-строительным проектированием. В письме от 23.09.2026 № 22673-ОГ/18 Минстрой России пояснил: Застройщик или технический заказчик вправе организовать такую проверку.';
 let status='missing',polls=0,posts=0,gets=0,mode='normal';
 const item={published_at:new Date().toISOString(),source:'Проверочный источник',source_id:'fixture',url:'https://example.org/article',score:1,relevance:{reasons:[],matched:[]},factors:[],event_type:'regulation',sources:1,story_id:999701,news_id:999702,title:'Минстрой разъяснил требования к проверке строительных работ на соответствие проектной документации',summary:raw,insight_id:null,assessment:null};
 await context.route('**/api/**',async route=>{
  const request=route.request(),url=new URL(request.url());const reply=(data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
  if(url.pathname==='/api/me')return reply({id:777,login:'fixture',display_name:'',role:'chief_accountant',role_title:'Главный бухгалтер',company_id:'U_9250',company:'Строительство',region:'Москва',role_selected:true});
  if(url.pathname==='/api/session/roles')return reply({roles:[{id:'chief_accountant',title:'Главный бухгалтер',description:'Налоги и отчётность'}],selected:'chief_accountant'});
  if(url.pathname==='/api/session/companies')return reply([{id:'U_9250',title:'Строительство',selected:true}]);
  if(url.pathname==='/api/profile')return reply({company_id:'U_9250',text:'Строительство',features:{company_id:'U_9250',okved:'42.99',okved_name:'Строительство',region:'Москва',products:[],fts_countries:[],assumed_currencies:[],payment_recipients:[],payment_senders:[],okved_code:'42.99',okved_section:'F',okved_section_name:'Строительство',group_size:0,linked_companies:0,revenue_rub:1},exposures:[]});
  if(url.pathname==='/api/backdrop')return reply({period_hours:24,from:new Date().toISOString(),to:new Date().toISOString(),total:0,assessed:0,unknown:0,risks:0,opportunities:0,preparing:0,failed:0,tone:'unknown',label:'Пока нет значимых событий',entries:[]});
  if(url.pathname==='/api/feed')return reply([item]);
  if(url.pathname==='/api/home/prepare'||url.pathname==='/api/home/preparation')return reply({status:'done',total:1,completed:1,failed:0,pending:0,story_ids:[item.story_id],failed_story_ids:[]});
  if(url.pathname.endsWith('/preview')){
   if(request.method()==='GET')gets++;
   if(request.method()==='POST'){posts++;status='pending';polls=0;}
   else if(status==='pending'&&++polls>=2)status='ready';
   return reply({origin:'ai',status:mode==='malformed'?'ready':mode==='error'?'error':mode==='insufficient'?'insufficient':status,summary:mode==='malformed'?raw:status==='ready'?summary:undefined,news_id:item.news_id,reason:mode==='insufficient'?'title_only':undefined});
  }
  if(!['GET','HEAD','OPTIONS'].includes(request.method()))throw Error('Unexpected paid call '+url.pathname);
  return reply([]);
 });
 const page=await context.newPage();page.on('pageerror',e=>report.errors.push(e.stack??e.message));
 await page.goto('http://localhost:8080/#/analytics');
 const lead='Заказчик вправе привлечь стороннюю организацию для проверки соответствия выполняемых строительных работ проектной документации.';
 await expect(page.locator('.news-card-preview>p')).toHaveText(lead,{timeout:30000});
 expect(posts).toBe(0);expect(gets).toBe(0);
 await page.locator('.news-card-preview').getByRole('button',{name:'Читать описание целиком'}).click();
 await expect(page.locator('.news-card-preview>p')).toHaveText(raw);
 await page.locator('.news-card-preview').getByRole('button',{name:'Свернуть описание'}).click();
 await expect(page.locator('.news-card-preview>p')).toHaveText(lead);
 await page.reload();await expect(page.locator('.news-card-preview>p')).toHaveText(lead,{timeout:30000});expect(posts).toBe(0);expect(gets).toBe(0);
 report.cases.push({nativeRssImmediate:true,zeroPreviewRequests:true,fullSourceDisclosure:true,reloadZeroRequests:true});
 for(const width of [1440,390,320]){
  await page.setViewportSize({width,height:1000});
  const bounds=await page.locator('.news-card-preview').evaluate(el=>{const style=getComputedStyle(el),r=el.getBoundingClientRect(),parent=el.parentElement.getBoundingClientRect();return {height:r.height,clamp:style.webkitLineClamp,overflow:style.overflow,inside:r.left>=parent.left&&r.right<=parent.right,noEllipsis:!/[.…]{2,}|…/.test(el.textContent),pageOverflow:document.documentElement.scrollWidth>innerWidth};});
  expect(bounds.inside).toBe(true);expect(bounds.noEllipsis).toBe(true);expect(bounds.overflow).toBe('visible');expect(bounds.pageOverflow).toBe(false);
  await page.locator('.home-priority').screenshot({path:folder+`/rss-${width}.png`});report.cases.push({width,...bounds});
 }
 item.summary='Единственное предложение '+ 'очень '.repeat(50)+'длинное.';
 await page.reload();await expect(page.locator('.news-card-preview').getByRole('button',{name:'Описание источника',exact:true})).toBeVisible();expect(posts).toBe(0);expect(gets).toBe(0);
 await page.locator('.news-card-preview').getByRole('button',{name:'Описание источника',exact:true}).click();await expect(page.locator('.news-card-preview>p')).toHaveText(item.summary);
 report.cases.push({longFirstSentenceDisclosure:true,noAiForLongRss:true});
 item.summary=item.title+'.';
 await page.reload();await expect(page.getByText('Готовим краткий пересказ',{exact:true})).toBeVisible();
 await expect(page.locator('.news-card-preview')).toHaveText(summary,{timeout:12000});expect(posts).toBe(1);
 await page.reload();await expect(page.locator('.news-card-preview')).toHaveText(summary,{timeout:30000});expect(posts).toBe(1);
 report.cases.push({duplicateHeadlineUsesAi:true,reloadCached:true});
 item.summary='';
 mode='error';await page.reload();await expect(page.locator('.news-card-preview')).toContainText('Краткий пересказ пока недоступен.');expect(posts).toBe(1);
 mode='normal';status='error';await page.locator('.news-card-preview').getByRole('button',{name:'Повторить',exact:true}).click();await expect(page.locator('.news-card-preview')).toHaveText(summary,{timeout:12000});expect(posts).toBe(2);
 mode='insufficient';await page.reload();await expect(page.locator('.news-card-preview')).toContainText('Доступен только заголовок');await expect(page.locator('.news-card-preview').getByRole('link',{name:'Открыть источник',exact:true})).toBeVisible();expect(posts).toBe(2);
 mode='malformed';await page.reload();await expect(page.locator('.news-card-preview')).toContainText('Краткий пересказ пока недоступен.');await expect(page.locator('.news-card-preview')).not.toContainText(raw);expect(posts).toBe(2);
 report.cases.push({explicitRetry:true,noAutomaticFailureRetry:true,insufficient:true,invalidModelOutputNotDisplayed:true});
 report.passed=!report.errors.length;
}catch(error){report.error=(error.stack??String(error)).replace(/cookie: [^\n]*/gi,'cookie: [redacted]');for(const page of browser.contexts().flatMap(context=>context.pages())){report.body=await page.locator('body').innerText();await page.screenshot({path:folder+'/failure.png'}).catch(()=>{});}}finally{await browser.close();await writeFile(folder+'/ui-verification.json',JSON.stringify(report,null,2)+'\n');}
console.log(JSON.stringify(report));if(!report.passed)process.exitCode=1;
