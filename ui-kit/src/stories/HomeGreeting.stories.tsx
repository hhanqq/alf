import type {Meta,StoryObj} from '@storybook/react-vite';
import {HomeGreeting,getHomeBriefing,type BriefingItem} from '../components/HomeGreeting';
const meta={id:'проектные-компоненты-приветствие-на-главной',title:'Проектные компоненты/Сводка на главной',parameters:{layout:'padded',docs:{description:{component:'Заголовок показывает фактическое состояние подборки. Кнопка ведёт к соответствующему срезу новостей.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const morning=new Date(2026,9,25,8),evening=new Date(2026,9,25,20);
const publications:BriefingItem[]=[{story_id:1,published_at:new Date(2026,9,25,2).toISOString()},{story_id:2,published_at:new Date(2026,9,25,7).toISOString()}];
const state=(now:Date,items:BriefingItem[],previousVisitAt?:number)=>getHomeBriefing({now,items,previousVisitAt,firstVisitToday:previousVisitAt===undefined||new Date(previousVisitAt).getDate()!==now.getDate()});
export const MorningNews:Story={name:'Утро · есть новости',render:()=> <HomeGreeting briefing={state(morning,publications)}/>};
export const QuietMorning:Story={name:'Утро · без новых публикаций',render:()=> <HomeGreeting briefing={state(morning,[{story_id:3,published_at:new Date(2026,9,24,15).toISOString()}])}/>};
export const Returning:Story={name:'Возвращение · новые события',render:()=> <HomeGreeting briefing={state(evening,publications,new Date(2026,9,24,19).getTime())}/>};
export const NoUpdates:Story={name:'Возвращение · без обновлений',render:()=> <HomeGreeting briefing={state(evening,publications,new Date(2026,9,25,12).getTime())}/>};
export const Night:Story={name:'Ночь',render:()=> <HomeGreeting briefing={state(new Date(2026,9,25,1),publications)}/>};
export const Empty:Story={name:'Пустая подборка',render:()=> <HomeGreeting briefing={state(evening,[])}/>};
export const Refreshing:Story={name:'Обновление подборки',render:()=> <HomeGreeting briefing={state(evening,publications)} updating/>};

export const Today:Story={name:'День · перейти к сегодняшним событиям',render:()=> <HomeGreeting briefing={state(new Date(2026,9,25,14),publications)}/>};
