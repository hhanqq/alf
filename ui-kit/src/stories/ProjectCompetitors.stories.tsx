import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { BusinessOverview } from '../components/BusinessOverview';
import { CompetitorAnalytics, type CompetitorOverview, type CompetitorBrief } from '../components/CompetitorAnalytics';
import { MarketIndicators } from '../components/MarketIndicators';
import { BankResearchWidget } from '../components/OverviewWidgets';

const meta = {
    // Keep existing review links working.
    id:'project-feed-analytics',
    title:'Проектные экраны/Обзор бизнеса/Конкуренты',
    parameters:{layout:'padded',docs:{description:{component:'Вымышленные конкуренты и публикации. На первом экране — последствие для бизнеса и действие. Расчёт в рублях использует только введённые значения.'}}},
    tags:['autodocs'],
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

const shared = {named_company:true,id:3,title:'Северная линия и Портовый парк договорились о совместных поставках',
    source:'Демо · отраслевая лента',url:'',published:'2026-11-26T10:00:00Z',summary:'Компании объявили о пилотных поставках через общий терминал.'};
const overview: CompetitorOverview = {
    from:'2026-11-22T12:00:00Z', to:'2026-11-29T12:00:00Z',
    companies:[
        {name:'Северная линия',since:'2026-11-10T12:00:00Z',publications:3,sources:2,latest:[
            {named_company:true,id:5,title:'Северная линия открыла распределительный центр',source:'Демо · деловой вестник',url:'https://example.org/',published:'2026-11-28T12:00:00Z',summary:'Новый центр будет обслуживать заказы в двух регионах.'},
            shared,
            {named_company:true,id:1,title:'Северная линия обновила тарифы на хранение',source:'Демо · отраслевая лента',url:'',published:'2026-11-24T12:00:00Z',summary:''}]},
        {name:'Портовый парк',since:'2026-11-12T12:00:00Z',publications:1,sources:1,latest:[shared]},
        {name:'Восточный терминал',since:'2026-11-28T12:00:00Z',publications:0,sources:0,latest:[]},
    ],
};

const risk: CompetitorBrief = {
    storyId:12, company:'Северная линия', title:'Северная линия обновила тарифы на хранение',
    source:'Демо · отраслевая лента', published:'2026-11-24T12:00:00Z',url:'',
    risk:'Ваши расходы на хранение могут вырасти при пересмотре договора.',
    basis:'В профиле компании указано хранение товаров на внешних складах.',
    action:'Сверьте новый тариф с ценой продления по своему договору.',
};
const opportunity: CompetitorBrief = {
    ...shared,storyId:13,company:'Портовый парк',opportunity:'Совместные поставки могут сократить ваши расходы на перевозку сборных грузов.',
    basis:'Ваша компания отправляет сборные грузы через этот терминал.',
    action:'Запросите цену за палету для вашего маршрута.',
};

function Preview({data=overview,narrow=false,brief}: {data?:CompetitorOverview; narrow?:boolean;brief?:CompetitorBrief}) {
    const [saved,setSaved] = useState(false);
    return <div style={{maxWidth:narrow?375:920,display:'grid',gap:18,margin:'0 auto'}}>
        <BusinessOverview initial="competitors" panels={{
            summary:<BankResearchWidget/>,
            market:<MarketIndicators data={[{id:'key_rate',points:[]}]}/>,
            payments:<section className="competitor-card"><h3>Контрагенты по платежам</h3><p>В демонстрационном профиле нет данных о платежах.</p></section>,
            competitors:<CompetitorAnalytics overview={data} brief={brief} role="cfo" context="Демо · Финансовый директор"
                onSave={()=>setSaved(value=>!value)} saved={saved} detailHref={id=>'?id=project-feed-analytics--decision-detail&viewMode=story&args=storyId:'+id}/>,
        }}/>
    </div>;
}
export const Overview:Story = {name:'Для ЛПР · риск роста затрат', render:() => <Preview brief={risk}/>};
export const NoAnalysis:Story = {name:'Конкурент без упоминаний', render:() => <Preview data={{...overview,companies:overview.companies.slice(-1)}}/>};
export const Empty:Story = {name:'Нет подписок на конкурентов', render:() => <Preview data={{...overview,companies:[]}}/>};
export const Narrow:Story = {name:'Узкий экран', render:() => <Preview narrow brief={risk}/>,globals:{viewport:{value:'mobile1'}}};

export const Opportunity:Story = {name:'Для ЛПР · возможность',render:()=> <Preview brief={opportunity}/>};
export const MissingCondition:Story = {name:'Для ЛПР · нужно проверить условие',render:()=> <Preview brief={{
    ...risk,risk:undefined,action:undefined,condition:'Уточните, действует ли фиксированная цена до конца вашего договора.',
}}/>};
export const Unassessed:Story = {name:'Только публикация · влияние неизвестно',render:()=> <Preview/>};
export const DecisionDetail = {
    name:'Разбор демонстрационного события',args:{storyId:12},
    render:({storyId}:{storyId:number})=>{
        const item = Number(storyId) === 13 ? opportunity : risk;
        return <article className="competitor-card"><h2>{item.title}</h2><p>{item.source}</p>
            <h3>Влияние на компанию</h3><p>{item.risk ?? item.opportunity}</p><p>{item.basis}</p>
            <h3>Что проверить</h3><p>{item.action}</p></article>;
    },
};
