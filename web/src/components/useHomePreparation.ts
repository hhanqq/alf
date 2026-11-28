import {useSession} from '../App';
import {canGenerate,modeCacheKey} from '../runtime-mode';
import {useEffect,useRef,useState} from 'react';
import {api,type FeedItem,type PreparationView} from '../api';

const POLL_MS=4_000;
type State={key:string;value?:PreparationView;error?:string;starting:boolean};

/** Starts a bounded server job. Polling and cached insight updates never retry generation. */
export function useHomePreparation(scope:string,feed:FeedItem[],attempt:number,onProgress:()=>Promise<void>|void) {
    const {me,backgroundEnabled}=useSession();
    const live=canGenerate(me)&&backgroundEnabled;
    const topId=feed[0]?.story_id;
    // Cache IDs change as preparation finishes; only a changed event set starts new work.
    const storyKey=[...new Set(feed.map(item=>item.story_id))].sort((a,b)=>a-b).join(',');
    const key=`${scope}:${modeCacheKey(me)}:${live}:${topId??''}:${storyKey}:${attempt}`;
    const lastAttempt=useRef(attempt);
    const onProgressRef=useRef(onProgress);
    onProgressRef.current=onProgress;
    const [state,setState]=useState<State>({key:'',starting:true});
    useEffect(()=>{
        if(!live){setState({key,starting:false});return;}
        const retry=lastAttempt.current!==attempt;
        lastAttempt.current=attempt;
        const controller=new AbortController();
        let timer:number|undefined;
        let previous:string|undefined;
        setState({key,starting:true});
        const read=async(start:boolean)=>{
            try{
                const value=start
                    ?await api.prepareHome({story_id:topId,retry},controller.signal)
                    :await api.homePreparation(controller.signal);
                if(controller.signal.aborted)return;
                setState({key,value,starting:false});
                const progress=`${value.status}:${value.completed}:${value.failed}:${value.pending}:${value.total}`;
                if(previous!==progress&&(value.completed>0||value.failed>0||value.status==='done')){
                    // Read failures must not turn into another costly generation attempt.
                    await Promise.resolve().then(()=>onProgressRef.current()).catch(()=>undefined);
                }
                previous=progress;
                if(value.status==='preparing'&&!controller.signal.aborted)timer=window.setTimeout(()=>{void read(false);},POLL_MS);
            }catch(error){
                if(!controller.signal.aborted)setState(previous=>({key,value:previous.key===key?previous.value:undefined,starting:false,error:(error as Error).message||'Не удалось проверить подготовку оценок.'}));
            }
        };
        void read(true);
        return()=>{controller.abort();window.clearTimeout(timer);};
    },[key,topId,attempt,live]);
    const current=state.key===key?state:{key,starting:live};
    return {...current,preparing:!current.error&&(current.starting||current.value?.status==='preparing')};
}
