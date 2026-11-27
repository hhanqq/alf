export type RuntimeMode = 'saved' | 'live';
export type ModeContext = {mode?: RuntimeMode; saved_at?: string} | null | undefined;

/** Missing mode is a closed gate until /api/me and explicit mode selection finish. */
export const canGenerate = (me: ModeContext): boolean => me?.mode === 'live';
export const modeCacheKey = (me: ModeContext): string => `${me?.mode ?? 'unknown'}:${me?.saved_at ?? ''}`;
export const modeRequirementText = (me: ModeContext): string => me?.mode === 'saved'
    ? 'Сохранённые материалы доступны для чтения. Новые разборы и вопросы — в режиме «Живой сбор».'
    : 'Выберите режим работы, чтобы включить поиск и новые разборы.';

export class ModeUnavailableError extends Error {
    readonly code = 'mode_unavailable';
    constructor(me: ModeContext) { super(modeRequirementText(me)); this.name = 'ModeUnavailableError'; }
}
export function assertLiveMode(me: ModeContext): void {
    if (!canGenerate(me)) throw new ModeUnavailableError(me);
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
