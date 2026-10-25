import type {FeedItem,InsightSectionEvent,InsightView} from '../api';

/** Never populate future analytical sections or manufacture a persisted insight id. */
export function partialInsight(story:FeedItem,event:InsightSectionEvent):InsightView|null {
    if(!Number.isInteger(story.news_id)||story.news_id<=0||story.is_manual||event?.story_id!==story.story_id||event.section!=='what_happened'||!Array.isArray(event.claims)||!event.sources)return null;
    const ref=`news:${story.news_id}`;
    if(event.sources[ref]?.kind!=='news'||event.sources[ref].ref!==ref)return null;
    const claims=event.claims.filter(claim=>claim.kind==='fact'&&typeof claim.text==='string'&&claim.text.trim()&&Array.isArray(claim.sources)&&claim.sources.length>0&&claim.sources.every(source=>source===ref));
    if(!claims.length)return null;
    return {id:0,story_id:story.story_id,created_at:'',feedback:null,trace:[],sources:{[ref]:event.sources[ref]},validation:{claims:claims.length,dropped:0,problems:[]},
        news:{id:story.news_id,title:story.title,summary:story.summary,source:story.source,url:story.url,published_at:story.published_at},
        insight:{headline:story.title,model:'pending',prompt_version:'',what_happened:claims,why_it_matters:[],risks:[],opportunities:[],actions:[],bank_view:[],confidence:0,limitations:[]}};
}
