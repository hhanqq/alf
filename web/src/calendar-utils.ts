import type { BusinessCalendarEvent } from './calendar-data';

export type ReminderOffset = 'week' | 'day' | 'hour' | 'same-day';
export const REMINDER_OPTIONS: { value: ReminderOffset; label: string }[] = [
    {value:'week',label:'За неделю'}, {value:'day',label:'За день'}, {value:'hour',label:'За час'}, {value:'same-day',label:'В день события'},
];
export interface CalendarReminder { offset: ReminderOffset; signature: string; acknowledged?: boolean; }
export type CalendarReminders = Record<string, CalendarReminder>;
export const moscowDay = (now = new Date()) => new Intl.DateTimeFormat('sv-SE', {timeZone:'Europe/Moscow',year:'numeric',month:'2-digit',day:'2-digit'}).format(now);
export const formatCalendarDay = (date: string, year = false) => new Date(`${date}T12:00:00Z`).toLocaleDateString('ru-RU',{day:'numeric',month:'long',...(year?{year:'numeric' as const}:{}),timeZone:'UTC'});
export const formatReminderTime = (timestamp: number) => new Date(timestamp).toLocaleString('ru-RU',{day:'numeric',month:'long',hour:'2-digit',minute:'2-digit',timeZone:'Europe/Moscow'}) + ' мск';
export function timeUntilEvent(date: string, now = new Date()) {
    const days = Math.round((Date.parse(date+'T00:00:00Z')-Date.parse(moscowDay(now)+'T00:00:00Z'))/86400000);
    if(days===0)return 'Сегодня';if(days===1)return 'Завтра';if(days<0)return 'Дата прошла';
    const form=new Intl.PluralRules('ru').select(days);
    return `Через ${days} ${form==='one'?'день':form==='few'?'дня':'дней'}`;
}
export const scheduleSignature = (event: BusinessCalendarEvent) => `${event.date}|${event.time ?? ''}|${event.status}`;
export const eventInstant = (event: BusinessCalendarEvent) => Date.parse(`${event.date}T${event.time ?? '23:59:59'}+03:00`);
export function calendarStatus(event: BusinessCalendarEvent, now = new Date()): string {
    if (event.status === 'cancelled') return 'Отменено';
    if (event.status === 'date-tbc') return 'Дата уточняется';
    if (event.result) return 'Результат опубликован';
    if (eventInstant(event) < now.getTime()) return 'Ожидаем публикацию';
    if (event.status === 'moved') return 'Перенесено';
    return 'Запланировано';
}
export function reminderTime(event: BusinessCalendarEvent, offset: ReminderOffset): number {
    const clock = offset === 'same-day' || !event.time ? '09:00' : event.time;
    const base = Date.parse(`${event.date}T${clock}+03:00`);
    return base - (offset === 'week' ? 7*86400000 : offset === 'day' ? 86400000 : offset === 'hour' ? 3600000 : 0);
}
export const canRemind = (event: BusinessCalendarEvent) => !event.result && !['cancelled','date-tbc'].includes(event.status);
export const isReminderCurrent = (event: BusinessCalendarEvent, reminder: CalendarReminder) => canRemind(event) && reminder.signature === scheduleSignature(event);
export const isReminderDue = (event: BusinessCalendarEvent, reminder: CalendarReminder, now = new Date()) => isReminderCurrent(event,reminder) && !reminder.acknowledged && reminderTime(event,reminder.offset) <= now.getTime();
const icsText = (value: string) => value.replace(/\\/g,'\\\\').replace(/\r?\n/g,'\\n').replace(/,/g,'\\,').replace(/;/g,'\\;');
const utcStamp = (time: number) => new Date(time).toISOString().replace(/[-:]/g,'').replace(/\.\d{3}Z/,'Z');
// RFC 5545 lines are limited in octets; never split a multibyte Cyrillic character.
const fold = (line: string) => {
    let result = '', current = '', length = 0;
    for (const char of line) {
        const bytes = new TextEncoder().encode(char).length;
        if (length + bytes > 75) { result += current+'\r\n'; current=' '; length=1; }
        current += char; length += bytes;
    }
    return result+current;
};
export function calendarIcs(event: BusinessCalendarEvent, reminder?: CalendarReminder, now = new Date()): string {
    const lines = ['BEGIN:VCALENDAR','VERSION:2.0','PRODID:-//Alfa Business Prototype//Business Calendar//RU','CALSCALE:GREGORIAN','BEGIN:VEVENT',`UID:${event.id}@alfa-business-calendar.local`,`DTSTAMP:${utcStamp(now.getTime())}`,`SEQUENCE:${Number(event.checkedAt.replaceAll('-',''))}`];
    if (event.time) lines.push(`DTSTART:${utcStamp(Date.parse(`${event.date}T${event.time}+03:00`))}`);
    else {
        const next = new Date(`${event.date}T12:00:00Z`); next.setUTCDate(next.getUTCDate()+1);
        lines.push(`DTSTART;VALUE=DATE:${event.date.replaceAll('-','')}`,`DTEND;VALUE=DATE:${next.toISOString().slice(0,10).replaceAll('-','')}`);
    }
    lines.push(`SUMMARY:${icsText(event.title)}`,`DESCRIPTION:${icsText(`${event.description}\nИсточник: ${event.sourceUrl}\nРасписание проверено ${event.checkedAt}. Даты могут измениться. Этот файл не обновляется автоматически.${!event.time?' Время публикации не объявлено.':''}`)}`,`URL:${event.sourceUrl}`,'TRANSP:TRANSPARENT',`STATUS:${event.status==='cancelled'?'CANCELLED':'TENTATIVE'}`);
    if (reminder && isReminderCurrent(event,reminder) && reminderTime(event,reminder.offset) > now.getTime()) lines.push('BEGIN:VALARM',`TRIGGER;VALUE=DATE-TIME:${utcStamp(reminderTime(event,reminder.offset))}`,'ACTION:DISPLAY',`DESCRIPTION:${icsText(event.title)}`,'END:VALARM');
    lines.push('END:VEVENT','END:VCALENDAR');
    return lines.map(fold).join('\r\n')+'\r\n';
}
export function downloadCalendar(event: BusinessCalendarEvent, reminder?: CalendarReminder) {
    const blob = new Blob([calendarIcs(event,reminder)], {type:'text/calendar;charset=utf-8'});
    const url = URL.createObjectURL(blob); const link = document.createElement('a');
    link.href=url; link.download=`${event.id}.ics`; document.body.appendChild(link); link.click(); link.remove();
    setTimeout(()=>URL.revokeObjectURL(url),1000);
}
