import {useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {ChevronRightMIcon} from '@alfalab/icons-glyph/ChevronRightMIcon';
import {CalendarLineMIcon} from '@alfalab/icons-glyph/CalendarLineMIcon';
import {CalendarDateBadge} from './MonthCalendar';
import './overview-widgets.css';

export type UpcomingWidgetEvent={id:string;date:string;title:string;when:string;href:string;reminder?:boolean};
/** A compact single-event entry: one link, with date, title and actual timing. */
export function UpcomingCalendarCard({event,reminderDue=false}:{event?:UpcomingWidgetEvent;reminderDue?:boolean}) {
 return <section className='u5-home-calendar' aria-label='Ближайшее событие' data-reminder={reminderDue||undefined}>
  <header><h2>{reminderDue?'Вы просили напомнить':'Впереди'}</h2><CalendarLineMIcon aria-hidden='true'/></header>
  {event?<a className='u5-home-calendar-event' href={event.href}>
   <div className='u5-home-calendar-main'><CalendarDateBadge date={event.date}/><strong className='u5-home-calendar-title'>{event.title}</strong></div>
   <div className='u5-home-calendar-meta'><span>{event.when}</span><ChevronRightMIcon aria-hidden='true'/></div>
  </a>:<><p>Ближайших событий для компании пока нет.</p><a className='u5-home-calendar-empty-link' href='#/calendar'>Открыть календарь <ChevronRightMIcon aria-hidden='true'/></a></>}
 </section>;
}
export function UpcomingEventsWidget({events,checkedAt}:{events:UpcomingWidgetEvent[];checkedAt:string}) {
 return <section className='overview-dates overview-widget' aria-label='Ближайшие события'>
  <header><h2>Ближайшие события</h2><a href='#/calendar' aria-label='Открыть календарь'><ChevronRightMIcon/></a></header>
  <div className='overview-dates-list'>{events.map(event=><a className='overview-date-event' key={event.id} href={event.href}><CalendarDateBadge date={event.date}/><span><small>{event.when}</small><strong>{event.title}</strong><span>{event.reminder?'Напоминание настроено':'Открыть и напомнить'} <ChevronRightMIcon/></span></span></a>)}</div>
  {!events.length&&<p className='overview-widget-empty'>В расписании пока нет ближайших событий для компании.</p>}
  <footer><a href='https://www.cbr.ru/calendar/' target='_blank' rel='noopener noreferrer'>Расписание Банка России</a><span>Проверено {checkedAt}</span></footer>
 </section>;
}
export type BankWidgetMaterial={id:string;title:string;date:string;excerpt?:string;fragments:string[];discussionHref:string;stale?:boolean};
export function BankResearchWidget({material,loading=false,failed=false,onRetry,artSrc}:{material?:BankWidgetMaterial;loading?:boolean;failed?:boolean;onRetry?:()=>void;artSrc?:string}) {
 const [expanded,setExpanded]=useState(false);
 return <section className='overview-research overview-widget' aria-label='Аналитика Альфа-Банка'>
  <header><h2>Аналитика Альфа-Банка</h2></header>
  {loading?<p className='overview-widget-empty' role='status'>Подбираем материал…</p>:failed?<div className='overview-widget-empty' role='alert'><p>Не удалось загрузить материалы.</p><Button size={32} view='secondary' onClick={onRetry}>Повторить</Button></div>:material?<>
   <div className={`overview-research-lead${artSrc?' has-art':''}`}>
    <div><time>{material.date}</time><h3>{material.title}</h3><span className='overview-material-origin'>Из источников готового разбора</span></div>
    {artSrc&&<img className='overview-research-art' src={artSrc} width='170' height='170' alt=''/>}
   </div>
   {material.excerpt&&<blockquote>{material.excerpt}</blockquote>}
   <p className='overview-material-date-note'>{material.stale?'Архивный материал. ':''}Выводы на дату публикации</p>
   <div className='overview-research-actions'>{material.fragments.length>0&&<Button size={40} view='secondary' aria-expanded={expanded} onClick={()=>setExpanded(v=>!v)}>{expanded?'Свернуть':'Читать фрагмент'}</Button>}<a href={material.discussionHref}>Обсудить в разборе <ChevronRightMIcon/></a></div>
   {expanded&&<div className='overview-material-fragments' aria-label='Фрагменты материала'>{material.fragments.map((text,i)=><p key={i}>{text}</p>)}</div>}
  </>:<p className='overview-widget-empty'>Материалы появятся после подготовки разбора с аналитикой банка.</p>}
 </section>;
}
