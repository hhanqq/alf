import type {FeedItem} from '../api';
import type {HomeBriefing} from './HomeGreeting';

const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;
export const OVERVIEW_WEEK = 7 * DAY;

export const OVERVIEW_PERIODS = {
    auto: 'Автоматически',
    hour: 'За последний час',
    visit: 'С прошлого визита',
    week: 'За последнюю неделю',
    night: 'За ночь',
    day: 'За день',
    morning: 'За утро',
    evening: 'За вечер',
} as const;
export const OVERVIEW_FOCUS = {ready:'Готовые разборы', risk:'Риски', opportunity:'Возможности'} as const;
export type OverviewPreset = keyof typeof OVERVIEW_PERIODS;
export type OverviewFocus = keyof typeof OVERVIEW_FOCUS;
export type OverviewPreferences = {period: OverviewPreset; focus: OverviewFocus};

export function readOverviewPreferences(key: string): OverviewPreferences {
    try {
        const value = JSON.parse(localStorage.getItem(key) ?? 'null');
        return {
            period: Object.hasOwn(OVERVIEW_PERIODS, value?.period) ? value.period : 'auto',
            focus: Object.hasOwn(OVERVIEW_FOCUS, value?.focus) ? value.focus : 'ready',
        };
    } catch {
        return {period:'auto', focus:'ready'};
    }
}

const partsOfDay = {night:[22,6], morning:[6,12], evening:[18,22]} as const;

function explicitRange(period: Exclude<OverviewPreset, 'auto'>, endAt: number, previousVisitAt?: number) {
    if (period === 'visit') {
        const startAt = previousVisitAt !== undefined && previousVisitAt < endAt ? previousVisitAt : endAt;
        return {startAt, endAt};
    }
    if (period === 'hour' || period === 'day' || period === 'week') {
        const duration = period === 'hour' ? HOUR : period === 'day' ? DAY : OVERVIEW_WEEK;
        return {startAt: endAt - duration, endAt};
    }
    const [startHour, stopHour] = partsOfDay[period];
    const start = new Date(endAt);
    start.setHours(startHour, 0, 0, 0);
    if (start.getTime() > endAt) start.setDate(start.getDate() - 1);
    const stop = new Date(start);
    stop.setHours(stopHour, 0, 0, 0);
    if (stopHour <= startHour) stop.setDate(stop.getDate() + 1);
    return {startAt: start.getTime() - 1, endAt: Math.min(endAt, stop.getTime() - 1)};
}
const hasEffect = (item: FeedItem) => Boolean(item.company_signal?.risk || item.company_signal?.opportunity);
export const hasOverviewPreview = (item: FeedItem) =>
    hasEffect(item) || Boolean(item.company_signal?.checks?.some(check => check.trim()));
export const hasReadyAnalysis = (item: FeedItem) => Boolean(item.insight_id && item.assessment?.relation_status !== 'unconfirmed'
    && (item.company_signal || item.relevance?.link === 'direct' || item.relevance?.link === 'conditional'));

/** Select the publications that belong to the labelled overview window. */
export function overviewPeriod(feed: FeedItem[], briefing: HomeBriefing, endAt: number, saved: boolean, archive: boolean,
    preset: OverviewPreset = 'auto', previousVisitAt?: number) {
    const publications = [...new Map(feed.map(item => [item.story_id, item])).values()].filter(item =>
        !item.is_manual && Number.isFinite(Date.parse(item.published_at)) && Date.parse(item.published_at) <= endAt);
    if (preset !== 'auto') {
        const range = explicitRange(preset, endAt, previousVisitAt);
        const items = publications.filter(item => {
            const time = Date.parse(item.published_at);
            return range.startAt < time && time <= range.endAt;
        });
        return {items, range, title:OVERVIEW_PERIODS[preset]};
    }
    const visit = briefing.range;
    const recent = visit ? publications.filter(item => {
        const time = Date.parse(item.published_at);
        return visit.startAt < time && time <= visit.endAt;
    }) : [];
    const startAt = endAt - OVERVIEW_WEEK - 1;
    const items = publications.filter(item => Date.parse(item.published_at) > startAt);
    const recentReady = recent.some(hasReadyAnalysis);
    if (!saved && !archive && visit && (recentReady || (recent.some(hasEffect) && !items.some(hasReadyAnalysis)))) {
        return {items: recent, range: visit, title: briefing.text};
    }
    if (archive) {
        const oldest = Math.min(...publications.map(item => Date.parse(item.published_at)));
        return {items: publications, range: {startAt: publications.length ? oldest - 1 : endAt - OVERVIEW_WEEK, endAt},
            title: 'Готовые материалы из архива'};
    }
    return {items, range: {startAt, endAt}, title: saved ? 'Сохранённая подборка за неделю' : 'События за неделю'};
}

export function overviewLead(items: FeedItem[], hasReadPreview?: (item: FeedItem) => boolean,
    focus: OverviewFocus = 'ready', hasFocusedPreview?: (item: FeedItem) => boolean) {
    if (focus !== 'ready') {
        const focused = items.filter(item => item.assessment?.relation_status !== 'unconfirmed' &&
            (item.company_signal?.[focus]?.trim() || hasFocusedPreview?.(item)));
        if (focused.length) items = focused;
    }
    return items.find(item => hasReadyAnalysis(item) && hasEffect(item))
        ?? items.find(item => hasReadyAnalysis(item) && (hasOverviewPreview(item) || hasReadPreview?.(item)))
        ?? items.find(hasReadyAnalysis)
        ?? items.find(hasEffect)
        ?? items.find(item => item.company_signal)
        ?? items.reduce<FeedItem | undefined>((latest, item) =>
            !latest || Date.parse(item.published_at) > Date.parse(latest.published_at) ? item : latest, undefined);
}
