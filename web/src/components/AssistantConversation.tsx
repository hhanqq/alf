import {NewsCardPreview} from './NewsCardPreview';
import {AssistantStart} from './AssistantStart';
import {assistantChatHref} from '../news-navigation';
import {collectionHref} from '../collection';
import {usefulRssDescription} from './rss-description';
import {canGenerate} from '../runtime-mode';
import {ModeRequirement} from './ModeRequirement';
import {AssistantQuestionForm} from './AssistantQuestionForm';
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Spinner } from '@alfalab/core-components/spinner';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { LightningMIcon } from '@alfalab/icons-glyph/LightningMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { api, ApiError, type ConversationMessage, type ConversationSummary, type FeedItem } from '../api';
import { useSession } from '../App';
import {useMobileLayout} from '../use-mobile-layout';
import { newClientId } from './client-id';
import { mergeMessages, toTurns } from './conversation-model';
import { EventAnalysis } from './InsightPanel';
import { useEventAnalysis } from './useEventAnalysis';
import { ResponseSources, sourcePanelId } from './ResponseSources';
import { CitedAnswer } from './CitedAnswer';
import { prepareChatSources } from './chat-answer-sources';
import { PromoCard } from './promo/PromoCard';
import { selectChatPromo, type ChatPromo } from './promo/chat-promo';
import { getChatOffer } from './promo/chat-offers';
import { getChatActions } from './promo/chat-actions';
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

export function clearNewGeneralDraft(scope: string) {
    writeDraft(`${DRAFT_PREFIX}${scope}:general:new`, {text: ''});
}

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
class ConversationContextError extends Error {}

type EventConversationProps = {
    clarify?: boolean;
    scope: string;
    story: FeedItem;
    context: ReactNode;
    onChanged?: () => void;
    initialRequest?: {id: string; question: string};
    onInitialRequestUsed?: () => void;
};

type GeneralConversationProps = {
    returnTo?: string;
    scope: string;
    conversationId?: number;
    onAccepted: (id: number) => void;
    onChanged?: () => void;
};

export function AssistantConversation({story, ...props}: EventConversationProps) {
    const analysis = useEventAnalysis(story, !props.clarify);
    return <Conversation {...props} event={{story, analysis}} />;
}

export function GeneralConversation({scope, conversationId, onAccepted, onChanged, returnTo}: GeneralConversationProps) {
    return <Conversation key={`${scope}:general:${conversationId ?? 'new'}`} scope={scope}
        returnTo={returnTo} requestedId={conversationId} onAccepted={onAccepted} onChanged={onChanged} />;
}

type ConversationProps = Pick<EventConversationProps, 'clarify' | 'scope' | 'onChanged' | 'initialRequest' | 'onInitialRequestUsed'> & {
    context?: ReactNode;
    event?: {story: FeedItem; analysis: ReturnType<typeof useEventAnalysis>};
    requestedId?: number;
    returnTo?: string;
    onAccepted?: (id: number) => void;
};

