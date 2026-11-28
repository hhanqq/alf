import {canGenerate,modeCacheKey} from '../runtime-mode';
import {ModeRequirement} from '../components/ModeRequirement';
import {automaticResearchChoice,researchErrorMessage,researchHeading,researchPending,resolveNewsResearch} from '../news-research';
import { useEffect, useRef, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Select } from '@alfalab/core-components/select';
import { Spinner } from '@alfalab/core-components/spinner';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { OutsideSIcon } from '@alfalab/icons-glyph/OutsideSIcon';
import { api, type FeedItem, type NewsResearchResult, type NewsResearchChoice } from '../api';
import { NewsResearchForm, type NewsResearchDraft } from '../components/NewsResearchForm';
import { ResearchCandidateCard } from '../components/ResearchCandidateCard';
import { displaySourceName, SourceLogo } from '../components/SourceLogo';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { DocumentsLinesMIcon } from '@alfalab/icons-glyph/DocumentsLinesMIcon';
import { useSession } from '../App';
import {AssistantHistory, useConversationHistory} from '../components/AssistantHistory';
import {collectionHref} from '../collection';
import { greeting } from '../components/greeting';
import { fmtDateTime } from '../format';
import { AssistantConversation, GeneralConversation, clearNewGeneralDraft, conversationScope, dropLegacyHistory } from '../components/AssistantConversation';
import {assistantChatHref,assistantHref,newsReturnTo} from '../news-navigation';
import {useAssistantEvent} from '../components/useAssistantEvent';
import {useAssistantHeaderScroll} from '../components/useAssistantHeaderScroll';
import {useMobileLayout} from '../use-mobile-layout';
import '../assistant.css';
import '../mobile-reading.css';

/** A company/user key remounts the entire workspace before a different context is displayed. */
type AssistantRoute = {storyId?: number; returnTo?: string; generalMode: boolean; generalChatId?: number | null};
export function AssistantPage({ storyId, returnTo, generalMode, generalChatId }: AssistantRoute) {
    const { me } = useSession();
    const scope = conversationScope(me);
    useEffect(() => { dropLegacyHistory(); }, []);
    return <AssistantWorkspace key={`${scope}:${modeCacheKey(me)}`} scope={scope} role={me.role} storyId={storyId} generalMode={generalMode} generalChatId={generalChatId} returnTo={newsReturnTo(returnTo)} />;
}

