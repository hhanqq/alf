export type RuntimeMode = 'saved' | 'live';
export type ModeContext = {id?: number; mode?: RuntimeMode; saved_at?: string} | null | undefined;

/** Newer servers omit the mode because live collection is the only option. */
export const canGenerate = (me: ModeContext): boolean => me?.mode === 'live' || (me?.mode === undefined && typeof me?.id === 'number');
export const modeCacheKey = (me: ModeContext): string => `${me?.mode ?? 'unknown'}:${me?.saved_at ?? ''}`;
export class ModeUnavailableError extends Error {
    readonly code = 'mode_unavailable';
    constructor() { super('Не удалось подтвердить доступ к живому сбору. Обновите страницу.'); this.name = 'ModeUnavailableError'; }
}
export function assertLiveMode(me: ModeContext): void {
    if (!canGenerate(me)) throw new ModeUnavailableError();
}
/** Metadata snapshots and feedback stay local; these paths invoke models or external sources. */
export function requiresLiveMode(path: string, method = 'GET'): boolean {
    if (method.toUpperCase() !== 'POST') return false;
    const route = path.split('?')[0];
    return route === '/api/home/prepare' || route === '/api/manual-events'
        || route.startsWith('/api/news/research')
        || /^\/api\/stories\/\d+\/(insight|preview)$/.test(route)
        || /^\/api\/insights\/\d+\/chat$/.test(route)
        || /^\/api\/analytics\/docs\/[^/]+\/chat$/.test(route)
        || /^\/api\/(conversations|collections)\/\d+\/messages$/.test(route);
}
