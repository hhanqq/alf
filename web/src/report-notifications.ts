import type { User } from './api';
import { modeCacheKey } from './runtime-mode';

export const REPORT_NOTIFICATIONS_CHANGED_EVENT = 'alfa:prepared-reports-changed';
const MAX_REPORTS = 3;
const PREFIX = 'alfa:prepared-reports:v1:';
const ID = /^report-[a-z0-9-]+$/;

/** A browser-tab snapshot, never a claim that a server PDF was generated. */
export interface PreparedReportSnapshot {
    key: string;
    companyId: string;
    from: string;
    to: string;
    preparedAt: string;
    items: { story_id: number }[];
    failed: number[];
    collectionContext?: { id: number };
}
type StoredReport = { id: string; snapshot: PreparedReportSnapshot };
const memory = new Map<string, StoredReport[]>();

export const reportNotificationScope = (me: User): string => `${me.id}:${me.company_id}:${me.role}:${modeCacheKey(me)}`;

const object = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value);
const positiveId = (value: unknown): value is number => Number.isSafeInteger(value) && (value as number) > 0;
const strings = (value: unknown): value is string[] => Array.isArray(value) && value.every(item => typeof item === 'string');
const validDay = (value: unknown): value is string => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value)
    && Number.isFinite(Date.parse(value)) && new Date(value).toISOString().slice(0, 10) === value;
function validSignal(value: unknown): boolean {
    return value == null || object(value) && ['risk','opportunity','conclusion'].every(k => value[k] == null || typeof value[k] === 'string')
        && ['conditions','checks'].every(k => value[k] == null || strings(value[k]))
        && (value.publications == null || Array.isArray(value.publications) && value.publications.every(p => object(p) && typeof p.url==='string' && typeof p.title==='string'));
}
const validItem = (value: unknown): boolean => object(value) && positiveId(value.story_id) && typeof value.title === 'string'
    && typeof value.source === 'string' && typeof value.published_at === 'string'
    && validSignal(value.company_signal) && validAssessment(value.assessment)
    && (value.summary == null || typeof value.summary === 'string')
    && (value.relevance == null || (object(value.relevance) && (value.relevance.reasons == null || strings(value.relevance.reasons))));
const validClaims = (value: unknown): boolean => Array.isArray(value) && value.every(claim => object(claim)
    && typeof claim.text === 'string' && (claim.sources == null || strings(claim.sources)));
