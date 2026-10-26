import {useEffect,useId,useState} from 'react';
import {TooltipDesktop} from '@alfalab/core-components/tooltip/desktop';
import {ClockSIcon} from '@alfalab/icons-glyph/ClockSIcon';
import './refresh-status.css';

/** The timestamp is committed by the data owner after a successful response. */
export function RefreshStatus({updatedAt}:{updatedAt:number|null}) {
    const [open,setOpen]=useState(false),[anchor,setAnchor]=useState<HTMLButtonElement|null>(null);
    const hintId=useId();
    useEffect(()=>{
        if(!open)return;
        const dismiss=(event:KeyboardEvent)=>{if(event.key==='Escape'){setOpen(false);event.stopPropagation();}};
        document.addEventListener('keydown',dismiss,true);
        return()=>document.removeEventListener('keydown',dismiss,true);
    },[open]);
    const valid=updatedAt!==null&&Number.isFinite(new Date(updatedAt).getTime());
    const time=valid?new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'long',year:'numeric',hour:'2-digit',minute:'2-digit',second:'2-digit'}).format(new Date(updatedAt!)):null;
    return <TooltipDesktop open={open} onOpen={()=>setOpen(true)} onClose={()=>setOpen(false)}
        onOpenDelay={120} onCloseDelay={100} position='bottom-end'
        fallbackPlacements={['bottom-start','top-end','top-start']} preventOverflow={false}
        anchor={anchor} offset={[0,8]} withTransition={false} targetTag='span'
        targetClassName='refresh-status-target' contentClassName='refresh-status-content'
        popoverClassName='refresh-status-popover'
        content={<div id={hintId} role='tooltip' className='refresh-status-hint'><strong>Последнее обновление подборки</strong>{time?<time dateTime={new Date(updatedAt!).toISOString()}>{time}</time>:<span>Подборка ещё не обновлялась</span>}</div>}
    >
        <button ref={setAnchor} className='refresh-status-trigger' type='button'
            aria-label='Когда обновлялась подборка' aria-describedby={open?hintId:undefined} aria-expanded={open}
            onFocus={event=>{if(event.currentTarget.matches(':focus-visible'))setOpen(true);}}
            onBlur={()=>setOpen(false)} onClick={()=>setOpen(true)}><ClockSIcon aria-hidden='true'/></button>
    </TooltipDesktop>;
}
