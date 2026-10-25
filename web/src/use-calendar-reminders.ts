import { useEffect, useState } from 'react';
import { useSession } from './App';
import { CALENDAR_EVENTS } from './calendar-data';
import type { CalendarReminder, CalendarReminders } from './calendar-utils';

const changedEvent = 'alfa:calendar-reminders';
function read(key: string): CalendarReminders {
    try {
        const value = JSON.parse(localStorage.getItem(key) ?? '{}');
        if (!value || Array.isArray(value) || typeof value !== 'object') return {};
        return Object.fromEntries(Object.entries(value).filter(([id, entry]) => {
            const r = entry as CalendarReminder | null;
            return CALENDAR_EVENTS.some(event=>event.id===id) && r && typeof r.signature==='string' && ['week','day','hour','same-day'].includes(r.offset) && (r.acknowledged===undefined || typeof r.acknowledged==='boolean');
        })) as CalendarReminders;
    } catch { return {}; }
}
export function useCalendarReminders() {
    const { me, notify } = useSession();
    const key = `alfa:calendar:v1:${me.id}:${me.company_id}`;
    const [reminders, setReminders] = useState<CalendarReminders>(()=>read(key));
    const [now,setNow] = useState(()=>new Date());
    useEffect(()=>{
        const refresh=()=>{setReminders(read(key));setNow(new Date());};
        refresh(); const timer=setInterval(()=>setNow(new Date()),30000);
        window.addEventListener(changedEvent,refresh);window.addEventListener('storage',refresh);window.addEventListener('focus',refresh);
        return()=>{clearInterval(timer);window.removeEventListener(changedEvent,refresh);window.removeEventListener('storage',refresh);window.removeEventListener('focus',refresh);};
    },[key]);
    const save = (id: string, reminder: CalendarReminder | null) => {
        const next={...read(key)};if(reminder)next[id]=reminder;else delete next[id];
        try {localStorage.setItem(key,JSON.stringify(next));setReminders(next);window.dispatchEvent(new Event(changedEvent));return true;}
        catch {notify('Не удалось сохранить напоминание','Проверьте доступ к хранилищу браузера. Событие можно скачать для календаря.');return false;}
    };
    return {reminders,save,now};
}
