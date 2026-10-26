import type {FeedItem,PortfolioFeed,SessionCompany} from './api';
export type PortfolioStory={story:FeedItem;companies:(SessionCompany&{role?:string;item:FeedItem})[]};
/** One publication, separate company relevance; never add unlike impact estimates. */
export function mergeCompanyFeeds(value:PortfolioFeed):PortfolioStory[]{
    const entries=new Map<number,PortfolioStory>();
    for(const company of value.companies)for(const item of company.feed){
        let entry=entries.get(item.story_id);
        if(!entry){entry={story:item,companies:[]};entries.set(item.story_id,entry);}
        if(!entry.companies.some(existing=>existing.id===company.id))entry.companies.push({id:company.id,title:company.title,region:company.region,role:company.role,item});
    }
    return [...entries.values()].sort((a,b)=>Date.parse(b.story.published_at)-Date.parse(a.story.published_at)||b.story.story_id-a.story.story_id);
}
