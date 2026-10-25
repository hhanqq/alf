import { createContext, ReactNode, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Notification } from '@alfalab/core-components/notification';
import { Spinner } from '@alfalab/core-components/spinner';
import { Button } from '@alfalab/core-components/button';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { NavigationChatMIcon } from '@alfalab/icons-glyph/NavigationChatMIcon';
import { OfficeMIcon } from '@alfalab/icons-glyph/OfficeMIcon';
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import { BurgerMIcon } from '@alfalab/icons-glyph/BurgerMIcon';
import { CalendarLineMIcon } from '@alfalab/icons-glyph/CalendarLineMIcon';
import { LogOutMIcon } from '@alfalab/icons-glyph/LogOutMIcon';
import { DocumentCheckmarkMIcon } from '@alfalab/icons-glyph/DocumentCheckmarkMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { api, FeedItem, Profile, SESSION_EXPIRED_EVENT, UnauthorizedError, User } from './api';
import { Login } from './pages/Login';
import { Home } from './pages/Home';
import { News } from './pages/News';
import { CompanyProfile } from './pages/CompanyProfile';
import { Metrics } from './pages/Metrics';
import { AssistantPage } from './pages/Assistant';
import { ReportPage } from './pages/Report';
import { CalendarPage, CalendarNotificationBell } from './pages/Calendar';
import { CountBadge } from './components/CountBadge';
import { Welcome } from './components/Welcome';