function validSources(value: unknown): boolean {
    return object(value) && Object.values(value).every(source => object(source)
        && ['title','kind','ref','text','date','url'].every(field => source[field] == null || typeof source[field] === 'string'));
}
function validAssessment(value: unknown): boolean {
    return value == null || object(value)
        && (value.sources == null || validSources(value.sources))
        && ['relation_basis','risks','opportunities'].every(key => value[key] == null || validClaims(value[key]))
        && (value.missing_conditions == null || strings(value.missing_conditions));
}
function validInsight(value: unknown): boolean {
    return object(value) && ['what_happened', 'why_it_matters', 'actions', 'risks', 'opportunities', 'bank_view'].every(key => value[key] == null || validClaims(value[key]))
        && (value.limitations == null || strings(value.limitations));
}
function validSynthesis(value: unknown): boolean {
    if (!object(value) || !positiveId(value.id) || value.status !== 'done' || typeof value.created_at !== 'string' || !object(value.response)) return false;
    const response = value.response;
    return (value.sources == null || validSources(value.sources)) && strings(response.limitations) && ['claims', 'summary', 'connections', 'risks', 'opportunities', 'actions'].every(key => validClaims(response[key]));
}
function validSnapshot(value: unknown, scope: string): value is PreparedReportSnapshot {
    if (!object(value) || value.key !== scope || value.companyId !== scope.split(':')[1]
        || !validDay(value.from) || !validDay(value.to) || value.from > value.to
        || typeof value.preparedAt !== 'string' || !Number.isFinite(Date.parse(value.preparedAt))
        || !Array.isArray(value.items) || value.items.length < 1 || value.items.length > 100
        || !value.items.every(validItem)
        || !Array.isArray(value.failed) || !value.failed.every(positiveId)) return false;
    if (value.window !== undefined) {
        if (!object(value.window)) return false;
        const {startAt,endAt}=value.window;
        if (typeof startAt!=='number' || typeof endAt!=='number' || !Number.isSafeInteger(startAt) || !Number.isSafeInteger(endAt)
            || startAt>=endAt || Math.abs(startAt)>=8.64e15 || Math.abs(endAt)>8.64e15
            || !value.items.every(item=>Date.parse(item.published_at)>startAt && Date.parse(item.published_at)<=endAt)) return false;
    }
    const selected = new Set(value.items.map(item => item.story_id));
    if (selected.size !== value.items.length || !value.failed.every(id => selected.has(id))) return false;
    // ReportPage renders these fields directly; corrupted storage is not a printable report.
    if (!object(value.profile) || value.profile.company_id !== value.companyId || !object(value.profile.features)
        || typeof value.company !== 'string' || typeof value.role !== 'string'
        || typeof value.loadedAt !== 'string' || !Number.isFinite(Date.parse(value.loadedAt))
        || typeof value.readyOnly !== 'boolean' || !object(value.insights)
        || typeof value.received !== 'number' || typeof value.invalidDates !== 'number') return false;
    if (value.profile.features.okved_name != null && typeof value.profile.features.okved_name !== 'string') return false;
    if (value.profile.features.region != null && typeof value.profile.features.region !== 'string') return false;
    if (!Object.entries(value.insights).every(([id, view]) => object(view) && positiveId(view.id)
        && view.story_id === Number(id) && selected.has(Number(id)) && validInsight(view.insight) && validSources(view.sources))) return false;
    if (value.profileWarning != null && typeof value.profileWarning !== 'string') return false;
    if (value.datasetItems !== undefined && (!Array.isArray(value.datasetItems) || value.datasetItems.length > 100 || !value.datasetItems.every(validItem))) return false;
    if (value.excludedIds !== undefined && (!Array.isArray(value.excludedIds) || !value.excludedIds.every(positiveId))) return false;
    if (value.collectionContext !== undefined && (!object(value.collectionContext) || !positiveId(value.collectionContext.id)
        || typeof value.collectionContext.title !== 'string' || typeof value.collectionContext.created_at !== 'string'
        || typeof value.collectionContext.updated_at !== 'string' || !Array.isArray(value.collectionContext.story_ids)
        || !value.collectionContext.story_ids.every(positiveId))) return false;
    if (value.synthesis !== undefined && !validSynthesis(value.synthesis)) return false;
    return true;
}
function reports(scope: string): StoredReport[] {
    const cached = memory.get(scope);
    if (cached) return cached;
    let list: StoredReport[] = [];
    try {
        const raw = sessionStorage.getItem(PREFIX + scope);
        const parsed: unknown = raw && raw.length <= 6_000_000 ? JSON.parse(raw) : [];
        if (Array.isArray(parsed)) list = parsed.filter((entry): entry is StoredReport => object(entry)
            && typeof entry.id === 'string' && ID.test(entry.id) && validSnapshot(entry.snapshot, scope)).slice(0, MAX_REPORTS);
    } catch { /* Storage can be disabled or full; the current tab can still keep its snapshot. */ }
    memory.set(scope, list);
    return list;
}

export function rememberPreparedReport<T extends PreparedReportSnapshot>(scope: string, snapshot: T): string {
    if (!validSnapshot(snapshot, scope)) throw new Error('Не удалось сохранить снимок отчёта текущей компании.');
    const id = `report-${globalThis.crypto?.randomUUID?.() ?? `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`}`;
    // Capture a separate value: later edits to filters or page state cannot rewrite the report.
    const copy = JSON.parse(JSON.stringify(snapshot)) as T;
    const next = [{ id, snapshot: copy }, ...reports(scope)].slice(0, MAX_REPORTS);
    memory.set(scope, next);
    try { sessionStorage.setItem(PREFIX + scope, JSON.stringify(next)); } catch { /* Memory fallback lasts until reload. */ }
    if (typeof window !== 'undefined') window.dispatchEvent(new Event(REPORT_NOTIFICATIONS_CHANGED_EVENT));
    return id;
}

export function readPreparedReport<T extends PreparedReportSnapshot>(scope: string, id: string): T | null {
    if (!ID.test(id)) return null;
    const entry = reports(scope).find(report => report.id === id);
    return entry && validSnapshot(entry.snapshot, scope) ? JSON.parse(JSON.stringify(entry.snapshot)) as T : null;
}

export function preparedReportNotifications<T extends PreparedReportSnapshot>(scope: string, include: (snapshot: T) => boolean = () => true) {
    return reports(scope).filter(entry => validSnapshot(entry.snapshot, scope) && include(entry.snapshot as T)).map(({ id, snapshot }) => {
        const params = new URLSearchParams({ prepared: id });
        if (snapshot.collectionContext) params.set('collection', String(snapshot.collectionContext.id));
        const period = `${snapshot.from.split('-').reverse().join('.')} — ${snapshot.to.split('-').reverse().join('.')}`;
        return {
            id,
            title: snapshot.failed.length ? 'Отчёт подготовлен с пропусками' : 'Отчёт готов',
            description: `${period}${snapshot.failed.length ? ` · недоступно разборов: ${snapshot.failed.length}` : ''}`,
            context: 'Скачать PDF',
            occurred_at: snapshot.preparedAt,
            href: `#/report?${params}`,
        };
    });
}
