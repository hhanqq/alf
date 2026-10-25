import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsBackdrop,NewsBackdropDetails,getNewsBackdrop,type BackdropItem,type BackdropFilter} from '../components/NewsBackdrop';
import type {ImpactAnalysis} from '../components/NewsImpact';

const meta={title:'Проектные компоненты/Новостной фон',parameters:{layout:'padded',docs:{description:{component:'Индикатор направления влияния для компании за 24 часа. Только готовые разборы с основаниями; неполная оценка серая. Счётчики раскрывают события и выводы. Все новости и оценки этих историй — синтетические примеры для проверки UI, не актуальные рекомендации.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const now=new Date('2026-10-25T16:00:00Z');
const analysis=(risks:string[],opportunities:string[],model='storybook-example'):ImpactAnalysis=>({insight:{model,risks:risks.map(text=>({text,sources:['sample']})),opportunities:opportunities.map(text=>({text,sources:['sample']}))},sources:{sample:{}}});
const item=(id:number,title:string,view?:ImpactAnalysis):BackdropItem=>({id,title,publishedAt:'2026-10-25T12:00:00Z',href:'#example-analysis',analysis:view});
const risks=item(1,'Демонстрационный сценарий: поставщики пересмотрели условия оплаты',analysis(['Предоплата может увеличить потребность в оборотных средствах.'],[]));
const opportunities=item(2,'Демонстрационный сценарий: появились альтернативные каналы закупки',analysis([],['Дополнительные поставщики могут расширить выбор условий закупки.']));
function Example({items,loading=false,initial=null}:{items:BackdropItem[];loading?:boolean;initial?:BackdropFilter|null}){
    const [filter,setFilter]=useState<BackdropFilter|null>(initial),value=getNewsBackdrop(items,now,loading);
    return <div style={{maxWidth:900,display:'grid',gap:20,gridTemplateColumns:'minmax(0,1fr)',background:'#f3f4f5',padding:20,borderRadius:20}}><div style={{maxWidth:320}}><NewsBackdrop value={value} activeFilter={filter} onSelect={setFilter}/></div>{filter&&<NewsBackdropDetails value={value} filter={filter} onFilter={setFilter} onClose={()=>setFilter(null)} onRetry={()=>{}}/>}</div>;
}
export const Opportunity:Story={name:'Есть возможности',render:()=> <Example items={[opportunities]}/>};
export const Risk:Story={name:'Есть риски',render:()=> <Example items={[risks]}/>};
export const Mixed:Story={name:'Смешанный фон · причины',render:()=> <Example items={[risks,opportunities]} initial='all'/>};
export const Partial:Story={name:'Неполная оценка',render:()=> <Example items={[risks,item(3,'Демонстрационный сценарий: новая публикация без разбора')]}/>};
export const Unassessed:Story={name:'Демо-разбор · без оценки',render:()=> <Example items={[item(4,'Демонстрационный сценарий: шаблонный разбор',analysis(['Шаблонный риск'],[],'rules-stub'))]}/>};
export const Loading:Story={name:'Загрузка готовых разборов',render:()=> <Example loading items={[{...item(5,'Демонстрационный сценарий: готовый разбор загружается'),analysisState:'loading'}]}/>};
export const Failed:Story={name:'Ошибка части разборов',render:()=> <Example initial='unknown' items={[opportunities,{...item(6,'Демонстрационный сценарий: разбор не загрузился'),analysisState:'error'}]}/>};
export const Empty:Story={name:'Нет публикаций за 24 часа',render:()=> <Example items={[]}/>};
