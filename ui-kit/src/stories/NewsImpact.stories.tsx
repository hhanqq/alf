import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsImpact,getNewsImpact,type ImpactAnalysis} from '../components/NewsImpact';
const meta={title:'Проектные компоненты/Влияние новости',parameters:{layout:'padded',docs:{description:{component:'Цвет отражает риски и возможности из готового разбора компании, а не тональность заголовка. В историях — демонстрационные сценарии. Нет разбора, нет оснований или только ML-заглушка — нейтральная карточка.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const make=(risks:string[],opportunities:string[],model='storybook-example'):ImpactAnalysis=>({insight:{model,risks:risks.map(text=>({text,sources:['example']})),opportunities:opportunities.map(text=>({text,sources:['example']}))},sources:{example:{}}});
function Example({view}:{view?:ImpactAnalysis}){const value=getNewsImpact(view);return <article data-impact={value.tone} style={{padding:24,maxWidth:720,borderRadius:18,background:'var(--impact-surface)',color:'#252629',fontFamily:'inherit'}}><NewsImpact value={value}/><h2 style={{margin:'0 0 12px',fontSize:24,lineHeight:'32px'}}>Демонстрационный сценарий: изменение условий поставок</h2><p style={{margin:0,fontSize:14,lineHeight:'22px',color:'var(--impact-ink)'}}>Нажмите на индикатор, чтобы увидеть выводы, определяющие цвет карточки.</p></article>}
export const Opportunity:Story={name:'Есть возможности',render:()=> <Example view={make([],['В демонстрационном сценарии новые условия позволяют снизить затраты на поставки.'])}/>};
export const Risk:Story={name:'Есть риски',render:()=> <Example view={make(['В демонстрационном сценарии сроки поставок могут увеличиться.'],[])}/>};
export const Mixed:Story={name:'Риски и возможности',render:()=> <Example view={make(['В демонстрационном сценарии сроки поставок могут увеличиться.'],['В демонстрационном сценарии есть альтернативные каналы закупки.'])}/>};
export const Unknown:Story={name:'Без оценки',render:()=> <Example/>};
export const DemoAnalysis:Story={name:'Демо-разбор не оцениваем',render:()=> <Example view={make(['Шаблонный риск'],['Шаблонная возможность'],'rules-stub')}/>};
