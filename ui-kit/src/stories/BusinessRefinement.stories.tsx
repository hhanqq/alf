import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { SourceLogo } from '../components/SourceLogo';
import sourceCatalog from '../components/catalog-source-brands.json';
import { CountBadge } from '../components/CountBadge';
import { Welcome } from '../components/Welcome';
import { ResponseSources } from '../components/ResponseSources';
import { greeting } from '../components/greeting';
const meta={title:'Проектные компоненты/UI5 · рабочие состояния',parameters:{layout:'fullscreen',docs:{description:{component:'Компоненты действующего прототипа. Канонические исходники синхронизируются scripts/sync-prototype.mjs. Издатель определяется по ID, официальному домену и названию; логотип не является оценкой достоверности. Счётчики нейтральные, приветствие — официальное, по местному времени.'}}}} satisfies Meta;
export default meta;
type Story=StoryObj<typeof meta>;
const brands=[['rbc','РБК'],['interfax','Интерфакс'],['kommersant','Коммерсантъ'],['vedomosti','Ведомости'],['tass','ТАСС'],['prime','ПРАЙМ'],['finam','Финам'],['lenta','Lenta.ru'],['cbr','Банк России'],['government','Правительство России'],['moex','Московская биржа'],['alfabank','Альфа-Банк'],['demo','Демо-новости'],['unknown','Неизвестный источник'],['manual','Добавлено вами']];
export const Publishers:Story={name:'Издатели · настоящие логотипы',render:()=> <div style={{padding:24,display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(220px,1fr))',gap:20}}>{brands.map(([id,name])=><div key={id} style={{display:'flex',gap:12,alignItems:'center',fontSize:14}}><SourceLogo source={name} sourceId={id} size={40}/>{name}</div>)}</div>};
const newPublishers=[['auto-components','Автокомпоненты'],['road-news','РОАД'],['fishnews','Fishnews'],['agroinvestor-news','Агроинвестор'],['infranews','InfraNews'],['oborot','Оборот.ру'],['mintrud-news','Минтруд России'],['garant-news','ГАРАНТ.РУ'],['buh-news','БУХ.1С'],['hr-portal','HR-Portal'],['procurement-gkgz','Госзакупки.ру'],['energyland','Energyland'],['autostat-news','Автостат'],['abreview-news','АвтоБизнесРевю'],['gruzovoy','Грузовики'],['retailer','Retailer'],['agroexpert','Агроэксперт'],['foodretail','Foodretail'],['meatinfo','Meatinfo'],['milknet','Milknet'],['asninfo','АСН-инфо'],['nopriz','НОПРИЗ'],['klerk','Клерк'],['new-retail','New Retail'],['sostav','Sostav'],['tks-news','TKS']];
export const NewPublishers:Story={name:'Новые издатели · все 26 логотипов',render:()=> <div style={{padding:24,display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(240px,1fr))',gap:20}}>{newPublishers.map(([id,name])=><div key={id} style={{display:'flex',gap:12,alignItems:'center',fontSize:14}}><SourceLogo source={name} sourceId={id} size={40}/><span style={{flex:1}}>{name}</span><SourceLogo source={name} sourceId={id} size={18}/></div>)}</div>};
export const CatalogPublishers:Story={name:'Полный каталог · 151 источник',render:()=> <div style={{padding:24,display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(260px,1fr))',gap:20}}>{sourceCatalog.sources.map(({id,name,url})=><div key={id} style={{display:'flex',gap:12,alignItems:'center',fontSize:14}} data-source-id={id}><SourceLogo source={name} sourceId={id} url={url} size={40}/><span style={{flex:1,minWidth:0}}>{name}</span><SourceLogo source={name} sourceId={id} url={url} size={18}/></div>)}</div>};
export const Counts:Story={name:'Счётчики · 0, 1, 19, 100, 1000',render:()=> <div style={{padding:24,display:'flex',gap:24,alignItems:'center'}}>{[0,1,19,100,1000].map(value=><CountBadge key={value} value={value}/>)}</div>};
export const Greeting:Story={name:'Вход · приветствие и красный диск',render:function Demo(){const [active,setActive]=useState(true);return active?<Welcome name='Анна' onDone={()=>setActive(false)}/>:<div style={{padding:40}}><p>Переход в кабинет выполнен.</p><button onClick={()=>setActive(true)}>Повторить приветствие</button></div>;}};
export const TimeOfDay:Story={name:'Обращение · время суток',render:()=> <div style={{padding:24,display:'grid',gap:16}}>{[2,8,14,20].map(hour=><div key={hour}><strong>{String(hour).padStart(2,'0')}:00</strong> · {greeting(new Date(2026,9,25,hour))}</div>)}</div>};

export const AnswerSources:Story={name:'Источники ответа · компактные таблетки',render:function Demo(){
 const [active,setActive]=useState<string|null>(null);
 return <div style={{padding:24,maxWidth:960,fontFamily:'var(--font-family-system, sans-serif)'}}><p>Демонстрация раскрытия источников. Два фрагмента одного документа объединены.</p><ResponseSources panelId='source-example' activeRef={active} onSelect={setActive} sources={{
  'demo:1':{ref:'demo:1',kind:'analytics',title:'Пример аналитического материала Альфа-Банка',date:'2026-07-31',page:1,text:'Первый фрагмент документа. Демонстрационные данные.'},
  'demo:2':{ref:'demo:2',kind:'forecast',title:'Пример аналитического материала Альфа-Банка',date:'2026-07-31',page:2,text:'Второй фрагмент того же документа. Все исходные ссылки сохраняются.'},
  'demo:3':{ref:'demo:3',kind:'market',title:'Банк России: официальный курс валют',date:'2026-10-24',url:'https://www.cbr.ru/currency_base/daily/',text:'Пример карточки источника со ссылкой на публикацию.'}
 }}/></div>;
}};
