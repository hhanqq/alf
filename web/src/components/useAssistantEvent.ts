import {useEffect,useState} from 'react';
import {api,type FeedItem} from '../api';

type LookupState={key:string;status:'loading'|'error'|'notFound'};
type EventCache={scope:string;items:FeedItem[]};

/** Resolve links outside the first feed page without starting analysis or widening access. */
export function useAssistantEvent(scope:string,storyId:number|null|undefined,localItems:FeedItem[],manualLoading:boolean) {
    const [attempt,setAttempt]=useState(0);
    const [cache,setCache]=useState<EventCache>({scope,items:[]});
    const [state,setState]=useState<LookupState>({key:'',status:'loading'});
    const remoteItems=cache.scope===scope?cache.items:[];
    const selected=localItems.find(item=>item.story_id===storyId)??remoteItems.find(item=>item.story_id===storyId);
    const found=!!selected;
    const key=`${scope}:${storyId??''}:${attempt}`;
    useEffect(()=>{
        const controller=new AbortController();
        // Manual events may still arrive through their own scoped endpoint.
        if(storyId==null||found||manualLoading)return()=>controller.abort();
        setState({key,status:'loading'});
        api.feedItem(storyId,controller.signal).then(item=>{
            if(controller.signal.aborted)return;
            if(item&&item.story_id!==storyId){setState({key,status:'error'});return;}
            if(item){
                setCache(current=>({scope,items:[item,...(current.scope===scope?current.items:[]).filter(cached=>cached.story_id!==item.story_id)]}));
            }else setState({key,status:'notFound'});
        }).catch(()=>{
            if(!controller.signal.aborted)setState({key,status:'error'});
        });
        return()=>controller.abort();
    },[scope,storyId,key,found,manualLoading]);
    const status=selected?'ready':storyId==null?'idle':manualLoading||state.key!==key?'loading':state.status;
    return {selected,remoteItems,status,retry:()=>setAttempt(value=>value+1)};
}