function Conversation({scope, clarify, event, context, onChanged = () => {}, initialRequest, onInitialRequestUsed, requestedId, onAccepted, returnTo}: ConversationProps) {
    const { me, profile, openModeSelection } = useSession();
    const mobile=useMobileLayout();
    const live=canGenerate(me);
    const story = event?.story;
    const analysis = event?.analysis;
    const draftPrefix = `${DRAFT_PREFIX}${scope}:`;
    const draftKey = useRef(draftPrefix + (story ? `story:${story.story_id}` : `general:${requestedId ?? 'new'}`));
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
    const [draft, setDraftState] = useState<Draft>(() => readDraft(draftKey.current));
    const draftRef = useRef(draft);
    const [earlierError, setEarlierError] = useState('');
    const [outgoing, setOutgoing] = useState<string | null>(null);
    const [sendError, setSendError] = useState('');
    const [sending, setSending] = useState(false);
    const [stage, setStage] = useState('');
    const [openSources, setOpenSources] = useState<Record<string, string | null>>({});
    const analysisView=analysis?.view??analysis?.partial;
    const input = useRef<HTMLTextAreaElement | null>(null);
    const attachInput = useCallback((field: HTMLTextAreaElement | null) => {
        input.current = field;
        if (clarify && live) field?.focus({preventScroll: true});
    }, [clarify, live]);
    const scrollArea = useRef<HTMLDivElement>(null);
    const followLatest = useRef(true);
    const turns = toTurns(messages);
    useLayoutEffect(() => {
        if ((turns.length || outgoing) && followLatest.current && scrollArea.current) scrollArea.current.scrollTop = scrollArea.current.scrollHeight;
    }, [messages, outgoing, stage, analysis?.view]);
    const active = useRef(true);
    const sendingRef = useRef(false);
    const controller = useRef<AbortController>();
    useEffect(() => { active.current = true; return () => { active.current = false; controller.current?.abort(); }; }, []);
    const changed = useRef(onChanged);
    changed.current = onChanged;

    function checkGeneral(summary: ConversationSummary, expectedId: number) {
        if (summary.id !== expectedId || summary.general !== true || summary.story_id !== null || summary.user_role !== me.role) {
            throw new ConversationContextError('Этот диалог недоступен в текущем общем чате.');
        }
    }

    async function readMessages(id: number, signal?: AbortSignal, before?: number) {
        const page = await api.conversationMessages(id, {limit: PAGE, before}, signal);
        if (!story) checkGeneral(page.conversation, id);
        return page;
    }

    // An event has one latest dialogue per role. A general chat is opened by its own ID.
    useEffect(() => {
        const ctl = new AbortController();
        setLoad({ status: 'loading' });
        (async () => {
            let id = requestedId ?? conversationRef.current?.id;
            if (story) {
                const [found] = await api.conversations({ story_id: story.story_id, role: me.role, limit: 1 }, ctl.signal);
                if (ctl.signal.aborted) return;
                id = found?.id;
            }
            if (!id) { setConversation(null); setMessages([]); setHasMore(false); setLoad({ status: 'ready' }); return; }
            const page = await readMessages(id, ctl.signal);
            if (ctl.signal.aborted) return;
            followLatest.current = true;
            setConversation(page.conversation); setMessages(page.messages); setHasMore(page.has_more); setLoad({ status: 'ready' });
        })().catch(error => { if (!ctl.signal.aborted) setLoad({ status: 'error', error: readableError(error, 'Не удалось загрузить историю диалога.') }); });
        return () => ctl.abort();
        // Both entry points remount when the session or the requested chat changes.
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
                const page = await readMessages(conversationId, ctl.signal);
                if (ctl.signal.aborted) return;
                setPollError('');
                setMessages(current => mergeMessages(current, page.messages));
                setConversation(page.conversation);
                if (!page.conversation.pending) { changed.current(); return; }
            } catch (error) {
                if (ctl.signal.aborted) return;
                // A rejected request will not succeed on repeat; network failures are retried.
                if (error instanceof ConversationContextError || (error instanceof ApiError && error.status >= 400 && error.status < 500 && error.status !== 429)) {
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

    function setDraft(next: Draft, store = true) { draftRef.current = next; setDraftState(next); if (store) writeDraft(draftKey.current, next); }

    async function ask(raw: string, clientId = newClientId()) {
        const text = raw.trim();
        if (!live || !text || sendingRef.current || load.status !== 'ready' || conversationRef.current?.pending) return;
        sendingRef.current = true;
        const ctl = new AbortController();
        controller.current = ctl;
        const current = () => active.current && !ctl.signal.aborted;
        // Kept until the server accepts the question: a resend after a lost response reuses the same clientId.
        const typedText = draftRef.current.text.trim();
        if (!typedText || typedText === text) {
            writeDraft(draftKey.current, { text, clientId });
            setDraft({ text: '' }, false);
        }
        followLatest.current = true;
        setOutgoing(text); setSendError(''); setSending(true);
        try {
            let target = conversationRef.current;
            let insightId = target?.insight_id ?? undefined;
            if (event && !insightId) {
                setStage('Открываем материалы события…');
                insightId = (await event.analysis.prepare()).id;
                if (!current()) return;
            }
            if (!target) {
                const client = `c:${clientId}`;
                const request = event
                    ? {story_id: event.story.story_id, insight_id: insightId, client_id: client}
                    : {general: true as const, title: text, client_id: client};
                setStage('Сохраняем диалог…');
                target = await api.createConversation(request, ctl.signal);
                if (!current()) return;
                if (!event) checkGeneral(target, target.id);
                setConversation(target);
            }
            setStage('Отправляем вопрос…');
            const accepted = await api.askConversation(target.id, text, clientId, ctl.signal);
            if (!current()) return;
            if (readDraft(draftKey.current).clientId === clientId) writeDraft(draftKey.current, { text: '' });
            setMessages(messages => mergeMessages(messages, [accepted.question, accepted.answer]));
            setConversation({ ...target, pending: accepted.answer.status === 'pending' });
            setOutgoing(null);
            if (!event && !requestedId) {
                // Carry a follow-up typed while the first send was pending into the saved chat.
                const savedKey = `${draftPrefix}general:${target.id}`;
                writeDraft(draftKey.current, { text: '' });
                draftKey.current = savedKey;
                writeDraft(savedKey, draftRef.current);
                onAccepted?.(target.id);
            }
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
            const page = await readMessages(target.id, undefined, messages[0].id);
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
    const lastTurn = turns.at(-1);
    const lastAnswer = lastTurn?.answer;
    const answered = !outgoing && lastAnswer?.status === 'done';
    const candidate = lastTurn && answered ? selectChatPromo(lastTurn.question, turns.at(-2)?.question) : undefined;
    const alreadyHasPayroll = profile.company_id === me.company_id && profile.features?.products?.includes('salary_project');
    const promoId = candidate === 'payroll' && alreadyHasPayroll ? undefined : candidate;
    const actions = live && lastTurn && answered ? getChatActions(lastTurn.question, promoId) : undefined;
    const suggested = !outgoing && lastAnswer?.status === 'done' ? lastAnswer.answer?.response.suggested_questions?.slice(0, 3) ?? [] : [];
    const model = analysis?.view?.insight.model;
    const panelScope = story?.story_id ?? conversation?.id ?? 0;
    const savedAnalysisMissing=Boolean(analysis&&!analysis.preparing&&!analysisView&&!analysis.error);
    const rssDescription=story?usefulRssDescription(story.title,story.summary):null;

    const notice = !live && <ModeRequirement me={me} onSwitch={openModeSelection} mobileNotice={mobile}
        message={!clarify&&savedAnalysisMissing?'Для этой новости есть публикация. Чтобы подготовить разбор, включите живой сбор.':undefined}/>;
    const showStart = !story && load.status === 'ready' && outgoing === null && !conversation?.messages && !messages.length;
    const offerStorySelection = !story && lastAnswer?.answer?.response.reply_kind === 'clarification' && suggested.length > 0;
    const materials = {storyHref: assistantChatHref({select:'story', returnTo}), collectionHref: mobile?undefined:collectionHref()};
    const composer = (live||!mobile) && <AssistantQuestionForm materials={!story && !showStart ? materials : undefined} inputRef={attachInput} value={draft.text} disabled={!live} busy={busy} onSubmit={submit}
            onChange={text=>setDraft({text,clientId:text===draft.text?draft.clientId:undefined})}
            label={story ? 'Вопрос по выбранному событию' : 'Вопрос помощнику'} placeholder={story ? 'Что хотите узнать об этом событии?' : 'О чём хотите спросить?'} sendLabel='Отправить вопрос'/>;
    if (showStart) {
        return <div className='assistant-start-scroll assistant-start-backdrop'>
            <AssistantStart composer={composer} disabled={!live || busy} showPrompts={live||!mobile} onPrompt={fillQuestion}
                notice={<>{notice}{sendError && <p role='alert' className='assistant-storage-note'>Вопрос не отправлен. {sendError}</p>}</>}
                {...materials}/>
        </div>;
    }

    return <div className={story ? 'assistant-dialogue assistant-dialogue--event' : 'assistant-dialogue'}>
        {!story && <h1 className='sr-only'>Общий чат</h1>}
        {clarify && context}
        <div className='assistant-scroll' ref={scrollArea} role='region' aria-label='Разбор и переписка' tabIndex={0} onScroll={event => {const el = event.currentTarget; followLatest.current = el.scrollHeight - el.scrollTop - el.clientHeight < 64;}}>
        {!clarify && context}
        {mobile&&notice}
        {!clarify && story && analysis && <>
        {!live&&savedAnalysisMissing&&(!mobile||rssDescription)&&<section className='assistant-saved-empty'><h2>{mobile?'О публикации':'Разбор ещё не сохранён'}</h2>{rssDescription&&<NewsCardPreview status='ready' origin='rss' summary={rssDescription} sourceUrl={story.url}/>}</section>}
        {analysis.error && <div className='assistant-response-error' role='alert'><h2>{analysis.partial?'Не удалось завершить разбор':'Не удалось открыть разбор'}</h2><p>{analysis.error}</p><Button view='secondary' size={40} disabled={analysis.preparing} onClick={()=>void analysis.prepare().catch(()=>undefined)}>Повторить разбор</Button></div>}
        {analysis.preparing && !analysisView && <div className='event-analysis-loading' role='status'><Spinner visible preset={24}/><span>{analysis.stage}</span></div>}
        {analysisView && <EventAnalysis key={story.story_id} view={analysisView} item={story} partial={!analysis.view} pending={analysis.preparing} stage={analysis.stage} busy={!live || busy || analysis.preparing} onRegenerate={()=>{if(live&&!busy)void analysis.prepare(true).catch(()=>undefined);}} />}
        </>}
        {load.status === 'loading' && <div className='event-analysis-loading' role='status'><Spinner visible preset={24}/><span>Загружаем историю диалога…</span></div>}
        {load.status === 'error' && <div className='assistant-response-error' role='alert'><h2>Не удалось загрузить историю диалога</h2><p>{load.error}</p><Button view='secondary' size={40} onClick={() => setLoadAttempt(value => value + 1)}>Повторить</Button></div>}
        {load.status === 'ready' && (turns.length > 0 || outgoing !== null) && <div className='assistant-conversation' aria-label={story ? 'Диалог по выбранному событию' : 'Общий чат'}>
            <h2 className='sr-only'>{story ? 'Обсуждение события' : 'Общий чат'}</h2>
            {hasMore && <Button view='text' size={32} loading={loadingEarlier} onClick={() => void loadEarlier()}>Показать более ранние сообщения</Button>}
            {earlierError && <p className='assistant-storage-note' role='alert'>{earlierError}</p>}
            {turns.map((turn, index) => <article className='assistant-turn' key={turn.id}><div className='assistant-user-question'><span>Вы</span><p>{turn.question}</p></div><div className='assistant-answer'>
                {turn.answer?.status === 'error' ? <div className='assistant-response-error' role='alert'><p>{turn.answer.text || 'Не удалось подготовить ответ.'}</p><Button view='secondary' size={40} disabled={!live || busy} onClick={() => void ask(turn.question)}>Повторить вопрос</Button></div>
                : turn.answer?.status !== 'done'&&!live ? <p role='status'>Ответ ещё не был готов при входе в сохранённые материалы.</p> : turn.answer?.status !== 'done' ? <div className='assistant-response-pending' role='status'><Spinner visible preset={24} /><span>Готовим ответ. Он сохранится в истории, даже если уйти со страницы.</span></div>
                : <AnswerView question={turn.question} answer={turn.answer} promoId={turn.id === lastTurn?.id ? promoId : undefined} model={model} general={!story} panelId={sourcePanelId(panelScope, index)} activeRef={openSources[turn.id] ?? null} onSource={ref => {
                    setOpenSources(current => ({...current, [turn.id]: ref}));
                }} onCite={() => {
                    followLatest.current=false;
                    requestAnimationFrame(() => {
                        const panel=document.getElementById(sourcePanelId(panelScope,index));
                        panel?.scrollIntoView({block:'nearest'});
                        panel?.focus({preventScroll:true});
                    });
                }} />}
            </div></article>)}
            {outgoing !== null && <article className='assistant-turn'><div className='assistant-user-question'><span>Вы</span><p>{outgoing}</p></div><div className='assistant-answer'>
                <div className='assistant-response-pending' role='status'><Spinner visible preset={24} /><span>{stage || 'Отправляем вопрос…'}</span></div>
            </div></article>}
            {pollError && <div className='assistant-response-error' role='alert'><p>Не удалось обновить ответ: {pollError}</p><Button view='secondary' size={40} onClick={() => setPollAttempt(value => value + 1)}>Обновить</Button></div>}
            {actions && <div className='assistant-followups' aria-label={actions.title ?? 'Действия по валютному платежу'}>
                {actions.title && <p className='assistant-action-question'>{actions.title}</p>}
                {actions.choices.map(action => <button type='button' key={action.label} disabled={busy} onClick={() => void ask(action.question)}>{action.label}<ChevronRightMIcon /></button>)}
            </div>}
            {!actions && !!suggested.length && (live||!mobile) && <div className='assistant-followups' aria-label='Продолжить разбор'>{suggested.map(text => <button type='button' key={text} disabled={!live || busy} onClick={() => {
                    if (selectChatPromo(text, lastTurn?.question)) void ask(text);
                    else fillQuestion(text);
                }}>{text}<ChevronRightMIcon /></button>)}
                {offerStorySelection && <button type='button' disabled={!live || busy} onClick={() => { window.location.hash = materials.storyHref; }}>Выбрать новость<ChevronRightMIcon /></button>}
            </div>}
        </div>}
        {story && (live||!mobile) && load.status === 'ready' && turns.length === 0 && outgoing === null && <div className='assistant-quick-prompts' aria-label='Быстрые вопросы'>{PROMPTS.map(prompt => <button type='button' key={prompt.label} onClick={() => fillQuestion(prompt.question)} disabled={!live || busy}><MagnifierMIcon /><span>{prompt.label}</span></button>)}</div>}
        {sendError && <p className='assistant-storage-note' role='alert'>Вопрос не отправлен. {sendError}</p>}
        </div>
        {!mobile&&notice}
        {composer}
    </div>;
}

function AnswerView({ question, answer, promoId, model, general, panelId, activeRef, onSource, onCite }: { question: string; answer: ConversationMessage; promoId?: ChatPromo; model?: string; general: boolean; panelId: string; activeRef: string | null; onSource: (ref: string | null) => void; onCite: () => void }) {
    const text = answer.answer?.response.answer ?? answer.text;
    const claims = answer.answer?.response.claims;
    const {sources, order} = prepareChatSources(question, answer.answer?.sources ?? {}, text, claims);
    return <>
        <span className='assistant-answer-label'>Помощник{general ? '' : model?.includes('rules-stub') ? ' · ответ по шаблону · требует проверки' : ' · ответ по материалам разбора'}</span>
        <CitedAnswer sourceOrder={order} text={text} claims={claims} sources={sources} panelId={panelId} onSource={ref => { onSource(ref); onCite(); }} />
        {promoId && <div className='assistant-bank-offer'><PromoCard id={promoId} offer={getChatOffer(promoId)} compact /></div>}
        {!!Object.keys(sources).length && <ResponseSources sources={sources} order={order} activeRef={activeRef} panelId={panelId} onSelect={onSource} />}
    </>;
}
