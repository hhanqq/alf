import {useSession} from '../App';
import {modeCacheKey} from '../runtime-mode';
import {useEffect,useMemo,useState} from 'react';
import {api,type FeedItem,type InsightView} from '../api';
import {inBackdropWindow} from './NewsBackdrop';

/** Read cached analyses only. Bound parallelism; never generate analyses from Home. */
export function useHomeInsights(feed:FeedItem[],now:Date,attempt:number,baseScope:string) {
    const {me}=useSession();
    const scope=`${baseScope}:${modeCacheKey(me)}`;
    const ready=useMemo(()=>feed.filter(item=>item.insight_id),[feed]);
    const windowKey=ready.filter(item=>inBackdropWindow(item.published_at,now,item.is_manual)).map(item=>`${item.story_id}:${item.insight_id}`).join(',');
    const wanted=useMemo(()=>[...new Map([...ready.slice(0,4),...ready.filter(item=>inBackdropWindow(item.published_at,now,item.is_manual))].map(item=>[item.story_id,item])).values()],[ready,windowKey]);
    const key=`${scope}:${wanted.map(item=>`${item.story_id}:${item.insight_id}`).join(',')}:${attempt}`;
    const [state,setState]=useState<{key:string;insights:Record<number,InsightView>;failedIds:number[];loading:boolean}>({key:'',insights:{},failedIds:[],loading:true});
    useEffect(()=>{
        const controller=new AbortController();
        let cursor=0;
        const insights:Record<number,InsightView>={},failedIds:number[]=[];
        setState({key,insights:{},failedIds:[],loading:wanted.length>0});
        async function read(){
            while(cursor<wanted.length&&!controller.signal.aborted){
                const item=wanted[cursor++];
                try{
                    const view=await api.insight(item.insight_id!,controller.signal);
                    if(view.id!==item.insight_id||view.story_id!==item.story_id)throw new Error('Разбор не соответствует событию');
                    insights[item.story_id]=view;
                }catch{
                    if(!controller.signal.aborted)failedIds.push(item.story_id);
                }
            }
        }
        void Promise.all(Array.from({length:Math.min(4,wanted.length)},()=>read())).then(()=>{
            if(!controller.signal.aborted)setState({key,insights,failedIds,loading:false});
        });
        return()=>controller.abort();
    },[key,wanted]);
    return state.key===key?state:{insights:{} as Record<number,InsightView>,failedIds:[] as number[],loading:wanted.length>0};
}
