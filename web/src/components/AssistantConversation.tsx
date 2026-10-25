import { useEffect, useLayoutEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Input } from '@alfalab/core-components/input';
import { Spinner } from '@alfalab/core-components/spinner';
import { ArrowUpMIcon } from '@alfalab/icons-glyph/ArrowUpMIcon';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { LightningMIcon } from '@alfalab/icons-glyph/LightningMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { api, type Claim, type FeedItem, type Source } from '../api';
import { EventAnalysis } from './InsightPanel';
import { useEventAnalysis } from './useEventAnalysis';
import { ResponseSources, sourcePanelId } from './ResponseSources';
import '../assistant.css';
import '../decision-scanability.css';

export const conversationScope = (me: { id: number; company_id: string }) => `${encodeURIComponent(String(me.id))}:${encodeURIComponent(me.company_id)}`;

type Turn = {
    id: string;
    question: string;
    answer?: string;
    claims?: Claim[];
    sources?: Record<string, Source>;
    suggestions?: string[];
    error?: string;
    model?: string;
};
type Conversation = { version: 1; scope: string; storyId: number; title: string; updatedAt: string; turns: Turn[] };
const PREFIX = 'alfa-assistant:v1:';
const PROMPTS = [
    { label: 'Что изменилось для компании?', question: 'Что изменилось в этом событии и почему это касается нашей компании?', Icon: NavigationNewsMIcon },
    { label: 'Что стоит проверить?', question: 'Каких данных о компании не хватает и что стоит проверить перед решением?', Icon: LightningMIcon },
    { label: 'На чём основан вывод?', question: 'На какие источники опирается вывод? Отдели внешние факты, оценку банка и предположения.', Icon: BookOpenCheckMIcon },
];
const storageKey = (scope: string, storyId: number) => `${PREFIX}${scope}:${storyId}`;
const readableError = (error: unknown) => error instanceof Error ? error.message : 'Не удалось получить ответ. Попробуйте ещё раз.';

export function readConversation(scope: string, storyId: number): Conversation | null {
    try {
        const value = JSON.parse(sessionStorage.getItem(storageKey(scope, storyId)) ?? 'null') as Conversation | null;
        if (value?.version !== 1 || value.scope !== scope || value.storyId !== storyId || typeof value.title !== 'string' || typeof value.updatedAt !== 'string' || !Number.isFinite(Date.parse(value.updatedAt)) || !Array.isArray(value.turns)) return null;
        return { ...value, turns: value.turns.filter(turn => typeof turn.question === 'string' && (typeof turn.answer === 'string' || typeof turn.error === 'string')).slice(-20) };
    } catch { return null; }
}

