import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { MonthCalendar, CalendarDateBadge } from '../components/MonthCalendar';
const meta = {title:'Проектные компоненты/Календарь событий',parameters:{layout:'padded',docs:{description:{component:'Календарь запланированных публикаций. Основной вид продукта — компактная повестка; месяц служит навигацией. Точка означает наличие события, а не важность или результат. Даты, время и напоминания разделены. Arrow/Home/End/PageUp/PageDown перемещают фокус, Enter выбирает день. Компоненты синхронизируются в прототип.'}}}} satisfies Meta;
export default meta;
type Story=StoryObj<typeof meta>;
function Example({empty=false}:{empty?:boolean}) {
    const [month,setMonth]=useState('2026-11');const [selected,setSelected]=useState<string|null>(null);
    return <div style={{maxWidth:300,background:'#f2f5f6',padding:12,borderRadius:16}}><MonthCalendar month={month} today='2026-10-25' selectedDate={selected} eventDates={empty?{}:{'2026-11-02':1,'2026-11-05':1,'2026-11-09':1,'2026-11-11':1,'2026-11-16':1,'2026-12-18':1,'2026-12-30':1}} onMonthChange={setMonth} onSelectDate={setSelected}/><p style={{fontSize:12,padding:'0 8px',color:'#6b6175'}}>{selected?`Выбрано: ${selected}`:'Выберите дату'}</p></div>;
}
export const Month:Story={name:'Месяц · выбор даты',render:()=> <Example/>};
export const EmptyMonth:Story={name:'Месяц · без событий',render:()=> <Example empty/>};
export const DateBadge:Story={name:'Дата в повестке',render:()=> <div style={{display:'flex',gap:16,alignItems:'center',fontSize:15}}><CalendarDateBadge date='2026-12-18'/><div><strong>Решение по ключевой ставке</strong><p style={{fontSize:12,color:'#6b6175',margin:'6px 0 0'}}>13:30 мск · по расписанию ЦБ</p></div></div>};
