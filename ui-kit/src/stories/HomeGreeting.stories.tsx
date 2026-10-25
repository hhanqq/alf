import type {Meta,StoryObj} from '@storybook/react-vite';
import {HomeGreeting,getHomeBriefing,type BriefingItem} from '../components/HomeGreeting';
const meta={title:'Проектные компоненты/Приветствие на главной',parameters:{layout:'padded',docs:{description:{component:'Официальное приветствие по локальному времени. Имя — из профиля; роль не подставляется вместо имени. Приветствие H2 над главным статусом H1 и кнопкой перехода к соответствующему срезу новостей. Сводка относится к доступной подборке: первая утренняя сессия, новые публикации с прошлого визита, сегодня или пустое состояние. Данные историй демонстрационные.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const morning=new Date(2026,9,25,8),evening=new Date(2026,9,25,20);
const publications:BriefingItem[]=[{story_id:1,published_at:new Date(2026,9,25,2).toISOString()},{story_id:2,published_at:new Date(2026,9,25,7).toISOString()}];
const state=(now:Date,items:BriefingItem[],previousVisitAt?:number)=>getHomeBriefing({now,items,previousVisitAt,firstVisitToday:previousVisitAt===undefined||new Date(previousVisitAt).getDate()!==now.getDate()});
export const MorningNews:Story={name:'Утро · есть новости',render:()=> <HomeGreeting name='Александр' now={morning} briefing={state(morning,publications)}/>};
export const QuietMorning:Story={name:'Утро · без новых публикаций',render:()=> <HomeGreeting name='Александр' now={morning} briefing={state(morning,[{story_id:3,published_at:new Date(2026,9,24,15).toISOString()}])}/>};
export const Returning:Story={name:'Возвращение · новые события',render:()=> <HomeGreeting name='Александр' now={evening} briefing={state(evening,publications,new Date(2026,9,24,19).getTime())}/>};
export const NoUpdates:Story={name:'Возвращение · без обновлений',render:()=> <HomeGreeting name='Александр' now={evening} briefing={state(evening,publications,new Date(2026,9,25,12).getTime())}/>};
export const Night:Story={name:'Ночь',render:()=> <HomeGreeting name='Александр' now={new Date(2026,9,25,1)} briefing={state(new Date(2026,9,25,1),publications)}/>};
export const Empty:Story={name:'Пустая подборка · без имени',render:()=> <HomeGreeting now={evening} briefing={state(evening,[])}/>};
export const Refreshing:Story={name:'Обновление подборки',render:()=> <HomeGreeting name='Александр' now={evening} briefing={state(evening,publications)} updating/>};

export const Today:Story={name:'День · перейти к сегодняшним событиям',render:()=> <HomeGreeting name='Анна' now={new Date(2026,9,25,14)} briefing={state(new Date(2026,9,25,14),publications)}/>};
