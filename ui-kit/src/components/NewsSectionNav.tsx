import {useId,useRef,useState} from 'react';
import {CountBadge} from './CountBadge';
import './news-section-nav.css';

export type NewsSection={id:string;title:string;count:number};
/** Direct section selection; only the chosen section is rendered in the adjacent list. */
export function NewsSectionNav({sections,value,onChange,label='Темы',allLabel='Все события'}:{sections:NewsSection[];value:string;onChange:(id:string)=>void;label?:string;allLabel?:string}) {
    const [open,setOpen]=useState(false),listId=useId(),trigger=useRef<HTMLButtonElement>(null);
    const current=sections.find(section=>section.id===value);
    const choose=(id:string)=>{onChange(id);setOpen(false);if(trigger.current?.offsetParent!==null)trigger.current?.focus({preventScroll:true});};
    return <nav className={`news-section-nav${open?' is-open':''}`} aria-label='Разделы событий'>
        <h2>{label}</h2>
        <button className='news-section-trigger' type='button' ref={trigger} aria-expanded={open} aria-controls={listId} onClick={()=>setOpen(previous=>!previous)}><span>{current?.title??allLabel}</span>{current&&<CountBadge value={current.count}/>}<svg viewBox='0 0 16 16' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.5'><path d='m4 6 4 4 4-4'/></svg></button>
        <div className='news-section-options' id={listId}>
            <button type='button' aria-pressed={value==='all'} onClick={()=>choose('all')}>{allLabel}</button>
            {sections.map(section=><button key={section.id} type='button' aria-pressed={value===section.id} onClick={()=>choose(section.id)}><span>{section.title}</span><CountBadge value={section.count}/></button>)}
        </div>
    </nav>;
}
