import {api, UnauthorizedError, type FeedItem, type Profile, type InsightView, type CollectionTurn} from './api';

import type {Series} from './components/MarketIndicators';

export type ReportSnapshot = {
    key: string;
    company: string;
    companyId: string;
    role: string;
    from: string;
    to: string;
    window?: {startAt: number; endAt: number};
    readyOnly: boolean;
    loadedAt: string;
    preparedAt: string;
    profile: Profile;
    benchmarks?: Series[];
    profileWarning: string | null;
    received: number;
    invalidDates: number;
    items: FeedItem[];
    insights: Record<number, InsightView>;
    failed: number[];
    synthesis?: CollectionTurn;
    datasetItems?: FeedItem[];
    excludedIds?: number[];
    collectionContext?: { id: number; title: string; story_ids: number[]; created_at: string; updated_at: string };
};

/** Capture exactly the requested saved versions. An unavailable story keeps its place in the period. */
export async function loadReportInsights(items: FeedItem[], signal?: AbortSignal, progress?: (done: number) => void, collectedAt?: string) {
    const existing = items.filter(item => item.insight_id != null);
    const insights: Record<number, InsightView> = {};
    const failed: number[] = [];
    let cursor = 0;
    let done = 0;
    let denied = false;
    await Promise.all(Array.from({length: Math.min(4, existing.length)}, async () => {
        while (!denied && cursor < existing.length) {
            signal?.throwIfAborted();
            const item = existing[cursor++];
            try {
                const view = await api.insight(item.insight_id!, signal);
                const changed = item.insight_updated_at ? view.created_at !== item.insight_updated_at
                    : collectedAt && Date.parse(view.created_at) > Date.parse(collectedAt);
                if (changed || view.story_id !== item.story_id || view.id !== item.insight_id) throw new Error('Версия разбора изменилась');
                insights[item.story_id] = view;
            } catch (reason) {
                if (reason instanceof UnauthorizedError) {denied = true; throw reason;}
                if (signal?.aborted) throw reason;
                failed.push(item.story_id);
            }
            progress?.(++done);
        }
    }));
    return {insights, failed};
}
