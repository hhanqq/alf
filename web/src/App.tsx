import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Notification } from '@alfalab/core-components/notification';
import { Button } from '@alfalab/core-components/button';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';
import { MobileAppNavigation } from './components/MobileAppNavigation';
import { useMobileLayout } from './use-mobile-layout';
import { DoorOpenLine24Icon } from '@alfalab/icons-glyph-26/DoorOpenLine24Icon';
import { useAssistantViewport } from './components/useAssistantViewport';
import { api, FeedItem, Profile, SESSION_CONTEXT_CHANGED_EVENT, SESSION_EXPIRED_EVENT, UnauthorizedError, User, type BackgroundWork, type SessionCompany } from './api';
import { BackgroundWorkButton } from './components/BackgroundWorkButton';
import { BankSignalExample } from './components/BankNewsSignal';
import { Login } from './pages/Login';
import { PublicChat } from './pages/PublicChat';
import {Subscriptions} from './pages/Subscriptions';
import { Home } from './pages/Home';
import { News, SavedNews } from './pages/News';
import { CompanyProfile } from './pages/CompanyProfile';
import { Metrics } from './pages/Metrics';
import { AssistantPage } from './pages/Assistant';
import {BankMaterialPage} from './pages/BankMaterial';
import {CollectionAssistantPage} from './pages/CollectionAssistant';
import { ReportPage } from './pages/Report';
import { CalendarPage } from './pages/Calendar';
import {NotificationCenter} from './components/NotificationCenter';
import {AnalyticsNavigation,BankServicePage,BankHome,BankSidebar,CompanySwitcher,bankMenuSettingsHref} from './components/BankShell';
import {Portfolio} from './pages/Portfolio';
import {routeAfterContextChange} from './context-routes';
import { Welcome } from './components/Welcome';
import {RoleSelection,RoleSwitcher,OnboardingProgress,type RoleChoice} from './components/RoleSelection';
import {personalGreetingName} from './components/HomeGreeting';
import {ModeSelection,ModeSettings,type WorkspaceMode} from './components/ModeSelection';

