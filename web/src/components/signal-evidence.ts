import type { Claim, FeedItem, InsightView, Source } from '../api';
import { selectionReason } from './NewsSelectionReason';
import {overviewConditionalEffects} from './overview-impact';

function supportedClaim<T extends Claim>(claims: T[], sources: Record<string, Source>) {
    return claims.find(claim => claim.text.trim() && claim.sources.length &&
        claim.sources.every(ref => Object.hasOwn(sources, ref)));
}

interface SignalEvidence {
    reason?: string;
    quotes?: {news: string; profile: string};
    risk?: string;
    opportunity?: string;
    condition?: string;
    review?: string[];
    conclusion?: string;
}

/** Uses only the selected event's existing analysis and ranking evidence. Never starts a run. */
export function signalEvidence(item: FeedItem, ready?: InsightView): SignalEvidence {
    const signal = item.company_signal;
    const quick = item.assessment;
    const basis = quick && supportedClaim(quick.relation_basis ?? [], quick.sources);
    const conditional = overviewConditionalEffects(item, ready);
    return {
        reason: basis?.text ?? selectionReason(item.relevance) ?? undefined,
        quotes: basis && {news: basis.news_quote, profile: basis.feature_quote},
        conclusion: signal?.conclusion,
        risk: signal?.risk || conditional.risk,
        opportunity: signal?.opportunity || conditional.opportunity,
        condition: signal?.conditions?.join(' '),
        review: signal?.checks?.length ? signal.checks : conditional.review,
    };
}
