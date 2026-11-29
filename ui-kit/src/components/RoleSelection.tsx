import {Button} from '@alfalab/core-components/button';
import {useEffect,useId,useRef,useState,type ReactNode} from 'react';
import {Spinner} from '@alfalab/core-components/spinner';
import './role-selection.css';

export type RoleChoice={id:string;title:string;description:string};
const PORTRAITS=new Set(['owner','ceo','cfo','chief_accountant','treasurer','commercial_director','procurement_head','logistics_head','foreign_trade_head','hr_director']);
function Portrait({role}:{role:RoleChoice}) {
    return PORTRAITS.has(role.id)?<img src={`/assets/roles/${role.id}.webp`} alt='' width={300} height={400} decoding='async'/>:<span className='role-portrait-fallback' aria-hidden='true'>{role.title.slice(0,1)}</span>;
}

/** One choice opens the role context; portraits illustrate roles, not account identities. */
export function RoleSelection({company,roles,onSelect,pending,error,loading=false,onRetry,brand,onLogout}:{company:string;roles:RoleChoice[];onSelect:(id:string)=>void;pending?:string|null;error?:string|null;loading?:boolean;onRetry?:()=>void;brand?:ReactNode;onLogout?:()=>void}) {
    return <div className='role-selection'>
        <header className='role-selection-top'><div>{brand}</div><div><span className='role-selection-company'>{company}</span>{onLogout&&<button type='button' className='role-selection-exit' onClick={onLogout} disabled={Boolean(pending)}>Выйти</button>}</div></header>
        <main className='role-selection-main'>
            <div className='role-selection-heading'><h1>Выберите свою роль</h1><p>Покажем новости с учётом ваших задач</p></div>
            {loading?<OnboardingProgress label='Загружаем роли'/>:<>
                {roles.length>0&&<div className='role-selection-grid' aria-label='Доступные роли' aria-busy={Boolean(pending)}>
                    {roles.map(role=><button type='button' key={role.id} className='role-option' onClick={()=>onSelect(role.id)} disabled={Boolean(pending)} aria-label={`${role.title}. ${role.description}`}>
                        <span className='role-option-portrait'><Portrait role={role}/>{pending===role.id&&<span className='role-option-progress'><Spinner visible preset={48}/></span>}</span>
                        <span className='role-option-title'>{role.title}</span><span className='role-option-description'>{role.description}</span>
                    </button>)}
                </div>}
                {error&&<div className='role-selection-error' role='alert'><p>{error}</p>{onRetry&&<Button type='button' view='secondary' size={40} onClick={onRetry}>Повторить</Button>}</div>}
                {!roles.length&&!error&&<div className='role-selection-error' role='status'><p>Для этой компании пока нет доступных ролей.</p>{onRetry&&<Button type='button' view='secondary' size={40} onClick={onRetry}>Обновить</Button>}</div>}
            </>}
        </main>
    </div>;
}

export function OnboardingProgress({label}:{label:string}) {
    return <div className='role-loading' role='status' aria-live='polite'><span>{label}</span><span className='role-loading-dots' aria-hidden='true'><i/><i/><i/></span></div>;
}

/** A compact menu keeps the active role and all permitted alternatives in one place. */
export function RoleSwitcher({roles,value,onSelect,disabled=false}:{roles:RoleChoice[];value:string;onSelect:(id:string)=>void;disabled?:boolean}) {
    const [open,setOpen]=useState(false),root=useRef<HTMLDivElement>(null),trigger=useRef<HTMLButtonElement>(null),menuId=useId();
    const active=roles.find(role=>role.id===value);const options=useRef<(HTMLButtonElement|null)[]>([]);
    useEffect(()=>{if(!open)return;const close=(event:PointerEvent)=>{if(!root.current?.contains(event.target as Node))setOpen(false)};document.addEventListener('pointerdown',close);return()=>document.removeEventListener('pointerdown',close)},[open]);
    useEffect(()=>{if(open)options.current[Math.max(0,roles.findIndex(role=>role.id===value))]?.focus()},[open,roles,value]);
    if(!active)return null;
    return <div className='role-switcher' ref={root} onBlurCapture={event=>{if(event.relatedTarget&&!event.currentTarget.contains(event.relatedTarget as Node))setOpen(false)}}>
        <button ref={trigger} type='button' className='role-switcher-trigger' aria-label={`Роль: ${active.title}. Сменить роль`} aria-haspopup='menu' aria-expanded={open} aria-controls={menuId} disabled={disabled||roles.length<2} onClick={()=>setOpen(!open)} onKeyDown={event=>{if(event.key==='ArrowDown'||event.key==='ArrowUp'){event.preventDefault();setOpen(true)}}}>
            <span className='role-switcher-avatar'><Portrait role={active}/></span><span className='role-switcher-current'>{active.title}</span><svg viewBox='0 0 16 16' aria-hidden='true'><path d='m4 6 4 4 4-4' fill='none' stroke='currentColor' strokeWidth='1.5' strokeLinecap='round' strokeLinejoin='round'/></svg>
        </button>
        {open&&<div className='role-switcher-menu' id={menuId} role='menu' aria-label='Выбор роли' onKeyDown={event=>{
            const index=options.current.indexOf(document.activeElement as HTMLButtonElement);let next:number|null=null;
            if(event.key==='ArrowDown')next=(index+1)%roles.length;
            if(event.key==='ArrowUp')next=(index-1+roles.length)%roles.length;
            if(event.key==='Home')next=0;if(event.key==='End')next=roles.length-1;
            if(next!==null){event.preventDefault();options.current[next]?.focus()}
            if(event.key==='Escape'){event.preventDefault();setOpen(false);trigger.current?.focus()}
        }}>{roles.map((role,index)=><button type='button' key={role.id} ref={element=>{options.current[index]=element}} className='role-switcher-option' role='menuitemradio' aria-checked={role.id===value} onClick={()=>{setOpen(false);trigger.current?.focus();if(role.id!==value)onSelect(role.id)}}><span className='role-switcher-photo'><Portrait role={role}/></span><span><strong>{role.title}</strong><small>{role.description}</small></span>{role.id===value&&<svg viewBox='0 0 16 16' aria-hidden='true'><path d='m3 8 3 3 7-7' fill='none' stroke='currentColor' strokeWidth='1.5' strokeLinecap='round' strokeLinejoin='round'/></svg>}</button>)}</div>}
    </div>;
}
