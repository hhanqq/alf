import type { Claim, FeedItem, InsightView, Source } from '../api';
import { getNewsImpact } from './NewsImpact';
import { selectionReason } from './NewsSelectionReason';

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
    review?: string;
    unconfirmed: boolean;
}

/** Uses only the selected event's existing analysis and ranking evidence. Never starts a run. */
export function signalEvidence(item: FeedItem, cached?: InsightView): SignalEvidence {
    const full = cached && cached.story_id === item.story_id && cached.id === item.insight_id &&
        !/stub|mock|demo/i.test(cached.insight.model) ? cached : undefined;
    const quick = item.assessment;
    const unconfirmed = quick?.relation_status === 'unconfirmed' || quick?.uncertainty === 'relation_unconfirmed';
    const missing = quick?.missing_conditions?.map(text => text.trim()).filter(Boolean).join(' · ');
    if (unconfirmed) {
        const explanation = quick.reason?.trim() || 'Связь с компанией пока не подтверждена.';
        return {reason: explanation, unconfirmed: true, condition: explanation, review: missing};
    }
    const groundedQuick = quick && quick.tone !== 'unknown' && quick.uncertainty !== 'evidence_unavailable';
    const evidence = full ?? (groundedQuick ? {insight: quick, sources: quick.sources} : undefined);
    const value = getNewsImpact(evidence);
    const reason = full && supportedClaim(full.insight.why_it_matters, full.sources);
    const basis = quick && supportedClaim(quick.relation_basis ?? [], quick.sources);
    const needsConditions = quick?.uncertainty === 'conditions_unknown';
    return {
        unconfirmed: false,
        quotes: basis && {news: basis.news_quote, profile: basis.feature_quote},
        reason: basis?.text ?? reason?.text ?? selectionReason(item.relevance) ?? undefined,
        risk: value.risks[0],
        opportunity: value.opportunities[0],
        condition: needsConditions ? quick.reason : full?.insight.limitations.find(text => text.trim()),
        review: (full && supportedClaim(full.insight.actions, full.sources)?.text) || missing,
    };
}