export interface Session {
    me: User; profile: Profile; feed: FeedItem[]; feedUpdatedAt:number|null;
    feedIsArchive: boolean;
    reloadFeed: () => Promise<void>;
    notify: (title: string, text?: string) => void;
    openModeSelection: () => void;
    backgroundEnabled?: boolean;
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

async function loadCompanyFeed(mode: User['mode']) {
    const items = await api.feed(100);
    if (items.length || mode !== 'saved') return { items, isArchive: false };

    const archivedItems = await api.feed(100, 'all');
    return { items: archivedItems, isArchive: archivedItems.length > 0 };
}

export function App() {
    const mobile = useMobileLayout();
    const [state, setState] = useState<'loading'|'login'|'roles'|'ready'|'mode'>('loading');
    const [me, setMe] = useState<User|null>(null);
    const [profile, setProfile] = useState<Profile|null>(null);
    const [feed, setFeed] = useState<FeedItem[]>([]);
    const [feedIsArchive, setFeedIsArchive] = useState(false);
    const [feedUpdatedAt,setFeedUpdatedAt]=useState<number|null>(null);
    const [savedIds, setSavedIds] = useState<number[]>([]);
    const [error, setError] = useState<string|null>(null);
    const [note, setNote] = useState<{title:string;text?:string}|null>(null);
    const [menu, setMenu] = useState(false);
    const [backgroundWork, setBackgroundWork] = useState<BackgroundWork>();
    const [backgroundPending, setBackgroundPending] = useState(false);
    const acceptBackgroundWork = useCallback((next: BackgroundWork) => {
        setBackgroundWork(previous => previous && previous.revision > next.revision ? previous : next);
    }, []);
    useEffect(() => {
        if (state !== 'ready' || me?.viewer) {
            setBackgroundWork(undefined);
            return;
        }
        const controller = new AbortController();
        const read = () => {
            void api.backgroundWork(controller.signal).then(acceptBackgroundWork).catch(() => undefined);
        };
        read();
        const timer = window.setInterval(read, 5_000);
        return () => {
            controller.abort();
            window.clearInterval(timer);
        };
    }, [state, me?.id, me?.viewer, acceptBackgroundWork]);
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
    const openModeSelection=useCallback(()=>{setModeError(null);setMenu(false);window.location.hash=bankMenuSettingsHref;},[]);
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
    const shell = useRef<HTMLDivElement>(null);
    useAssistantViewport(shell, page === 'assistant' && state === 'ready' && !welcome, mobile);
    const localHost=['localhost','127.0.0.1','[::1]'].includes(window.location.hostname);
    const rateExample=localHost&&page===''&&new URLSearchParams(query).get('example')==='rate';
    const signalExample=localHost&&page==='bank'&&arg==='signal-example';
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
            if (user.viewer) { setState('ready'); return; }
            setLoadingLabel('Готовим вашу подборку');
            const [p, f] = await Promise.all([api.profile(), loadCompanyFeed(user.mode)]);
            if(sequence!==loadSequence.current)return;
            setMe(user); setProfile(p); setFeed(f.items); setFeedIsArchive(f.isArchive); setFeedUpdatedAt(Date.now()); setSavedIds(readSaved(user)); setState('ready');
        } catch (e) { if(sequence!==loadSequence.current)return;if (e instanceof UnauthorizedError) setState('login'); else setError((e as Error).message); }
    }, []);
    useEffect(() => { void load(); }, [load]);
    useEffect(()=>{
        if(state!=='ready'||companyPending||rolePending)return;
        let checking=false,active=true,reloading=false;
        const changed=()=>{if(!active||reloading)return;reloading=true;loadSequence.current+=1;setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);setWelcome(false);setMenu(false);setLoadingLabel('Обновляем контекст кабинета');setState('loading');window.location.hash=routeAfterContextChange(window.location.hash);setNote({title:'Контекст кабинета обновлён',text:'Компания, роль или режим изменились в другой вкладке.'});void load();};
        const check=async()=>{if(modePending||checking||document.visibilityState==='hidden')return;checking=true;try{const current=await api.me();if(active&&(current.id!==me?.id||current.company_id!==me?.company_id||current.role!==me?.role||current.mode!==me?.mode||current.saved_at!==me?.saved_at||current.role_selected!==me?.role_selected))changed();}catch{}finally{checking=false;}};
        const visible=()=>{if(document.visibilityState==='visible')void check();};
        window.addEventListener(SESSION_CONTEXT_CHANGED_EVENT,changed);window.addEventListener('focus',check);document.addEventListener('visibilitychange',visible);
        return()=>{active=false;window.removeEventListener(SESSION_CONTEXT_CHANGED_EVENT,changed);window.removeEventListener('focus',check);document.removeEventListener('visibilitychange',visible);};
    },[state,me?.id,me?.company_id,me?.role,me?.role_selected,companyPending,rolePending,modePending,me?.mode,me?.saved_at,load]);
    useEffect(() => { setMenu(false); setModeError(null); }, [page, arg]);
    useEffect(()=>{if(page==='companies'){setAllCompanies(companies.length>1);return;}if(['','bank'].includes(page))return;setAllCompanies(false);if(me)try{localStorage.setItem(`alfa-ui5:company-scope:${me.id}`,'single');}catch{}},[page,me?.id,companies.length]);
    useEffect(()=>{if(!mobile)setMenu(false);},[mobile]);
    const feedRead = useRef(0);
    const reloadFeed = useCallback(async () => {
        const request = ++feedRead.current;
        const sequence = loadSequence.current;
        const next = await loadCompanyFeed(me?.mode);
        if (sequence !== loadSequence.current || request !== feedRead.current) return;
        setFeed(next.items);
        setFeedIsArchive(next.isArchive);
        setFeedUpdatedAt(Date.now());
    }, [me?.mode]);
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
        if(modePending||companyPending||rolePending||mode===me?.mode)return;setModePending(true);setModeError(null);
        try{await api.sessionMode(mode);loadSequence.current+=1;setProfile(null);setFeed([]);setFeedUpdatedAt(null);setSavedIds([]);setWelcome(false);setNote(null);setLoadingLabel('Открываем кабинет');setState('loading');await load();}
        catch(error){setModeError(error instanceof Error?error.message:'Не удалось сменить режим. Попробуйте ещё раз.');}
        finally{setModePending(false);}
    };
    const toggleSaved = (id:number) => {
        if (!me) return;
        setSavedIds(previous => {
            const next = previous.includes(id) ? previous.filter(value => value !== id) : [...previous,id];
            try { localStorage.setItem(savedKey(me),JSON.stringify(next)); } catch { notify('Не удалось сохранить на устройстве','Выбор доступен до закрытия страницы.'); }
            return next;
        });
    };
    const accessScreen = (content: ReactNode) => mobile ? <div className="mk-frame mobile-access">{content}</div> : content;
    if(state==='mode')return accessScreen(<ModeSelection brand={<Brand/>} value={me?.mode} pending={modePending} error={modeError} onSelect={mode=>{void selectMode(mode)}}/>);
    if (error) return accessScreen(<div className='u5-start-state'><Brand/><h1>{loadingLabel==='Загружаем роли'?'Не удалось загрузить роли':'Не удалось загрузить кабинет'}</h1><p>{error}</p><Button view='primary' size={40} onClick={load}>Повторить</Button></div>);
    if (state === 'loading') return accessScreen(<div className='u5-start-state'><Brand/><OnboardingProgress label={loadingLabel}/></div>);
    if(state==='roles'&&me)return accessScreen(<RoleSelection brand={<Brand/>} company={roleCompany||me.company} roles={roles} onSelect={role=>{void selectRole(role)}} pending={rolePending} error={roleError} onRetry={()=>{void load()}} onLogout={()=>{void logout()}}/>);
    if (state === 'ready' && me?.viewer) {
        return <PublicChat key={me.company_id + ':' + me.role} me={me} companies={companies} roles={roles}
            onCompanyChange={id => { void selectCompany(id); }} onRoleChange={role => { void selectRole(role); }}
            onLogout={() => { void logout(); }} pending={companyPending || Boolean(rolePending)} error={note?.title}/>;
    }
    if (state === 'login' || !me || !profile) return accessScreen(<Login notice={sessionNotice} onLogin={async (login,password,mode) => { await api.login(login,password,mode);if(rateExample||signalExample)destinationAfterRole.current=window.location.hash;setSessionNotice('');setWelcome(false);setLoadingLabel('Загружаем роли');setState('loading');await load(); }}/>);
    if (welcome) return accessScreen(<Welcome name={personalGreetingName(me.display_name,me.role_title)??''} onDone={()=>{setWelcome(false);window.setTimeout(()=>document.querySelector<HTMLElement>('.page h1')?.focus(),0);}}/>);
    const isAssistant = page === 'assistant';
    const isAnalytics=['subscriptions','analytics','companies','news','saved','assistant','bank-material','report','profile','metrics','calendar'].includes(page);
    const analyticsHref=allCompanies?'#/companies':'#/analytics';
    const companyName=allCompanies?'Мои компании':companies.find(company=>company.id===me.company_id)?.title??me.company;
    const routeParams=new URLSearchParams(query),rawCollectionId=Number(routeParams.get('collection'));
    const collectionId=Number.isSafeInteger(rawCollectionId)&&rawCollectionId>0?rawCollectionId:undefined;
    const chatParam = routeParams.get('chat');
    const generalChatId = chatParam === null ? undefined
        : /^[1-9]\d*$/.test(chatParam) && Number.isSafeInteger(Number(chatParam)) ? Number(chatParam) : null;
    const signalLayout=routeParams.get('layout')==='brief'?'brief':'signal';
    const collectionMode=Boolean(collectionId)||routeParams.get('select')==='collection';
    const historyPage = page === 'assistant' && !collectionMode && routeParams.get('history') === '1';
    const overviewPage=page==='analytics'||page==='companies';
    const contextPending=companyPending||Boolean(rolePending)||modePending;
    const analyticsNavigation=mobile ? null : <AnalyticsNavigation page={page} saved={savedIds.length} all={allCompanies} onRequireCompany={(target,title)=>setCompanyRequest({page:target,title})}/>;
    const toggleBackgroundWork = async () => {
        if (!backgroundWork || backgroundPending) return;
        setBackgroundPending(true);
        try {
            const next = await api.setBackgroundWork(!backgroundWork.enabled);
            acceptBackgroundWork(next);
            notify(next.enabled ? 'Фоновая работа включена' : 'Фоновая работа остановлена');
        } catch (error) {
            notify('Не удалось изменить фоновую работу', (error as Error).message);
        } finally {
            setBackgroundPending(false);
        }
    };
    const backgroundControl=<BackgroundWorkButton enabled={backgroundWork?.enabled} pending={backgroundPending} onToggle={() => { void toggleBackgroundWork(); }}/>;
    const companyPicker=<CompanySwitcher companies={companies} value={allCompanies?'all':me.company_id} name={companyName} user={mobile?me.role_title:me.display_name} pending={contextPending} onSelect={id=>{void selectCompany(id);}} onAll={selectAllCompanies} openRequest={Boolean(companyRequest)} requestLabel={companyRequest?`Выберите компанию: ${companyRequest.title}`:undefined} onCloseRequest={closeCompanyRequest} onLogout={()=>{void logout();}}/>;
    const rolePicker=<RoleSwitcher roles={roles} value={me.role} onSelect={role=>{void selectRole(role)}} disabled={contextPending}/>;
    const notifications=<span className='bank-header-notifications'><NotificationCenter key={`${me.id}:${me.company_id}:${me.role}:${me.mode}:${me.saved_at??''}:${allCompanies}`} aggregate={allCompanies}/></span>;
    return <SessionContext.Provider value={{me,profile,feed,feedUpdatedAt,feedIsArchive,reloadFeed,notify,savedIds,toggleSaved,openModeSelection,backgroundEnabled: backgroundWork?.enabled}}>
        <div ref={shell} className={`shell ab5-theme bank-shell ${mobile?'mk-frame':''} ${isAssistant?'shell--assistant':''}`}>
            <header className='topbar'>
                {!mobile&&<Brand/>}
                <div className='u5-header-tools'>
                    {!mobile&&backgroundControl}
                    {mobile
                        ? <>{rolePicker}{companyPicker}{notifications}</>
                        : <>{notifications}{companyPicker}{rolePicker}
                            <span className='bank-header-logout'><IconButton icon={DoorOpenLine24Icon} view='secondary' size={40} onClick={logout} disabled={contextPending} aria-label='Выйти'/></span>
                        </>}
                </div>
            </header>
            {!mobile&&!isAssistant&&<BankSidebar analytics={isAnalytics} bankPage={page==='bank'?arg:undefined} analyticsHref={analyticsHref} onNavigate={()=>setMenu(false)}/>}
            <div className='main'>
            {isAnalytics&&!overviewPage&&!isAssistant&&analyticsNavigation}
            <main className={`page ${isAnalytics?'page--analytics':'page--bank'} ${overviewPage?'page--overview':''}`} key={`${me.id}:${me.company_id}:${me.role}:${me.mode}:${me.saved_at??''}`}>
                {!isAnalytics&&page!=='bank'&&<BankHome company={companyName} companyCount={allCompanies?companies.length:1} analyticsHref={analyticsHref} signalLayout={signalLayout} rateExample={rateExample}/>}
                {signalExample&&<BankSignalExample layout={signalLayout} detail/>}
                {page==='bank'&&!signalExample&&<BankServicePage id={arg} analyticsHref={analyticsHref}>
                    {arg==='settings'&&me.mode?<ModeSettings value={me.mode} pending={modePending} disabled={contextPending} error={modeError} onSelect={mode=>{void selectMode(mode)}}/>:null}
                </BankServicePage>}
                {page==='companies'&&<Portfolio navigation={analyticsNavigation} onOpenCompany={(id,storyId)=>{void selectCompany(id,storyId?`#/assistant/${storyId}`:'#/analytics');}}/>}
                {page==='subscriptions' && <Subscriptions/>}
                {page==='news' && <News key={`news:${query}`} initialFilter={new URLSearchParams(query).get('filter')??'all'} initialTopic={new URLSearchParams(query).get('topic')??'all'} briefingQuery={query}/>}
                {page==='saved' && <SavedNews/>}
                {page==='assistant' && (collectionMode?<CollectionAssistantPage key={`collection:${collectionId??'new'}`} collectionId={collectionId} start={routeParams.get('start')==='1'}/>:<AssistantPage clarify={routeParams.get('view') === 'chat' && Boolean(arg)} storyId={arg?Number(arg):undefined} generalMode={!arg&&routeParams.get('select')!=='story'} generalChatId={generalChatId} returnTo={routeParams.get('returnTo')??undefined} openHistory={historyPage}/>)}
                {page==='bank-material'&&<BankMaterialPage id={arg??''}/>}
                {page==='report' && <ReportPage key={`report:${collectionId??'new'}`} collectionId={collectionId}/>}
                {page==='calendar' && <CalendarPage eventId={arg} initialFilter={new URLSearchParams(query).get('filter')??'company'}/>}
                {page==='profile' && <CompanyProfile/>}
                {page==='metrics' && <Metrics/>}
                {page==='analytics' && <Home navigation={analyticsNavigation}/>}
            </main></div>
            {mobile&&<MobileAppNavigation page={page} bankPage={page==='bank'?arg:undefined} historyPage={historyPage} all={allCompanies} overviewHref={analyticsHref} open={menu} onToggle={setMenu} onRequireCompany={(target,title)=>setCompanyRequest({page:target,title})} backgroundControl={backgroundControl}/>}
        </div>
        {note && <Notification visible title={note.title} onClose={()=>setNote(null)} onCloseTimeout={()=>setNote(null)} autoCloseDelay={4500}>{note.text}</Notification>}
    </SessionContext.Provider>;
}