export function AssistantConversation({ scope, story, onSaved = () => {}, onStarted, initialRequest, onInitialRequestUsed, context }: { scope: string; story: FeedItem; onSaved?: () => void; onStarted?: () => void; initialRequest?:{id:string;question:string}; onInitialRequestUsed?:()=>void; context: ReactNode }) {
    const [turns, setTurns] = useState<Turn[]>(() => readConversation(scope, story.story_id)?.turns ?? []);
    const [question, setQuestion] = useState('');
    const [busy, setBusy] = useState(false);
    const [stage, setStage] = useState('');
    const [storageFailed, setStorageFailed] = useState(false);
    const [openSources, setOpenSources] = useState<Record<string, string | null>>({});
    const analysis = useEventAnalysis(story);
    const input = useRef<HTMLInputElement>(null);
    const dialogue = useRef<HTMLDivElement>(null);
    const scrollArea = useRef<HTMLDivElement>(null);
    const followLatest = useRef(true);
    useLayoutEffect(() => {
        if (turns.length && followLatest.current && scrollArea.current) scrollArea.current.scrollTop = scrollArea.current.scrollHeight;
    }, [turns, stage, analysis.view]);
    useEffect(() => {
        const surface = dialogue.current?.closest<HTMLElement>('.assistant-page');
        const resize = () => surface?.style.setProperty('--chat-viewport-height', `${window.visualViewport?.height ?? window.innerHeight}px`);
        resize();
        window.visualViewport?.addEventListener('resize', resize);
        window.addEventListener('resize', resize);
        return () => {window.visualViewport?.removeEventListener('resize', resize); window.removeEventListener('resize', resize); surface?.style.removeProperty('--chat-viewport-height');};
    }, []);
    const questionId = useId();
    const active = useRef(true);
    const requestId = useRef(0);
    const busyRef = useRef(false);
    const controller = useRef<AbortController>();
    useEffect(() => { active.current = true; return () => { active.current = false; requestId.current += 1; controller.current?.abort(); }; }, []);

    const consumedInitialRequest=useRef<string|null>(null);
    useEffect(()=>{
        if(!initialRequest||consumedInitialRequest.current===initialRequest.id)return;
        const timer=window.setTimeout(()=>{
            consumedInitialRequest.current=initialRequest.id;
            onInitialRequestUsed?.();
            void ask(initialRequest.question);
        },0);
        return ()=>window.clearTimeout(timer);
        // A request is consumed once, including React StrictMode's effect replay.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    },[initialRequest?.id]);

    function persist(next: Turn[]) {
        try {
            const record: Conversation = { version: 1, scope, storyId: story.story_id, title: story.title, updatedAt: new Date().toISOString(), turns: next.filter(turn => turn.answer !== undefined || turn.error).slice(-20) };
            sessionStorage.setItem(storageKey(scope, story.story_id), JSON.stringify(record));
            onSaved();
        } catch { setStorageFailed(true); }
    }

    async function ask(raw: string, retryId?: string) {
        const value = raw.trim();
        if (!value || busyRef.current) return;
        busyRef.current = true;
        const sequence = ++requestId.current;
        const isCurrent = () => active.current && sequence === requestId.current;
        const base = retryId ? turns.filter(turn => turn.id !== retryId) : turns;
        const id = retryId ?? `${Date.now()}-${sequence}`;
        const pending = [...base, { id, question: value }];
        const conversationHistory = base.filter(turn => turn.answer !== undefined).slice(-10).flatMap(turn => [{ role: 'user', content: turn.question }, { role: 'assistant', content: turn.answer! }]);
        followLatest.current = true;
        setTurns(pending); setQuestion(''); setBusy(true); onStarted?.();
        controller.current = new AbortController();
        try {
            setStage('Открываем материалы события…');
            const view = await analysis.prepare();
            if (!isCurrent()) return;
            setStage('Готовим ответ по выбранному событию…');
            const response = await api.chat(view.id, value, conversationHistory);
            if (!isCurrent()) return;
            const complete = [...base, { id, question: value, answer: response.response.answer, claims: response.response.claims, sources: response.sources, suggestions: response.response.suggested_questions, model: view.insight.model }];
            setTurns(complete); persist(complete);
        } catch (error) {
            if (!isCurrent()) return;
            const failed = [...base, { id, question: value, error: readableError(error) }];
            setTurns(failed); persist(failed);
        } finally {
            if (isCurrent()) { setBusy(false); busyRef.current = false; setStage(''); }
        }
    }

    function stop() {
        requestId.current += 1; controller.current?.abort(); busyRef.current = false; setBusy(false); setStage('');
        const next = turns.map(turn => turn.answer === undefined && !turn.error ? { ...turn, error: 'Запрос остановлен. Вопрос сохранён — его можно повторить.' } : turn);
        setTurns(next); persist(next);
    }

    const fillQuestion = (value: string) => { setQuestion(value); input.current?.focus(); };
    const submit = (event: FormEvent) => { event.preventDefault(); void ask(question); };
    const suggested = turns.at(-1)?.suggestions?.slice(0, 3) ?? [];

    return <div ref={dialogue} className='assistant-dialogue'>
        <div className='assistant-scroll' ref={scrollArea} role='region' aria-label='Разбор и переписка' tabIndex={0} onScroll={event => {const el = event.currentTarget; followLatest.current = el.scrollHeight - el.scrollTop - el.clientHeight < 64;}}>
        {context}
        {analysis.error && <div className='assistant-response-error' role='alert'><h2>Не удалось открыть разбор</h2><p>{analysis.error}</p><Button view='secondary' size={40} disabled={analysis.preparing} onClick={()=>void analysis.prepare().catch(()=>undefined)}>Повторить разбор</Button></div>}
        {analysis.preparing && <div className='event-analysis-loading' role='status'><Spinner visible preset={24}/><span>{analysis.stage}</span></div>}
        {analysis.view && <EventAnalysis key={analysis.view.id} view={analysis.view} item={story} busy={busy || analysis.preparing} onRegenerate={()=>{if(!busy)void analysis.prepare(true).catch(()=>undefined);}} />}
        {turns.length > 0 && <div className='assistant-conversation' aria-label='Диалог по выбранному событию'>
            <h2 className='sr-only'>Обсуждение события</h2>
            {turns.map((turn, index) => <article className='assistant-turn' key={turn.id}><div className='assistant-user-question'><span>Вы</span><p>{turn.question}</p></div><div className='assistant-answer'>
                {turn.error ? <div className='assistant-response-error' role='alert'><p>{turn.error}</p><Button view='secondary' size={40} disabled={busy} onClick={() => void ask(turn.question, turn.id)}>Повторить вопрос</Button></div> : turn.answer === undefined ? <div className='assistant-response-pending' role='status'><Spinner visible preset={24} /><span>{stage || 'Готовим ответ…'}</span><button type='button' onClick={stop}>Остановить</button></div> : <>
                    <span className='assistant-answer-label'>Помощник · {turn.model?.includes('rules-stub') ? 'ответ по шаблону · требует проверки' : 'ответ по материалам разбора'}</span>
                    {turn.claims?.length ? <AnswerClaimGroups claims={turn.claims} sources={turn.sources ?? {}} panelId={sourcePanelId(story.story_id, index)} onSource={ref => {
                        setOpenSources(current => ({...current, [turn.id]: ref}));
                        requestAnimationFrame(() => document.getElementById(sourcePanelId(story.story_id, index))?.scrollIntoView({block:'nearest'}));
                    }} /> : <AnswerText text={turn.answer} />}
                    {!!Object.keys(turn.sources ?? {}).length && <ResponseSources sources={turn.sources!} activeRef={openSources[turn.id] ?? null} panelId={sourcePanelId(story.story_id, index)} onSelect={ref => setOpenSources(current => ({...current, [turn.id]: ref}))} />}
                </>}
            </div></article>)}
            {!!suggested.length && <div className='assistant-followups' aria-label='Продолжить разбор'>{suggested.map(text => <button type='button' key={text} disabled={busy} onClick={() => fillQuestion(text)}>{text}<ChevronRightMIcon /></button>)}</div>}
        </div>}
        {turns.length === 0 && <div className='assistant-quick-prompts' aria-label='Быстрые вопросы'>{PROMPTS.map(prompt => <button type='button' key={prompt.label} onClick={() => fillQuestion(prompt.question)} disabled={busy}><MagnifierMIcon /><span>{prompt.label}</span></button>)}</div>}
        {storageFailed && <p className='assistant-storage-note' role='status'>Браузер не разрешил сохранить историю. Этот диалог доступен до ухода со страницы.</p>}
        </div>
        <form className='assistant-question' onSubmit={submit}>
            <label className='sr-only' htmlFor={questionId}>Вопрос по выбранному событию</label>
            <Input className='assistant-question-control' fieldClassName='assistant-question-field' id={questionId} ref={input} block size={64} value={question} onChange={event => setQuestion(event.target.value)} placeholder='Что хотите узнать об этом событии?' maxLength={4000} rightAddons={<IconButton icon={ArrowUpMIcon} type='submit' size={40} view='primary' aria-label='Отправить вопрос' disabled={busy || !question.trim()} />} />
        </form>


    </div>;
}

/** Group existing claims without rewriting them or mixing their provenance. */
function AnswerClaimGroups({claims, sources, panelId, onSource}: {claims: Claim[]; sources: Record<string, Source>; panelId: string; onSource: (ref: string) => void}) {
    const groups = new Map<Claim['kind'], Claim[]>();
    for (const claim of claims) groups.set(claim.kind, [...(groups.get(claim.kind) ?? []), claim]);
    const labels = {fact: 'Факты из источников', alfa_analytics: 'Оценка Альфа-Банка', model: 'Выводы сервиса'};
    const render = (items: Claim[]) => <ul className='assistant-claims'>{items.map((claim, index) => {
        const unique = new Set<string>();
        const refs = claim.sources.filter(ref => {
            const source = sources[ref];
            if (!source) return false;
            const key = JSON.stringify([source.title, source.date, source.url]);
            if (unique.has(key)) return false;
            unique.add(key); return true;
        });
        const material = refs.map(ref => sources[ref]).find(source => ['analytics', 'forecast'].includes(source.kind));
        const body = <><p>{claim.text}</p>{refs.map(ref => <a className='assistant-citation' title={sources[ref].title} href={`#${panelId}`} key={ref} onClick={event => {event.preventDefault(); onSource(ref);}}>{sources[ref].title}</a>)}</>;
        // Long bank excerpts support the answer; retain their full text under the dated material.
        // Facts and model conclusions are not arbitrarily trimmed or hidden by character count.
        return <li key={index}>{claim.kind === 'alfa_analytics' && material && claim.text.length > 360
            ? <details className='assistant-bank-material'><summary><span>{material.title}</span><small>{material.date ? new Date(material.date).toLocaleDateString('ru-RU', {day:'numeric',month:'long',year:'numeric'}) : 'Дата не передана'} · полный текст оценки</small></summary>{material.stale && <p>Материал может быть устаревшим.</p>}{body}</details>
            : body}</li>;
    })}</ul>;
    return <div className='assistant-claim-groups'>{[...groups].map(([kind,items]) => <section className={`assistant-claim-group assistant-claim-group--${kind}`} key={kind}>
        <h3>{labels[kind] ?? 'Утверждения ответа'}</h3>
        {kind === 'alfa_analytics' && <p className='assistant-bank-date-note'>На дату материала · не отдельная оценка вашей компании</p>}
        {render(kind === 'alfa_analytics' ? [...items.filter(item => item.text.length <= 360), ...items.filter(item => item.text.length > 360)] : items)}
    </section>)}</div>;
}

/** Preserve every paragraph: the API does not identify disposable or secondary text. */
function AnswerText({text}: {text: string}) {
    const paragraphs = text.split(/\n\s*\n/).filter(paragraph => paragraph.trim());
    const render = (items: string[]) => items.map((paragraph, index) => <p className='assistant-answer-text' key={index}>{paragraph}</p>);
    return <div className='assistant-plain-answer'>{render(paragraphs)}</div>;
}
