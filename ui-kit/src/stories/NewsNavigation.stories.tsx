import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsSectionNav,type NewsSection} from '../components/NewsSectionNav';
import './news-navigation-preview.css';
const meta={title:'Проектные компоненты/Навигация по новостям',parameters:{layout:'padded',docs:{description:{component:'Прямой выбор одного раздела вместо вертикальной последовательности тематических блоков. На desktop навигация слева, при ширине≤1050px — раскрываемый выбор над результатами. Счётчики показывают события с текущими условиями, не срочность. Фикстуры демонстрационные.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const sections:NewsSection[]=[{id:'industry',title:'Отрасль',count:1},{id:'commodity',title:'Сырьевые рынки',count:17},{id:'trade',title:'Внешняя торговля',count:4},{id:'policy',title:'Денежно-кредитная политика',count:3}];
function Example({items=sections,initial='all',label='Темы'}:{items?:NewsSection[];initial?:string;label?:string}){
 const [value,setValue]=useState(initial),current=items.find(item=>item.id===value);
 return <div className='news-navigation-preview'><NewsSectionNav sections={items} value={value} onChange={setValue} label={label} allLabel={label==='Даты'?'Все даты':'Все события'}/><section style={{padding:20,background:'#fff',borderRadius:16,minWidth:0}}><h2 style={{fontSize:20,margin:'0 0 12px'}}>{current?.title??'Все события'}</h2><p style={{fontSize:14,lineHeight:'22px',margin:0,color:'#716b78'}}>Демонстрационный список выбранного раздела. В приложении здесь появляются публикации без прокрутки остальных тем.</p></section></div>;
}
export const Overview:Story={name:'Общий список и разделы',render:()=> <Example/>};
export const Selected:Story={name:'Выбрана тема',render:()=> <Example initial='commodity'/>};
export const EmptySection:Story={name:'Выбранная тема без совпадений',render:()=> <Example initial='industry' items={sections.map(item=>item.id==='industry'?{...item,count:0}:item)}/>};
export const Dates:Story={name:'Переключение по датам',render:()=> <Example label='Даты' items={[{id:'2026-10-25',title:'25 октября 2026 г.',count:7},{id:'2026-10-24',title:'24 октября 2026 г.',count:11},{id:'2026-10-23',title:'23 октября 2026 г.',count:3}]}/>};
