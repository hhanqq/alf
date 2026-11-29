import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { Button } from '@alfalab/core-components/button';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Spinner } from '@alfalab/core-components/spinner';
import { LayoutSidebarExpandLine24Icon } from '@alfalab/icons-glyph-26/LayoutSidebarExpandLine24Icon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { PlusMIcon } from '@alfalab/icons-glyph/PlusMIcon';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { api, type CollectionSummary, type ConversationSummary } from '../api';
import { collectionCount, collectionHref } from '../collection';
import { assistantChatHref } from '../news-navigation';
import { fmtDateTime } from '../format';
import { useSession } from '../App';
import { useMobileLayout } from '../use-mobile-layout';

type HistoryState = { status: 'loading' | 'ready' | 'error'; items: ConversationSummary[]; error?: string };

/** A story opens its newest dialog, so older dialogs about the same story are not listed separately. */
function newestPerStory(items: ConversationSummary[]) {
    const seen = new Set<number>();
    return items.filter(item => {
        if (item.general) return item.messages > 0;
        if (item.story_id === null || seen.has(item.story_id)) return false;
        seen.add(item.story_id);
        return true;
    });
}

/** Saved dialogs of the active role; the list does not depend on the current feed. */
export function useConversationHistory(role: string, revision: number) {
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

export function AssistantHistory({ history, selectedId, onSelectStory, onNewChat, onRetry, collectionId, generalChatId, returnTo, revision = 0, collapsed, onToggleCollapse, mobileReturn, openFromRoute = false }: { history: HistoryState; selectedId?: number; onSelectStory: (id: number) => void; onNewChat: () => void; onRetry: () => void; collectionId?: number; generalChatId?: number; returnTo?: string; revision?: number; collapsed: boolean; onToggleCollapse: () => void; mobileReturn?: ReactNode; openFromRoute?: boolean }) {
    const { me } = useSession();
    const mobile = useMobileLayout();
    const scope = `${me.id}:${me.company_id}:${me.role}`;
    const [expanded, setExpanded] = useState(false), [retry, setRetry] = useState(0);
    const [collections, setCollections] = useState<{ scope: string; status: 'loading' | 'ready' | 'error'; items: CollectionSummary[] }>({ scope, status: 'loading', items: [] });
    const listId = useId();
    const drawer = useRef<HTMLDialogElement>(null);
    const drawerOpen = mobile && (expanded || openFromRoute);
    useEffect(() => {
        if (!drawerOpen || !drawer.current) return;
        const dialog = drawer.current;
        dialog.showModal();
        return () => dialog.close();
    }, [drawerOpen]);
    useEffect(() => {
        const controller = new AbortController();
        setCollections(current => current.scope === scope ? { ...current, status: 'loading' } : { scope, status: 'loading', items: [] });
        api.collections(controller.signal)
            .then(items => { if (!controller.signal.aborted) setCollections({ scope, status: 'ready', items: items ?? [] }); })
            .catch(() => { if (!controller.signal.aborted) setCollections(current => ({ scope, status: 'error', items: current.scope === scope ? current.items : [] })); });
        return () => controller.abort();
    }, [scope, collectionId, revision, retry]);
    const items = collections.scope === scope ? collections.items : [];
    const entries = [
        ...history.items.map(item => item.general ? {
            key: `chat:${item.id}`, title: item.title, detail: item.pending ? 'Готовим ответ…' : item.last_message,
            updatedAt: item.updated_at, current: item.id === generalChatId,
            open: () => { window.location.hash = assistantChatHref({chat: item.id, returnTo}); },
        } : ({ key: `story:${item.story_id}`, title: item.story_title || item.title, detail: item.pending ? 'Готовим ответ…' : item.last_message, updatedAt: item.updated_at, current: item.story_id === selectedId, open: () => onSelectStory(item.story_id!) })),
        ...items.map(item => ({ key: `collection:${item.id}`, title: item.title, detail: `Подборка · ${collectionCount(item.story_ids.length)}`, updatedAt: item.updated_at, current: item.id === collectionId, open: () => { window.location.hash = collectionHref(item.id); } })),
    ].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
    const desktopToggleLabel=collapsed?'Развернуть историю':'Свернуть историю';
    const closeDrawer = () => {
        setExpanded(false);
        if (openFromRoute) window.location.replace(assistantChatHref({returnTo}));
    };
    const content = <>
        <div className='assistant-history-create'><Button block size={40} view='secondary' leftAddons={<PlusMIcon />} onClick={() => { onNewChat(); setExpanded(false); }}>Новый чат</Button></div>
        {entries.map(item => <button key={item.key} type='button' aria-current={item.current ? 'true' : undefined} onClick={() => { item.open(); setExpanded(false); }}><span><strong>{item.title}</strong><small>{item.detail}</small><time dateTime={item.updatedAt}>{fmtDateTime(item.updatedAt)}</time></span><ChevronRightMIcon /></button>)}
        {(history.status === 'loading' || collections.status === 'loading') && <div className='assistant-history-empty' role='status'><Spinner visible preset={24} /><span>Загружаем историю…</span></div>}
        {history.status === 'error' && <div className='assistant-history-empty' role='alert'><p>Не удалось загрузить историю</p><span>{history.error}</span><Button size={32} view='text' onClick={onRetry}>Повторить</Button></div>}
        {collections.status === 'error' && <div className='assistant-history-empty' role='alert'><p>Не удалось загрузить подборки</p><Button size={32} view='text' onClick={() => setRetry(value => value + 1)}>Повторить</Button></div>}
        {!entries.length && history.status === 'ready' && collections.status === 'ready' && <div className='assistant-history-empty'><p>Здесь появятся ваши диалоги</p></div>}
    </>;
    if (mobile) return <aside className='assistant-history-rail' aria-label='История диалогов'>
        <div className='reading-history-nav'>{mobileReturn}<button type='button' className='assistant-history-toggle' aria-haspopup='dialog' aria-expanded={drawerOpen} aria-controls={`${listId}-drawer`} onClick={() => setExpanded(true)}>История диалогов <ChevronRightMIcon aria-hidden='true'/></button></div>
        {drawerOpen && <dialog id={`${listId}-drawer`} className='assistant-history-drawer' ref={drawer} aria-labelledby={`${listId}-title`}
            onCancel={event => { event.preventDefault(); closeDrawer(); }} onClick={event => { if (event.target === drawer.current) closeDrawer(); }}>
            <div className='assistant-history-drawer-content'>
                <header><h2 id={`${listId}-title`}>История диалогов</h2><IconButton autoFocus type='button' view='secondary' size={48} icon={CrossMIcon} aria-label='Закрыть историю' onClick={closeDrawer}/></header>
                <section className='assistant-history'>{content}</section>
            </div>
        </dialog>}
    </aside>;
    return <aside className='assistant-history-rail' aria-label='История диалогов'>
        <div className='reading-history-nav'>{mobileReturn}<button type='button' className='assistant-history-toggle' aria-expanded={expanded} aria-controls={listId} onClick={() => setExpanded(value => !value)}>История диалогов <ChevronRightMIcon /></button></div>
        <div className='assistant-history-desktop-title'>
            <h2>История</h2>
            <IconButton type='button' view='secondary' size={32} icon={LayoutSidebarExpandLine24Icon}
                aria-label={desktopToggleLabel} title={desktopToggleLabel} aria-expanded={!collapsed} aria-controls={listId}
                onClick={onToggleCollapse}/>
        </div>
        <section id={listId} className={`assistant-history${expanded ? ' is-expanded' : ''}`}>
            <div className='assistant-history-title'><h2>История</h2></div>
            {content}
        </section>
    </aside>;
}
