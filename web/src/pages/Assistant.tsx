import { useEffect, useRef, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Select } from '@alfalab/core-components/select';
import { Spinner } from '@alfalab/core-components/spinner';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { PlusMIcon } from '@alfalab/icons-glyph/PlusMIcon';
import { api, type ConversationSummary, type FeedItem, type NewsResearchResult } from '../api';
import { NewsResearchForm, type NewsResearchDraft } from '../components/NewsResearchForm';
import { displaySourceName, SourceLogo } from '../components/SourceLogo';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { useSession } from '../App';
import { greeting } from '../components/greeting';
import { fmtDateTime } from '../format';
import { AssistantConversation, conversationScope, dropLegacyHistory } from '../components/AssistantConversation';
import {assistantHref,newsReturnTo} from '../news-navigation';
import {useAssistantEvent} from '../components/useAssistantEvent';
import '../assistant.css';

/** A company/user key remounts the entire workspace before a different context is displayed. */
export function AssistantPage({ storyId,returnTo }: { storyId?: number;returnTo?:string }) {
    const { me } = useSession();
    const scope = conversationScope(me);
    useEffect(() => { dropLegacyHistory(); }, []);
    return <AssistantWorkspace key={scope} scope={scope} role={me.role} requestedStoryId={storyId} returnTo={newsReturnTo(returnTo)} />;
}

/** A story opens its newest dialog, so older dialogs about the same story are not listed separately. */
function newestPerStory(items: ConversationSummary[]) {
    const seen = new Set<number>();
    return items.filter(item => item.story_id !== null && !seen.has(item.story_id) && !!seen.add(item.story_id));
}

type HistoryState ={ status: 'loading' | 'ready' | 'error'; items: ConversationSummary[]; error?: string };

/** Saved dialogs of the active role; the list does not depend on the current feed. */
function useConversationHistory(role: string, revision: number) {
    const [history, setHistory] = useState<HistoryState>({ status: 'loading', items: [] });
    const [attempt, setAttempt] = useState(0);
    useEffect(() => {
        const controller = new AbortController();
        // Refreshes keep the visible list; only the first load and a retry show the loading state.
        setHistory(current => current.status === 'ready' ? current : { status: 'loading', items: [] });
        api.conversations({ role, limit: 50 }, controller.signal)
            .then(items => { if (!controller.signal.aborted) setHistory({ status: 'ready', items: newestPerStory(items) }); })
            .catch(error => { if (!controller.signal.aborted) setHistory(current => current.status === 'ready' ? current : { status: 'error', items: [], error: error instanceof Error ? error.message : 'Не удалось загрузить историю.' }); });
        return () => controller.abort();
    }, [role, revision, attempt]);
    return { ...history, retry: () => setAttempt(value => value + 1) };
}

