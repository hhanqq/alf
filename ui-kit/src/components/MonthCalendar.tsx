import { useId, useRef } from 'react';
import { ChevronLeftMIcon } from '@alfalab/icons-glyph/ChevronLeftMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import './month-calendar.css';

const dayKey = (date: Date) => date.toISOString().slice(0, 10);
const fullDate = (date: string) => new Date(`${date}T12:00:00Z`).toLocaleDateString('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
export function shiftMonth(month: string, offset: number) {
    const [year, number] = month.split('-').map(Number);
    return dayKey(new Date(Date.UTC(year, number - 1 + offset, 1))).slice(0, 7);
}

/** Controlled date navigation. Dots mean scheduled events, never predicted importance. */
export function MonthCalendar({ month, selectedDate, today, eventDates, onMonthChange, onSelectDate }: {
    month: string; selectedDate?: string | null; today: string;
    eventDates: Record<string, number>;
    onMonthChange: (month: string) => void; onSelectDate: (date: string) => void;
}) {
    const titleId = useId();
    const root = useRef<HTMLElement>(null);
    const [year, number] = month.split('-').map(Number);
    const start = new Date(Date.UTC(year, number - 1, 1));
    const count = new Date(Date.UTC(year, number, 0)).getUTCDate();
    const leading = (start.getUTCDay() + 6) % 7;
    const dates = Array.from({ length: Math.ceil((count + leading) / 7) * 7 }, (_, i) => {
        const day = i - leading + 1;
        return day > 0 && day <= count ? `${month}-${String(day).padStart(2, '0')}` : null;
    });
    const focusDate = selectedDate?.startsWith(month) ? selectedDate : today.startsWith(month) ? today : `${month}-01`;
    const focus = (date: string) => {
        if (!date.startsWith(month)) onMonthChange(date.slice(0, 7));
        requestAnimationFrame(() => root.current?.querySelector<HTMLButtonElement>(`[data-day="${date}"]`)?.focus());
    };
    return <section className='u5-month-calendar' ref={root} aria-labelledby={titleId}>
        <header><h2 id={titleId} aria-live='polite'>{start.toLocaleDateString('ru-RU', { month: 'long', year: 'numeric', timeZone: 'UTC' }).replace(' г.', '')}</h2>
            <div><button type='button' aria-label='Предыдущий месяц' onClick={() => onMonthChange(shiftMonth(month, -1))}><ChevronLeftMIcon/></button><button type='button' aria-label='Следующий месяц' onClick={() => onMonthChange(shiftMonth(month, 1))}><ChevronRightMIcon/></button></div>
        </header>
        <table role='grid' aria-labelledby={titleId}><thead><tr>{['Понедельник', 'Вторник', 'Среда', 'Четверг', 'Пятница', 'Суббота', 'Воскресенье'].map((day, i) => <th key={day} scope='col' abbr={day}>{['Пн','Вт','Ср','Чт','Пт','Сб','Вс'][i]}</th>)}</tr></thead>
            <tbody>{Array.from({ length: dates.length / 7 }, (_, week) => <tr key={week}>{dates.slice(week * 7, week * 7 + 7).map((date, i) => <td key={date ?? i} aria-selected={date ? date === selectedDate : undefined}>
                {date && <button type='button' data-day={date} tabIndex={date === focusDate ? 0 : -1} aria-current={date === today ? 'date' : undefined}
                    aria-label={`${fullDate(date)}${eventDates[date] ? `, событий: ${eventDates[date]}` : ', нет событий'}`}
                    className={`${date === selectedDate ? 'is-selected' : ''} ${eventDates[date] ? 'has-events' : ''}`}
                    onClick={() => onSelectDate(date)} onKeyDown={event => {
                        const parsed = new Date(`${date}T12:00:00Z`);
                        const weekday = (parsed.getUTCDay() + 6) % 7;
                        const offsets: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7, Home: -weekday, End: 6 - weekday };
                        if (event.key in offsets) { event.preventDefault(); parsed.setUTCDate(parsed.getUTCDate() + offsets[event.key]); focus(dayKey(parsed)); }
                        if (event.key === 'PageUp' || event.key === 'PageDown') { event.preventDefault(); const next = shiftMonth(month, event.key === 'PageUp' ? -1 : 1); const [y,m] = next.split('-').map(Number); focus(`${next}-${String(Math.min(parsed.getUTCDate(), new Date(Date.UTC(y,m,0)).getUTCDate())).padStart(2,'0')}`); }
                    }}>{Number(date.slice(-2))}<span className='u5-month-dot' aria-hidden='true'/></button>}
            </td>)}</tr>)}</tbody>
        </table>
        <p className='u5-month-legend'><span aria-hidden='true'/>Запланировано событие</p>
    </section>;
}

export function CalendarDateBadge({ date }: { date: string }) {
    return <time dateTime={date} className='u5-calendar-date'><strong>{Number(date.slice(-2))}</strong><span>{new Date(`${date}T12:00:00Z`).toLocaleDateString('ru-RU', { month: 'short', timeZone: 'UTC' }).replace('.', '')}</span></time>;
}
