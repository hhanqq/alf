import { useEffect, useRef, useState, type ReactNode } from 'react';
import { InputDesktop } from '@alfalab/core-components/input/desktop';
import { Checkbox } from '@alfalab/core-components/checkbox';
import { asset, type RoleId, type CompanyId } from '../data';
import { BankButton, BrandMark, CompanySwitcher, DetailDialog, IconButton, RoleSwitcher, SectionTabs, VisibilityControls } from './primitives';
import { BellIcon, CalendarIcon, CardIcon, ChevronLeft, ChevronRight, CloseIcon, DocumentIcon, DocumentsIcon, DownloadIcon, HeartIcon, LogoutIcon, MailIcon, MicIcon, PlusIcon, ScanIcon, SearchIcon, ServicesIcon, SettingsIcon, TransferIcon, UsersIcon, ArrowUpIcon } from '../icons';
import { BalanceCard, EditorialStory, LoyaltyDeck, PersonalSummary, QuickActions, WorkQueue } from './cards';
import { AnalyticsDashboard, MultiBankTable, OperationsFeed } from './analytics';
import { BiometricCard, EntryScreen, LoadingRole, RoleSelection } from './onboarding';

const navigation = [
  { label: 'Все сервисы', icon: ServicesIcon, color: 'blue' }, { label: 'Выгода', icon: HeartIcon, color: 'red' },
  { label: 'Новый платёж', icon: PlusIcon, separator: true }, { label: 'Лента операций', icon: MailIcon },
  { label: 'Платежи в работе', icon: TransferIcon }, { label: 'Реестры платежей', icon: DocumentsIcon },
  { label: 'Выписка', icon: DownloadIcon }, { label: 'Контрагенты', icon: UsersIcon },
  { label: 'Справки', icon: DocumentIcon }, { label: 'Счета на оплату', icon: DocumentIcon }, { label: 'Карты', icon: CardIcon },
];

export function Sidebar({ active, hiddenItems = [], onNavigate, onSettings }: { active?: string; hiddenItems?: string[]; onNavigate?: (label: string) => void; onSettings?: () => void }) {
  return <aside className="ab5-sidebar"><nav aria-label="Основное меню">{navigation.filter(item => !hiddenItems.includes(item.label)).map(({label,icon:Icon,color,separator}) => <button key={label} className={`${separator ? 'has-separator' : ''} ${active === label ? 'is-active' : ''}`} aria-current={active === label ? 'page' : undefined} onClick={() => onNavigate?.(label)}><Icon className={color ? `ab5-icon-${color}` : ''} /><span>{label}</span></button>)}</nav><button className="ab5-menu-settings" onClick={onSettings}><SettingsIcon /><span>Настроить меню</span></button></aside>;
}

export function AssistantDock({ onSubmit }: { onSubmit?: (query: string, mode: string) => void }) {
  const [mode, setMode] = useState('Поиск'); const [query, setQuery] = useState(''); const [expanded, setExpanded] = useState(false); const [answer, setAnswer] = useState('');
  function send() { if (!query.trim()) return; onSubmit?.(query.trim(), mode); setAnswer(query.trim()); setExpanded(true); }
  return <div className="ab5-assistant-wrap">{expanded && <section className="ab5-assistant-panel" aria-label="Поиск и помощник"><header><h2>{mode}</h2><IconButton label="Свернуть помощника" onClick={() => setExpanded(false)}><CloseIcon /></IconButton></header>{answer ? <><p className="ab5-query-bubble">{answer}</p><p>Запрос принят в демонстрации компонента.</p><p className="ab5-muted">В видео ответы помощника не показаны. Для рабочего сервиса здесь подключается поиск или API аналитики.</p></> : <><p>Найдите операцию или сформулируйте задачу</p><div className="ab5-suggestions">{['Показать выписку', 'Что требует внимания?', 'Найти контрагента'].map(s => <button key={s} onClick={() => setQuery(s)}>{s}</button>)}</div></>}</section>}
    <form className="ab5-assistant-dock" onSubmit={event => { event.preventDefault(); send(); }}><button type="button" className="ab5-orb" aria-label="Открыть помощника" onClick={() => setExpanded(!expanded)}><img src={asset('assistant-orb.png')} alt="" /></button><div className="ab5-dock-modes" role="group" aria-label="Режим помощника">{['Поиск','Офис'].map(item => <button key={item} type="button" aria-pressed={mode===item} onClick={() => setMode(item)}>{item}</button>)}</div><input aria-label="Вопрос или задача" placeholder="Напишите вопрос или задачу" value={query} onChange={e => setQuery(e.target.value)} onFocus={() => setExpanded(true)} />{query ? <IconButton type="submit" label="Отправить запрос"><ArrowUpIcon /></IconButton> : <><IconButton label="Сканирование" onClick={() => { setExpanded(true); setAnswer('Сканирование — демонстрация точки входа'); }}><ScanIcon /></IconButton><IconButton label="Голосовой ввод" onClick={() => { setExpanded(true); setAnswer('Голосовой ввод — демонстрация точки входа'); }}><MicIcon /></IconButton></>}</form>
  </div>;
}

