import {useSession} from '../App';
import {modeCacheKey} from '../runtime-mode';
import {useCallback,useEffect,useMemo,useState} from 'react';
import {api,type BackdropView} from '../api';
import {BACKDROP_HOURS,getBackdropRelation,type NewsBackdropValue} from './NewsBackdrop';
import type {NewsImpactValue} from './NewsImpact';

const POLL_MS=45_000;
const labels={risk:'Есть риски',opportunity:'Есть возможности',mixed:'Риски и возможности',unknown:'Уточнить влияние'};

/** Server-validated relations; legacy unknown is unchecked, never unrelated. */
export function backdropValue(snapshot:BackdropView|undefined,loading:boolean,error?:string):NewsBackdropValue {
    const entries=(snapshot?.entries??[]).map(entry=>{
        const impact:NewsImpactValue={
            tone:entry.tone,
            label:labels[entry.tone],
            explanation:entry.reason?.trim()||(entry.tone==='unknown'?(entry.relation_status==='confirmed'?'Связь с компанией подтверждена, но для вывода о последствиях недостаточно данных.':'Связь с компанией и влияние пока не определены.'):'По готовому разбору. Это возможные последствия, а не гарантия результата.'),
            risks:entry.tone==='unknown'?[]:entry.risks,
            opportunities:entry.tone==='unknown'?[]:entry.opportunities,
        };
        const relationStatus=entry.relation_status??(entry.state==='ready'&&entry.tone!=='unknown'?'confirmed':'unchecked');
        return {relationStatus,uncertainty:entry.uncertainty,missingConditions:entry.missing_conditions,id:entry.story_id,title:entry.title,assessmentKind:entry.assessment_kind,evidenceSources:entry.evidence_sources,publishedAt:entry.published_at,href:`#/assistant/${entry.story_id}`,impact};
    });
    // Entries remain the full personal window; only confirmed relations form the backdrop.
    // Recompute from entries so old API counters cannot include unrelated unknown news.
    const total=snapshot?.total??0,unknown=entries.filter(entry=>entry.impact.tone==='unknown').length;
    const relatedEntries=entries.filter(entry=>getBackdropRelation(entry)==='confirmed');
    const related=relatedEntries.length,needsClarification=relatedEntries.filter(entry=>entry.impact.tone==='unknown').length;
    const assessed=related-needsClarification;
    const risks=relatedEntries.filter(entry=>entry.impact.risks.length>0).length,opportunities=relatedEntries.filter(entry=>entry.impact.opportunities.length>0).length;
    const unconfirmed=entries.filter(entry=>getBackdropRelation(entry)==='unconfirmed').length,unchecked=entries.filter(entry=>getBackdropRelation(entry)==='unchecked').length;
    const preparing=!!snapshot?.preparing,failed=snapshot?.failed??0;
    const tone=!assessed?'unknown':risks&&opportunities?'mixed':risks?'risk':'opportunity';
    const label=assessed?(tone==='mixed'?'Смешанный фон':tone==='risk'?'Есть риски':'Есть возможности'):related?'Влияние уточняется':error?(snapshot?'Фон не обновлён':'Фон недоступен'):preparing?'Проверяем новости':loading?'Загружаем фон':failed?'Оценки не готовы':unchecked?'Связь ещё не проверена':'Пока нет значимых событий';
    return {entries,total,related,needsClarification,unconfirmed,unchecked,assessed,checked:(snapshot?.entries??[]).filter(entry=>entry.state==='ready'||entry.state==='insufficient').length,risks,opportunities,unknown,tone,label,loading,preparing,failed,error,scope:'personal'};
}

type State={scope:string;snapshot?:BackdropView;loading:boolean;error?:string};

/** Read-only summary of the entire personal window. Never starts an analysis. */
export function useNewsBackdrop(baseScope:string,refreshKey:string) {
    const {me}=useSession();
    const scope=`${baseScope}:${modeCacheKey(me)}`;
    const [revision,setRevision]=useState(0);
    const refresh=useCallback(()=>setRevision(value=>value+1),[]);
    const [state,setState]=useState<State>({scope:'',loading:true});
    useEffect(()=>{
        let active=true,sequence=0;
        let controller:AbortController|undefined;
        const read=async()=>{
            const ticket=++sequence;
            controller?.abort();
            controller=new AbortController();
            const signal=controller.signal;
            setState(previous=>({scope,snapshot:previous.scope===scope?previous.snapshot:undefined,loading:true}));
            try{
                const snapshot=await api.backdrop(signal,BACKDROP_HOURS);
                // A broken/partial response must not be displayed as an empty personal feed.
                if(snapshot.period_hours!==BACKDROP_HOURS||!Array.isArray(snapshot.entries)||snapshot.entries.length!==snapshot.total)throw new Error('Неполный ответ новостного фона');
                if(active&&!signal.aborted&&ticket===sequence)setState({scope,snapshot,loading:false});
            }catch{
                if(active&&!signal.aborted&&ticket===sequence)setState(previous=>{
                    const snapshot=previous.scope===scope?previous.snapshot:undefined;
                    return {scope,snapshot,loading:false,error:snapshot?'Не удалось обновить фон. Показан предыдущий срез.':'Не удалось загрузить новостной фон. Повторите загрузку.'};
                });
            }
        };
        const onFocus=()=>{void read();};
        const onVisible=()=>{if(document.visibilityState==='visible')void read();};
        void read();
        const timer=window.setInterval(()=>{if(document.visibilityState!=='hidden')void read();},POLL_MS);
        window.addEventListener('focus',onFocus);
        document.addEventListener('visibilitychange',onVisible);
        return()=>{
            active=false;
            sequence++;
            controller?.abort();
            window.clearInterval(timer);
            window.removeEventListener('focus',onFocus);
            document.removeEventListener('visibilitychange',onVisible);
        };
    },[scope,refreshKey,revision]);
    const value=useMemo(()=>state.scope===scope?backdropValue(state.snapshot,state.loading,state.error):backdropValue(undefined,true),[scope,state]);
    return {value,refresh};
}
