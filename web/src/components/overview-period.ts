import type {FeedItem} from '../api';
import type {HomeBriefing} from './HomeGreeting';

const WEEK = 7 * 24 * 60 * 60 * 1000;

/** The lead, report and PDF use one explicitly labelled selection. */
export function overviewPeriod(feed: FeedItem[], briefing: HomeBriefing, endAt: number, saved: boolean, archive: boolean) {
    const publications = [...new Map(feed.map(item => [item.story_id, item])).values()].filter(item =>
        !item.is_manual && Number.isFinite(Date.parse(item.published_at)) && Date.parse(item.published_at) <= endAt);
    const visit = briefing.range;
    const recent = visit ? publications.filter(item => {
        const time = Date.parse(item.published_at);
        return visit.startAt < time && time <= visit.endAt;
    }) : [];
    if (!saved && !archive && visit && recent.some(item => item.company_signal)) {
        return {items: recent, range: visit, title: briefing.text, action: 'Разбор за период'};
    }
    if (archive) {
        const oldest = Math.min(...publications.map(item => Date.parse(item.published_at)));
        return {items: publications, range: {startAt: publications.length ? oldest - 1 : endAt - WEEK, endAt},
            title: 'Готовые материалы из архива', action: 'Разбор за период'};
    }
    const startAt = endAt - WEEK - 1;
    const items = publications.filter(item => Date.parse(item.published_at) > startAt);
    return {items, range: {startAt, endAt}, title: saved ? 'Сохранённая подборка за неделю' : 'События за неделю',
        action: 'Разбор за неделю'};
}
