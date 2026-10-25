import { useEffect, useRef, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Select } from '@alfalab/core-components/select';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { useSession } from '../App';
import { greeting } from '../components/greeting';
import { fmtDateTime } from '../format';
import { AssistantConversation, conversationScope, readConversation } from '../components/AssistantConversation';
import '../assistant.css';

/** A company/user key remounts the entire workspace before a different context is displayed. */
export function AssistantPage({ storyId }: { storyId?: number }) {
    const { me } = useSession();
    const scope = conversationScope(me);
    return <AssistantWorkspace key={`${scope}:${storyId ?? 'auto'}`} scope={scope} requestedStoryId={storyId} />;
}

function AssistantWorkspace({ scope, requestedStoryId }: { scope: string; requestedStoryId?: number }) {
    const { feed } = useSession();
    const [selectedId, setSelectedId] = useState(() => requestedStoryId ?? feed[0]?.story_id);
    const [historyRevision, setHistoryRevision] = useState(0);
    const [startedStories, setStartedStories] = useState<Set<number>>(() => new Set());
    const eventSelect = useRef<HTMLDivElement>(null);
    const selected = selectedId === undefined ? feed[0] : feed.find(item => item.story_id === selectedId);
    useEffect(() => { if (requestedStoryId !== undefined) setSelectedId(requestedStoryId); }, [requestedStoryId]);
    useEffect(() => {
        // Core 50 labels the focusable field, but its outer combobox omits that name.
        eventSelect.current?.querySelector('[role=combobox]')?.setAttribute('aria-label', 'Событие для разбора');
    }, [selected?.story_id]);
    // Only conversations whose events belong to the current company feed can be opened here.
    const history = feed.map(item => readConversation(scope, item.story_id)).filter((item): item is NonNullable<typeof item> => item !== null && item.turns.length > 0).sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
    void historyRevision;
    const hasDialogue = !!selected && (startedStories.has(selected.story_id) || history.some(item => item.storyId === selected.story_id));

    return <section className={`assistant-page${hasDialogue ? ' assistant-page--discussing' : ''}`} aria-labelledby='assistant-title'>
        <div className='assistant-page-top'><span><span className='assistant-orbit' aria-hidden='true'><svg viewBox='0 0 24 24' focusable='false'><path d='M12 2c1.2 6.2 3.8 8.8 10 10-6.2 1.2-8.8 3.8-10 10C10.8 15.8 8.2 13.2 2 12c6.2-1.2 8.8-3.8 10-10Z' fill='currentColor'/></svg></span>Помощник по бизнес-аналитике</span><a href='#/news'>К событиям <ChevronRightMIcon /></a></div>
        <div className='assistant-stage'>
            {hasDialogue ? <h1 id='assistant-title' className='sr-only'>Помощник по бизнес-аналитике</h1> : <AssistantWelcome />}
            {!selected ? <div className='assistant-no-events'><h2>{selectedId === undefined ? 'Сначала нужно событие' : 'Событие недоступно'}</h2><p>{selectedId === undefined ? 'В подборке пока нет событий. Вернитесь сюда, когда появятся новости для вашей компании.' : 'Этого события нет в подборке компании. Выберите другое в ленте.'}</p><Button view='secondary' size={40} href='#/news'>Открыть ленту</Button></div> : <>
                <div className='assistant-workspace'><AssistantHistory history={history} selectedId={selected.story_id} onSelectStory={setSelectedId} /><div className='assistant-main'><div className='assistant-scope'><div className='assistant-event-select' ref={eventSelect}><Select label='Событие для разбора' optionProps={{ 'aria-label': 'Событие для разбора' }} labelView='outer' size={48} block selected={String(selected.story_id)} options={feed.map(item => ({ key: String(item.story_id), content: item.title }))} onChange={({ selected: option }) => { if (option) setSelectedId(Number(option.key)); }} /></div></div>
                <AssistantConversation key={`${scope}:${selected.story_id}`} scope={scope} story={selected} onStarted={() => setStartedStories(current => new Set(current).add(selected.story_id))} onSaved={() => setHistoryRevision(value => value + 1)} />
                </div></div>
            </>}
        </div>
    </section>;
}


function AssistantHistory({history, selectedId, onSelectStory}: {history: NonNullable<ReturnType<typeof readConversation>>[]; selectedId: number; onSelectStory: (id: number) => void}) {
    const [expanded, setExpanded] = useState(false);
    return <aside className='assistant-history-rail' aria-label='История диалогов'>
        <button type='button' className='assistant-history-toggle' aria-expanded={expanded} aria-controls='assistant-history-list' onClick={() => setExpanded(value => !value)}>История диалогов <ChevronRightMIcon /></button>
        <section id='assistant-history-list' className={`assistant-history${expanded ? ' is-expanded' : ''}`}>
            <div className='assistant-history-title'><h2>История</h2></div>
            {history.length ? history.map(item => <button type='button' key={item.storyId} onClick={() => {onSelectStory(item.storyId); setExpanded(false);}} aria-current={item.storyId === selectedId ? 'true' : undefined}>
                <span><strong>{item.turns.at(-1)?.question}</strong><small>{item.title}</small><time>{fmtDateTime(item.updatedAt)}</time></span><ChevronRightMIcon />
            </button>) : <div className='assistant-history-empty'><p>Здесь будут ваши диалоги</p><span>История сохраняется в этой вкладке.</span></div>}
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
