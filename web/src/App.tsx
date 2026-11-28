import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Notification } from '@alfalab/core-components/notification';
import { Button } from '@alfalab/core-components/button';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';
import { BurgerMIcon } from '@alfalab/icons-glyph/BurgerMIcon';
import { LogOutMIcon } from '@alfalab/icons-glyph/LogOutMIcon';
import { api, FeedItem, Profile, SESSION_CONTEXT_CHANGED_EVENT, SESSION_EXPIRED_EVENT, UnauthorizedError, User, type SessionCompany } from './api';
import { Login } from './pages/Login';
import {Subscriptions} from './pages/Subscriptions';
import { Home } from './pages/Home';
import { News } from './pages/News';
import { CompanyProfile } from './pages/CompanyProfile';
import { Metrics } from './pages/Metrics';
import { AssistantPage } from './pages/Assistant';
import {BankMaterialPage} from './pages/BankMaterial';
import {CollectionAssistantPage} from './pages/CollectionAssistant';
import { ReportPage } from './pages/Report';
import { CalendarPage } from './pages/Calendar';
import {NotificationCenter} from './components/NotificationCenter';
import {AnalyticsNavigation,BankServicePage,BankHome,BankSidebar,CompanySwitcher} from './components/BankShell';
import {Portfolio} from './pages/Portfolio';
import {routeAfterContextChange} from './context-routes';
import { Welcome } from './components/Welcome';
import {RoleSelection,RoleSwitcher,OnboardingProgress,type RoleChoice} from './components/RoleSelection';
import {personalGreetingName} from './components/HomeGreeting';
import {ModeSelection,ModeControl,type WorkspaceMode} from './components/ModeSelection';

