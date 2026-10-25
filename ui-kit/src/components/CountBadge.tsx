import './count-badge.css';

/** A count is not urgency. Neutral by default; the capsule grows with the number. */
export function CountBadge({value,label,className=''}:{value:number;label?:string;className?:string}) {
    const count=Math.max(0,Math.floor(Number.isFinite(value)?value:0));
    return <span className={`u5-count-badge ${className}`} aria-label={label?`${label}: ${count}`:undefined}>{count.toLocaleString('ru-RU')}</span>;
}
