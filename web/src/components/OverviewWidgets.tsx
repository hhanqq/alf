import {useId,useState} from 'react';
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
export type BankWidgetMaterial={id:string;title:string;date:string;dateISO?:string;excerpt?:string;fragments:string[];discussionHref:string;stale?:boolean;excerptOrigin?:'ocr'|'digest';fragmentDetails?:{text:string;page:number;origin:string}[];selectionReasons?:string[]};
export function BankResearchWidget({material,loading=false,failed=false,onRetry,notice}:{material?:BankWidgetMaterial;loading?:boolean;failed?:boolean;onRetry?:()=>void;notice?:string}) {
 const [expanded,setExpanded]=useState(false),fragmentsId=useId();
 const ready=!!material&&!loading&&!failed;
 return <section className='overview-research overview-widget' aria-label='Аналитика Альфа-Банка'>
  <header><h2>Аналитика Альфа-Банка</h2>{ready&&<div className='overview-research-date'>{material.stale&&<span>Архивный материал</span>}<time dateTime={material.dateISO}>{material.dateISO?'Оценка от ':''}{material.date}</time></div>}</header>
  {notice&&<p className='overview-research-notice' role='status'>{notice} <Button size={32} view='text' onClick={onRetry}>Повторить</Button></p>}
  {loading?<p className='overview-widget-empty' role='status'>Подбираем материал…</p>:failed?<div className='overview-widget-empty' role='alert'><p>Не удалось загрузить материалы.</p><Button size={40} view='secondary' onClick={onRetry}>Повторить</Button></div>:material?<>
   {material.excerpt?material.excerptOrigin==='digest'?<p className='overview-research-thought'><span className='overview-research-origin'>Краткое содержание материала</span>{material.excerpt}</p>:<blockquote className='overview-research-thought'>{material.excerpt}</blockquote>:<p className='overview-research-no-excerpt'>В доступном фрагменте нет отдельного текстового вывода.</p>}
   <div className='overview-research-bottom'><div className='overview-research-copy'><h3 className='overview-research-title'>{material.title}</h3>{Boolean(material.selectionReasons?.length)&&<details className='overview-research-selection'><summary>Почему подобран этот материал</summary><ul>{material.selectionReasons!.map(reason=><li key={reason}>{reason}</li>)}</ul></details>}
   <div className='overview-research-actions'>{material.fragments.length>0&&<Button size={40} view='secondary' aria-expanded={expanded} aria-controls={fragmentsId} onClick={()=>setExpanded(v=>!v)}>{expanded?'Свернуть':'Читать фрагмент'}</Button>}<a href={material.discussionHref}>Обсудить влияние <ChevronRightMIcon aria-hidden='true'/></a></div></div><img className='overview-research-object' src='/assets/ui5/research-report-object.png' width={260} height={174} alt='' aria-hidden='true'/></div>
   {expanded&&<div id={fragmentsId} className='overview-material-fragments' role='region' aria-label='Фрагменты материала' tabIndex={0}>{material.fragments.map((text,i)=><section key={i}>{material.fragmentDetails?.[i]&&<small>Страница {material.fragmentDetails[i].page} · {material.fragmentDetails[i].origin==='ocr'?'Текст документа':'Краткое содержание, подготовленное командой'}</small>}<p>{text}</p></section>)}</div>}
  </>:<p className='overview-widget-empty'>Подходящих материалов для компании пока нет.</p>}
 </section>;
}