export interface Session {
    me: User; profile: Profile; feed: FeedItem[]; feedUpdatedAt:number|null;
    reloadFeed: () => Promise<void>;
    notify: (title: string, text?: string) => void;
    openModeSelection: () => void;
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
    const [state, setState] = useState<'loading'|'login'|'roles'|'ready'|'mode'>('loading');
    const [me, setMe] = useState<User|null>(null);
    const [profile, setProfile] = useState<Profile|null>(null);
    const [feed, setFeed] = useState<FeedItem[]>([]);
    const [feedUpdatedAt,setFeedUpdatedAt]=useState<number|null>(null);
    const [savedIds, setSavedIds] = useState<number[]>([]);
    const [error, setError] = useState<string|null>(null);
    const [note, setNote] = useState<{title:string;text?:string}|null>(null);
    const [menu, setMenu] = useState(false);
    const [companies,setCompanies]=useState<SessionCompany[]>([]);
    const [allCompanies,setAllCompanies]=useState(false);
    const [companyPending,setCompanyPending]=useState(false);
    const [companyRequest,setCompanyRequest]=useState<{page:string;title:string}|null>(null);
    const closeCompanyRequest=useCallback(()=>setCompanyRequest(null),[]);
    const [welcome,setWelcome]=useState(false);
    const [sessionNotice,setSessionNotice]=useState('');
    const [roles,setRoles]=useState<RoleChoice[]>([]);
    const [roleCompany,setRoleCompany]=useState('');
    const [rolePending,setRolePending]=useState<string|null>(null);
    const [roleError,setRoleError]=useState<string|null>(null);
    const [loadingLabel,setLoadingLabel]=useState('Проверяем вход');
    const [modePending,setModePending]=useState(false),[modeError,setModeError]=useState<string|null>(null);
    const openModeSelection=useCallback(()=>{setModeError(null);setMenu(false);setState('mode');},[]);
    const loadSequence=useRef(0);
    const returnAfterLogin=useRef<string|null>(null);
    const returnRole=useRef<string|null>(null);
    const destinationAfterRole=useRef<string|null>(null);
    useEffect(() => {
        const expire = () => {
            if (state !== 'ready') return;
            returnAfterLogin.current = window.location.hash;
            returnRole.current=me?.role??null;loadSequence.current+=1;
            setMe(null); setProfile(null); setFeed([]);setFeedUpdatedAt(null); setSavedIds([]); setNote(null);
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
            if(user.mode!=='saved'&&user.mode!=='live'){setMe(user);setState('mode');return;}
            setLoadingLabel('Загружаем роли');
            const [available,permitted]=await Promise.all([api.sessionRoles(),api.sessionCompanies()]);
            if(sequence!==loadSequence.current)return;
            setMe(user);setRoles(available.roles);setCompanies(permitted);setRoleCompany(permitted.find(company=>company.id===user.company_id)?.title??user.company);setRoleError(null);
            let all=false;try{all=localStorage.getItem(`alfa-ui5:company-scope:${user.id}`)==='all';}catch{}
            setAllCompanies(permitted.length>1&&(all||window.location.hash.startsWith('#/companies')));
            if(user.role_selected===false||!available.roles.some(role=>role.id===user.role)){setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);setState('roles');return}
            setLoadingLabel('Готовим вашу подборку');
            const [p, f] = await Promise.all([api.profile(), api.feed(100)]);
            if(sequence!==loadSequence.current)return;
            setMe(user); setProfile(p); setFeed(f); setFeedUpdatedAt(Date.now()); setSavedIds(readSaved(user)); setState('ready');
        } catch (e) { if(sequence!==loadSequence.current)return;if (e instanceof UnauthorizedError) setState('login'); else setError((e as Error).message); }
    }, []);
    useEffect(() => { void load(); }, [load]);
    useEffect(()=>{
        if(state!=='ready'||companyPending||rolePending)return;
        let checking=false,active=true,reloading=false;
        const changed=()=>{if(!active||reloading)return;reloading=true;loadSequence.current+=1;setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);setWelcome(false);setMenu(false);setLoadingLabel('Обновляем контекст кабинета');setState('loading');window.location.hash=routeAfterContextChange(window.location.hash);setNote({title:'Контекст кабинета обновлён',text:'Компания, роль или режим изменились в другой вкладке.'});void load();};
        const check=async()=>{if(checking||document.visibilityState==='hidden')return;checking=true;try{const current=await api.me();if(active&&(current.id!==me?.id||current.company_id!==me?.company_id||current.role!==me?.role||current.mode!==me?.mode||current.saved_at!==me?.saved_at||current.role_selected!==me?.role_selected))changed();}catch{}finally{checking=false;}};
        const visible=()=>{if(document.visibilityState==='visible')void check();};
        window.addEventListener(SESSION_CONTEXT_CHANGED_EVENT,changed);window.addEventListener('focus',check);document.addEventListener('visibilitychange',visible);
        return()=>{active=false;window.removeEventListener(SESSION_CONTEXT_CHANGED_EVENT,changed);window.removeEventListener('focus',check);document.removeEventListener('visibilitychange',visible);};
    },[state,me?.id,me?.company_id,me?.role,me?.role_selected,companyPending,rolePending,me?.mode,me?.saved_at,load]);
    useEffect(() => { setMenu(false); }, [page, arg]);
    useEffect(()=>{if(page==='companies'){setAllCompanies(companies.length>1);return;}if(['','bank'].includes(page))return;setAllCompanies(false);if(me)try{localStorage.setItem(`alfa-ui5:company-scope:${me.id}`,'single');}catch{}},[page,me?.id,companies.length]);
    useEffect(()=>{if(!menu)return;const escape=(event:KeyboardEvent)=>{if(event.key==='Escape'){setMenu(false);document.querySelector<HTMLButtonElement>('.u5-mobile-menu')?.focus();}};window.addEventListener('keydown',escape);return()=>window.removeEventListener('keydown',escape);},[menu]);
    const reloadFeed = useCallback(async () => {const sequence=loadSequence.current;const next=await api.feed(100);if(sequence===loadSequence.current){setFeed(next);setFeedUpdatedAt(Date.now());}}, []);
    const notify = useCallback((title:string,text?:string) => setNote({title,text}), []);
    const logout = async () => { loadSequence.current+=1;await api.logout().catch(() => undefined);setRoles([]);setRolePending(null);setRoleError(null);setWelcome(false);returnAfterLogin.current=null;returnRole.current=null;destinationAfterRole.current=null;setMe(null); setProfile(null); setFeed([]);setFeedUpdatedAt(null); setSavedIds([]); setNote(null); setState('login'); };
    const selectRole=async(role:string)=>{
        if(rolePending)return;const initial=state==='roles';setRolePending(role);setRoleError(null);
        try{
            await api.selectRole(role);
            const destination=initial?(destinationAfterRole.current??(returnRole.current===role?returnAfterLogin.current:null)):null;
            destinationAfterRole.current=null;
            returnAfterLogin.current=null;returnRole.current=null;
            setMenu(false);setNote(null);setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);setWelcome(initial&&!destination);
            setLoadingLabel('Готовим вашу подборку');setState('loading');window.location.hash=destination||(initial?'#/':window.location.hash);await load();
        }catch(e){const message=(e as Error).message;if(initial)setRoleError(message);else notify('Не удалось сменить роль',message)}
        finally{setRolePending(null)}
    };
    const selectAllCompanies=()=>{if(!me||companies.length<2)return;try{localStorage.setItem(`alfa-ui5:company-scope:${me.id}`,'all');}catch{}setAllCompanies(true);setMenu(false);window.location.hash='#/companies';};
    const selectCompany=async(id:string,destination?:string)=>{
        if(companyPending||!me)return;
        const target=destination??(companyRequest?`#/${companyRequest.page}`:routeAfterContextChange(window.location.hash));
        setCompanyPending(true);setCompanyRequest(null);setMenu(false);setWelcome(false);setNote(null);loadSequence.current+=1;
        setLoadingLabel('Меняем компанию');setState('loading');
        try{
            const previousRole=me.role;const updated=await api.switchCompany(id);
            destinationAfterRole.current=updated.role_selected===false?target:null;
            try{localStorage.setItem(`alfa-ui5:company-scope:${me.id}`,'single');}catch{}
            setAllCompanies(false);setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);window.location.hash=target;
            await load();if(updated.role!==previousRole)notify('Компания изменена',`Подборка открыта для роли «${updated.role_title}».`);
        }catch(e){notify('Не удалось сменить компанию',(e as Error).message);await load();}
        finally{setCompanyPending(false);}
    };
    const selectMode=async(mode:WorkspaceMode)=>{
        if(modePending)return;setModePending(true);setModeError(null);
        try{await api.sessionMode(mode);loadSequence.current+=1;setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);setWelcome(false);setNote(null);setLoadingLabel('Открываем кабинет');setState('loading');await load();}
        catch(error){setModeError(error instanceof Error?error.message:'Не удалось сменить режим. Попробуйте ещё раз.');setState('mode');}
        finally{setModePending(false);}
    };
    const toggleSaved = (id:number) => {
        if (!me || !feed.some(item => item.story_id === id)) return;
        setSavedIds(previous => {
            const next = previous.includes(id) ? previous.filter(value => value !== id) : [...previous,id];
            try { localStorage.setItem(savedKey(me),JSON.stringify(next)); } catch { notify('Не удалось сохранить на устройстве','Выбор доступен до закрытия страницы.'); }
            return next;
        });
    };
    if(state==='mode')return <ModeSelection brand={<Brand/>} value={me?.mode} pending={modePending} error={modeError} onSelect={mode=>{void selectMode(mode)}} onCancel={profile?()=>{setState('loading');void load();}:undefined}/>;
    if (error) return <div className='u5-start-state'><Brand/><h1>{loadingLabel==='Загружаем роли'?'Не удалось загрузить роли':'Не удалось загрузить кабинет'}</h1><p>{error}</p><Button view='primary' size={40} onClick={load}>Повторить</Button></div>;
    if (state === 'loading') return <div className='u5-start-state'><Brand/><OnboardingProgress label={loadingLabel}/></div>;
    if(state==='roles'&&me)return <RoleSelection brand={<Brand/>} company={roleCompany||me.company} roles={roles} onSelect={role=>{void selectRole(role)}} pending={rolePending} error={roleError} onRetry={()=>{void load()}} onLogout={()=>{void logout()}}/>;
    if (state === 'login' || !me || !profile) return <Login notice={sessionNotice} onLogin={async (login,password,mode) => { await api.login(login,password,mode);setSessionNotice('');setWelcome(false);setLoadingLabel('Загружаем роли');setState('loading');await load(); }}/>
    if (welcome) return <Welcome name={personalGreetingName(me.display_name,me.role_title)??''} onDone={()=>{setWelcome(false);window.setTimeout(()=>document.querySelector<HTMLElement>('.page h1')?.focus(),0);}}/>;
    const isAssistant = page === 'assistant';
    const isAnalytics=['subscriptions','analytics','companies','news','saved','assistant','bank-material','report','profile','metrics','calendar'].includes(page);
    const analyticsHref=allCompanies?'#/companies':'#/analytics';
    const companyName=allCompanies?'Мои компании':companies.find(company=>company.id===me.company_id)?.title??me.company;
    const routeParams=new URLSearchParams(query),rawCollectionId=Number(routeParams.get('collection'));
    const collectionId=Number.isSafeInteger(rawCollectionId)&&rawCollectionId>0?rawCollectionId:undefined;
    const collectionMode=Boolean(collectionId)||routeParams.get('select')==='collection';
    const overviewPage=page==='analytics'||page==='companies';
    const analyticsNavigation=<AnalyticsNavigation page={page} saved={savedIds.length} all={allCompanies} onRequireCompany={(target,title)=>setCompanyRequest({page:target,title})}/>;
    return <SessionContext.Provider value={{me,profile,feed,feedUpdatedAt,reloadFeed,notify,savedIds,toggleSaved,openModeSelection}}>
        <div className={`shell ab5-theme bank-shell ${isAssistant?'shell--assistant':''} ${menu?'shell--menu-open':''}`}>
            <header className='topbar'>
                <Brand/>
                <div className='u5-header-tools'>
                    {me.mode&&<ModeControl mode={me.mode} onClick={openModeSelection} disabled={companyPending||Boolean(rolePending)}/>}
                    <span className='bank-header-notifications'><NotificationCenter key={`${me.id}:${me.company_id}:${me.role}:${me.mode}:${me.saved_at??''}:${allCompanies}`} aggregate={allCompanies}/></span>
                    <CompanySwitcher companies={companies} value={allCompanies?'all':me.company_id} name={companyName} user={me.display_name} pending={companyPending||Boolean(rolePending)} onSelect={id=>{void selectCompany(id);}} onAll={selectAllCompanies} openRequest={Boolean(companyRequest)} requestLabel={companyRequest?`Выберите компанию: ${companyRequest.title}`:undefined} onCloseRequest={closeCompanyRequest} onLogout={()=>{void logout();}}/>
                    <RoleSwitcher roles={roles} value={me.role} onSelect={role=>{void selectRole(role)}} disabled={companyPending||Boolean(rolePending)}/>
                    <span className='bank-header-logout'><IconButton icon={LogOutMIcon} size={40} onClick={logout} disabled={companyPending||Boolean(rolePending)} aria-label='Выйти'/></span>
                    <button className='u5-mobile-menu' aria-label='Открыть меню' aria-expanded={menu} onClick={()=>setMenu(!menu)}><BurgerMIcon/></button>
                </div>
            </header>
            {menu&&<button className='bank-menu-backdrop' aria-label='Закрыть меню' onClick={()=>setMenu(false)}/>}
            <BankSidebar analytics={isAnalytics} bankPage={page==='bank'?arg:undefined} analyticsHref={analyticsHref} onNavigate={()=>setMenu(false)}/>
            <div className='main'>
            {isAnalytics&&!overviewPage&&analyticsNavigation}
            <main className={`page ${isAnalytics?'page--analytics':'page--bank'} ${overviewPage?'page--overview':''}`} key={`${me.id}:${me.company_id}:${me.role}:${me.mode}:${me.saved_at??''}`}>
                {!isAnalytics&&page!=='bank'&&<BankHome company={companyName} companyCount={allCompanies?companies.length:1} analyticsHref={analyticsHref} feedCount={allCompanies?0:feed.length}/>}
                {page==='bank'&&<BankServicePage id={arg} analyticsHref={analyticsHref}/>}
                {page==='companies'&&<Portfolio navigation={analyticsNavigation} onOpenCompany={(id,storyId)=>{void selectCompany(id,storyId?`#/assistant/${storyId}`:'#/analytics');}}/>}
                {page==='subscriptions' && <Subscriptions/>}
                {page==='news' && <News key={`news:${query}`} initialFilter={new URLSearchParams(query).get('filter')??'all'} initialTopic={new URLSearchParams(query).get('topic')??'all'} briefingQuery={query}/>}
                {page==='saved' && <News key='saved' savedOnly/>}
                {page==='assistant' && (collectionMode?<CollectionAssistantPage key={`collection:${collectionId??'new'}`} collectionId={collectionId} start={routeParams.get('start')==='1'}/>:<AssistantPage storyId={arg?Number(arg):undefined} returnTo={routeParams.get('returnTo')??undefined}/>)}
                {page==='bank-material'&&<BankMaterialPage id={arg??''}/>}
                {page==='report' && <ReportPage key={`report:${collectionId??'new'}`} collectionId={collectionId}/>}
                {page==='calendar' && <CalendarPage eventId={arg} initialFilter={new URLSearchParams(query).get('filter')??'company'}/>}
                {page==='profile' && <CompanyProfile/>}
                {page==='metrics' && <Metrics/>}
                {page==='analytics' && <Home navigation={analyticsNavigation}/>}
            </main></div>
        </div>
        {note && <Notification visible title={note.title} onClose={()=>setNote(null)} onCloseTimeout={()=>setNote(null)} autoCloseDelay={4500}>{note.text}</Notification>}
    </SessionContext.Provider>;
}
