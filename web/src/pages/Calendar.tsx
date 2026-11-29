import { useEffect, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { IconButton } from '@alfalab/core-components/icon-button';
import { BellMIcon } from '@alfalab/icons-glyph/BellMIcon';
import { CalendarLineMIcon } from '@alfalab/icons-glyph/CalendarLineMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { DownloadMIcon } from '@alfalab/icons-glyph/DownloadMIcon';
import { useSession } from '../App';
import { useMobileLayout } from '../use-mobile-layout';
import { KeyFacts } from '../components/KeyFacts';
import { calendarFacts, calendarSteps } from '../calendar-presentation';
import '../calendar-scanability.css';
import { SelectField } from '../components/SelectField';
import { MonthCalendar, CalendarDateBadge } from '../components/MonthCalendar';
import { SourceLogo } from '../components/SourceLogo';
import { UpcomingCalendarCard } from '../components/OverviewWidgets';
import { CALENDAR_EVENTS, CALENDAR_CHECKED_AT, CALENDAR_TOPICS, calendarRelevance, type BusinessCalendarEvent } from '../calendar-data';
import { calendarStatus, canRemind, downloadCalendar, eventInstant, formatCalendarDay, formatReminderTime, isReminderCurrent, isReminderDue, moscowDay, REMINDER_OPTIONS, reminderTime, scheduleSignature, timeUntilEvent, type CalendarReminder, type ReminderOffset } from '../calendar-utils';
import { useCalendarReminders } from '../use-calendar-reminders';
import '../calendar.css';
import '../mobile-utilities.css';

type Filter = 'company' | 'all' | 'reminders';
export function CalendarPage({ eventId, initialFilter }: { eventId?: string; initialFilter?: string }) {
    const mobile = useMobileLayout();
    const { profile } = useSession();
    const { reminders, save, now } = useCalendarReminders();
    const today = moscowDay(now);
    const [filter,setFilter] = useState<Filter>(initialFilter === 'reminders' ? 'reminders' : eventId ? 'all' : 'company');
    const [topic,setTopic] = useState('all');
    const [month,setMonth] = useState(today.slice(0,7));
    const [range,setRange] = useState<'upcoming'|'month'|'all'>(initialFilter === 'reminders' || eventId ? 'all' : 'upcoming');
    const [day,setDay] = useState<string|null>(null);
    const [selected,setSelected] = useState<string|null>(eventId ?? null);
    const [showDates,setShowDates] = useState(false);
    useEffect(()=>{if(eventId){setSelected(eventId);setRange('all');setDay(null);setFilter('all');setTopic('all');}},[eventId]);
    useEffect(() => {
        if (!mobile || !eventId) return;
        const frame = requestAnimationFrame(() => {
            document.getElementById(`calendar-trigger-${eventId}`)?.focus({ preventScroll: true });
            document.getElementById(`calendar-event-${eventId}`)?.scrollIntoView({ block: 'start' });
        });
        return () => cancelAnimationFrame(frame);
    }, [mobile, eventId]);
    useEffect(()=>{if(initialFilter==='reminders'){setFilter('reminders');setRange('all');setDay(null);}},[initialFilter]);
    const eligible = CALENDAR_EVENTS.filter(event => (filter === 'all' || (filter === 'reminders' ? Boolean(reminders[event.id]) : Boolean(calendarRelevance(event,profile)))) && (topic === 'all' || event.topic===topic));
    const visible = eligible.filter(event => day ? event.date===day : range==='month' ? event.date.startsWith(month) : range==='upcoming' ? event.date>=today : true);
    const dateCounts = eligible.reduce<Record<string,number>>((counts,event)=>({...counts,[event.date]:(counts[event.date]??0)+1}),{});
    const grouped = new Map<string,BusinessCalendarEvent[]>();
    visible.forEach(event=>{const key=event.date.slice(0,7);grouped.set(key,[...(grouped.get(key)??[]),event]);});
    const due = CALENDAR_EVENTS.filter(event=>reminders[event.id]&&isReminderDue(event,reminders[event.id],now));
    const noSavedReminders=filter==='reminders'&&!Object.keys(reminders).length;
    const filteredReminders=filter==='reminders'&&!noSavedReminders;
    const defaultRange=(scope:Filter)=>scope==='reminders'||mobile&&scope==='all'?'all':'upcoming';
    const scopeTitle=filter==='reminders'?'События с напоминаниями':filter==='all'?'Расписание Банка России':'Ближайшие для вашей компании';
    const showUpcoming=()=>{setRange('upcoming');setDay(null);setMonth(today.slice(0,7));};
    const chooseMonth=(value:string)=>{setMonth(value);setDay(null);setRange('month');};
    const open=(id:string)=>{setSelected(id);setFilter('all');setTopic('all');setDay(null);setRange('all');requestAnimationFrame(()=>document.getElementById(`calendar-event-${id}`)?.scrollIntoView({block:'nearest',behavior:'smooth'}));};
    return <div className='u5-calendar-page utility-page'>
        <header className='u5-calendar-heading'><div><h1 tabIndex={-1}>Календарь событий</h1><p>Что впереди и к чему подготовиться</p></div><span>Время — московское</span></header>
        {due.length>0&&<section className='u5-calendar-due' aria-label='Напоминания'><BellMIcon/><div><strong>Вы просили напомнить</strong>{due.map(event=><div key={event.id}><button onClick={()=>open(event.id)}>{event.title} · {formatCalendarDay(event.date)}</button><button aria-label={`Отметить напоминание просмотренным: ${event.title}`} onClick={()=>save(event.id,{...reminders[event.id],acknowledged:true})}><CrossMIcon/></button></div>)}</div></section>}
        <div className='u5-calendar-toolbar'>
            <div className='u5-calendar-filters' role='group' aria-label='Подборка событий'>{([['company','Для компании'],['all','Все события'],['reminders','Мои напоминания']] as const).map(([value,label])=><button key={value} aria-pressed={filter===value} onClick={()=>{setFilter(value);setDay(null);setRange(defaultRange(value));}}>{label}{value==='reminders'&&Object.keys(reminders).length>0&&<span>{Object.keys(reminders).length}</span>}</button>)}</div>
            <label className='u5-calendar-topic'><span className='sr-only'>Тема события</span><SelectField aria-label='Тема события' value={topic} onChange={event=>setTopic(event.target.value)}><option value='all'>Все темы</option>{Object.entries(CALENDAR_TOPICS).map(([value,label])=><option key={value} value={value}>{label}</option>)}</SelectField></label>
        </div>
        <div className='u5-calendar-layout'>
            <div className='u5-calendar-agenda'>
                <div className='u5-calendar-range'><h2>{day?formatCalendarDay(day):range==='month'?new Date(`${month}-01T12:00:00Z`).toLocaleDateString('ru-RU',{month:'long',year:'numeric',timeZone:'UTC'}):mobile?scopeTitle:filter==='reminders'?'Выбранные события':'Ближайшие события'}</h2>{(day||range==='month')&&<button type='button' onClick={()=>{setDay(null);setRange(defaultRange(filter));}}>{defaultRange(filter)==='all'?'За все даты':'Все ближайшие'} <CrossMIcon/></button>}</div>
                {visible.length>0?<div className='u5-calendar-groups'>{[...grouped.entries()].map(([key,events])=><section className='u5-calendar-group' key={key} aria-label={new Date(`${key}-01T12:00:00Z`).toLocaleDateString('ru-RU',{month:'long',year:'numeric',timeZone:'UTC'})}>
                    {range!=='month'&&!day&&<h3>{new Date(`${key}-01T12:00:00Z`).toLocaleDateString('ru-RU',{month:'long',timeZone:'UTC'})}</h3>}
                    <ul>{events.map(event=>{const reminder=reminders[event.id];const expanded=selected===event.id;const state=calendarStatus(event,now);return <li id={`calendar-event-${event.id}`} key={event.id} className={expanded?'is-expanded':''}>
                        <div className='u5-calendar-event-row'><button id={`calendar-trigger-${event.id}`} className='u5-calendar-event-trigger' aria-expanded={expanded} aria-controls={`calendar-detail-${event.id}`} onClick={()=>setSelected(expanded?null:event.id)}><CalendarDateBadge date={event.date}/><span className='u5-calendar-event-copy'><span className='u5-calendar-event-meta'>{CALENDAR_TOPICS[event.topic]}{event.time&&<> · {event.time} мск</>}</span><strong>{event.title}</strong><span className='u5-calendar-event-state'>{state==='Запланировано'?timeUntilEvent(event.date,now):state}</span></span><ChevronRightMIcon className='u5-calendar-event-chevron'/></button>
                        {reminder&&<button className='u5-calendar-reminder-mark' aria-label={`Напоминание: ${event.title}`} onClick={()=>setSelected(event.id)}><BellMIcon/></button>}</div>
                        {expanded&&<div className='u5-calendar-event-detail' id={`calendar-detail-${event.id}`} role='region' aria-labelledby={`calendar-trigger-${event.id}`}><EventDetails event={event} now={now}/><ReminderEditor key={`${event.id}:${reminder?.offset ?? 'new'}:${reminder?.signature ?? ''}`} event={event} reminder={reminder} now={now} onSave={value=>save(event.id,value)}/></div>}
                    </li>;})}</ul>
                </section>)}</div>:<div className='u5-calendar-empty'><CalendarLineMIcon/><h3>{noSavedReminders?'Напоминаний пока нет':filteredReminders?'Нет напоминаний по выбранным условиям':day?'На этот день нет событий в подборке':'В этом периоде нет событий в подборке'}</h3><p>{noSavedReminders?'Откройте событие и выберите, когда напомнить.':filteredReminders?'Сбросьте выбор темы и даты, чтобы увидеть все свои напоминания.':'Сейчас добавлены отдельные публикации ЦБ за октябрь — декабрь 2026 года. Попробуйте другую дату или тему.'}</p><Button size={40} view='secondary' onClick={()=>{setFilter(filteredReminders?'reminders':'all');setTopic('all');setRange('all');setDay(null);}}>{filteredReminders?'Сбросить фильтры':'Посмотреть расписание'}</Button></div>}
                {eventId&&!CALENDAR_EVENTS.some(event=>event.id===eventId)&&<p className='u5-calendar-footnote' role='status'>Это событие не найдено. Выберите другое из расписания.</p>}
                <p className='u5-calendar-footnote'>Выбранные публикации ЦБ · проверено {formatCalendarDay(CALENDAR_CHECKED_AT)}. Даты могут измениться.</p>
            </div>
            <aside className='u5-calendar-sidebar' aria-label='Навигация по датам'>
                <button className='u5-calendar-dates-toggle' onClick={()=>setShowDates(!showDates)} aria-expanded={showDates}><CalendarLineMIcon/>{showDates?'Скрыть календарь':'Выбрать дату'}<ChevronRightMIcon/></button>
                <div className={`u5-calendar-date-tools ${showDates?'is-open':''}`}><MonthCalendar month={month} today={today} selectedDate={day} eventDates={dateCounts} onMonthChange={chooseMonth} onSelectDate={value=>{setDay(day===value?null:value);setRange('month');}}/><button className='u5-calendar-today' onClick={showUpcoming}>К ближайшим событиям</button></div>
                <NextRateDecision onSelect={open} now={now}/>
                <details className='u5-calendar-about'><summary>Как устроена подборка</summary><dl><div><dt>Охват</dt><dd>Отдельные публикации ЦБ. Полное расписание — у источника.</dd></div><div><dt>Для компании</dt><dd>По продуктам, отрасли и данным ФТС в профиле.</dd></div><div><dt>Обновление</dt><dd>Вручную. Даты могут измениться.</dd></div></dl><a href='https://www.cbr.ru/calendar/' target='_blank' rel='noreferrer'>Расписание Банка России</a></details>
            </aside>
        </div>
    </div>;
}

function EventDetails({event,now}:{event:BusinessCalendarEvent;now:Date}) {
    const {profile}=useSession();const reason=calendarRelevance(event,profile);
    const past=eventInstant(event)<now.getTime();
    return <>
        <div className='u5-calendar-fact-meta'><span>{event.time?`${event.time} мск`:'Время не объявлено'}</span><a href={event.sourceUrl} target='_blank' rel='noreferrer'><SourceLogo source='Банк России' sourceId='cbr' size={20}/>Банк России<ChevronRightMIcon/></a></div>
        {event.previousDate&&<p className='u5-calendar-change'><strong>Дата изменилась</strong> · было {formatCalendarDay(event.previousDate)}. Обновите внешний календарь.</p>}
        <KeyFacts facts={calendarFacts(event,profile)} label='Главное о событии'/>
        {!['cancelled','date-tbc'].includes(event.status)&&<section className='u5-calendar-next-steps' aria-label='Подготовка к событию'><h4>{past?'Что проверить':'К чему подготовиться'}</h4><ul>{calendarSteps(event,profile).map(step=><li key={step.text}><span>{step.when}</span><p>{step.text}</p></li>)}</ul></section>}
        {event.result?<a className='u5-calendar-result' href={event.result.storyId?`#/assistant/${event.result.storyId}`:event.result.url} target={event.result.storyId?undefined:'_blank'} rel='noreferrer'>Результат опубликован · {event.result.storyId?'Открыть разбор':'Открыть публикацию'} <ChevronRightMIcon/></a>:past&&<p className='u5-calendar-change'>Результат пока не добавлен. Проверьте публикацию у источника.</p>}
        <details className='u5-calendar-evidence'><summary>Основания и расписание</summary><dl><div><dt>Публикация</dt><dd>{event.description}</dd></div><div><dt>Связь с профилем</dt><dd>{reason??'В профиле недостаточно данных, чтобы подтвердить связь.'}</dd></div><div><dt>Проверено</dt><dd>{formatCalendarDay(event.checkedAt)} · даты могут измениться</dd></div></dl></details>
    </>;
}

function ReminderEditor({event,reminder,now,onSave}:{event:BusinessCalendarEvent;reminder?:CalendarReminder;now:Date;onSave:(value:CalendarReminder|null)=>boolean}) {
    const {notify}=useSession();
    const options=REMINDER_OPTIONS.filter(option=>option.value!=='hour'||Boolean(event.time));
    const valid=(offset:ReminderOffset)=>reminderTime(event,offset)>now.getTime()&&reminderTime(event,offset)<=eventInstant(event);
    const [offset,setOffset]=useState<ReminderOffset>(reminder?.offset??options.find(option=>valid(option.value))?.value??'day');
    const [editing,setEditing]=useState(false);
    const available=canRemind(event)&&eventInstant(event)>now.getTime();
    const changed=Boolean(reminder&&!isReminderCurrent(event,reminder));
    const exportEvent=()=>{downloadCalendar(event,(editing||changed)&&valid(offset)?{offset,signature:scheduleSignature(event)}:reminder??(valid(offset)?{offset,signature:scheduleSignature(event)}:undefined));notify('Файл календаря скачан','Откройте .ics в своём календаре и подтвердите добавление.');};
    return <section className='u5-calendar-reminder-editor' aria-label='Напоминание'>
        {changed&&<p className='u5-calendar-change'><strong>Расписание изменилось.</strong> Обновите напоминание и файл в своём календаре.</p>}
        {reminder&&!editing&&!changed&&<div className='u5-calendar-reminder-saved' role='status'><BellMIcon/><div><strong>{formatReminderTime(reminderTime(event,reminder.offset))}</strong><span>{isReminderDue(event,reminder,now)?'Срок напоминания наступил':'Напоминание сохранено'} · на этом устройстве</span></div></div>}
        {available&&(editing||changed)&&<form onSubmit={e=>{e.preventDefault();if(!valid(offset))return;if(onSave({offset,signature:scheduleSignature(event)})){setEditing(false);notify('Напоминание сохранено','В открытом сервисе на этом устройстве.');}}}>
            <label htmlFor={`reminder-offset-${event.id}`}>Когда напомнить</label><div className='u5-calendar-reminder-controls'><SelectField surface='white' id={`reminder-offset-${event.id}`} value={offset} onChange={e=>setOffset(e.target.value as ReminderOffset)}>{options.map(option=><option key={option.value} value={option.value} disabled={!valid(option.value)}>{option.label}</option>)}</SelectField><Button view='primary' size={40} type='submit' disabled={!valid(offset)}>Сохранить</Button>{!changed&&<button className='u5-calendar-cancel' type='button' onClick={()=>{setOffset(reminder?.offset??options.find(option=>valid(option.value))?.value??'day');setEditing(false);}}>Отмена</button>}</div>
            <p className='u5-calendar-reminder-preview'>{valid(offset)?formatReminderTime(reminderTime(event,offset)):'Подходящего времени для напоминания уже нет.'}</p>
        </form>}
        {!available&&<p>{event.status==='cancelled'?'Событие отменено. Удалите его и из внешнего календаря.':event.status==='date-tbc'?'Напоминание станет доступно после подтверждения даты.':'Дата прошла или результат опубликован. Новое напоминание недоступно.'}</p>}
        <div className='u5-calendar-reminder-actions'>
            {available&&!editing&&!changed&&<Button view={reminder?'secondary':'primary'} size={40} leftAddons={<BellMIcon/>} onClick={()=>setEditing(true)}>{reminder?'Изменить напоминание':'Напомнить'}</Button>}
            {available&&<Button view='text' size={32} leftAddons={<DownloadMIcon/>} onClick={exportEvent}>В свой календарь</Button>}
            {reminder&&<button onClick={()=>{if(onSave(null))notify('Напоминание удалено','Если событие добавлено во внешний календарь, удалите его и там.');}}>Удалить</button>}
        </div>
        {available&&<div className='u5-calendar-delivery'><span>В сервисе — на этом устройстве, пока он открыт.</span><span>Файл .ics — для внешних уведомлений, без автообновления.</span></div>}
    </section>;
}

function NextRateDecision({onSelect,now}:{onSelect:(id:string)=>void;now:Date}) {
    const event=CALENDAR_EVENTS.find(item=>item.id==='cbr-key-rate-2026-12');
    if(!event||!canRemind(event)||eventInstant(event)<now.getTime())return null;
    return <button className='u5-calendar-rate' onClick={()=>onSelect(event.id)}><span>Следующее решение по ставке</span><strong>{formatCalendarDay(event.date)}</strong><span>{event.time?`${event.time} мск · `:''}Банк России</span><span className='u5-calendar-rate-action'>Что проверить заранее <ChevronRightMIcon/></span></button>;
}

export function UpcomingCalendarEntry() {
    const {profile}=useSession();const {reminders,now}=useCalendarReminders();
    const due=CALENDAR_EVENTS.find(event=>reminders[event.id]&&isReminderDue(event,reminders[event.id],now));
    const next=due??CALENDAR_EVENTS.find(event=>event.date>=moscowDay(now)&&calendarRelevance(event,profile)&&canRemind(event));
    return <UpcomingCalendarCard reminderDue={Boolean(due)} event={next?{id:next.id,date:next.date,title:next.title,when:`${timeUntilEvent(next.date,now)}${next.time?` · ${next.time} мск`:''}`,href:`#/calendar/${next.id}`}:undefined}/>;
}

export function CalendarNotificationBell({fresh}:{fresh:number}) {
    const {reminders,now}=useCalendarReminders();
    const count=CALENDAR_EVENTS.filter(event=>reminders[event.id]&&isReminderDue(event,reminders[event.id],now)).length;
    return <span className='u5-calendar-header-bell'><IconButton icon={BellMIcon} size={40} href={count?'#/calendar?filter=reminders':'#/news?filter=new'} aria-label={count?`Напоминания календаря: ${count}`:`События без разбора: ${fresh}`}/>{count>0&&<span aria-hidden='true'>{count}</span>}</span>;
}
