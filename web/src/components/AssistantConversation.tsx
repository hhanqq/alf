import {NewsCardPreview} from './NewsCardPreview';
import {usefulRssDescription} from './rss-description';
import {canGenerate} from '../runtime-mode';
import {ModeRequirement} from './ModeRequirement';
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
import { api, ApiError, type ConversationMessage, type ConversationSummary, type FeedItem } from '../api';
import { useSession } from '../App';
import { newClientId } from './client-id';
import { mergeMessages, toTurns } from './conversation-model';
import { EventAnalysis } from './InsightPanel';
import { useEventAnalysis } from './useEventAnalysis';
import { ResponseSources, sourcePanelId } from './ResponseSources';
import { CitedAnswer, getAnswerSourceOrder } from './CitedAnswer';
import '../assistant.css';
import '../decision-scanability.css';

export const conversationScope = (me: { id: number; company_id: string; role:string }) => `${encodeURIComponent(String(me.id))}:${encodeURIComponent(me.company_id)}:${encodeURIComponent(me.role)}`;

const PROMPTS = [
    { label: 'Что изменилось для компании?', question: 'Что изменилось в этом событии и почему это касается нашей компании?', Icon: NavigationNewsMIcon },
    { label: 'Что стоит проверить?', question: 'Каких данных о компании не хватает и что стоит проверить перед решением?', Icon: LightningMIcon },
    { label: 'На чём основан вывод?', question: 'На какие источники опирается вывод? Отдели внешние факты, оценку банка и предположения.', Icon: BookOpenCheckMIcon },
];
const POLL_MS = 1500;
const PAGE = 50;
const DRAFT_PREFIX = 'alfa-assistant-draft:v2:';
const LEGACY_HISTORY_PREFIX = 'alfa-assistant:v1:';
const readableError = (error: unknown, fallback = 'Не удалось получить ответ. Попробуйте ещё раз.') => error instanceof Error ? error.message : fallback;

/** The history lives on the server; drop dialogs the previous version kept in this tab. */
export function dropLegacyHistory() {
    try {
        for (let i = sessionStorage.length - 1; i >= 0; i--) {
            const key = sessionStorage.key(i);
            if (key?.startsWith(LEGACY_HISTORY_PREFIX)) sessionStorage.removeItem(key);
        }
    } catch { /* storage is optional */ }
}

/** An unsent question; clientId is kept while the text is unchanged so that a resend is recognised by the server. */
type Draft = { text: string; clientId?: string };
function readDraft(key: string): Draft {
    try {
        const value = JSON.parse(sessionStorage.getItem(key) ?? 'null') as Partial<Draft> | null;
        if (value && typeof value.text === 'string') return { text: value.text.slice(0, 4000), clientId: typeof value.clientId === 'string' && value.clientId.length <= 64 ? value.clientId : undefined };
    } catch { /* storage is optional */ }
    return { text: '' };
}
function writeDraft(key: string, draft: Draft) {
    try {
        if (draft.text) sessionStorage.setItem(key, JSON.stringify(draft));
        else sessionStorage.removeItem(key);
    } catch { /* storage is optional */ }
}

type LoadState = { status: 'loading' | 'ready' | 'error'; error?: string };