export function BrowserFrame({ children, dock, canvasClass = '' }: { children: ReactNode; dock?: ReactNode; canvasClass?: string }) {
  const wrapper = useRef<HTMLDivElement>(null); const [scale, setScale] = useState(1);
  useEffect(() => { const observer = new ResizeObserver(([entry]) => setScale(Math.min(entry.contentRect.width / 1280, 1))); observer.observe(wrapper.current!); return () => observer.disconnect(); }, []);
  return <div className="ab5-reference-wrapper" ref={wrapper} style={{ height: 720 * scale }}><div className={`ab5-reference-canvas ${canvasClass}`} style={{ transform: `scale(${scale})` }}>
    <div className="ab5-browser-bar" aria-hidden="true"><span className="ab5-traffic-lights"><i /><i /><i /></span><span className="ab5-browser-sidebar">◫</span><ChevronLeft /><ChevronRight /><div className="ab5-address"><span>▣</span> link.alfabank.ru <span>↻</span></div><div className="ab5-browser-right"><span>♧</span><PlusIcon /><DocumentsIcon /></div></div>
    <div className={`ab5-window ${dock ? '' : 'ab5-window--entry'}`}>{children}</div>{dock && <div className="ab5-dock-position">{dock}</div>}
  </div></div>;
}

export type BankScreen = 'overview' | 'loyalty' | 'multibank' | 'analytics' | 'operations';
export type BankAppProps = { initialRole?: RoleId; initialCompany?: CompanyId; initialScreen?: BankScreen; menuInitiallyOpen?: boolean; reference?: boolean };
export function BankApp({ initialRole = 'accountant', initialCompany = 'smart', initialScreen = 'overview', menuInitiallyOpen = false, reference = false }: BankAppProps) {
  const [role, setRole] = useState<RoleId>(initialRole); const [company, setCompany] = useState<CompanyId>(initialCompany); const [screen, setScreen] = useState<BankScreen>(initialScreen);
  const [hidden, setHidden] = useState(false); const [detail, setDetail] = useState(''); const [settings, setSettings] = useState(false); const [hiddenItems, setHiddenItems] = useState<string[]>([]);
  const [secondaryTab, setSecondaryTab] = useState(''); const scroller = useRef<HTMLDivElement>(null);
  const isTreasurer = role === 'treasurer';
  const tabs = isTreasurer ? ['Мультибанк','Аналитика','Обороты','Сводка'] : ['Выгода','Тарифы и подписки','Моя отрасль'];
  const selectedTab = secondaryTab || (screen === 'analytics' ? 'Аналитика' : isTreasurer ? 'Мультибанк' : 'Выгода');
  useEffect(() => { scroller.current?.scrollTo({ top: 0 }); }, [screen, company, role]);
  function navigate(label: string) { setSecondaryTab(''); if (label === 'Лента операций') setScreen('operations'); else if (label === 'Выгода') setScreen('loyalty'); else setDetail(label); }
  function selectTab(tab: string) { setSecondaryTab(''); if (tab === 'Аналитика') setScreen('analytics'); else if (tab === 'Мультибанк') setScreen('multibank'); else if (tab === 'Выгода') setScreen('loyalty'); else { setSecondaryTab(tab); setDetail(tab); } }
  function changeRole(next: RoleId) { setRole(next); setSecondaryTab(''); setScreen('overview'); }
  const controls = <VisibilityControls hidden={hidden} onChange={setHidden} onSettings={() => setDetail('Настроить виджеты')} />;
  const extraDeck = isTreasurer ? <MultiBankTable onOpen={setDetail} /> : <LoyaltyDeck onOpen={setDetail} />;
  return <><BrowserFrame dock={<AssistantDock />}><div className="ab5-app">
    <header className="ab5-app-header"><div className="ab5-app-brand"><BrandMark onClick={() => setScreen('overview')} /><RoleSwitcher value={role} onChange={changeRole} initiallyOpen={menuInitiallyOpen} /></div><div className="ab5-header-tools"><IconButton label="Сообщения" onClick={() => setDetail('Сообщения')}><MailIcon /></IconButton><IconButton label="Уведомления" onClick={() => setDetail('Уведомления')}><BellIcon /></IconButton><span className="ab5-header-divider" /><CompanySwitcher value={company} onChange={value => { setCompany(value); setScreen('overview'); }} /><span className="ab5-header-divider" /><IconButton label="Выход" onClick={() => setDetail('Завершить сеанс')}><LogoutIcon /></IconButton></div></header>
    <Sidebar active={screen === 'operations' ? 'Лента операций' : undefined} hiddenItems={hiddenItems} onNavigate={navigate} onSettings={() => setSettings(true)} />
    <main ref={scroller} className={`ab5-main ${hidden ? 'ab5-values-hidden' : ''}`} aria-label="Рабочая область">
      {screen === 'overview' && <><PersonalSummary onOpen={() => setDetail('Отчётность готова')} /><QuickActions onAction={setDetail} /><div className="ab5-dashboard-grid"><BalanceCard company={company} hidden={hidden} onAction={setDetail} /><WorkQueue company={company} onSelect={status => setDetail(`Дела в работе · ${status}`)} /><EditorialStory variant={company === 'smart' ? 'business' : 'credit'} /></div><SectionTabs items={tabs} selected={selectedTab} onChange={selectTab}>{controls}</SectionTabs>{extraDeck}<section className="ab5-embedded-operations"><OperationsFeed onOpen={setDetail} /></section></>}
      {screen === 'loyalty' && <><SectionTabs items={['Выгода','Тарифы и подписки','Моя отрасль']} selected={selectedTab === 'Мультибанк' ? 'Выгода' : selectedTab} onChange={selectTab}>{controls}</SectionTabs><LoyaltyDeck onOpen={setDetail} /><section className="ab5-embedded-operations"><OperationsFeed reference={reference} onOpen={setDetail} /></section></>}
      {(screen === 'analytics' || screen === 'multibank') && <><SectionTabs items={['Мультибанк','Аналитика','Обороты','Сводка']} selected={selectedTab} onChange={selectTab}>{controls}</SectionTabs>{screen === 'analytics' ? <AnalyticsDashboard onOpen={setDetail} /> : <MultiBankTable onOpen={setDetail} />}</>}
      {screen === 'operations' && <OperationsFeed reference={reference} onOpen={setDetail} />}
    </main>
  </div></BrowserFrame>{detail && <DetailDialog title={detail} onClose={() => setDetail('')} />}{settings && <DetailDialog title="Настроить меню" onClose={() => setSettings(false)}><p className="ab5-muted">Дополнительное поведение UI-кита: этот экран не раскрыт в видео.</p><div className="ab5-settings-list">{navigation.map(item => <Checkbox key={item.label} label={item.label} checked={!hiddenItems.includes(item.label)} onChange={(_,payload) => setHiddenItems(prev => payload.checked ? prev.filter(i => i !== item.label) : [...prev,item.label])} />)}</div></DetailDialog>}</>;
}

