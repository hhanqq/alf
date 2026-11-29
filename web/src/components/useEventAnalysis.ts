import {canGenerate,modeCacheKey,ModeUnavailableError} from '../runtime-mode';
import { useEffect, useRef, useState } from 'react';
import { api, ApiError, runInsight, type FeedItem, type InsightView } from '../api';
import { useSession } from '../App';
import {partialInsight} from './analysis-progress-model';

/** One preparation owner for the initial report and every question in this workspace. */
export function useEventAnalysis(story: FeedItem, prepareOnOpen = true) {
    const { reloadFeed,me } = useSession();
    const live=canGenerate(me),modeKey=modeCacheKey(me);
    const [view, setView] = useState<InsightView | null>(null);
    const [partial,setPartial]=useState<InsightView|null>(null);
    const [preparing, setPreparing] = useState(prepareOnOpen);
    const [error, setError] = useState('');
    const [stage, setStage] = useState('Открываем разбор…');
    const cached = useRef<InsightView | null>(null);
    const insightId = useRef(story.insight_id);
    const retryRefresh = useRef(false);
    const pending = useRef<Promise<InsightView> | null>(null);
    const controller = useRef<AbortController>();
    const active = useRef(true);

    function prepare(refresh = false): Promise<InsightView> {
        if (pending.current) return pending.current;
        const regenerate = refresh || retryRefresh.current;
        if(!live&&(!insightId.current||regenerate)){
            setPreparing(false);setStage('');
            return Promise.reject(new ModeUnavailableError());
        }
        if (cached.current && !regenerate) return Promise.resolve(cached.current);
        // Retain the visible old report while retrying the failed refresh stage.
        cached.current = null;
        retryRefresh.current = regenerate;
        const ctl = new AbortController();
        controller.current = ctl;
        const current = () => active.current && !ctl.signal.aborted;
        setPreparing(true); setError(''); setPartial(null);
        setStage(insightId.current && !regenerate ? 'Открываем готовый разбор…' : 'Готовим разбор события…');
        const operation = (async () => {
            try {
                const generate = !insightId.current || regenerate;
                const id = generate
                    ? await runInsight(story.story_id, regenerate, step => { if (current()) setStage(step.title || 'Готовим разбор…'); }, ctl.signal, section=>{
                        if(!current())return;
                        const ready=partialInsight(story,section);
                        if(ready)setPartial(ready);
                    })
                    : insightId.current!;
                // A failed GET can retry the prepared report without generating it again.
                if (current()) { insightId.current = id; retryRefresh.current = false; }
                const result = await api.insight(id,ctl.signal);
                if (!current()) throw new DOMException('Aborted', 'AbortError');
                if (result.story_id !== story.story_id) throw new Error('Разбор относится к другому событию. Выберите событие заново.');
                cached.current = result; setView(result); setPartial(null);
                if (generate) void reloadFeed().catch(() => undefined);
                return result;
            } catch (reason) {
                if (current()) {
                    if (reason instanceof ApiError && reason.code === 'legacy_unavailable') retryRefresh.current = true;
                    setError(reason instanceof Error ? reason.message : 'Не удалось открыть разбор.');
                }
                throw reason;
            } finally {
                if (current()) { setPreparing(false); setStage(''); }
                if (controller.current === ctl) pending.current = null;
            }
        })();
        pending.current = operation;
        return operation;
    }

    useEffect(() => {
        active.current = true;
        cached.current=null;pending.current=null;insightId.current=story.insight_id;retryRefresh.current=false;
        setView(null);setPartial(null);setError('');
        // Defer side effects until after StrictMode's setup/cleanup replay.
        const timer = prepareOnOpen ? window.setTimeout(() => { void prepare().catch(() => undefined); }, 0) : undefined;
        return () => { window.clearTimeout(timer); active.current = false; controller.current?.abort(); };
        // The conversation is keyed by company/user/story, not by mutable feed metadata.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [modeKey, prepareOnOpen]);
    return { view, partial, preparing, error, stage, prepare,readOnly:!live };
}
