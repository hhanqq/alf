import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsImpact,getNewsImpact,type ImpactAnalysis} from '../components/NewsImpact';
import '../../../web/src/home-widgets.css';
const meta={title:'Проектные компоненты/Влияние новости',parameters:{layout:'padded',docs:{description:{component:'Цвет отражает риски и возможности из готового разбора компании, а не тональность заголовка. В историях — демонстрационные сценарии. Нет разбора, нет оснований или только ML-заглушка — нейтральный индикатор. Подсказка240px с кратким описанием, без заголовка/счётчиков, привязана к кнопке с отступом6px.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const make=(risks:string[],opportunities:string[],model='storybook-example'):ImpactAnalysis=>({insight:{model,risks:risks.map(text=>({text,sources:['example']})),opportunities:opportunities.map(text=>({text,sources:['example']}))},sources:{example:{}}});
function Example({view,state}:{view?:ImpactAnalysis;state?:'loading'|'missing'|'error'}) {
    const value=getNewsImpact(view,state);
    return <article className='home-priority-news' data-impact={value.tone} style={{maxWidth:720,color:'#252629'}}>
        <div className='home-priority-meta'>
            <div className='home-priority-source'><span>Отраслевой источник<time>26 октября в 14:47</time></span></div>
            <NewsImpact value={value}/>
        </div>
        <h2 style={{margin:'0 0 12px',fontSize:24,lineHeight:'32px'}}>Демонстрационный сценарий: изменение условий поставок</h2>
        <p style={{margin:0,fontSize:14,lineHeight:'22px',color:'var(--impact-ink)'}}>Наведите курсор на индикатор или перейдите к нему клавишей Tab. На телефоне коснитесь индикатора.</p>
    </article>;
}
export const Opportunity:Story={name:'Есть возможности',render:()=> <Example view={make([],['В демонстрационном сценарии новые условия позволяют снизить затраты на поставки.'])}/>};
export const Risk:Story={name:'Есть риски',render:()=> <Example view={make(['В демонстрационном сценарии сроки поставок могут увеличиться.'],[])}/>};
export const Mixed:Story={name:'Риски и возможности',render:()=> <Example view={make(['В демонстрационном сценарии сроки поставок могут увеличиться.'],['В демонстрационном сценарии есть альтернативные каналы закупки.'])}/>};
export const Unknown:Story={name:'Без оценки',render:()=> <Example/>};
export const DemoAnalysis:Story={name:'Демо-разбор не оцениваем',render:()=> <Example view={make(['Шаблонный риск'],['Шаблонная возможность'],'rules-stub')}/>};
export const Loading:Story={name:'Оценка загружается',render:()=> <Example state='loading'/>};
export const Error:Story={name:'Ошибка оценки',render:()=> <Example state='error'/>};
export const LongAnalysis:Story={name:'Длинный разбор — короткая подсказка',render:()=> <Example view={make(Array.from({length:6},(_,index)=>`Демонстрационный риск ${index+1}. ${'Последствие зависит от подтверждения условий и исходных данных компании. '.repeat(12)}`),Array.from({length:4},(_,index)=>`Демонстрационная возможность ${index+1}. ${'Возможность требует проверки доступных ресурсов и ограничений. '.repeat(12)}`))}/>};
export const Narrow:Story={name:'Узкая карточка',render:()=> <div style={{width:260,maxWidth:'100%'}}><Example view={make(['Демонстрационный риск'],['Демонстрационная возможность'])}/></div>};
