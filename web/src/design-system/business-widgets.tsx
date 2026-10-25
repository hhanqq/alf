import { useEffect, useId, useRef, useState, type CSSProperties } from 'react';
import './business-widgets.css';

export type ActivityDay = { date: string; label: string; events: number; ready: number };

function useEntered<T extends HTMLElement>(replayKey = 0) {
  const ref = useRef<T>(null);
  const [entered, setEntered] = useState(false);
  useEffect(() => {
    const node = ref.current;
    if (!node) return;
    setEntered(false);
    if (!('IntersectionObserver' in window)) { setEntered(true); return; }
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) { setEntered(true); observer.disconnect(); }
    }, { threshold: 0.15 });
    observer.observe(node);
    return () => observer.disconnect();
  }, [replayKey]);
  return { ref, entered };
}
function useReducedMotion() {
  const [reduced, setReduced] = useState(() => typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  useEffect(() => {
    const media = window.matchMedia('(prefers-reduced-motion: reduce)');
    const update = () => setReduced(media.matches);
    update(); media.addEventListener('change', update);
    return () => media.removeEventListener('change', update);
  }, []);
  return reduced;
}
function WidgetIcon({ kind }: { kind: 'chevron' | 'check' | 'info' }) {
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    {kind === 'chevron' ? <path d="m9 6 6 6-6 6" /> : kind === 'check' ? <><circle cx="12" cy="12" r="9" /><path d="m8 12 3 3 5-6" /></> : <><circle cx="12" cy="12" r="9" /><path d="M12 11v6M12 7h.01" /></>}
  </svg>;
}

export type RollingNumberProps = { value: number; durationMs?: number; className?: string; locale?: string; label?: string; replayKey?: number };
/** Decorative digit strips are hidden from AT. Only the actual final number is accessible. */
export function RollingNumber({ value, durationMs = 1650, className = '', locale = 'ru-RU', label, replayKey = 0 }: RollingNumberProps) {
  const formatted = value.toLocaleString(locale);
  const previous = useRef(formatted);
  const { ref, entered } = useEntered<HTMLSpanElement>(replayKey);
  const reduced = useReducedMotion();
  const [roll, setRoll] = useState({ from: formatted, to: formatted, version: 0 });
  useEffect(() => {
    if (!entered || reduced) { previous.current = formatted; return; }
    setRoll(old => ({ from: previous.current, to: formatted, version: old.version + 1 }));
    previous.current = formatted;
  }, [formatted, entered, reduced]);
  const animate = entered && !reduced && roll.to === formatted && roll.version > 0;
  const oldDigits = roll.from.padStart(formatted.length, '0');
  const digitCount = [...formatted].filter(char => /\d/.test(char)).length;
  let digitIndex = 0;
  return <span ref={ref} className={`u5-rolling-number ${className}`}>
    <span className="u5-sr-only">{label ? `${label}: ` : ''}{formatted}</span>
    <span className="u5-rolling-visual" aria-hidden="true">{[...formatted].map((char, index) => {
      if (!/\d/.test(char) || !animate) return <span key={`${index}-static`}>{char}</span>;
      const from = Number(/\d/.test(oldDigits[index] ?? '') ? oldDigits[index] : char);
      const count = 10 + ((Number(char) - from + 10) % 10);
      const delay = digitIndex++ * Math.min(45, 240 / Math.max(1, digitCount - 1));
      return <span key={`${roll.version}-${index}`} className="u5-digit-window"><span className="u5-digit-strip" style={{ '--u5-digit-steps': count, '--u5-roll-duration': `${Math.max(0, durationMs - delay)}ms`, '--u5-roll-delay': `${delay}ms` } as CSSProperties}>{Array.from({ length: count + 1 }, (_, step) => <span key={step}>{(from + step) % 10}</span>)}</span></span>;
    })}</span>
  </span>;
}

/** Geometry from the user's Alfa reference. Coverage is not financial risk or confidence. */
export function CoverageGauge({ ready, total, saved = 0, href = '#/news', replayKey = 0 }: { ready: number; total: number; saved?: number; href?: string; replayKey?: number }) {
  const id = useId().replace(/:/g, '');
  const { ref, entered } = useEntered<HTMLElement>(replayKey);
  const reduced = useReducedMotion();
  const progress = total > 0 ? Math.min(100, Math.max(0, ready / total * 100)) : 0;
  const shown = entered || reduced ? progress : 0;
  const complete = total > 0 && ready === total;
  const state = total <= 0 ? 'empty' : complete ? 'full' : 'partial';
  return <section ref={ref} className="u5-coverage" aria-label={`Готово разборов: ${ready} из ${total}`}>
    <a className="u5-widget-title" href={href}><h2>Покрытие разборами</h2><WidgetIcon kind="chevron" /></a>
    <div className="u5-gauge">
      <svg viewBox="0 0 320 182" aria-hidden="true">
        <defs><linearGradient id={id} x1="0" y1="1" x2="1" y2="0"><stop stopColor="#cc864d"/><stop offset="1" stopColor="#da777d"/></linearGradient></defs>
        <path d="M 20 160 A 140 140 0 0 1 300 160" pathLength="100" fill="none" stroke="#f0efed" strokeWidth="5"/>
        <path className="u5-gauge-track" d="M 20 160 A 140 140 0 0 1 300 160" pathLength="100" fill="none" stroke={`url(#${id})`} strokeWidth="5" strokeLinecap="round" strokeDasharray={`${shown} 100`} opacity={shown > 0 ? 1 : 0}/>
        {[0,1,2].map(step => { const a=Math.PI-(step+1)*Math.PI/4; return <circle className="u5-gauge-point" key={step} cx={160+140*Math.cos(a)} cy={160-140*Math.sin(a)} r="5" fill={(step+1)*25<=shown?'#c98f70':'#e2dfdb'} stroke="white" strokeWidth="4"/>; })}
      </svg>
      <div className="u5-gauge-copy"><span className="u5-gauge-mark" aria-hidden="true"><WidgetIcon kind={complete ? 'check' : 'info'} /></span><strong>{total > 0 ? <><RollingNumber value={ready} replayKey={replayKey} /> из {total} готовы</> : 'Пока нет событий'}</strong><p key={state} className="u5-gauge-label">{state === 'full' ? 'У всех событий есть разбор' : state === 'empty' ? 'Покрытие появится, когда в подборке будут события' : 'Откройте событие, чтобы проверить влияние на компанию'}</p></div>
    </div>
    <div className="u5-criteria"><a href={`${href}?filter=ready`}><span>Готовые разборы</span><b>{ready}</b></a><a href={`${href}?filter=new`}><span>Без разбора</span><b>{Math.max(0,total-ready)}</b></a><a href="#/saved"><span>Сохранённое</span><b>{saved}</b></a></div>
    <p className="u5-widget-caption">Состояние текущей подборки: {ready} из {total}. Это покрытие, не достоверность.</p>
  </section>;
}

export type ActivityChartProps = { days: ActivityDay[]; title?: string; staggerMs?: number; replayKey?: number };
/** Existing groups transition their scale ratio on updates; only entry/replay grows from baseline. */
export function ActivityChart({ days, title = 'События за неделю', staggerMs = 90, replayKey = 0 }: ActivityChartProps) {
  const { ref, entered } = useEntered<HTMLElement>(replayKey);
  const reduced = useReducedMotion();
  const maximum = Math.max(2,...days.flatMap(day => [day.events, day.ready]));
  const top = Math.ceil(maximum / 2) * 2;
  return <section ref={ref} className={`u5-activity ${entered || reduced ? 'u5-chart-entered' : 'u5-chart-waiting'}`} aria-label="Динамика событий и готовых разборов" style={{ '--u5-stagger': `${staggerMs}ms`, '--u5-chart-columns': Math.max(1, days.length) } as CSSProperties}>
    <div className="u5-widget-title"><h2>{title}</h2></div>
    <div className="u5-chart-legend"><span><i className="u5-dot--green"/>События</span><span><i className="u5-dot--red"/>С разбором</span></div>
    {days.length ? <div className="u5-bars-layout"><div className="u5-chart-axis" aria-hidden="true">{[top,top/2,0].map(value=><span key={value}>{value}</span>)}</div><div className="u5-chart-bars">{days.map((day,index)=><div key={day.date} className="u5-bar-group" style={{'--u5-order':index} as CSSProperties} tabIndex={0} aria-label={`${day.label}: событий ${day.events}, с разбором ${day.ready}`}><div className="u5-bar-pair" aria-hidden="true"><i className="u5-bar u5-bar--green" style={{ '--u5-bar-ratio': Math.max(0,day.events)/top } as CSSProperties}/><i className="u5-bar u5-bar--red" style={{ '--u5-bar-ratio': Math.max(0,day.ready)/top } as CSSProperties}/></div><span aria-hidden="true">{day.label}</span><div role="tooltip">{day.events} событий · {day.ready} с разбором</div></div>)}</div></div> : <p className="u5-chart-empty">Нет данных за выбранный период</p>}
    <p className="u5-widget-caption">По дате публикации в текущей подборке. «С разбором» — часть событий, серии не суммируются.</p>
  </section>;
}