export interface Session {
    me: User; profile: Profile; feed: FeedItem[];
    reloadFeed: () => Promise<void>;
    notify: (title: string, text?: string) => void;
    savedIds: number[]; toggleSaved: (id: number) => void;
}
const SessionContext = createContext<Session | null>(null);
export function useSession(): Session {
    const session = useContext(SessionContext);
    if (!session) throw new Error('session is not loaded');
    return session;
}
function useRoute(): [string, string | undefined, string] {
    const parse = (): [string, string | undefined, string] => {
        const [path, query = ''] = window.location.hash.slice(1).split('?');
        const [, page = '', arg] = path.split('/');
        // Old news deep links resolve to the same event workspace.
        return [page === 'news' && arg ? 'assistant' : page, arg, query];
    };
    const [route, setRoute] = useState(parse);
    useEffect(() => { const on = () => { setRoute(parse()); window.scrollTo(0, 0); }; window.addEventListener('hashchange', on); return () => window.removeEventListener('hashchange', on); }, []);
    return route;
}
export function Brand() {
    return <a className='brand' href='#/' aria-label='Альфа-Бизнес, главная'><span className='brand-mark'><AlfaBankLogoMIcon width={25} height={25} color='#fff'/></span><strong>Альфа-Бизнес</strong></a>;
}
const savedKey = (user: User) => `alfa-ui5:saved:${user.id}:${user.company_id}`;
function readSaved(user: User): number[] {
    try { const value = JSON.parse(localStorage.getItem(savedKey(user)) ?? '[]'); return Array.isArray(value) ? value.filter(item => Number.isSafeInteger(item)) : []; } catch { return []; }
}
export function App() {
    const [state, setState] = useState<'loading'|'login'|'ready'>('loading');
    const [me, setMe] = useState<User|null>(null);
    const [profile, setProfile] = useState<Profile|null>(null);
    const [feed, setFeed] = useState<FeedItem[]>([]);
    const [savedIds, setSavedIds] = useState<number[]>([]);
    const [error, setError] = useState<string|null>(null);
    const [note, setNote] = useState<{title:string;text?:string}|null>(null);
    const [menu, setMenu] = useState(false);
    const [welcome,setWelcome]=useState(false);
    const [sessionNotice,setSessionNotice]=useState('');
    const returnAfterLogin=useRef<string|null>(null);
    useEffect(() => {
        const expire = () => {
            if (state !== 'ready') return;
            returnAfterLogin.current = window.location.hash;
            setMe(null); setProfile(null); setFeed([]); setSavedIds([]); setNote(null);
            setWelcome(false); setError(null); setMenu(false);
            setSessionNotice('Сессия завершилась. Войдите снова, чтобы продолжить.');
            setState('login');
        };
        window.addEventListener(SESSION_EXPIRED_EVENT, expire);
        return () => window.removeEventListener(SESSION_EXPIRED_EVENT, expire);
    }, [state]);
    const [page, arg, query] = useRoute();
    const load = useCallback(async () => {
        setError(null);
        try {
            const user = await api.me();
            const [p, f] = await Promise.all([api.profile(), api.feed(100)]);
            setMe(user); setProfile(p); setFeed(f); setSavedIds(readSaved(user)); setState('ready');
        } catch (e) { if (e instanceof UnauthorizedError) setState('login'); else setError((e as Error).message); }
    }, []);
    useEffect(() => { void load(); }, [load]);
    useEffect(() => { setMenu(false); }, [page, arg]);
    const reloadFeed = useCallback(async () => setFeed(await api.feed(100)), []);
    const notify = useCallback((title:string,text?:string) => setNote({title,text}), []);
    const logout = async () => { await api.logout().catch(() => undefined); setMe(null); setProfile(null); setFeed([]); setSavedIds([]); setNote(null); setState('login'); };
    const toggleSaved = (id:number) => {
        if (!me || !feed.some(item => item.story_id === id)) return;
        setSavedIds(previous => {
            const next = previous.includes(id) ? previous.filter(value => value !== id) : [...previous,id];
            try { localStorage.setItem(savedKey(me),JSON.stringify(next)); } catch { notify('Не удалось сохранить на устройстве','Выбор доступен до закрытия страницы.'); }
            return next;
        });
    };
    if (error) return <div className='u5-start-state'><Brand/><h1>Не удалось загрузить кабинет</h1><p>{error}</p><Button view='primary' size={40} onClick={load}>Повторить</Button></div>;
    if (state === 'loading') return <div className='u5-start-state'><Brand/><Spinner preset={48} visible/><p>Загружаем компанию и подборку событий…</p></div>;
    if (state === 'login' || !me || !profile) return <Login notice={sessionNotice} onLogin={async (login,password) => { await api.login(login,password); const destination=returnAfterLogin.current; returnAfterLogin.current=null; setSessionNotice(''); setWelcome(!destination); window.location.hash=destination||'#/'; setState('loading'); await load(); }}/>;
    if (welcome) return <Welcome name={me.display_name===me.role_title?'':me.display_name} onDone={()=>{setWelcome(false);window.setTimeout(()=>document.querySelector<HTMLElement>('.page h1')?.focus(),0);}}/>;
    const fresh = feed.filter(item => !item.insight_id).length;
    const isAssistant = page === 'assistant';
    return <SessionContext.Provider value={{me,profile,feed,reloadFeed,notify,savedIds,toggleSaved}}>
        <div className={`shell ab5-theme ${isAssistant?'shell--assistant':''} ${menu?'shell--menu-open':''}`}>
            <header className='topbar'>
                <Brand/>
                <span className='u5-role-pill'>{me.role_title}</span>
                <div className='u5-header-tools'>
                    <CalendarNotificationBell fresh={fresh}/>
                    <a className='company-switch' href='#/profile'><span className='company-logo' aria-hidden='true'>{me.company.replace(/[«»"\s]/g,'').slice(0,1)}</span><span className='company-switch-text'><strong>{me.company}</strong><small>{me.display_name}</small></span></a>
                    <IconButton icon={LogOutMIcon} size={40} onClick={logout} aria-label='Сменить пользователя'/>
                    <button className='u5-mobile-menu' aria-label='Открыть меню' aria-expanded={menu} onClick={()=>setMenu(!menu)}><BurgerMIcon/></button>
                </div>
            </header>
            <aside className='sidebar' aria-label='Разделы интернет-банка'>
                <nav className='menu'>
                    <MenuItem href='#/' current={page===''} icon={<NavigationHomeMIcon/>}>Главная</MenuItem>
                    <MenuItem href='#/news' current={page==='news'} icon={<NavigationNewsMIcon/>}>События для бизнеса</MenuItem>
                    <MenuItem href='#/calendar' current={page==='calendar'} icon={<CalendarLineMIcon/>}>Календарь</MenuItem>
                    <MenuItem href='#/saved' current={page==='saved'} icon={<BookOpenCheckMIcon/>} count={savedIds.length}>Сохранённое</MenuItem>
                    <hr className='menu-divider'/>
                    <MenuItem href='#/report' current={page==='report'} icon={<DocumentCheckmarkMIcon/>}>Отчёт за период</MenuItem>
                    <MenuItem href='#/profile' current={page==='profile'} icon={<OfficeMIcon/>}>Профиль компании</MenuItem>
                    <MenuItem href='#/metrics' current={page==='metrics'} icon={<ChartLineAscMIcon/>}>Качество сервиса</MenuItem>
                </nav>
                <a className='u5-sidebar-assistant' href='#/assistant' aria-current={isAssistant?'page':undefined}><span className='u5-orb' aria-hidden='true'/><strong>Помощник</strong><span>Задать вопрос о бизнесе</span><NavigationChatMIcon aria-hidden='true'/></a>
            </aside>
            <div className='main'><main className='page' key={`${me.id}:${me.company_id}`}>
                {page==='news' && <News key={`news:${query}`} initialFilter={new URLSearchParams(query).get('filter')??'all'} initialTopic={new URLSearchParams(query).get('topic')??'all'} briefingQuery={query}/>}
                {page==='saved' && <News key='saved' savedOnly/>}
                {page==='assistant' && <AssistantPage storyId={arg?Number(arg):undefined} returnTo={new URLSearchParams(query).get('returnTo')??undefined}/>}
                {page==='report' && <ReportPage/>}
                {page==='calendar' && <CalendarPage eventId={arg} initialFilter={new URLSearchParams(query).get('filter')??'company'}/>}
                {page==='profile' && <CompanyProfile/>}
                {page==='metrics' && <Metrics/>}
                {!['news','saved','assistant','report','profile','metrics','calendar'].includes(page) && <Home/>}
            </main></div>
        </div>
        {note && <Notification visible title={note.title} onClose={()=>setNote(null)} onCloseTimeout={()=>setNote(null)} autoCloseDelay={4500}>{note.text}</Notification>}
    </SessionContext.Provider>;
}
function MenuItem({href,current,icon,children,count}:{href:string;current:boolean;icon:ReactNode;children:ReactNode;count?:number}) {
    return <a className='menu-item' href={href} aria-current={current?'page':undefined}><span className='menu-item-icon'>{icon}</span><span className='menu-item-text'>{children}</span>{Boolean(count)&&<CountBadge className='u5-nav-count' value={count!}/>}</a>;
}