function AssistantWorkspace({ scope, role, storyId: requestedStoryId, returnTo, generalMode, generalChatId }: AssistantRoute & {scope: string; role: string}) {
    const { feed, reloadFeed, notify,me,openModeSelection } = useSession();
    const live=canGenerate(me);
    const [newChatKey, setNewChatKey] = useState(0);
    const [adding, setAdding] = useState(false);
    const [choosingEvent, setChoosingEvent] = useState(false);
    const editorSession = useRef(0);
    const [research, setResearch] = useState<NewsResearchResult|null>(null);
    const [researchSelected, setResearchSelected] = useState<number|undefined>();
    const [researchItems, setResearchItems] = useState<FeedItem[]>([]);
    const [searching, setSearching] = useState(false);
    const [submittedQuery, setSubmittedQuery] = useState('');
    const [choosing, setChoosing] = useState<string|null>(null);
    const researchController=useRef<AbortController>();
    const lastResearchDraft=useRef<NewsResearchDraft>();
    const [researchError, setResearchError] = useState('');
    const [initialQuestion, setInitialQuestion] = useState<{id:string;storyId:number;question:string}|null>(null);
    const [manualEvents, setManualEvents] = useState<FeedItem[]>(() => feed.filter(item => item.is_manual));
    const [manualError, setManualError] = useState('');
    const [manualLoading, setManualLoading] = useState(true);
    const [manualRevision, setManualRevision] = useState(0);
    const localEvents = [...new Map([...researchItems, ...manualEvents, ...feed].map(item => [item.story_id, item])).values()];
    useEffect(() => {
        if (generalMode) return;
        let current = true; setManualLoading(true);
        api.manualEvents().then(items => {if(current){setManualEvents(items);setManualError('');}}).catch(error => {if(current)setManualError(error instanceof Error ? error.message : 'Не удалось загрузить добавленные события.');}).finally(() => {if(current)setManualLoading(false);});
        return () => {current=false;};
    }, [manualRevision, generalMode]);
    const [selectedId, setSelectedId] = useState<number | null | undefined>(() => requestedStoryId ?? null);
    const {compact,trackHeaderScroll}=useAssistantHeaderScroll(generalMode ? `chat:${generalChatId ?? 'new'}` : adding ? 'search' : selectedId);
    const [historyRevision, setHistoryRevision] = useState(0);
    const [historyCollapsed, setHistoryCollapsed] = useState(false);
    const eventSelect = useRef<HTMLDivElement>(null);
    const {selected,remoteItems,status:eventStatus,retry:retryEvent}=useAssistantEvent(scope,role,selectedId,localEvents,manualLoading);
    const events=[...new Map([...remoteItems,...localEvents].map(item=>[item.story_id,item])).values()];
    useEffect(() => {
        researchController.current?.abort();editorSession.current++;
        setSelectedId(requestedStoryId ?? null); setAdding(false); setChoosingEvent(false); setSearching(false); setChoosing(null);
        setInitialQuestion(current => current?.storyId === requestedStoryId ? current : null);
    }, [requestedStoryId, generalMode]);
    useEffect(() => () => { researchController.current?.abort();editorSession.current++; }, []);
    useEffect(() => {
        // Core 50 labels the focusable field, but its outer combobox omits that name.
        eventSelect.current?.querySelector('[role=combobox]')?.setAttribute('aria-label', 'Событие для разбора');
    }, [selected?.story_id, adding, choosingEvent, generalMode]);
    const history = useConversationHistory(role, historyRevision);
    const hasDialogue = generalMode || !!selected;

    async function choosePublication(result:NewsResearchResult, choice:NewsResearchChoice) {
        if(!live)return false;
        const editor=editorSession.current;setChoosing(choiceKey(choice));setResearchError('');
        try {
            const selected=await api.selectResearchNews(result.research_id,choice);
            if(editor!==editorSession.current)return false;
            setResearchItems(current=>[selected.item,...current.filter(item=>item.story_id!==selected.item.story_id)]);
            setResearch(result);setResearchSelected(selected.item.story_id);setSelectedId(selected.item.story_id);setAdding(false);setChoosingEvent(false);
            window.location.hash=assistantHref(selected.item.story_id,returnTo);
            setInitialQuestion({id:`${result.research_id}:${selected.item.story_id}:${Date.now()}`,storyId:selected.item.story_id,question:selected.question||selected.query});
            void reloadFeed().catch(()=>notify('Публикация выбрана','Подборка обновится позже. Разбор доступен в помощнике.'));
            return true;
        } catch(error) {if(editor===editorSession.current)setResearchError(error instanceof Error?error.message:'Не удалось открыть публикацию. Повторите выбор.');return false;}
        finally {if(editor===editorSession.current)setChoosing(null);}
    }
    async function findPublications(draft:NewsResearchDraft,resume?:NewsResearchResult) {
        if(!live)return;
        researchController.current?.abort();
        const controller=new AbortController();researchController.current=controller;
        const editor=editorSession.current;lastResearchDraft.current=draft;
        setSubmittedQuery(draft.query);setSearching(true);if(!resume)setResearch(null);setResearchError('');
        try {
            const initial=resume?await api.newsResearch(resume.research_id,controller.signal):await api.researchNews(draft,controller.signal);
            const result=await resolveNewsResearch(initial,id=>api.newsResearch(id,controller.signal),{
                signal:controller.signal,onUpdate:value=>{if(editor===editorSession.current)setResearch(value);},
            });
            if(controller.signal.aborted||editor!==editorSession.current)return;
            setResearch(result);setResearchSelected(undefined);
            const automatic=automaticResearchChoice(result);
            if(automatic)await choosePublication(result,automatic);
        } catch(error) {
            if(!controller.signal.aborted&&editor===editorSession.current)setResearchError(error instanceof Error?error.message:'Не удалось завершить поиск. Повторите попытку.');
        } finally {if(!controller.signal.aborted&&editor===editorSession.current)setSearching(false);}
    }
    function retryResearch(){
        if(lastResearchDraft.current)void findPublications(lastResearchDraft.current,research&&researchPending(research)?research:undefined);
    }
    function openNewsSearch() {
        if(!live){openModeSelection();return;}
        researchController.current?.abort();editorSession.current++;setAdding(true);setSearching(false);setChoosing(null);
        setResearch(null);setResearchSelected(undefined);setSubmittedQuery('');setResearchError('');setInitialQuestion(null);
    }
    function startNewChat() {
        researchController.current?.abort();editorSession.current++;
        setAdding(false); setResearch(null); setResearchSelected(undefined);
        setSubmittedQuery('');setSearching(false);setChoosing(null);setResearchError(''); setInitialQuestion(null);
        setSelectedId(null); setChoosingEvent(false); window.location.hash=assistantHref(undefined,returnTo);
        clearNewGeneralDraft(scope);
        setNewChatKey(value => value + 1);
    }
    function selectEvent(id:number) {
        researchController.current?.abort();editorSession.current++; setAdding(false); setSearching(false); setResearch(null); setInitialQuestion(null); setChoosingEvent(false); setSelectedId(id);
        window.location.hash=assistantHref(id,returnTo);
    }
    const showingResults=adding&&!!research&&researchSelected===undefined;
    const initialChoice=!selected&&!adding&&!choosingEvent&&eventStatus==='idle';
    return <section className={`assistant-page${hasDialogue || adding || showingResults ? ' assistant-page--discussing' : ''}`} aria-labelledby='assistant-title'
        data-header-compact={compact||undefined} data-reading-flow={!live || choosingEvent || !hasDialogue && !adding || undefined} onScrollCapture={trackHeaderScroll}>
        <div className='assistant-page-top'><span><span className='assistant-orbit' aria-hidden='true'><svg viewBox='0 0 24 24' focusable='false'><path d='M12 2c1.2 6.2 3.8 8.8 10 10-6.2 1.2-8.8 3.8-10 10C10.8 15.8 8.2 13.2 2 12c6.2-1.2 8.8-3.8 10-10Z' fill='currentColor'/></svg></span>Помощник по бизнес-аналитике</span></div>
        <div className='assistant-stage'>
            {generalMode && generalChatId === undefined ? <AssistantWelcome general /> :
                hasDialogue || adding || showingResults ? <h1 id='assistant-title' className='sr-only'>Помощник по бизнес-аналитике</h1> : <AssistantWelcome />}
            <div className='assistant-workspace' data-history-collapsed={historyCollapsed||undefined}>
                <AssistantHistory history={history} onRetry={history.retry} revision={historyRevision} generalChatId={generalMode ? generalChatId ?? undefined : undefined} returnTo={returnTo} onNewChat={startNewChat} selectedId={adding || showingResults ? undefined : selected?.story_id} onSelectStory={selectEvent}
                    mobileReturn={selected && <a className='reading-return' href={returnTo ?? '#/analytics'}><ChevronRightMIcon aria-hidden='true'/>{returnTo ? 'К подборке' : 'К сводке'}</a>}
                    collapsed={historyCollapsed} onToggleCollapse={()=>setHistoryCollapsed(value=>!value)}/>
                <div className='assistant-main'>
                    {generalMode ? <>
                        <nav className='assistant-chat-choices' aria-label='Разбор новостей'>
                            <Button size={32} view='secondary' href={assistantChatHref({select:'story', returnTo})}>Выбрать новость</Button>
                            <Button size={32} view='secondary' href={collectionHref()}>Выбрать подборку</Button>
                        </nav>
                        {generalChatId === null ? <div className='assistant-no-events' role='alert'>
                            <h2>Некорректная ссылка на диалог</h2>
                            <Button size={40} view='secondary' onClick={startNewChat}>Открыть новый чат</Button>
                        </div> : <GeneralConversation key={newChatKey} scope={scope} conversationId={generalChatId}
                            onAccepted={id=>{window.location.hash=assistantChatHref({chat:id, returnTo});}}
                            onChanged={()=>setHistoryRevision(value=>value+1)}/>}
                    </> : <>
                        {!adding && (!selected || choosingEvent) && <section className='assistant-selection' aria-label='Выбор событий для разбора' data-intro={initialChoice||undefined}>
                            {initialChoice&&<header><h2>Что обсудим?</h2><p>Выберите одну новость или несколько событий для общего вывода.</p></header>}
                            <div className='assistant-selection-controls'>
                            <div className='assistant-event-select' ref={eventSelect}><Select label='Событие для разбора' optionProps={{'aria-label':'Событие для разбора'}} labelView='outer' size={48} block placeholder='Выберите событие' selected={selected?String(selected.story_id):null} options={[{key:'search',content:'Найти другую новость',disabled:!live},...events.map(item=>({key:String(item.story_id),content:item.title}))]} onChange={({selected:option})=>{if(option?.key==='search'){openNewsSearch();}else if(option){selectEvent(Number(option.key));}}}/></div>
                            <div className='assistant-selection-multiple'><span>Общий разбор</span><Button className='assistant-collection-choice' size={48} view='secondary' block href={collectionHref()} leftAddons={<DocumentsLinesMIcon/>} aria-label='Выбрать несколько событий'>Выбрать несколько</Button></div>
                            </div>
                            {initialChoice&&<footer><Button className='assistant-selection-search' size={40} view='text' disabled={!live} onClick={openNewsSearch}>Найти другую новость <ChevronRightMIcon/></Button></footer>}
                            {selected && choosingEvent && <footer><Button size={32} view='text' onClick={()=>setChoosingEvent(false)}>Отмена</Button></footer>}
                            {!live&&<ModeRequirement me={me} onSwitch={openModeSelection}/>}
                        </section>}
                        {adding ? <div className='assistant-research-dialogue'>
                            <div className='assistant-scroll assistant-research-transcript' role='region' aria-label='Поиск новости'>
                                {submittedQuery ? <div className='assistant-user-question'><span>Вы</span><p>{submittedQuery}</p></div> : <div className='assistant-research-intro'><h2>Какую новость разберём?</h2><p>Опишите своими словами и задайте вопрос.</p><span>Например: «Китайские банки задерживают платежи. Это касается оплаты нашим поставщикам?»</span></div>}
                                {(searching||choosing!==null)&&<div className='assistant-response-pending' role='status'><Spinner visible preset={24}/><span>{choosing!==null?'Открываем найденную публикацию…':research?.status==='checking'?'Проверяем найденные публикации…':'Ищем публикации…'}</span></div>}
                                {!searching&&research&&<ResearchResults result={research} busyId={choosing} error={researchError} onRetry={retryResearch} onChoose={choice=>void choosePublication(research,choice)}/>}
                                {!searching&&!research&&researchError&&<div className='assistant-response-error' role='alert'><p>{researchError}</p><Button view='secondary' size={40} onClick={retryResearch}>Повторить поиск</Button></div>}
                            </div>
                            <NewsResearchForm onSubmit={findPublications} disabled={!live||searching||choosing!==null}/>
                        </div> : <>
                            {manualError&&<div className='assistant-manual-load-error' role='status'><span>Не удалось загрузить добавленные события.</span><Button size={32} view='text' onClick={()=>setManualRevision(value=>value+1)}>Повторить</Button></div>}
                            {selected ? <>
                                {selected.is_manual&&<details className='assistant-manual-context'><summary><strong>Добавлено вами</strong><span>Без внешней проверки</span></summary><p>{selected.summary}</p>{/^https?:\/\//.test(selected.url)&&<a href={selected.url} target='_blank' rel='noopener noreferrer'>Указанный источник</a>}</details>}
                                <AssistantConversation key={`${scope}:${selected.story_id}`} scope={scope} story={selected} initialRequest={initialQuestion?.storyId===selected.story_id?initialQuestion:undefined} onInitialRequestUsed={()=>setInitialQuestion(null)} context={<EventContext item={selected} onChange={()=>setChoosingEvent(true)}/>}  onChanged={()=>setHistoryRevision(value=>value+1)}/>
                            </> : eventStatus==='loading' ? <div className='assistant-no-events'><div className='assistant-response-pending' role='status'><Spinner visible preset={24}/><span>Открываем новость…</span></div></div> : eventStatus==='error' ? <div className='assistant-no-events' role='alert'><h2>Не удалось загрузить новость</h2><p>Повторите загрузку или выберите другое событие.</p><Button view='secondary' size={40} onClick={retryEvent}>Повторить</Button></div> : eventStatus==='notFound' ? <div className='assistant-no-events'><h2>Новость недоступна для выбранной компании и роли</h2><p>Выберите другое событие в подборке или найдите новость.</p><Button view='secondary' size={40} onClick={()=>{window.location.hash=returnTo??'#/news';}}>К подборке</Button> <Button view='text' size={40} onClick={openNewsSearch}>Найти другую новость</Button></div> : null}
                        </>}
                    </>}
                </div>
            </div>
        </div>
    </section>;
}


/** Refresh on return to the tab and while it stays open across a time-of-day boundary. */
function AssistantWelcome({general = false}: {general?: boolean}) {
    const [salutation, setSalutation] = useState(() => greeting());
    useEffect(() => {
        const refresh = () => setSalutation(greeting());
        const timer = window.setInterval(refresh, 60_000);
        window.addEventListener('focus', refresh);
        document.addEventListener('visibilitychange', refresh);
        return () => {window.clearInterval(timer); window.removeEventListener('focus', refresh); document.removeEventListener('visibilitychange', refresh);};
    }, []);
    return <div className='assistant-welcome'><h1 id='assistant-title'>{salutation}</h1>{!general && <p>Помогу разобраться, что новости меняют для вашего бизнеса.</p>}</div>;
}

function choiceKey(choice:NewsResearchChoice):string {
    return 'story_id' in choice?`story:${choice.story_id}`:'candidate' in choice?`web:${choice.candidate}`:`url:${choice.url}`;
}
function ResearchResults({result,busyId,error,onChoose,onRetry}:{result:NewsResearchResult;busyId:string|null;error:string;onChoose:(choice:NewsResearchChoice)=>void;onRetry:()=>void}) {
    const heading=researchHeading(result),serverError=researchErrorMessage(result);
    return <section className='assistant-research-results'>
        <header><h2>{heading.title}</h2><p>{heading.detail}</p></header>
        {!!error&&<p role='alert' className='u5-news-research-error'>{error}</p>}
        {!!serverError&&result.status!=='error'&&<p role='alert' className='u5-news-research-error'>{serverError}</p>}
        {(error||serverError||researchPending(result))&&<Button size={40} view='secondary' disabled={busyId!==null} onClick={onRetry}>{researchPending(result)?'Обновить статус':'Повторить поиск'}</Button>}
        {!researchPending(result)&&<div className='assistant-research-candidates'>
            {result.matches.slice(0,3).map(({item})=><ResearchCandidateCard key={`corpus:${item.story_id}`}
                source={item.source} sourceId={item.source_id} url={item.url} title={item.title}
                publishedAt={{value:item.published_at,label:fmtDateTime(item.published_at)}} actionLabel='Разобрать'
                busy={busyId===`story:${item.story_id}`} disabled={busyId!==null} onChoose={()=>onChoose({story_id:item.story_id})}/>) }
            {(result.web_candidates??[]).map((candidate,index)=><ResearchCandidateCard key={`web:${candidate.url}`}
                source={candidate.source} url={candidate.url} title={candidate.title} verdict={candidate.verdict}
                publishedAt={candidate.published_at&&Number.isFinite(Date.parse(candidate.published_at))
                    ?{value:candidate.published_at,label:fmtDateTime(candidate.published_at)}:undefined}
                reason={candidate.reason} excerpt={candidate.snippet} partial={candidate.content_scope!=='full'}
                busy={busyId===`web:${index}`} disabled={busyId!==null} onChoose={()=>onChoose({candidate:index})}/>) }
        </div>}
    </section>;
}
function EventContext({item,onChange}:{item:FeedItem;onChange:()=>void}) {
    const {savedIds,toggleSaved}=useSession();
    const mobile=useMobileLayout();
    const saved=savedIds.includes(item.story_id);
    const action = {
        className: 'mk-button mk-button--secondary',
        labelClassName: 'mk-button-label',
        size: 48,
        view: 'secondary',
    } as const;
    return <header className='event-context'>
        <div className='event-context-meta'><SourceLogo source={item.source} sourceId={item.source_id} url={item.url} size={28}/><span>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})} · {fmtDateTime(item.published_at)}</span></div>
        <h2>{item.title}</h2>
        {mobile ? <div className='event-context-actions mk-actions'>
            <Button {...action} onClick={onChange} aria-label='Сменить событие'>Сменить</Button>
            {/^https?:\/\//.test(item.url) && <Button {...action} href={item.url} target='_blank' rel='noopener noreferrer'
                aria-label='Открыть первоисточник' rightAddons={<OutsideSIcon aria-hidden='true' />}>
                Оригинал
            </Button>}
            <Button {...action} aria-pressed={saved}
                leftAddons={<BookOpenCheckMIcon aria-hidden='true' />} onClick={()=>toggleSaved(item.story_id)}>
                {saved ? 'Сохранено' : 'Сохранить'}
            </Button>
        </div> : <div className='event-context-actions'>
            <Button size={32} view='text' onClick={onChange}>Сменить событие</Button>
            {/^https?:\/\//.test(item.url)&&<a href={item.url} target='_blank' rel='noopener noreferrer'>Первоисточник ↗</a>}
            <button type='button' className='event-save' aria-pressed={saved} onClick={()=>toggleSaved(item.story_id)}><BookOpenCheckMIcon/>{saved?'Сохранено':'Сохранить'}</button>
        </div>}
    </header>;
}
