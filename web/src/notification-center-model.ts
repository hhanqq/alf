import type {BackdropEntry, User} from './api';

export type CenterNotification = {
    id: string;
    kind: 'insight'|'answer'|'collection'|'news'|'report'|'calendar';
    status: 'preparing'|'ready'|'error';
    title: string;
    description: string;
    occurred_at: string;
    href: string;
    context?: string;
};

export const notificationScope = (user: User) => `${user.id}:${user.company_id}:${user.role}:${user.mode??'unknown'}:${user.saved_at??''}`;
export const notificationReadKey = (scope: string) => `alfa:notifications:read:v1:${scope}`;
export const notificationVersion = (item: CenterNotification) => `${item.id}:${item.status}:${item.occurred_at}`;
export const isUnreadNotification = (item: CenterNotification, read: ReadonlySet<string>) => item.status !== 'preparing' && !read.has(notificationVersion(item));

/** Only internal destinations understood by the existing app router are actionable. */
export function safeNotificationHref(value: unknown): value is string {
    if (typeof value !== 'string') return false;
    if (/^#\/assistant\/[1-9]\d*$/.test(value)) return true;
    if (/^#\/calendar\/[a-zA-Z0-9_-]+$/.test(value)) return true;
    const [path, query, extra] = value.split('?');
    if (extra !== undefined || !['#/assistant', '#/report'].includes(path) || !query) return false;
    const params = new URLSearchParams(query);
    if (path === '#/assistant') return [...params.keys()].length === 1 && /^[1-9]\d*$/.test(params.get('collection')??'');
    return [...params.keys()].every(key=>['collection','prepared'].includes(key))
        && /^[a-zA-Z0-9_-]{1,100}$/.test(params.get('prepared')??'')
        && (!params.has('collection') || /^[1-9]\d*$/.test(params.get('collection')??''));
}

export function validCenterNotification(value: unknown): value is CenterNotification {
    if (!value || typeof value !== 'object') return false;
    const item = value as CenterNotification;
    return typeof item.id === 'string' && item.id.length > 0 && item.id.length <= 200
        && ['insight','answer','collection','news','report','calendar'].includes(item.kind)
        && ['preparing','ready','error'].includes(item.status)
        && typeof item.title === 'string' && !!item.title.trim() && item.title.length <= 300
        && typeof item.description === 'string' && item.description.length <= 3000
        && Number.isFinite(Date.parse(item.occurred_at)) && safeNotificationHref(item.href);
}

export function importantNewsNotifications(entries: BackdropEntry[]): CenterNotification[] {
    return entries.filter(entry => entry && typeof entry === 'object' && Array.isArray(entry.risks) && Array.isArray(entry.opportunities)
        && Number.isSafeInteger(entry.story_id) && entry.story_id > 0 && Number.isSafeInteger(entry.news_id) && entry.news_id > 0
        && typeof entry.title === 'string' && Number.isFinite(Date.parse(entry.published_at))
        && entry.state === 'ready' && entry.relation_status === 'confirmed'
        && (entry.tone === 'risk' || entry.tone === 'opportunity' || entry.tone === 'mixed')
        && (entry.risks.length > 0 || entry.opportunities.length > 0))
        .sort((a,b)=>Date.parse(b.published_at)-Date.parse(a.published_at)).slice(0,3)
        .map(entry=>({id:`news:${entry.news_id}`,kind:'news',status:'ready',title:'Важное для компании',description:entry.title,
            context:entry.risks.length&&entry.opportunities.length?'Возможные риски и возможности':entry.risks.length?'Возможные риски':'Возможности',
            occurred_at:entry.published_at,href:`#/assistant/${entry.story_id}`}));
}

export function mergeCenterNotifications(...groups: CenterNotification[][]): CenterNotification[] {
    const byId = new Map<string,CenterNotification>();
    for (const item of groups.flat()) if (validCenterNotification(item)) {
        const previous = byId.get(item.id);
        if (!previous || Date.parse(item.occurred_at) >= Date.parse(previous.occurred_at)) byId.set(item.id,item);
    }
    return [...byId.values()].sort((a,b)=>Date.parse(b.occurred_at)-Date.parse(a.occurred_at)||a.id.localeCompare(b.id)).slice(0,50);
}

export function parseReadNotifications(raw: string|null): Set<string> {
    try {const values:unknown=JSON.parse(raw??'[]');return new Set(Array.isArray(values)?values.filter((item):item is string=>typeof item==='string'&&item.length<=400).slice(-200):[]);} catch{return new Set();}
}
