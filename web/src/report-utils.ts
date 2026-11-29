import type { FeedItem } from './api';

/** The existing feed endpoint caps the score-ranked response before date filtering. */
export const REPORT_FEED_LIMIT = 100;

export function reportDay(value: string): string | null {
    if (!value) return null;
    const date = new Date(value);
    return Number.isFinite(date.getTime()) ? date.toISOString().slice(0, 10) : null;
}

export function isReportPeriodValid(from: string, to: string): boolean {
    return /^\d{4}-\d{2}-\d{2}$/.test(from) && /^\d{4}-\d{2}-\d{2}$/.test(to)
        && reportDay(from) === from && reportDay(to) === to && from <= to;
}

/** UTC dates make boundaries explicit and independent of the viewer's time zone. */
export function selectReportItems(items: FeedItem[], from: string, to: string, readyOnly = false): FeedItem[] {
    if (!isReportPeriodValid(from, to)) return [];
    const sorted = items.filter(item => {
        const day = reportDay(item.published_at);
        return day !== null && day >= from && day <= to && (!readyOnly || item.insight_id != null);
    }).sort((a, b) => {
        const aScore = Number.isFinite(a.score) ? a.score : -Infinity;
        const bScore = Number.isFinite(b.score) ? b.score : -Infinity;
        if (aScore !== bScore) return aScore > bScore ? -1 : 1;
        return new Date(b.published_at).getTime() - new Date(a.published_at).getTime() || a.story_id - b.story_id;
    });
    const seen = new Set<number>();
    return sorted.filter(item => {
        if (seen.has(item.story_id)) return false;
        seen.add(item.story_id);
        return true;
    });
}

export function reportDate(value?: string, includeTime = false): string {
    if (!value || !reportDay(value)) return 'Дата не указана';
    return new Intl.DateTimeFormat('ru-RU', {
        day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC',
        ...(includeTime ? { hour: '2-digit', minute: '2-digit' } : {}),
    }).format(new Date(value)) + (includeTime ? ' UTC' : '');
}

export function reportPeriodLabel(snapshot: {from: string; to: string; window?: {startAt: number; endAt: number}}): string {
    const {from, to, window} = snapshot;
    const formatter = new Intl.DateTimeFormat('ru-RU', {
        day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC',
        ...(window ? {hour: '2-digit', minute: '2-digit'} : {}),
    });
    const start = new Date(window ? window.startAt + 1 : from);
    const end = new Date(window ? window.endAt : to);
    return formatter.formatRange(start, end) + ' · UTC';
}

export function reportWebUrl(value?: string): string | undefined {
    if (!value) return undefined;
    try {
        const url = new URL(value);
        return ['https:', 'http:'].includes(url.protocol) ? url.href : undefined;
    } catch { return undefined; }
}

export function reportScore(value: number): string {
    return Number.isFinite(value)
        ? new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 }).format(value)
        : 'не задана';
}
