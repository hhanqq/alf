import {useSession} from '../App';
import {canGenerate,modeCacheKey} from '../runtime-mode';
import {useEffect,useRef,useState} from 'react';
import {api,type CardPreview,type FeedItem} from '../api';
import {validCardPreview} from './NewsCardPreview';
import {usefulRssDescription} from './rss-description';

/** A source change never leaves the previous card's summary on screen. */
export function useCardPreview(scope:string,item:FeedItem|undefined,revision=0) {
    const {me}=useSession();
    const live=canGenerate(me);
    const storyId=item?.story_id,newsId=item?.news_id??0;
    const rss=item?.is_manual?undefined:usefulRssDescription(item?.title??'',item?.summary);
    const key=`${scope}:${modeCacheKey(me)}:${storyId??''}:${newsId}:${item?.is_manual?'manual':''}:${item?.title??''}:${rss??''}`;
    const [stored,setStored]=useState<{key:string;value:CardPreview}>({key,value:{status:live?'missing':'insufficient',news_id:newsId}});
    const [retryTick,setRetryTick]=useState(0),handledRetry=useRef(0);
    useEffect(()=>{
        const controller=new AbortController();let timer:number|undefined,polls=0;
        const force=retryTick>handledRetry.current;handledRetry.current=retryTick;
        const put=(value:CardPreview)=>{if(!controller.signal.aborted)setStored({key,value});};
        const failed=()=>put({status:'error',news_id:newsId});
        if(!storyId)return()=>controller.abort();
        if(item?.is_manual){put({status:'insufficient',news_id:newsId});return()=>controller.abort();}
        // Feed already contains publisher text: render synchronously, no preview request.
        if(rss)return()=>controller.abort();
        put({status:'pending',news_id:newsId});
        const read=async(start=false)=>{
            try{
                let value=start&&live?await api.prepareCardPreview(storyId,force,controller.signal):await api.cardPreview(storyId,controller.signal);
                if(controller.signal.aborted)return;
                if(value.status==='missing'&&live)value=await api.prepareCardPreview(storyId,false,controller.signal);
                if(controller.signal.aborted)return;
                if(!live&&(value.status==='missing'||value.status==='pending')){put({...value,status:'insufficient'});return;}
                if(value.news_id!==newsId||!['ready','pending','error','insufficient'].includes(value.status)||(value.status==='ready'&&!(value.origin==='rss'?Boolean(value.summary?.trim()):validCardPreview(value.summary)))){failed();return;}
                put(value);
                if(value.status==='pending'&&live){
                    if(++polls>120){failed();return;}
                    timer=window.setTimeout(()=>void read(),2000);
                }
            }catch{if(!controller.signal.aborted)failed();}
        };
        void read(force);
        return()=>{controller.abort();window.clearTimeout(timer);};
    },[key,storyId,newsId,item?.is_manual,rss,revision,retryTick,live]);
    const value:CardPreview=rss?{status:'ready',summary:rss,origin:'rss',news_id:newsId,version:'rss-description-v1'}:stored.key===key?stored.value:{status:live?'pending':'insufficient',news_id:newsId};
    return {value,retry:()=>setRetryTick(value=>value+1)};
}
