// Isolated UI fixtures. No model calls and no requests to the live application.
import {createServer} from 'node:http';
import {readFile} from 'node:fs/promises';
import {resolve,extname} from 'node:path';
const root=resolve('prototype/alf-git/web/dist');
let scenario='normal';
const stamp='2026-10-26T13:30:00Z';
const user={id:777,login:'notification-fixture',display_name:'Проверка уведомлений',company_id:'C1',company:'Проверочная компания',region:'Москва',role:'ceo',role_title:'Генеральный директор',role_selected:true,mode:'saved',saved_at:'2026-10-26T14:00:00Z'};
const features={company_id:'C1',okved_code:'42.99',okved_name:'Строительство',okved_section:'F',okved_section_name:'Строительство',revenue_rub:1,products:[],fts_countries:[],assumed_currencies:[],payment_recipients:[],payment_senders:[],group_size:0,linked_companies:0};
const feed={story_id:7,news_id:17,title:'Проверочная новость об условиях поставок',summary:'Материалы для проверки снимка отчёта.',source:'Проверочный источник',source_id:'fixture',url:'https://example.org/article',published_at:stamp,score:1,relevance:{score:1,components:{},matched:[],reasons:[]},factors:[],event_type:'regulation',sources:1,insight_id:null};
const jobs=[
 {id:'insight:1:ready',kind:'insight',status:'ready',title:'Разбор готов',description:'Как изменения валютного курса могут повлиять на закупки компании',occurred_at:stamp,href:'#/assistant/7'},
 {id:'collection:2:preparing',kind:'collection',status:'preparing',title:'Готовим общий обзор',description:'Подборка из 10 событий: поставки, спрос и стоимость финансирования',occurred_at:'2026-10-26T13:25:00Z',href:'#/assistant?collection=2'},
 {id:'answer:3:error',kind:'answer',status:'error',title:'Не удалось подготовить ответ',description:'Уточнение по условиям закупок',occurred_at:'2026-10-26T13:20:00Z',href:'#/assistant/9'},
];
createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');
 const send=(value,code=200)=>{res.writeHead(code,{'Content-Type':'application/json','Cache-Control':'no-store'});res.end(JSON.stringify(value));};
 if(url.pathname==='/fixture'){scenario=url.searchParams.get('scenario')??'normal';return send({scenario});}
 if(url.pathname.startsWith('/api/')){
  if(url.pathname==='/api/me')return send(user);
  if(url.pathname==='/api/session/roles')return send({roles:[{id:'ceo',title:'Генеральный директор',description:'Управление компанией'}],selected:'ceo'});
  if(url.pathname==='/api/session/companies')return send([{id:'C1',title:user.company,selected:true}]);
  if(url.pathname==='/api/profile')return send({company_id:'C1',text:'Проверочные данные интерфейса',features,exposures:[]});
  if(url.pathname==='/api/feed')return send([feed]);
  if(url.pathname==='/api/notifications')return scenario==='error'?send({error:'Fixture unavailable'},503):send({items:scenario==='empty'?[]:scenario==='complete'?jobs.map(item=>item.status==='preparing'?{...item,id:'collection:2:ready',status:'ready',title:'Общий обзор готов'}:item):scenario==='long'?Array.from({length:24},(_,i)=>({...jobs[0],id:`insight:${i}:ready`,description:i===0?'Очень длинный заголовок новости с важными условиями и подробностями, который должен полностью переноситься внутри панели уведомлений, не обрезая существенную информацию и не выходя за её края.':`Проверочный разбор ${i+1}`})):jobs});
  if(url.pathname==='/api/backdrop')return send({period_hours:24,from:stamp,to:stamp,total:0,assessed:0,related:0,risks:0,opportunities:0,unknown:0,preparing:0,failed:0,tone:'unknown',label:'Пока нет значимых событий',entries:[]});
  if(url.pathname==='/api/collections'||url.pathname==='/api/conversations')return send([]);
  return send([]);
 }
 const path=url.pathname==='/'?'index.html':decodeURIComponent(url.pathname).replace(/^\//,'');
 const file=resolve(root,path);if(!file.startsWith(root+'/')){res.writeHead(403);res.end();return;}
 try{const bytes=await readFile(file);res.writeHead(200,{'Content-Type':{'.html':'text/html','.js':'application/javascript','.css':'text/css','.woff2':'font/woff2','.png':'image/png','.svg':'image/svg+xml'}[extname(file)]??'application/octet-stream'});res.end(bytes);}catch{res.writeHead(404);res.end();}
}).listen(4188,'127.0.0.1',()=>console.log('Notification fixture http://127.0.0.1:4188'));
