import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {RoleSelection,RoleSwitcher,type RoleChoice} from '../components/RoleSelection';
const roles:Record<string,RoleChoice>={
    owner:{id:'owner',title:'Собственник',description:'Рынки, инвестиции и направления развития'},
    ceo:{id:'ceo',title:'Генеральный директор',description:'Главные события и их влияние на планы компании'},
    cfo:{id:'cfo',title:'Финансовый директор',description:'Финансирование, издержки и финансовый план'},
    chief_accountant:{id:'chief_accountant',title:'Главный бухгалтер',description:'Изменения в учёте, документах и отчётности'},
    treasurer:{id:'treasurer',title:'Руководитель казначейства',description:'Расчёты, ставки и валютные условия'},
    commercial_director:{id:'commercial_director',title:'Коммерческий директор',description:'Спрос, цены и условия продаж'},
    procurement_head:{id:'procurement_head',title:'Руководитель закупок',description:'Цены и доступность товаров и ресурсов'},
    logistics_head:{id:'logistics_head',title:'Руководитель логистики',description:'Перевозки, тарифы и ограничения доставки'},
    foreign_trade_head:{id:'foreign_trade_head',title:'Руководитель ВЭД',description:'Внешняя торговля, расчёты и ограничения'},
    hr_director:{id:'hr_director',title:'HR-директор',description:'Рынок труда, найм и расходы на персонал'},
};
const groups=[['Инфраструктурное строительство',['ceo','cfo','chief_accountant','procurement_head']],['Оптовая торговля автозапчастями',['owner','commercial_director','procurement_head','foreign_trade_head']],['Оптовая торговля продуктами',['ceo','commercial_director','logistics_head','hr_director']],['Оптовая торговля топливом',['cfo','treasurer','procurement_head','foreign_trade_head']],['Грузоперевозки',['owner','cfo','logistics_head','hr_director']]] as const;
const meta:Meta={title:'Проектные компоненты/Выбор роли',parameters:{layout:'fullscreen'}};export default meta;type Story=StoryObj;
function Selection({group=0}:{group?:number}){const [pending,setPending]=useState<string|null>(null);return <RoleSelection company={groups[group][0]} roles={groups[group][1].map(id=>roles[id])} onSelect={id=>{setPending(id);window.setTimeout(()=>setPending(null),800)}} pending={pending} brand={<strong style={{fontSize:20}}>Альфа-Бизнес</strong>} onLogout={()=>setPending(null)}/>}
export const Infrastructure:Story={name:'Строительство · четыре роли',render:()=><Selection/>};
export const Parts:Story={name:'Автозапчасти',render:()=><Selection group={1}/>};
export const Food:Story={name:'Продукты',render:()=><Selection group={2}/>};
export const Fuel:Story={name:'Топливо',render:()=><Selection group={3}/>};
export const Logistics:Story={name:'Грузоперевозки',render:()=><Selection group={4}/>};
export const Loading:Story={name:'Загрузка ролей',render:()=><RoleSelection company={groups[0][0]} roles={[]} onSelect={()=>{}} loading/>};
export const Error:Story={name:'Ошибка и повтор',render:()=><RoleSelection company={groups[0][0]} roles={[]} onSelect={()=>{}} error='Не удалось загрузить роли. Попробуйте ещё раз.' onRetry={()=>{}}/>};
export const Empty:Story={name:'Нет доступных ролей',render:()=><RoleSelection company={groups[0][0]} roles={[]} onSelect={()=>{}} onRetry={()=>{}}/>};
function Switch(){const [value,setValue]=useState('ceo');return <div style={{padding:28,minHeight:400}}><RoleSwitcher roles={groups[0][1].map(id=>roles[id])} value={value} onSelect={setValue}/></div>}
export const Switcher:Story={name:'Переключатель в кабинете',render:()=><Switch/>};
