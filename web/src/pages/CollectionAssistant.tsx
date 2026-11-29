import {canGenerate,modeCacheKey} from '../runtime-mode';
import {ModeRequirement} from '../components/ModeRequirement';
import {AssistantQuestionForm} from '../components/AssistantQuestionForm';
import {useAssistantHeaderScroll} from '../components/useAssistantHeaderScroll';
import {useEffect,useLayoutEffect,useRef,useState,type FormEvent} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Spinner} from '@alfalab/core-components/spinner';
import {ChevronRightMIcon} from '@alfalab/icons-glyph/ChevronRightMIcon';
import {api,type CollectionView} from '../api';
import {useSession} from '../App';
import {COLLECTION_INITIAL_QUESTION,collectionCount,collectionHref,collectionPeriod,newRequestId} from '../collection';
import {assistantChatHref,assistantHref} from '../news-navigation';
import {clearNewGeneralDraft,conversationScope} from '../components/AssistantConversation';
import {AssistantHistory,useConversationHistory} from '../components/AssistantHistory';
import {CollectionSelection} from '../components/CollectionSelection';
import {CollectionAnswer} from '../components/CollectionAnswer';
import {CollectionNewsPills} from '../components/CollectionNewsPills';
import '../collection.css';

const errorText=(error:unknown)=>error instanceof Error?error.message:'Не удалось загрузить подборку. Повторите попытку.';
export function CollectionAssistantPage({collectionId,start=false}:{collectionId?:number;start?:boolean}) {
    const {compact,trackHeaderScroll}=useAssistantHeaderScroll(collectionId);
    const {me,feed,openModeSelection}=useSession();
    const live=canGenerate(me),modeKey=modeCacheKey(me);
    const [view,setView]=useState<CollectionView|null>(null),[loading,setLoading]=useState(Boolean(collectionId)),[error,setError]=useState('');
    const [revision,setRevision]=useState(0),[creating,setCreating]=useState(false),[posting,setPosting]=useState(false);
    const [selected,setSelected]=useState<number[]>([]),[question,setQuestion]=useState(''),[sources,setSources]=useState<Record<number,string|null>>({});
    const [historyRevision,setHistoryRevision]=useState(0),[away,setAway]=useState(false);
    const [historyCollapsed,setHistoryCollapsed]=useState(false);
    const area=useRef<HTMLDivElement>(null),input=useRef<HTMLTextAreaElement>(null),follow=useRef(true),autoStarted=useRef(false),mounted=useRef(true),sending=useRef(false);
    const createAttempt=useRef<{signature:string;id:string}|null>(null),questionAttempt=useRef<{text:string;id:string}|null>(null);
    useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;};},[]);
    const pending=view?.turns?.some(turn=>turn.status==='pending')??false,busy=pending||posting;
    useEffect(()=>{
        if(!collectionId){setView(null);setLoading(false);return;}
        const controller=new AbortController();let timer:number|undefined;
        const load=async()=>{
            try{
                const next=await api.collection(collectionId,controller.signal);
                if(controller.signal.aborted)return;
                setView(next);setError('');setLoading(false);
                if(live&&next.turns?.some(turn=>turn.status==='pending'))timer=window.setTimeout(load,1500);
                else setHistoryRevision(value=>value+1);
            }catch(reason){if(!controller.signal.aborted){setError(errorText(reason));setLoading(false);}}
        };
        void load();return()=>{controller.abort();window.clearTimeout(timer);};
    },[collectionId,revision,modeKey]);
    useEffect(()=>{
        const refresh=()=>{if(collectionId)setRevision(value=>value+1);};
        window.addEventListener('focus',refresh);return()=>window.removeEventListener('focus',refresh);
    },[collectionId]);
    useEffect(()=>{
        const surface=area.current?.closest<HTMLElement>('.assistant-page');
        const resize=()=>surface?.style.setProperty('--chat-viewport-height',`${window.visualViewport?.height??innerHeight}px`);
        resize();window.visualViewport?.addEventListener('resize',resize);return()=>window.visualViewport?.removeEventListener('resize',resize);
    },[loading,view?.id]);
    useLayoutEffect(()=>{if(follow.current&&area.current)area.current.scrollTop=area.current.scrollHeight;},[view?.turns,posting]);
    async function ask(text:string,initial=false,retry=false){
        const value=text.trim();if(!live||!view||!value||sending.current||pending)return;
        sending.current=true;setPosting(true);setError('');follow.current=true;setAway(false);
        const attempt=initial?{text:value,id:`collection-${view.id}-initial`}:!retry&&questionAttempt.current?.text===value?questionAttempt.current:{text:value,id:newRequestId()};
        questionAttempt.current=attempt;
        try{
            await api.askCollection(view.id,value,attempt.id);
            if(!mounted.current)return;
            setQuestion('');questionAttempt.current=null;setRevision(value=>value+1);
        }catch(reason){if(mounted.current){setError(errorText(reason));setRevision(value=>value+1);}}
        finally{if(mounted.current){setPosting(false);sending.current=false;}}
    }
    useEffect(()=>{if(live&&start&&view&&!view.turns?.length&&!autoStarted.current){autoStarted.current=true;void ask(COLLECTION_INITIAL_QUESTION,true);}},[view?.id,start,live]);
    async function create(){
        if(!selected.length||creating)return;setCreating(true);setError('');
        const signature=[...selected].sort((a,b)=>a-b).join(',');
        if(createAttempt.current?.signature!==signature)createAttempt.current={signature,id:newRequestId()};
        try{const next=await api.createCollection(selected,`Общий разбор · ${collectionCount(selected.length)}`,createAttempt.current!.id);if(mounted.current)window.location.hash=`${collectionHref(next.id)}${live?'&start=1':''}`;}
        catch(reason){if(mounted.current)setError(errorText(reason));}
        finally{if(mounted.current)setCreating(false);}
    }
    const history=useConversationHistory(me.role,historyRevision);
    const latest=view?.turns?.at(-1),suggestions=latest?.status==='done'?latest.response?.suggested_questions?.slice(0,3)??[]:[];
    const submit=(event:FormEvent)=>{event.preventDefault();void ask(question);};
    function fillQuestion(text: string) {
        setQuestion(text);
        input.current?.focus();
    }
    const ready=view?.turns?.some(turn=>turn.status==='done'&&turn.response);
    const selectSource=(turnId:number,ref:string|null)=>{follow.current=false;setSources(previous=>({...previous,[turnId]:ref}));if(ref)requestAnimationFrame(()=>document.getElementById(`collection-${collectionId}-turn-${turnId}-sources`)?.scrollIntoView({block:'nearest'}));};
    return <section className='assistant-page assistant-page--discussing collection-workspace' aria-labelledby='collection-title'
        data-header-compact={compact||undefined} data-reading-flow={!live || !collectionId || undefined} onScrollCapture={trackHeaderScroll}>
        <div className='assistant-page-top'><span><span className='assistant-orbit' aria-hidden='true'><svg viewBox='0 0 24 24' focusable='false'><path d='M12 2c1.2 6.2 3.8 8.8 10 10-6.2 1.2-8.8 3.8-10 10C10.8 15.8 8.2 13.2 2 12c6.2-1.2 8.8-3.8 10-10Z' fill='currentColor'/></svg></span>Помощник по бизнес-аналитике</span><a href='#/report'>К отчёту <ChevronRightMIcon/></a></div>
        <div className='assistant-stage'><h1 id='collection-title' className='sr-only'>Общий разбор подборки</h1><div className='assistant-workspace' data-history-collapsed={historyCollapsed||undefined}>
            <AssistantHistory history={history} onRetry={history.retry} collectionId={collectionId} revision={historyRevision} onNewChat={()=>{clearNewGeneralDraft(conversationScope(me));window.location.hash=assistantChatHref();}} onSelectStory={id=>{window.location.hash=assistantHref(id);}}
                mobileReturn={<a className='reading-return' href='#/report'><ChevronRightMIcon aria-hidden='true'/>К отчёту</a>}
                collapsed={historyCollapsed} onToggleCollapse={()=>setHistoryCollapsed(value=>!value)}/>
            <div className='assistant-main'>
                {!live&&<ModeRequirement me={me} onSwitch={openModeSelection}/>}
                {!collectionId?<div className='collection-create'><CollectionSelection items={feed} value={selected} onChange={setSelected} disabled={creating}/><div className='collection-create-actions'><p>Получите общий вывод по выбранным публикациям и готовым разборам.</p>{error&&<p className='collection-error' role='alert'>{error}</p>}<Button view='primary' size={48} loading={creating} disabled={!selected.length||creating} onClick={()=>void create()}>{live?'Обсудить подборку':'Открыть подборку'}</Button><Button view='text' size={40} href={assistantChatHref({select:'story'})}>К одной новости</Button></div></div>:loading?<div className='assistant-no-events' role='status'><Spinner visible preset={24}/><p>Открываем подборку…</p></div>:!view?<div className='assistant-no-events' role='alert'><h2>Не удалось открыть подборку</h2><p>{error}</p><Button view='secondary' size={40} onClick={()=>setRevision(value=>value+1)}>Повторить</Button> <Button view='text' size={40} href={collectionHref()}>Выбрать события</Button></div>:<>
                    <details className='collection-context'><summary><span><strong>{view.title}</strong><small>{collectionPeriod(view)}</small></span><span>{collectionCount(view.items.length)}</span><ChevronRightMIcon/></summary><div><ol>{view.items.map(item=><li key={item.story_id}>{item.title}</li>)}</ol><p>Состав зафиксирован. Для другого набора событий начните новый разбор.</p><Button view='secondary' size={32} href={collectionHref()}>Выбрать другие события</Button></div></details>
                    <div className='assistant-dialogue'>
                        <div className='assistant-scroll collection-transcript' ref={area} role='region' aria-label='Общий разбор и переписка' tabIndex={0} onScroll={event=>{const el=event.currentTarget;follow.current=el.scrollHeight-el.scrollTop-el.clientHeight<64;setAway(!follow.current);}}>
                            {error&&<div className='assistant-response-error' role='alert'><p>{error}</p><Button view='secondary' size={32} onClick={()=>setRevision(value=>value+1)}>Обновить статус</Button></div>}
                            {!view.turns?.length&&!posting&&<div className='collection-intro'><h2>Разберём события вместе</h2><p>Сопоставим факты, выделим общее влияние на компанию и вопросы, которые стоит проверить.</p><Button view='primary' size={40} disabled={!live} onClick={()=>void ask(COLLECTION_INITIAL_QUESTION,true)}>Сделать общий вывод</Button></div>}
                            {(view.turns??[]).map((turn,index)=><article className='assistant-turn' key={turn.id}><div className='assistant-user-question'><span>Вы</span><p>{turn.question===COLLECTION_INITIAL_QUESTION?'Сделайте общий вывод по этим новостям':turn.question}</p>{index===0&&<CollectionNewsPills items={view.items}/>}</div><div className='assistant-answer'>{turn.status==='pending'&&!live?<p role='status'>Ответ ещё не был готов при входе в сохранённые материалы.</p>:turn.status==='pending'?<div className='assistant-response-pending' role='status'><Spinner visible preset={24}/><span>{index===0?'Готовим общий разбор…':'Готовим ответ по подборке…'}</span></div>:turn.status==='error'?<div className='assistant-response-error' role='alert'><p>{turn.error||'Не удалось подготовить ответ. Вопрос сохранён.'}</p><Button view='secondary' size={40} disabled={!live||busy} onClick={()=>void ask(turn.question,false,true)}>Повторить вопрос</Button></div>:<CollectionAnswer turn={turn} structured={turn.id===view.turns.find(item=>item.status==='done')?.id} panelId={`collection-${view.id}-turn-${turn.id}-sources`} activeSource={sources[turn.id]??null} onSource={ref=>selectSource(turn.id,ref)}/>}</div></article>)}
                            {posting&&!pending&&<div className='assistant-response-pending' role='status'><Spinner visible preset={24}/><span>Сохраняем вопрос…</span></div>}
                            {!!suggestions.length&&<div className='assistant-followups' aria-label='Продолжить общий разбор'>{suggestions.map(text=><button type='button' key={text} disabled={!live} onClick={()=>fillQuestion(text)}>{text}<ChevronRightMIcon/></button>)}</div>}
                            {ready&&<div className='collection-export'><Button view='secondary' size={40} href={`#/report?collection=${view.id}`}>Включить общий вывод в отчёт</Button></div>}
                        </div>
                        {away&&<button className='collection-latest' onClick={()=>{follow.current=true;area.current?.scrollTo({top:area.current.scrollHeight,behavior:'smooth'});setAway(false);}}>К последнему ответу ↓</button>}
                        <AssistantQuestionForm inputRef={input} value={question} onChange={setQuestion} onSubmit={submit}
                            disabled={!live} busy={busy} label='Вопрос по подборке' placeholder='Что хотите узнать по этим новостям?'
                            sendLabel='Отправить вопрос по подборке'/>
                    </div>
                </>}
            </div>
        </div></div>
    </section>;
}
