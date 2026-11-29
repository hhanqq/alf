import {useSession} from '../App';
import {modeCacheKey} from '../runtime-mode';
import {useEffect,useState} from 'react';
import {api,type FeedItem} from '../api';

type LookupState={key:string;status:'loading'|'error'|'notFound'};
type EventCache={scope:string;items:FeedItem[]};

/** A saved dialog stays available after its event leaves the feed: describe the story from its publications. */
export async function savedDialogEvent(storyId:number,role:string,signal:AbortSignal):Promise<FeedItem|null> {
    const [dialog]=await api.conversations({story_id:storyId,role,limit:1},signal);
    if(!dialog)return null;
    const story=await api.story(storyId,signal);
    const news=story.news.at(-1);
    if(!news)return null;
    return {
        story_id:storyId,news_id:news.id,title:dialog.story_title||news.title,summary:news.summary??'',source:news.source,source_id:'',
        url:news.url,published_at:news.published_at,score:0,relevance:{score:0,components:{},matched:[],reasons:[]},
        factors:[],event_type:'',sources:story.news.length,insight_id:dialog.insight_id,
    };
}

/** Resolve links outside the first feed page without starting analysis or widening access. */
export function useAssistantEvent(baseScope:string,role:string,storyId:number|null|undefined,localItems:FeedItem[],manualLoading:boolean) {
    const {me}=useSession();
    const scope=`${baseScope}:${modeCacheKey(me)}`;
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
        api.feedItem(storyId,controller.signal)
            .then(item=>item??savedDialogEvent(storyId,role,controller.signal))
            .then(item=>{
                if(controller.signal.aborted)return;
                if(item&&item.story_id!==storyId){setState({key,status:'error'});return;}
                if(item){
                    setCache(current=>({scope,items:[item,...(current.scope===scope?current.items:[]).filter(cached=>cached.story_id!==item.story_id)]}));
                }else setState({key,status:'notFound'});
            }).catch(()=>{
                if(!controller.signal.aborted)setState({key,status:'error'});
            });
        return()=>controller.abort();
    },[scope,role,storyId,key,found,manualLoading]);
    const status=selected?'ready':storyId==null?'idle':manualLoading||state.key!==key?'loading':state.status;
    return {selected,remoteItems,status,retry:()=>setAttempt(value=>value+1)};
}