function AssistantWorkspace({ scope, role, requestedStoryId,returnTo }: { scope: string; role: string; requestedStoryId?: number;returnTo?:string }) {
    const { feed, reloadFeed, notify } = useSession();
    const [adding, setAdding] = useState(false);
    const [choosingEvent, setChoosingEvent] = useState(false);
    const editorSession = useRef(0);
    const [research, setResearch] = useState<NewsResearchResult|null>(null);
    const [researchSelected, setResearchSelected] = useState<number|undefined>();
    const [researchItems, setResearchItems] = useState<FeedItem[]>([]);
    const [searching, setSearching] = useState(false);
    const [submittedQuery, setSubmittedQuery] = useState('');
    const [choosing, setChoosing] = useState<number|null>(null);
    const [researchError, setResearchError] = useState('');
    const [initialQuestion, setInitialQuestion] = useState<{id:string;storyId:number;question:string}|null>(null);
    const [manualEvents, setManualEvents] = useState<FeedItem[]>(() => feed.filter(item => item.is_manual));
    const [manualError, setManualError] = useState('');
    const [manualLoading, setManualLoading] = useState(true);
    const [manualRevision, setManualRevision] = useState(0);
    const localEvents = [...new Map([...researchItems, ...manualEvents, ...feed].map(item => [item.story_id, item])).values()];
    useEffect(() => {
        let current = true; setManualLoading(true);
        api.manualEvents().then(items => {if(current){setManualEvents(items);setManualError('');}}).catch(error => {if(current)setManualError(error instanceof Error ? error.message : 'Не удалось загрузить добавленные события.');}).finally(() => {if(current)setManualLoading(false);});
        return () => {current=false;};
    }, [manualRevision]);
    const [selectedId, setSelectedId] = useState<number | null | undefined>(() => requestedStoryId ?? null);
    const [historyRevision, setHistoryRevision] = useState(0);
    const eventSelect = useRef<HTMLDivElement>(null);
    const {selected,remoteItems,status:eventStatus,retry:retryEvent}=useAssistantEvent(scope,role,selectedId,localEvents,manualLoading);
    const events=[...new Map([...remoteItems,...localEvents].map(item=>[item.story_id,item])).values()];
    useEffect(() => {
        editorSession.current++;
        setSelectedId(requestedStoryId ?? null); setAdding(false); setChoosingEvent(false); setSearching(false); setChoosing(null);
        setInitialQuestion(current => current?.storyId === requestedStoryId ? current : null);
    }, [requestedStoryId]);
    useEffect(() => () => { editorSession.current++; }, []);
    useEffect(() => {
        // Core 50 labels the focusable field, but its outer combobox omits that name.
        eventSelect.current?.querySelector('[role=combobox]')?.setAttribute('aria-label', 'Событие для разбора');
    }, [selected?.story_id, adding, choosingEvent]);
    const history = useConversationHistory(role, historyRevision);
    const hasDialogue = !!selected;

    async function choosePublication(result:NewsResearchResult, storyId:number) {
        const editor=editorSession.current;setChoosing(storyId);setResearchError('');
        try {
            const choice=await api.selectResearchNews(result.research_id,storyId);
            if(editor!==editorSession.current)return false;
            setResearchItems(current=>[choice.item,...current.filter(item=>item.story_id!==choice.item.story_id)]);
            setResearch(result);setResearchSelected(choice.item.story_id);setSelectedId(choice.item.story_id);setAdding(false);setChoosingEvent(false);
            window.location.hash=assistantHref(choice.item.story_id,returnTo);
            setInitialQuestion({id:`${result.research_id}:${choice.item.story_id}:${Date.now()}`,storyId:choice.item.story_id,question:choice.question||choice.query});
            void reloadFeed().catch(()=>notify('Публикация выбрана','Подборка обновится позже. Разбор доступен в помощнике.'));
            return true;
        } catch(error) {if(editor===editorSession.current)setResearchError(error instanceof Error?error.message:'Не удалось открыть публикацию. Повторите выбор.');return false;}
        finally {if(editor===editorSession.current)setChoosing(null);}
    }
    async function findPublications(draft:NewsResearchDraft) {
        const editor=editorSession.current;
        setSubmittedQuery(draft.query);setSearching(true);setResearch(null);setResearchError('');
        try {
            const result=await api.researchNews(draft);
            if(editor!==editorSession.current)return;
            setResearch(result);setResearchSelected(undefined);
            if(result.matches.length&&!result.ambiguous)await choosePublication(result,result.matches[0].item.story_id);
        } finally {if(editor===editorSession.current)setSearching(false);}
    }
    function openNewsSearch() {
        editorSession.current++;setAdding(true);setSearching(false);setChoosing(null);
        setResearch(null);setResearchSelected(undefined);setSubmittedQuery('');setResearchError('');setInitialQuestion(null);
    }
    function startNewChat() {
        editorSession.current++;
        setAdding(false); setResearch(null); setResearchSelected(undefined);
        setSubmittedQuery('');setSearching(false);setChoosing(null);setResearchError(''); setInitialQuestion(null);
        setSelectedId(null); setChoosingEvent(false); window.location.hash=assistantHref(undefined,returnTo);
        requestAnimationFrame(() => eventSelect.current?.querySelector<HTMLElement>('[role=combobox] input, [role=combobox] button, [role=combobox]')?.focus());
    }
    function selectEvent(id:number) {
        editorSession.current++; setAdding(false); setSearching(false); setResearch(null); setInitialQuestion(null); setChoosingEvent(false); setSelectedId(id);
        window.location.hash=assistantHref(id,returnTo);
    }
    const showingResults=adding&&!!research&&researchSelected===undefined;
    return <section className={`assistant-page${hasDialogue || adding || showingResults ? ' assistant-page--discussing' : ''}`} aria-labelledby='assistant-title'>
        <div className='assistant-page-top'><span><span className='assistant-orbit' aria-hidden='true'><svg viewBox='0 0 24 24' focusable='false'><path d='M12 2c1.2 6.2 3.8 8.8 10 10-6.2 1.2-8.8 3.8-10 10C10.8 15.8 8.2 13.2 2 12c6.2-1.2 8.8-3.8 10-10Z' fill='currentColor'/></svg></span>Помощник по бизнес-аналитике</span><a href={returnTo??'#/news'}>{returnTo?.startsWith('#/saved')?'К сохранённым':'К событиям'} <ChevronRightMIcon /></a></div>
        <div className='assistant-stage'>
            {hasDialogue || adding || showingResults ? <h1 id='assistant-title' className='sr-only'>Помощник по бизнес-аналитике</h1> : <AssistantWelcome />}
            <div className='assistant-workspace'>
                <AssistantHistory history={history} onRetry={history.retry} onNewChat={startNewChat} selectedId={adding || showingResults ? undefined : selected?.story_id} onSelectStory={selectEvent} />
                <div className='assistant-main'>
                    {(!selected || choosingEvent || adding) && <div className='assistant-scope'>
                        <div className='assistant-event-select' ref={eventSelect}><Select label='Событие для разбора' optionProps={{'aria-label':'Событие для разбора'}} labelView='outer' size={48} block placeholder='Выберите событие' selected={adding?'search':selected?String(selected.story_id):null} options={[{key:'search',content:'Найти другую новость'},...events.map(item=>({key:String(item.story_id),content:item.title}))]} onChange={({selected:option})=>{if(option?.key==='search'){openNewsSearch();}else if(option){selectEvent(Number(option.key));}}}/></div>
                        {selected && choosingEvent && !adding && <Button size={32} view='text' onClick={()=>setChoosingEvent(false)}>Отмена</Button>}
                    </div>}
                    {adding ? <div className='assistant-research-dialogue'>
                        <span className='assistant-research-scope'>Поиск по доступным материалам · веб-поиск пока не подключён</span>
                        <div className='assistant-scroll assistant-research-transcript' role='region' aria-label='Поиск новости'>
                            {submittedQuery ? <div className='assistant-user-question'><span>Вы</span><p>{submittedQuery}</p></div> : <div className='assistant-research-intro'><h2>Какую новость разберём?</h2><p>Опишите своими словами и задайте вопрос.</p><span>Например: «Китайские банки задерживают платежи. Это касается оплаты нашим поставщикам?»</span></div>}
                            {(searching||choosing!==null)&&<div className='assistant-response-pending' role='status'><Spinner visible preset={24}/><span>{choosing!==null?'Открываем найденную публикацию…':'Ищем публикации…'}</span></div>}
                            {!searching&&research&&<ResearchResults result={research} busyId={choosing} error={researchError} onChoose={id=>void choosePublication(research,id)}/>}
                        </div>
                        <NewsResearchForm onSubmit={findPublications} disabled={choosing!==null}/>
                    </div> : <>
                        {manualError&&<div className='assistant-manual-load-error' role='status'><span>Не удалось загрузить добавленные события.</span><Button size={32} view='text' onClick={()=>setManualRevision(value=>value+1)}>Повторить</Button></div>}
                        {selected ? <>
                            {selected.is_manual&&<details className='assistant-manual-context'><summary><strong>Добавлено вами</strong><span>Без внешней проверки</span></summary><p>{selected.summary}</p>{/^https?:\/\//.test(selected.url)&&<a href={selected.url} target='_blank' rel='noopener noreferrer'>Указанный источник</a>}</details>}
                            <AssistantConversation key={`${scope}:${selected.story_id}`} scope={scope} story={selected} initialRequest={initialQuestion?.storyId===selected.story_id?initialQuestion:undefined} onInitialRequestUsed={()=>setInitialQuestion(null)} context={<EventContext item={selected} onChange={()=>setChoosingEvent(true)}/>} onChanged={()=>setHistoryRevision(value=>value+1)}/>
                        </> : eventStatus==='loading' ? <div className='assistant-no-events'><div className='assistant-response-pending' role='status'><Spinner visible preset={24}/><span>Открываем новость…</span></div></div> : eventStatus==='error' ? <div className='assistant-no-events' role='alert'><h2>Не удалось загрузить новость</h2><p>Повторите загрузку или выберите другое событие.</p><Button view='secondary' size={40} onClick={retryEvent}>Повторить</Button></div> : eventStatus==='notFound' ? <div className='assistant-no-events'><h2>Новость недоступна для выбранной компании и роли</h2><p>Выберите другое событие в подборке или найдите новость.</p><Button view='secondary' size={40} onClick={()=>{window.location.hash=returnTo??'#/news';}}>К подборке</Button> <Button view='text' size={40} onClick={openNewsSearch}>Найти другую новость</Button></div> : <div className='assistant-no-events'><h2>Выберите событие</h2><p>Выберите событие выше или опишите новость своими словами.</p><Button view='secondary' size={40} onClick={openNewsSearch}>Найти другую новость</Button></div>}
                    </>}
                </div>
            </div>
        </div>
    </section>;
}


function AssistantHistory({history, selectedId, onSelectStory, onNewChat, onRetry}: {history: HistoryState; selectedId?: number; onSelectStory: (id: number) => void; onNewChat: () => void; onRetry: () => void}) {
    const [expanded, setExpanded] = useState(false);
    return <aside className='assistant-history-rail' aria-label='История диалогов'>
        <button type='button' className='assistant-history-toggle' aria-expanded={expanded} aria-controls='assistant-history-list' onClick={() => setExpanded(value => !value)}>История диалогов <ChevronRightMIcon /></button>
        <section id='assistant-history-list' className={`assistant-history${expanded ? ' is-expanded' : ''}`}>
            <div className='assistant-history-title'><h2>История</h2></div>
            <div className='assistant-history-create'><Button block size={40} view='secondary' leftAddons={<PlusMIcon />} onClick={() => {onNewChat(); setExpanded(false);}}>Новый чат</Button></div>
            {history.status === 'loading' ? <div className='assistant-history-empty' role='status'><Spinner visible preset={24}/><span>Загружаем историю…</span></div>
            : history.status === 'error' ? <div className='assistant-history-empty' role='alert'><p>Не удалось загрузить историю</p><span>{history.error}</span><Button size={32} view='text' onClick={onRetry}>Повторить</Button></div>
            : history.items.length ? history.items.map(item => <button type='button' key={item.id} onClick={() => {onSelectStory(item.story_id!); setExpanded(false);}} aria-current={item.story_id === selectedId ? 'true' : undefined}>
                <span><strong>{item.story_title || item.title}</strong><small>{item.pending ? 'Готовим ответ…' : item.last_message}</small><time>{fmtDateTime(item.updated_at)}</time></span><ChevronRightMIcon />
            </button>) : <div className='assistant-history-empty'><p>Здесь будут ваши диалоги</p><span>Диалоги сохраняются и доступны после перезахода и на другом устройстве.</span></div>}
        </section>
    </aside>;
}

/** Refresh on return to the tab and while it stays open across a time-of-day boundary. */
function AssistantWelcome() {
    const [salutation, setSalutation] = useState(() => greeting());
    useEffect(() => {
        const refresh = () => setSalutation(greeting());
        const timer = window.setInterval(refresh, 60_000);
        window.addEventListener('focus', refresh);
        document.addEventListener('visibilitychange', refresh);
        return () => {window.clearInterval(timer); window.removeEventListener('focus', refresh); document.removeEventListener('visibilitychange', refresh);};
    }, []);
    return <div className='assistant-welcome'><h1 id='assistant-title'>{salutation}</h1><p>Помогу разобраться, что новости меняют для вашего бизнеса.</p></div>;
}

function ResearchResults({result,busyId,error,onChoose}:{result:NewsResearchResult;busyId:number|null;error:string;onChoose:(id:number)=>void}) {
    return <section className='assistant-research-results'>
        <header><h2>{result.matches.length?'Какую новость вы имели в виду?':'Публикацию не нашли'}</h2><p>{result.matches.length?'Выберите событие, чтобы продолжить разбор.':'Уточните участников, место или примерную дату в поле ниже.'}</p></header>
        {!!error&&<p role='alert' className='u5-news-research-error'>{error}</p>}
        <div className='assistant-research-candidates'>{result.matches.slice(0,3).map(({item})=><article key={item.story_id}>
            <div className='assistant-research-source'><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={28}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})}<time>{fmtDateTime(item.published_at)}</time></span></div>
            <h3>{item.title}</h3><div className='assistant-research-candidate-actions'><Button size={40} view='secondary' loading={busyId===item.story_id} disabled={busyId!==null} onClick={()=>onChoose(item.story_id)}>Разобрать</Button><a href={item.url} target='_blank' rel='noopener noreferrer'>Источник</a></div>
        </article>)}</div>
    </section>;
}
function EventContext({item,onChange}:{item:FeedItem;onChange:()=>void}) {
    const {savedIds,toggleSaved}=useSession();
    const saved=savedIds.includes(item.story_id);
    return <header className='event-context'>
        <div className='event-context-meta'><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={28}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})} · {fmtDateTime(item.published_at)}</span></div>
        <h2>{item.title}</h2>
        <div className='event-context-actions'>
            <Button size={32} view='text' onClick={onChange}>Сменить событие</Button>
            {/^https?:\/\//.test(item.url)&&<a href={item.url} target='_blank' rel='noopener noreferrer'>Первоисточник ↗</a>}
            <button type='button' className='event-save' aria-pressed={saved} onClick={()=>toggleSaved(item.story_id)}><BookOpenCheckMIcon/>{saved?'Сохранено':'Сохранить'}</button>
        </div>
    </header>;
}
