import {useCallback,useEffect,useMemo,useState} from 'react';
import {api,type BackdropView} from '../api';
import type {NewsBackdropValue} from './NewsBackdrop';
import type {NewsImpactValue} from './NewsImpact';

const POLL_MS=45_000;
const labels={risk:'Есть риски',opportunity:'Есть возможности',mixed:'Риски и возможности',unknown:'Без оценки'};

/** The server already checks every claim reference in the active company/role. */
export function backdropValue(snapshot:BackdropView|undefined,loading:boolean,error?:string):NewsBackdropValue {
    const entries=(snapshot?.entries??[]).map(entry=>{
        const impact:NewsImpactValue={
            tone:entry.tone,
            label:labels[entry.tone],
            explanation:entry.reason??'По готовому разбору для вашей компании. Это возможные последствия, а не гарантия результата.',
            risks:entry.tone==='unknown'?[]:entry.risks,
            opportunities:entry.tone==='unknown'?[]:entry.opportunities,
        };
        return {id:entry.story_id,title:entry.title,assessmentKind:entry.assessment_kind,evidenceSources:entry.evidence_sources,publishedAt:entry.published_at,href:`#/assistant/${entry.story_id}`,impact};
    });
    const total=snapshot?.total??0,assessed=snapshot?.assessed??0,unknown=snapshot?.unknown??0;
    const tone=loading||error||unknown>0||assessed<total||!total?'unknown':snapshot!.tone;
    const label=error?(snapshot?'Фон не обновлён':'Фон недоступен'):loading?'Проверяем разборы':snapshot?.label??'Пока нет событий';
    return {entries,total,assessed,checked:(snapshot?.entries??[]).filter(entry=>entry.state==='ready'||entry.state==='insufficient').length,risks:snapshot?.risks??0,opportunities:snapshot?.opportunities??0,unknown,tone,label,loading,failed:snapshot?.failed??0,error,scope:'personal'};
}

type State={scope:string;snapshot?:BackdropView;loading:boolean;error?:string};

/** Read-only summary of the entire personal window. Never starts an analysis. */
export function useNewsBackdrop(scope:string,refreshKey:string) {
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
                const snapshot=await api.backdrop(signal);
                // A broken/partial response must not be displayed as an empty personal feed.
                if(snapshot.period_hours!==24||!Array.isArray(snapshot.entries)||snapshot.entries.length!==snapshot.total)throw new Error('Неполный ответ новостного фона');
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
