import type { CompetitorBrief, CompetitorOverview } from '../design-system/CompetitorAnalytics';
import type { FeedItem } from '../api';

// The feed is already ranked for the active company and role. Only an exact
// publication with the named competitor can supply a personal conclusion.
export function selectCompetitorBrief(overview:CompetitorOverview, feed:FeedItem[]): CompetitorBrief | undefined {
    const names = new Map<number,string[]>();
    for (const company of overview.companies) {
        for (const id of company.personal_news_ids ?? []) {
            const matches = names.get(id) ?? [];
            matches.push(company.name);
            names.set(id,matches);
        }
    }
    let firstMatch:CompetitorBrief | undefined;
    let toCheck:CompetitorBrief | undefined;
    for (const item of feed) {
        const companies = names.get(item.news_id);
        if (!companies) continue;
        const event = {storyId:item.story_id, company:companies.join(' · '), title:item.title,
            source:item.source, url:item.url, published:item.published_at};
        firstMatch ??= {...event,basis:item.relevance?.matched?.[0]?.reasons?.[0]};
        const signal = item.company_signal;
        if (!signal) continue;
        const basis = item.assessment?.relation_basis?.[0]?.feature_quote;
        const condition = signal.conditions?.join(' ');
        const action = signal.checks?.[0];
        if (signal.risk || signal.opportunity) {
            return {...event,risk:signal.risk,opportunity:signal.opportunity,basis,condition,action};
        }
        if (!toCheck && (action || condition || signal.conclusion)) {
            toCheck = {...event,basis,condition:[signal.conclusion,condition,action].filter(Boolean).join(' ')};
        }
    }
    return toCheck ?? firstMatch;
}