export function AssistantConversation({ scope, story, onChanged = () => {}, initialRequest, onInitialRequestUsed, context }: { scope: string; story: FeedItem; onChanged?: () => void; initialRequest?:{id:string;question:string}; onInitialRequestUsed?:()=>void; context: ReactNode }) {
    const { me,openModeSelection } = useSession();
    const live=canGenerate(me);
    const draftKey = `${DRAFT_PREFIX}${scope}:story:${story.story_id}`;
    const [conversation, setConversationState] = useState<ConversationSummary | null>(null);
    const conversationRef = useRef<ConversationSummary | null>(null);
    const setConversation = (value: ConversationSummary | null) => { conversationRef.current = value; setConversationState(value); };
    const [messages, setMessages] = useState<ConversationMessage[]>([]);
    const [hasMore, setHasMore] = useState(false);
    const [loadingEarlier, setLoadingEarlier] = useState(false);
    const [load, setLoad] = useState<LoadState>({ status: 'loading' });
    const [loadAttempt, setLoadAttempt] = useState(0);
    const [pollError, setPollError] = useState('');
    const [pollAttempt, setPollAttempt] = useState(0);
    const [draft, setDraftState] = useState<Draft>(() => readDraft(draftKey));
    const draftRef = useRef(draft);
    const [earlierError, setEarlierError] = useState('');
    const [outgoing, setOutgoing] = useState<string | null>(null);
    const [sendError, setSendError] = useState('');
    const [sending, setSending] = useState(false);
    const [stage, setStage] = useState('');
    const [openSources, setOpenSources] = useState<Record<string, string | null>>({});
    const analysis = useEventAnalysis(story);
    const analysisView=analysis.view??analysis.partial;
    const input = useRef<HTMLInputElement>(null);
    const dialogue = useRef<HTMLDivElement>(null);
    const scrollArea = useRef<HTMLDivElement>(null);
    const followLatest = useRef(true);
    const turns = toTurns(messages);
    useLayoutEffect(() => {
        if ((turns.length || outgoing) && followLatest.current && scrollArea.current) scrollArea.current.scrollTop = scrollArea.current.scrollHeight;
    }, [messages, outgoing, stage, analysis.view]);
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
    const sendingRef = useRef(false);
    const controller = useRef<AbortController>();
    useEffect(() => { active.current = true; return () => { active.current = false; controller.current?.abort(); }; }, []);
    const changed = useRef(onChanged);
    changed.current = onChanged;

    // The saved dialog for this story in the active role; another device or an earlier visit may have started it.
    useEffect(() => {
        const ctl = new AbortController();
        setLoad({ status: 'loading' });
        (async () => {
            const [found] = await api.conversations({ story_id: story.story_id, role: me.role, limit: 1 }, ctl.signal);
            if (ctl.signal.aborted) return;
            if (!found) { setConversation(null); setMessages([]); setHasMore(false); setLoad({ status: 'ready' }); return; }
            const page = await api.conversationMessages(found.id, { limit: PAGE }, ctl.signal);
            if (ctl.signal.aborted) return;
            followLatest.current = true;
            setConversation(page.conversation); setMessages(page.messages); setHasMore(page.has_more); setLoad({ status: 'ready' });
        })().catch(error => { if (!ctl.signal.aborted) setLoad({ status: 'error', error: readableError(error, 'Не удалось загрузить историю диалога.') }); });
        return () => ctl.abort();
        // The component is keyed by user, company, role and story.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [loadAttempt]);

    // An accepted question is answered in the background; poll until the server reports no pending answer.
    const conversationId = conversation?.id;
    const pending = conversation?.pending ?? false;
    useEffect(() => {
        if (!live || !conversationId || !pending) return;
        const ctl = new AbortController();
        let timer = 0;
        const schedule = () => { timer = window.setTimeout(poll, POLL_MS); };
        const poll = async () => {
            try {
                const page = await api.conversationMessages(conversationId, { limit: PAGE }, ctl.signal);
                if (ctl.signal.aborted) return;
                setPollError('');
                setMessages(current => mergeMessages(current, page.messages));
                setConversation(page.conversation);
                if (!page.conversation.pending) { changed.current(); return; }
            } catch (error) {
                if (ctl.signal.aborted) return;
                // A rejected request will not succeed on repeat; network failures are retried.
                if (error instanceof ApiError && error.status >= 400 && error.status < 500 && error.status !== 429) {
                    setPollError(readableError(error)); return;
                }
            }
            schedule();
        };
        setPollError('');
        schedule();
        return () => { ctl.abort(); window.clearTimeout(timer); };
    }, [conversationId, pending, pollAttempt,live]);

    const consumedInitialRequest=useRef<string|null>(null);
    useEffect(()=>{
        if(!live||!initialRequest||load.status!=='ready'||consumedInitialRequest.current===initialRequest.id)return;
        const timer=window.setTimeout(()=>{
            consumedInitialRequest.current=initialRequest.id;
            onInitialRequestUsed?.();
            void ask(initialRequest.question);
        },0);
        return ()=>window.clearTimeout(timer);
        // A request is consumed once, including React StrictMode's effect replay.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    },[initialRequest?.id, load.status,live]);

    function setDraft(next: Draft, store = true) { draftRef.current = next; setDraftState(next); if (store) writeDraft(draftKey, next); }

    async function ask(raw: string, clientId = newClientId()) {
        const text = raw.trim();
        if (!live || !text || sendingRef.current || load.status !== 'ready' || conversationRef.current?.pending) return;
        sendingRef.current = true;
        const ctl = new AbortController();
        controller.current = ctl;
        const current = () => active.current && !ctl.signal.aborted;
        // Kept until the server accepts the question: a resend after a lost response reuses the same clientId.
        writeDraft(draftKey, { text, clientId });
        followLatest.current = true;
        setDraft({ text: '' }, false); setOutgoing(text); setSendError(''); setSending(true);
        try {
            let target = conversationRef.current;
            let insightId = target?.insight_id ?? undefined;
            if (!insightId) {
                setStage('Открываем материалы события…');
                insightId = (await analysis.prepare()).id;
                if (!current()) return;
            }
            if (!target) {
                setStage('Сохраняем диалог…');
                target = await api.createConversation({ story_id: story.story_id, insight_id: insightId, client_id: `c:${clientId}` }, ctl.signal);
                if (!current()) return;
                setConversation(target);
            }
            setStage('Отправляем вопрос…');
            const accepted = await api.askConversation(target.id, text, clientId, ctl.signal);
            if (!current()) return;
            if (readDraft(draftKey).clientId === clientId) writeDraft(draftKey, { text: '' });
            setMessages(messages => mergeMessages(messages, [accepted.question, accepted.answer]));
            setConversation({ ...target, pending: accepted.answer.status === 'pending' });
            setOutgoing(null);
            changed.current();
        } catch (error) {
            if (!current()) return;
            setOutgoing(null);
            setSendError(readableError(error, 'Не удалось отправить вопрос.'));
            // Return the question to the field unless a new one is already being typed.
            if (!draftRef.current.text) setDraft({ text, clientId });
            // Another tab may have asked a question meanwhile: show its pending answer.
            if (error instanceof ApiError && error.status === 409) setLoadAttempt(value => value + 1);
        } finally {
            if (current()) { sendingRef.current = false; setSending(false); setStage(''); }
        }
    }

    async function loadEarlier() {
        const target = conversationRef.current;
        if (!target || !messages.length || loadingEarlier) return;
        setLoadingEarlier(true); setEarlierError('');
        try {
            const page = await api.conversationMessages(target.id, { before: messages[0].id, limit: PAGE });
            if (!active.current) return;
            followLatest.current = false;
            setMessages(current => mergeMessages(current, page.messages)); setHasMore(page.has_more);
        } catch (error) {
            if (active.current) setEarlierError(readableError(error, 'Не удалось загрузить ранние сообщения.'));
        } finally { if (active.current) setLoadingEarlier(false); }
    }

    const busy = sending || pending || load.status !== 'ready';
    const fillQuestion = (value: string) => { setDraft({ text: value }); input.current?.focus(); };
    const submit = (event: FormEvent) => { event.preventDefault(); void ask(draft.text, draft.clientId); };
    const lastAnswer = turns.at(-1)?.answer;
    const suggested = !outgoing && lastAnswer?.status === 'done' ? lastAnswer.answer?.response.suggested_questions?.slice(0, 3) ?? [] : [];
    const model = analysis.view?.insight.model;

    return <div ref={dialogue} className='assistant-dialogue'>
        <div className='assistant-scroll' ref={scrollArea} role='region' aria-label='Разбор и переписка' tabIndex={0} onScroll={event => {const el = event.currentTarget; followLatest.current = el.scrollHeight - el.scrollTop - el.clientHeight < 64;}}>
        {context}
        {!live&&!analysis.preparing&&!analysisView&&!analysis.error&&<section className='assistant-saved-empty'><h2>Разбор ещё не сохранён</h2>{usefulRssDescription(story.title,story.summary)&&<NewsCardPreview status='ready' origin='rss' summary={usefulRssDescription(story.title,story.summary)} sourceUrl={story.url}/>}</section>}
        {analysis.error && <div className='assistant-response-error' role='alert'><h2>{analysis.partial?'Не удалось завершить разбор':'Не удалось открыть разбор'}</h2><p>{analysis.error}</p><Button view='secondary' size={40} disabled={analysis.preparing} onClick={()=>void analysis.prepare().catch(()=>undefined)}>Повторить разбор</Button></div>}
        {analysis.preparing && !analysisView && <div className='event-analysis-loading' role='status'><Spinner visible preset={24}/><span>{analysis.stage}</span></div>}
        {analysisView && <EventAnalysis key={story.story_id} view={analysisView} item={story} partial={!analysis.view} pending={analysis.preparing} stage={analysis.stage} busy={!live || busy || analysis.preparing} onRegenerate={()=>{if(live&&!busy)void analysis.prepare(true).catch(()=>undefined);}} />}
        {load.status === 'loading' && <div className='event-analysis-loading' role='status'><Spinner visible preset={24}/><span>Загружаем историю диалога…</span></div>}
        {load.status === 'error' && <div className='assistant-response-error' role='alert'><h2>Не удалось загрузить историю диалога</h2><p>{load.error}</p><Button view='secondary' size={40} onClick={() => setLoadAttempt(value => value + 1)}>Повторить</Button></div>}
        {load.status === 'ready' && (turns.length > 0 || outgoing !== null) && <div className='assistant-conversation' aria-label='Диалог по выбранному событию'>
            <h2 className='sr-only'>Обсуждение события</h2>
            {hasMore && <Button view='text' size={32} loading={loadingEarlier} onClick={() => void loadEarlier()}>Показать более ранние сообщения</Button>}
            {earlierError && <p className='assistant-storage-note' role='alert'>{earlierError}</p>}
            {turns.map((turn, index) => <article className='assistant-turn' key={turn.id}><div className='assistant-user-question'><span>Вы</span><p>{turn.question}</p></div><div className='assistant-answer'>
                {turn.answer?.status === 'error' ? <div className='assistant-response-error' role='alert'><p>{turn.answer.text || 'Не удалось подготовить ответ.'}</p><Button view='secondary' size={40} disabled={!live || busy} onClick={() => void ask(turn.question)}>Повторить вопрос</Button></div>
                : turn.answer?.status !== 'done'&&!live ? <p role='status'>Ответ ещё не был готов при входе в сохранённые материалы.</p> : turn.answer?.status !== 'done' ? <div className='assistant-response-pending' role='status'><Spinner visible preset={24} /><span>Готовим ответ. Он сохранится в истории, даже если уйти со страницы.</span></div>
                : <AnswerView answer={turn.answer} model={model} panelId={sourcePanelId(story.story_id, index)} activeRef={openSources[turn.id] ?? null} onSource={ref => {
                    setOpenSources(current => ({...current, [turn.id]: ref}));
                }} onCite={() => {
                    followLatest.current=false;
                    requestAnimationFrame(() => {
                        const panel=document.getElementById(sourcePanelId(story.story_id,index));
                        panel?.scrollIntoView({block:'nearest'});
                        panel?.focus({preventScroll:true});
                    });
                }} />}
            </div></article>)}
            {outgoing !== null && <article className='assistant-turn'><div className='assistant-user-question'><span>Вы</span><p>{outgoing}</p></div><div className='assistant-answer'>
                <div className='assistant-response-pending' role='status'><Spinner visible preset={24} /><span>{stage || 'Отправляем вопрос…'}</span></div>
            </div></article>}
            {pollError && <div className='assistant-response-error' role='alert'><p>Не удалось обновить ответ: {pollError}</p><Button view='secondary' size={40} onClick={() => setPollAttempt(value => value + 1)}>Обновить</Button></div>}
            {!!suggested.length && <div className='assistant-followups' aria-label='Продолжить разбор'>{suggested.map(text => <button type='button' key={text} disabled={!live || busy} onClick={() => fillQuestion(text)}>{text}<ChevronRightMIcon /></button>)}</div>}
        </div>}
        {load.status === 'ready' && turns.length === 0 && outgoing === null && <div className='assistant-quick-prompts' aria-label='Быстрые вопросы'>{PROMPTS.map(prompt => <button type='button' key={prompt.label} onClick={() => fillQuestion(prompt.question)} disabled={!live || busy}><MagnifierMIcon /><span>{prompt.label}</span></button>)}</div>}
        {sendError && <p className='assistant-storage-note' role='alert'>Вопрос не отправлен. {sendError}</p>}
        </div>
        {!live&&<ModeRequirement me={me} onSwitch={openModeSelection}/>}
        <form className='assistant-question' onSubmit={submit}>
            <label className='sr-only' htmlFor={questionId}>Вопрос по выбранному событию</label>
            <Input disabled={!live} className='assistant-question-control' fieldClassName='assistant-question-field' id={questionId} ref={input} block size={64} value={draft.text} onChange={event => { const text = event.target.value; setDraft({ text, clientId: text === draft.text ? draft.clientId : undefined }); }} placeholder='Что хотите узнать об этом событии?' maxLength={4000} rightAddons={<IconButton icon={ArrowUpMIcon} type='submit' size={40} view='primary' aria-label='Отправить вопрос' disabled={!live || busy || !draft.text.trim()} />} />
        </form>

    </div>;
}

function AnswerView({ answer, model, panelId, activeRef, onSource, onCite }: { answer: ConversationMessage; model?: string; panelId: string; activeRef: string | null; onSource: (ref: string | null) => void; onCite: () => void }) {
    const text = answer.answer?.response.answer ?? answer.text;
    const claims = answer.answer?.response.claims;
    const sources = answer.answer?.sources ?? {};
    return <>
        <span className='assistant-answer-label'>Помощник · {model?.includes('rules-stub') ? 'ответ по шаблону · требует проверки' : 'ответ по материалам разбора'}</span>
        <CitedAnswer text={text} claims={claims} sources={sources} panelId={panelId} onSource={ref => { onSource(ref); onCite(); }} />
        {!!Object.keys(sources).length && <ResponseSources sources={sources} order={getAnswerSourceOrder(text, claims)} activeRef={activeRef} panelId={panelId} onSelect={onSource} />}
    </>;
}
