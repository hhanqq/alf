import type { Claim, FeedItem, InsightView, Source } from '../api';
import { getNewsImpact } from './NewsImpact';
import { selectionReason } from './NewsSelectionReason';
import { rssDescriptionDisplay } from './rss-description';

function supportedAction(actions: Claim[], sources: Record<string, Source>) {
    return actions.find(claim => claim.text.trim() && claim.sources.length &&
        claim.sources.every(ref => Object.hasOwn(sources, ref)))?.text.trim();
}

interface SignalEvidence {
    reason?: string;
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
    if (unconfirmed) {
        const missing = quick.missing_conditions?.find(text=>text.trim());
        const explanation = quick.reason?.trim();
        return {
            reason: selectionReason(item.relevance) ?? undefined,
            unconfirmed: true,
            condition: missing?.trim() || (explanation && rssDescriptionDisplay(explanation, 300).lead) || undefined,
        };
    }
    const groundedQuick = quick && quick.tone !== 'unknown' &&
        quick.uncertainty !== 'evidence_unavailable';
    const evidence = full ?? (groundedQuick && quick ? { insight: quick, sources: quick.sources } : undefined);
    const value = getNewsImpact(evidence);
    const condition = (full?.insight.limitations ?? quick?.missing_conditions ?? []).find(text => text.trim());
    return {
        unconfirmed: false,
        reason: selectionReason(item.relevance) ?? undefined,
        risk: value.risks[0],
        opportunity: value.opportunities[0],
        condition: condition || undefined,
        review: full ? supportedAction(full.insight.actions, full.sources) : undefined,
    };
}