export function EntryDemo({ initialStep = 'login' }: { initialStep?: 'login' | 'roles' | 'loading' }) {
  const [step, setStep] = useState<string>(initialStep); const [role, setRole] = useState<RoleId>('accountant'); const [help, setHelp] = useState(false);
  if (step === 'app') return <BankApp initialRole={role} />;
  return <><BrowserFrame><EntryScreen onHelp={() => setHelp(true)}>{step === 'login' ? <BiometricCard onSuccess={() => setStep('roles')} /> : step === 'roles' ? <RoleSelection onSelect={selected => { setRole(selected); setStep('loading'); }} /> : <LoadingRole role={role} animated onReady={() => setStep('app')} />}</EntryScreen></BrowserFrame>{help && <DetailDialog title="Помощь со входом" onClose={() => setHelp(false)}><p>Это демонстрация интерфейса из видео. Для продолжения выберите «Войти по биометрии», затем «Продолжить демо».</p></DetailDialog>}</>;
}

export function ReferenceComparison({ frame = 'accountant', children }: { frame?: string; children: ReactNode }) {
  const [opacity, setOpacity] = useState(0);
  return <div className="ab5-comparison"><div className="ab5-comparison-controls"><strong>Сверка с кадром</strong><label>Прозрачность оригинала <input aria-label="Прозрачность оригинала" type="range" min="0" max="100" value={opacity} onChange={e => setOpacity(Number(e.target.value))} /><output>{opacity}%</output></label><button onClick={() => setOpacity(opacity ? 0 : 100)}>{opacity ? 'Показать React' : 'Показать оригинал'}</button></div><div className="ab5-comparison-stage">{children}<img className="ab5-comparison-overlay" src={`./reference/${frame}.jpg`} alt={`Исходный кадр: ${frame}`} style={{ opacity: opacity / 100 }} /></div><p className="ab5-reference-note">0% — работающий React, 100% — кадр из видео 1280×720. Фотографии и промоплитки извлечены из записи; структура и текст интерфейса — HTML/CSS.</p></div>;
}
