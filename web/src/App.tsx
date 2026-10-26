import { createContext, ReactNode, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Notification } from '@alfalab/core-components/notification';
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
import {RoleSelection,RoleSwitcher,OnboardingProgress,type RoleChoice} from './components/RoleSelection';
import {personalGreetingName} from './components/HomeGreeting';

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
    const [state, setState] = useState<'loading'|'login'|'roles'|'ready'>('loading');
    const [me, setMe] = useState<User|null>(null);
    const [profile, setProfile] = useState<Profile|null>(null);
    const [feed, setFeed] = useState<FeedItem[]>([]);
    const [savedIds, setSavedIds] = useState<number[]>([]);
    const [error, setError] = useState<string|null>(null);
    const [note, setNote] = useState<{title:string;text?:string}|null>(null);
    const [menu, setMenu] = useState(false);
    const [welcome,setWelcome]=useState(false);
    const [sessionNotice,setSessionNotice]=useState('');
    const [roles,setRoles]=useState<RoleChoice[]>([]);
    const [roleCompany,setRoleCompany]=useState('');
    const [rolePending,setRolePending]=useState<string|null>(null);
    const [roleError,setRoleError]=useState<string|null>(null);
    const [loadingLabel,setLoadingLabel]=useState('Проверяем вход');
    const loadSequence=useRef(0);
    const returnAfterLogin=useRef<string|null>(null);
    const returnRole=useRef<string|null>(null);
    useEffect(() => {
        const expire = () => {
            if (state !== 'ready') return;
            returnAfterLogin.current = window.location.hash;
            returnRole.current=me?.role??null;loadSequence.current+=1;
            setMe(null); setProfile(null); setFeed([]); setSavedIds([]); setNote(null);
            setWelcome(false); setError(null); setMenu(false);
            setSessionNotice('Сессия завершилась. Войдите снова, чтобы продолжить.');
            setState('login');
        };
        window.addEventListener(SESSION_EXPIRED_EVENT, expire);
        return () => window.removeEventListener(SESSION_EXPIRED_EVENT, expire);
    }, [state,me]);
    const [page, arg, query] = useRoute();
    const load = useCallback(async () => {
        const sequence=++loadSequence.current;
        setError(null);
        try {
            const user = await api.me();
            if(sequence!==loadSequence.current)return;
            setLoadingLabel('Загружаем роли');
            const [available,companies]=await Promise.all([api.sessionRoles(),api.companies().catch(()=>[])]);
            if(sequence!==loadSequence.current)return;
            setMe(user);setRoles(available.roles);setRoleCompany(companies.find(company=>company.id===user.company_id)?.title??user.company);setRoleError(null);
            if(user.role_selected===false||!available.roles.some(role=>role.id===user.role)){setProfile(null);setFeed([]);setSavedIds([]);setState('roles');return}
            setLoadingLabel('Готовим вашу подборку');
            const [p, f] = await Promise.all([api.profile(), api.feed(100)]);
            if(sequence!==loadSequence.current)return;
            setMe(user); setProfile(p); setFeed(f); setSavedIds(readSaved(user)); setState('ready');
        } catch (e) { if(sequence!==loadSequence.current)return;if (e instanceof UnauthorizedError) setState('login'); else setError((e as Error).message); }
    }, []);
    useEffect(() => { void load(); }, [load]);
    useEffect(() => { setMenu(false); }, [page, arg]);
    const reloadFeed = useCallback(async () => setFeed(await api.feed(100)), []);
    const notify = useCallback((title:string,text?:string) => setNote({title,text}), []);
    const logout = async () => { loadSequence.current+=1;await api.logout().catch(() => undefined);setRoles([]);setRolePending(null);setRoleError(null);setWelcome(false);returnAfterLogin.current=null;returnRole.current=null;setMe(null); setProfile(null); setFeed([]); setSavedIds([]); setNote(null); setState('login'); };
    const selectRole=async(role:string)=>{
        if(rolePending)return;const initial=state==='roles';setRolePending(role);setRoleError(null);
        try{
            await api.selectRole(role);
            const destination=initial&&returnRole.current===role?returnAfterLogin.current:null;
            returnAfterLogin.current=null;returnRole.current=null;
            setMenu(false);setNote(null);setProfile(null);setFeed([]);setSavedIds([]);setWelcome(initial&&!destination);
            setLoadingLabel('Готовим вашу подборку');setState('loading');window.location.hash=destination||'#/';await load();
        }catch(e){const message=(e as Error).message;if(initial)setRoleError(message);else notify('Не удалось сменить роль',message)}
        finally{setRolePending(null)}
    };
    const toggleSaved = (id:number) => {
        if (!me || !feed.some(item => item.story_id === id)) return;
        setSavedIds(previous => {
            const next = previous.includes(id) ? previous.filter(value => value !== id) : [...previous,id];
            try { localStorage.setItem(savedKey(me),JSON.stringify(next)); } catch { notify('Не удалось сохранить на устройстве','Выбор доступен до закрытия страницы.'); }
            return next;
        });
    };
    if (error) return <div className='u5-start-state'><Brand/><h1>{loadingLabel==='Загружаем роли'?'Не удалось загрузить роли':'Не удалось загрузить кабинет'}</h1><p>{error}</p><Button view='primary' size={40} onClick={load}>Повторить</Button></div>;
    if (state === 'loading') return <div className='u5-start-state'><Brand/><OnboardingProgress label={loadingLabel}/></div>;
    if(state==='roles'&&me)return <RoleSelection brand={<Brand/>} company={roleCompany||me.company} roles={roles} onSelect={role=>{void selectRole(role)}} pending={rolePending} error={roleError} onRetry={()=>{void load()}} onLogout={()=>{void logout()}}/>;
    if (state === 'login' || !me || !profile) return <Login notice={sessionNotice} onLogin={async (login,password) => { await api.login(login,password);setSessionNotice('');setWelcome(false);setLoadingLabel('Загружаем роли');setState('loading');await load(); }}/>
    if (welcome) return <Welcome name={personalGreetingName(me.display_name,me.role_title)??''} onDone={()=>{setWelcome(false);window.setTimeout(()=>document.querySelector<HTMLElement>('.page h1')?.focus(),0);}}/>;
    const fresh = feed.filter(item => !item.insight_id).length;
    const isAssistant = page === 'assistant';
    return <SessionContext.Provider value={{me,profile,feed,reloadFeed,notify,savedIds,toggleSaved}}>
        <div className={`shell ab5-theme ${isAssistant?'shell--assistant':''} ${menu?'shell--menu-open':''}`}>
            <header className='topbar'>
                <Brand/>
                <RoleSwitcher roles={roles} value={me.role} onSelect={role=>{void selectRole(role)}} disabled={Boolean(rolePending)}/>
                <div className='u5-header-tools'>
                    <CalendarNotificationBell fresh={fresh}/>
                    <a className='company-switch' href='#/profile'><span className='company-logo' aria-hidden='true'>{me.company.replace(/[«»"\s]/g,'').slice(0,1)}</span><span className='company-switch-text'><strong>{me.company}</strong><small>{me.display_name}</small></span></a>
                    <IconButton icon={LogOutMIcon} size={40} onClick={logout} disabled={Boolean(rolePending)} aria-label='Выйти'/>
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
            <div className='main'><main className='page' key={`${me.id}:${me.company_id}:${me.role}`}>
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
