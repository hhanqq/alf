import {useEffect,useId,useState} from 'react';
import {TooltipDesktop} from '@alfalab/core-components/tooltip/desktop';
import './news-impact.css';

export type ImpactTone = 'opportunity' | 'risk' | 'mixed' | 'unknown';
type ImpactClaim = {text:string;sources:string[]};
export type ImpactAnalysis = {
    insight:{model:string;risks:ImpactClaim[];opportunities:ImpactClaim[]};
    sources:Record<string,unknown>;
};
export type NewsImpactValue = {
    tone:ImpactTone;
    label:string;
    explanation:string;
    risks:string[];
    opportunities:string[];
};
const unknown=(label:string,explanation:string):NewsImpactValue=>({tone:'unknown',label,explanation,risks:[],opportunities:[]});

/** A summary of the company analysis, not headline sentiment or a probability score. */
export function getNewsImpact(view?:ImpactAnalysis, state:'loading'|'missing'|'error'='missing'):NewsImpactValue {
    if(!view)return state==='loading'
        ?unknown('Проверяем влияние','Читаем готовый разбор для выбранной компании.')
        :state==='error'?unknown('Оценка недоступна','Оценка не загрузилась. Повторите загрузку в разборе новости.')
        :unknown('Влияние ещё не оценено','Риски и возможности для компании появятся после AI-разбора.');
    if(/stub|mock|demo/i.test(view.insight.model))return unknown('Влияние ещё не оценено','Шаблонного разбора недостаточно для оценки влияния на компанию.');
    const risks=view.insight.risks.filter(claim=>claim.text.trim());
    const opportunities=view.insight.opportunities.filter(claim=>claim.text.trim());
    if(!risks.length&&!opportunities.length)return unknown('Влияние не определено','Влияние не определено. Это не означает отсутствия рисков.');
    // Never turn partial/missing evidence into an apparently positive assessment.
    if([...risks,...opportunities].some(claim=>!claim.sources.length||claim.sources.some(ref=>!view.sources[ref])))return unknown('Недостаточно оснований','Не хватает источников для оценки. Проверьте основания в разборе.');
    const tone:ImpactTone=risks.length&&opportunities.length?'mixed':risks.length?'risk':'opportunity';
    return {tone,label:tone==='mixed'?'Риски и возможности':tone==='risk'?'Есть риски':'Есть возможности',explanation:'Оценка по разбору вашей компании. Возможные последствия, а не гарантия результата.',risks:risks.map(claim=>claim.text),opportunities:opportunities.map(claim=>claim.text)};
}

export function NewsImpact({value}:{value:NewsImpactValue}) {
    const [open,setOpen]=useState(false);
    const hintId=useId();
    const contentKey=JSON.stringify(value);
    useEffect(()=>{
        if(!open)return;
        const dismiss=(event:KeyboardEvent)=>{
            if(event.key==='Escape'){
                setOpen(false);
                event.stopPropagation();
            }
        };
        document.addEventListener('keydown',dismiss,true);
        return()=>document.removeEventListener('keydown',dismiss,true);
    },[open]);
    // A changed company/analysis must not retain the previous explanation.
    useEffect(()=>setOpen(false),[contentKey]);
    const [anchor,setAnchor]=useState<HTMLButtonElement|null>(null);
    return <div className='news-impact' data-impact={value.tone}>
        <TooltipDesktop
            open={open}
            onOpen={()=>setOpen(true)}
            onClose={()=>setOpen(false)}
            onOpenDelay={120}
            onCloseDelay={100}
            position='right-start'
            fallbackPlacements={['bottom-start','top-start','left-start']}
            // Let Core/Popper shift the hint when start alignment reaches a viewport edge.
            preventOverflow={false}
            anchor={anchor}
            offset={[0,6]}
            withTransition={false}
            targetTag='span'
            targetClassName='news-impact-target'
            contentClassName='news-impact-tooltip-content'
            popoverClassName='news-impact-popover'
            content={<div id={hintId} role='tooltip' className='news-impact-hint'>
                <p>{value.explanation}</p>

            </div>}
        >
        <button ref={setAnchor} type='button' className='news-impact-trigger'
            aria-describedby={open?hintId:undefined}
            aria-expanded={open}
            onFocus={event=>{if(event.currentTarget.matches(':focus-visible'))setOpen(true);}}
            onBlur={()=>setOpen(false)}
            onClick={()=>setOpen(true)}
        ><svg className='news-impact-icon' viewBox='0 0 20 20' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.6' strokeLinecap='round' strokeLinejoin='round'>
            {value.tone==='opportunity'?<path d='M4 14 9 9l3 3 4-8m-5 0h5v5'/>:value.tone==='risk'?<path d='m4 6 5 5 3-3 4 8m-5 0h5v-5'/>:value.tone==='mixed'?<path d='M6 16V4m-3 3 3-3 3 3m5-3v12m-3-3 3 3 3-3'/>:<><circle cx='10' cy='10' r='7'/><path d='M10 9v5m0-8v.1'/></>}
        </svg><span>{value.label}</span><svg className='news-impact-help' viewBox='0 0 16 16' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.3'><circle cx='8' cy='8' r='6'/><path d='M8 7v4m0-7v1'/></svg></button>
        </TooltipDesktop>
    </div>;
}
