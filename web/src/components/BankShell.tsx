import {useCallback,useEffect,useId,useLayoutEffect,useRef,useState,type ReactNode,type KeyboardEvent as ReactKeyboardEvent} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Input} from '@alfalab/core-components/input';
import {NavigationHomeMIcon} from '@alfalab/icons-glyph/NavigationHomeMIcon';
import {NavigationNewsMIcon} from '@alfalab/icons-glyph/NavigationNewsMIcon';
import {NavigationChatMIcon} from '@alfalab/icons-glyph/NavigationChatMIcon';
import {DocumentMIcon} from '@alfalab/icons-glyph/DocumentMIcon';
import {DocumentCheckmarkMIcon} from '@alfalab/icons-glyph/DocumentCheckmarkMIcon';
import {DocumentArrowRightMIcon} from '@alfalab/icons-glyph/DocumentArrowRightMIcon';
import {BookOpenCheckMIcon} from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import {CalendarLineMIcon} from '@alfalab/icons-glyph/CalendarLineMIcon';
import {ChartLineAscMIcon} from '@alfalab/icons-glyph/ChartLineAscMIcon';
import {OfficeMIcon} from '@alfalab/icons-glyph/OfficeMIcon';
import {SettingsLineMIcon} from '@alfalab/icons-glyph/SettingsLineMIcon';
import {DownloadMIcon} from '@alfalab/icons-glyph/DownloadMIcon';
import {PlusMIcon} from '@alfalab/icons-glyph/PlusMIcon';
import {WalletMIcon} from '@alfalab/icons-glyph/WalletMIcon';
import {ReceiptMIcon} from '@alfalab/icons-glyph/ReceiptMIcon';
import {CoinCoinArrowRightLineExtMIcon} from '@alfalab/icons-glyph/CoinCoinArrowRightLineExtMIcon';
import {DotsHorizontalMIcon} from '@alfalab/icons-glyph/DotsHorizontalMIcon';
import {ChevronRightMIcon} from '@alfalab/icons-glyph/ChevronRightMIcon';
import {ChevronDownMIcon} from '@alfalab/icons-glyph/ChevronDownMIcon';
import {CheckmarkMIcon} from '@alfalab/icons-glyph/CheckmarkMIcon';
import type {SessionCompany} from '../api';
import {useMobileLayout} from '../use-mobile-layout';
import {CountBadge} from './CountBadge';
import './analytics-more.css';
import {useSession} from '../App';
import {BossHomeBrief} from './BossHomeBrief';
import { BankAnalyticsPromo, BankSignalExample } from './BankNewsSignal';
import type { SignalLayout } from './CompanyNewsSignal';

export const bankItems=[
    {id:'services',title:'Все сервисы',icon:OfficeMIcon},
    {id:'requests',title:'Заявки',icon:DocumentCheckmarkMIcon},
    {id:'payment',title:'Новый платёж',icon:PlusMIcon},
    {id:'operations',title:'Лента операций',icon:ReceiptMIcon},
    {id:'pending',title:'Платежи в работе',icon:CalendarLineMIcon},
    {id:'import',title:'Импорт реестров',icon:DocumentArrowRightMIcon},
    {id:'statement',title:'Выписка',icon:DownloadMIcon},
    {id:'accounts',title:'Счета',icon:WalletMIcon},
    {id:'counterparties',title:'Контрагенты',icon:OfficeMIcon},
    {id:'certificates',title:'Справки',icon:DocumentMIcon},
    {id:'invoices',title:'Счета на оплату',icon:ReceiptMIcon},
    {id:'cards',title:'Карты',icon:WalletMIcon},
    {id:'procurement',title:'Госзакупки',icon:OfficeMIcon},
];
export const bankMenuSettingsHref='#/bank/settings';
export function BankSidebar({analytics,bankPage,analyticsHref,onNavigate}:{analytics:boolean;bankPage?:string;analyticsHref:string;onNavigate:()=>void}) {
    return <aside className='sidebar bank-sidebar' aria-label='Разделы интернет-банка'><nav className='menu'>
        <BankLink href='#/' current={!analytics&&!bankPage} icon={<NavigationHomeMIcon/>} onClick={onNavigate}>Главная</BankLink>
        <BankLink href='#/bank/services' current={bankPage==='services'} icon={<OfficeMIcon/>} onClick={onNavigate}>Все сервисы</BankLink>
        <hr className='menu-divider'/>
        <BankLink href={analyticsHref} current={analytics} featured icon={<NavigationNewsMIcon/>} onClick={onNavigate}>Новостная аналитика</BankLink>
        {bankItems.slice(1).map(({id,title,icon:Icon})=><BankLink key={id} href={`#/bank/${id}`} current={bankPage===id} icon={<Icon/>} onClick={onNavigate}>{title}</BankLink>)}
    </nav><a className='bank-menu-settings' href={bankMenuSettingsHref} aria-current={bankPage==='settings'?'page':undefined} onClick={onNavigate}><SettingsLineMIcon aria-hidden='true'/>Настроить меню</a></aside>;
}
function BankLink({href,current,featured=false,icon,children,onClick}:{href:string;current:boolean;featured?:boolean;icon:ReactNode;children:ReactNode;onClick:()=>void}) {
    return <a className={`menu-item${featured?' menu-item--featured':''}`} href={href} aria-current={current?'page':undefined} title={featured?'Новый раздел':undefined} onClick={onClick}><span className='menu-item-icon' aria-hidden='true'>{icon}</span><span className='menu-item-text'>{children}</span></a>;
}

export function CompanySwitcher({companies,value,name,user,pending,onSelect,onAll,openRequest,onCloseRequest,requestLabel,onLogout}:{companies:SessionCompany[];value:string;name:string;user:string;pending:boolean;onSelect:(id:string)=>void;onAll:()=>void;openRequest:boolean;onCloseRequest:()=>void;requestLabel?:string;onLogout:()=>void}) {
    const [open,setOpen]=useState(false),[search,setSearch]=useState('');
    const root=useRef<HTMLDivElement>(null),trigger=useRef<HTMLButtonElement>(null),searchRef=useRef<HTMLInputElement>(null),menuId=useId();
    const visible=open||openRequest;
    const close=()=>{setOpen(false);onCloseRequest();setSearch('');};
    useEffect(()=>{if(visible)searchRef.current?.focus();},[visible]);
    useEffect(()=>{if(!visible)return;const outside=(event:PointerEvent)=>{if(!root.current?.contains(event.target as Node)){setOpen(false);onCloseRequest();setSearch('');}};document.addEventListener('pointerdown',outside);return()=>document.removeEventListener('pointerdown',outside);},[visible,onCloseRequest]);
    const filtered=companies.filter(company=>`${company.title} ${company.region??''}`.toLocaleLowerCase('ru').includes(search.trim().toLocaleLowerCase('ru')));
    return <div className='bank-company' ref={root} onBlurCapture={event=>{if(event.relatedTarget&&!event.currentTarget.contains(event.relatedTarget as Node))close();}} onKeyDown={event=>{if(event.key==='Escape'&&visible){event.stopPropagation();close();trigger.current?.focus();}}}>
        <button ref={trigger} className='company-switch' type='button' disabled={pending} aria-expanded={visible} aria-haspopup='dialog' aria-controls={menuId} aria-label={`Компания: ${name}. Выбрать компанию`} onClick={()=>visible?close():setOpen(true)}>
            <span className={`company-logo ${value==='all'?'company-logo--all':''}`} aria-hidden='true'>{value==='all'?<OfficeMIcon/>:name.slice(0,1)}</span><span className='company-switch-text'><strong>{name}</strong><small>{pending?'Меняем компанию…':user}</small></span><ChevronDownMIcon/>
        </button>
        {visible&&<div className='bank-company-menu' id={menuId} role='dialog' aria-label={requestLabel??'Мои компании'}>
            <header><strong>{requestLabel??'Мои компании'}</strong><button type='button' aria-label='Закрыть выбор компании' onClick={()=>{close();trigger.current?.focus();}}>×</button></header>
            <Input ref={searchRef} block size={40} label='Найти компанию' value={search} onChange={(_,data)=>setSearch(data.value)}/>
            {!requestLabel&&companies.length>1&&!search.trim()&&<button className='bank-company-option bank-company-all' type='button' disabled={pending} aria-pressed={value==='all'} onClick={()=>{close();onAll();}}><span className='company-logo company-logo--all'><OfficeMIcon/></span><span><strong>Мои компании</strong><small>Общая подборка · {companies.length} компаний</small></span>{value==='all'&&<CheckmarkMIcon/>}</button>}
            <div className='bank-company-options'>{filtered.map(company=><button className='bank-company-option' key={company.id} type='button' disabled={pending} aria-pressed={value===company.id} onClick={()=>{close();onSelect(company.id);}}><span className='company-logo'>{company.title.slice(0,1)}</span><span><strong>{company.title}</strong><small>{company.region??company.id}</small></span>{value===company.id&&<CheckmarkMIcon/>}</button>)}{!filtered.length&&<p className='bank-company-empty'>Компания не найдена. Измените запрос.</p>}</div>
            <footer><span>Доступные компании</span><button type='button' onClick={onLogout} disabled={pending}>Выйти</button></footer>
        </div>}
    </div>;
}

export const analyticsItems=[
    {id:'analytics',title:'Обзор',icon:NavigationHomeMIcon},
    {id:'report',title:'Отчёт за период',icon:DocumentCheckmarkMIcon},
    {id:'assistant',title:'Помощник',icon:NavigationChatMIcon},
    {id:'calendar',title:'Календарь',icon:CalendarLineMIcon},
    {id:'saved',title:'Сохранённое',icon:BookOpenCheckMIcon},
];
/** Navigation only: the overview owns its greeting above these actions. */
export function AnalyticsNavigation({page,saved,all,onRequireCompany}:{page:string;saved:number;all:boolean;onRequireCompany:(page:string,title:string)=>void}) {
    const root=useRef<HTMLElement>(null);
    useEffect(()=>{const update=()=>document.documentElement.style.setProperty('--analytics-nav-height',`${root.current?.getBoundingClientRect().height??0}px`);update();const observer=new ResizeObserver(update);if(root.current)observer.observe(root.current);return()=>{observer.disconnect();document.documentElement.style.removeProperty('--analytics-nav-height');};},[]);
    function href(id:string){return all&&id==='analytics'?'#/companies':`#/${id}`;}
    return <section className='analytics-navigation' ref={root} aria-label='Навигация аналитики'>
        <nav className='analytics-tabs' aria-label='Разделы новостной аналитики'>{analyticsItems.map(({id,title,icon:Icon})=><a key={id} href={href(id)} aria-current={page===id||page==='companies'&&id==='analytics'?'page':undefined} onClick={event=>{if(all&&id!=='analytics'){event.preventDefault();onRequireCompany(id,title);}}}><Icon/>{title}{id==='saved'&&!all&&saved>0&&<CountBadge value={saved}/>}</a>)}<AnalyticsMoreMenu page={page} all={all} onRequireCompany={onRequireCompany}/></nav>
    </section>;
}


export const secondaryAnalyticsItems=[
    {id:'news',title:'События для бизнеса',icon:NavigationNewsMIcon},
    {id:'profile',title:'Профиль компании',icon:OfficeMIcon},
    {id:'metrics',title:'Качество сервиса',icon:ChartLineAscMIcon},
];
function AnalyticsMoreMenu({page,all,onRequireCompany}:{page:string;all:boolean;onRequireCompany:(page:string,title:string)=>void}) {
    const [open,setOpen]=useState(false);
    const [placement,setPlacement]=useState<{left:number;above:boolean;maxHeight?:number}>({left:0,above:false});
    const root=useRef<HTMLDivElement>(null),trigger=useRef<HTMLButtonElement>(null),items=useRef<(HTMLAnchorElement|null)[]>([]),initialFocus=useRef(0);
    const menu=useRef<HTMLDivElement>(null);
    const menuId=useId(),current=secondaryAnalyticsItems.some(item=>item.id===page);
    const placeMenu=useCallback(()=>{
        const bounds=root.current?.getBoundingClientRect();
        if(!bounds||!menu.current)return;
        const viewportWidth=document.documentElement.clientWidth;
        const width=menu.current.offsetWidth;
        const left=Math.max(12,Math.min(bounds.right-width,viewportWidth-width-12))-bounds.left;
        const headerBottom=document.querySelector('.topbar')?.getBoundingClientRect().bottom??0;
        const spaceBelow=window.innerHeight-bounds.bottom-20;
        const spaceAbove=bounds.top-Math.max(0,headerBottom)-20;
        const above=menu.current.scrollHeight>spaceBelow&&spaceAbove>spaceBelow;
        setPlacement({left,above,maxHeight:Math.max(0,above?spaceAbove:spaceBelow)});
    },[]);
    const show=(index:number)=>{initialFocus.current=index;if(open)items.current[index]?.focus();else setOpen(true);};
    useLayoutEffect(()=>{if(open)placeMenu();},[open,placeMenu]);
    useEffect(()=>{if(open)items.current[initialFocus.current]?.focus();},[open]);
    useEffect(()=>setOpen(false),[page,all]);
    useEffect(()=>{
        if(!open)return;
        const outside=(event:PointerEvent)=>{if(!root.current?.contains(event.target as Node))setOpen(false);};
        document.addEventListener('pointerdown',outside);
        window.addEventListener('resize',placeMenu);
        window.addEventListener('scroll',placeMenu,{passive:true});
        return()=>{
            document.removeEventListener('pointerdown',outside);
            window.removeEventListener('resize',placeMenu);
            window.removeEventListener('scroll',placeMenu);
        };
    },[open,placeMenu]);
    return <div className='analytics-more' ref={root} onBlurCapture={event=>{if(event.relatedTarget&&!event.currentTarget.contains(event.relatedTarget as Node))setOpen(false);}} onKeyDown={event=>{if(event.key==='Escape'&&open){event.preventDefault();event.stopPropagation();setOpen(false);trigger.current?.focus();}}}>
        <Button ref={trigger} className='analytics-more-trigger' size={40} view='secondary' aria-label='Ещё разделы' aria-haspopup='menu' aria-expanded={open} aria-controls={menuId} data-current={current||undefined} rightAddons={<ChevronDownMIcon/>} onClick={()=>open?setOpen(false):show(Math.max(0,secondaryAnalyticsItems.findIndex(item=>item.id===page)))} onKeyDown={(event:ReactKeyboardEvent<HTMLButtonElement>)=>{if(event.key==='ArrowDown'||event.key==='ArrowUp'){event.preventDefault();show(event.key==='ArrowUp'?secondaryAnalyticsItems.length-1:0);}}}>Ещё</Button>
        {open&&<div ref={menu} className='analytics-more-menu' data-above={placement.above||undefined} style={{left:placement.left,maxHeight:placement.maxHeight}} id={menuId} role='menu' aria-label='Дополнительные разделы аналитики' onKeyDown={event=>{
            const index=items.current.indexOf(document.activeElement as HTMLAnchorElement);let next:number|null=null;
            if(event.key==='ArrowDown')next=(index+1)%secondaryAnalyticsItems.length;
            if(event.key==='ArrowUp')next=(index-1+secondaryAnalyticsItems.length)%secondaryAnalyticsItems.length;
            if(event.key==='Home')next=0;if(event.key==='End')next=secondaryAnalyticsItems.length-1;
            if(next!==null){event.preventDefault();items.current[next]?.focus();}
        }}>{secondaryAnalyticsItems.map(({id,title,icon:Icon},index)=><a key={id} ref={element=>{items.current[index]=element;}} className='analytics-more-item' href={`#/${id}`} role='menuitem' tabIndex={-1} aria-current={page===id?'page':undefined} onClick={event=>{setOpen(false);if(all){event.preventDefault();onRequireCompany(id,title);}else trigger.current?.focus();}}><Icon aria-hidden='true'/><span>{title}</span></a>)}</div>}
    </div>;
}

export function BankHome({company,companyCount,analyticsHref,signalLayout='signal',rateExample=false}:{company:string;companyCount:number;analyticsHref:string;signalLayout?:SignalLayout;rateExample?:boolean}) {
    const demo=(id:string)=>`#/bank/${id}`;
    const mobile=useMobileLayout();
    const boss=mobile&&!rateExample;
    const session=useSession();
    const feed='visibleFeed' in session && Array.isArray(session.visibleFeed) ? session.visibleFeed : session.feed;
    const promo=!rateExample&&!mobile && <BankAnalyticsPromo analyticsHref={analyticsHref}/>;
    const workLinks=['Подписать и отправить','В работе у банка','Отклонённые','Черновики','Оплатить','Доработать','Принять предложение'].map((title,i)=><a key={title} href={demo('pending')}><span>{title}</span><b>{[1,7,4,1,1,0,3][i]}</b></a>);
    const quickActions=<nav className='bank-quick-actions' aria-label='Быстрые действия банка'><Button view='secondary' size={48} href={demo('statement')} leftAddons={<DownloadMIcon/>}>Скачать выписку</Button><Button view='secondary' size={48} href={demo('import')} leftAddons={<DocumentArrowRightMIcon/>}>Импорт платежей</Button><Button view='secondary' size={48} href={demo('payment')} leftAddons={<PlusMIcon/>}>Создать платёж</Button><Button view='secondary' size={48} href={demo('services')}>Ещё</Button></nav>;
    const bankShortcuts=[
        {id:'payment', title:'Платежи', icon:CoinCoinArrowRightLineExtMIcon},
        {id:'accounts', title:'Счета', icon:WalletMIcon},
        {id:'statement', title:'Выписка', icon:DownloadMIcon},
        {id:'services', title:'Все действия', icon:DotsHorizontalMIcon},
    ];
    const accountLinks=<><div className='bank-account-services'>
        <a href={demo('accounts')}><WalletMIcon/><span>Счета</span><ChevronRightMIcon/></a>
        <a href={demo('cards')}><PlusMIcon/><span>Бизнес-карты<small>Реквизиты и операции</small></span></a>
    </div><footer className='bank-balance-links'><a href={demo('accounts')}>Реквизиты</a><a href={demo('services')}>Тариф</a></footer></>;
    return <div className={boss?'bank-home bank-home--boss':'bank-home'}>
        <h1 className={mobile?'mobile-bank-title':'visually-hidden'}>{boss?'Альфа-Босс':mobile?'Альфа-Бизнес':'Главная Альфа-Бизнеса'}</h1>
        {boss && <BossHomeBrief feed={feed} group={companyCount > 1} analyticsHref={analyticsHref}/>}
        {!mobile && quickActions}
        {rateExample && <BankSignalExample layout={signalLayout} detail={false}/>}
        <section className='bank-account-overview' aria-label='Банковская сводка'><div className='bank-account-panels' data-example={rateExample || undefined}>
            <div className='bank-balance'>
                <span>{boss?'Демоостаток · ':''}{companyCount>1?`В ${companyCount} компаниях`:company}</span>
                <strong>2 524 550 000,00 <span>{boss?'₽':'RUB'}</span></strong>
                <small>10 800 570 344,95 RUB с овердрафтом</small>
                <p>4 000,00 CNY <span>·</span> 40 000,00 KZT</p>
                {!boss && accountLinks}
            </div>
            {boss ? <>
                <nav className='boss-bank-actions' aria-label='Быстрые действия банка'>
                    {bankShortcuts.map(({id,title,icon:Icon})=><a href={demo(id)} key={id}>
                        <span className='boss-bank-action-icon'><Icon aria-hidden='true'/></span><span>{title}</span>
                    </a>)}
                </nav>
                <details className='boss-bank-links'>
                    <summary>Счета и реквизиты</summary>{accountLinks}
                </details>
            </> : mobile && quickActions}
            {mobile
                ? <details className='bank-work mobile-bank-work'><summary>Дела в работе</summary>{workLinks}</details>
                : <div className='bank-work'><h2>Дела в работе</h2>{workLinks}</div>}
            {promo}
        </div></section>
        <nav className='bank-summary-tabs' aria-label='Сводка банка'><a href='#/' aria-current='page'>Сводка</a><a href={demo('accounts')}>{companyCount>1?'Остатки по компаниям':'Счета на главной'}</a><a href={demo('multibank')}>Мультибанк</a><a href={demo('metals')}>Металлы</a></nav>
        <section className="bank-requests-summary">
            <div><h2>Активные заявки</h2><p>Данные по заявкам недоступны.</p></div>
            <Button view="secondary" size={40} href={demo('requests')}>Посмотреть раздел</Button>
        </section>
    </div>;
}
export function BankServicePage({id,analyticsHref,children}:{id?:string;analyticsHref:string;children?:ReactNode}) {
    const mobile=useMobileLayout();
    const heading=useRef<HTMLHeadingElement>(null);
    useEffect(()=>{if(id==='settings') heading.current?.focus();},[id]);
    const operations=id==='operations';
    const title=operations&&mobile ? 'История операций'
        : bankItems.find(item=>item.id===id)?.title??({settings:'Настройки меню',multibank:'Мультибанк',metals:'Металлы'}[id??'']??'Все сервисы');
    return <div className='bank-service-page'>
        <a href='#/'>← На главную Альфа-Бизнеса</a>
        <h1 ref={heading} tabIndex={id==='settings'?-1:undefined}>{title}</h1>
        {children??(id==='services'
            ? <div className='bank-services'><a href={analyticsHref}><NavigationNewsMIcon/><span><strong>Новостная аналитика</strong><small>Новости, готовые разборы, помощник, календарь и отчёты</small></span><ChevronRightMIcon/></a></div>
            : <section className='bank-unavailable'>
                {operations?<ReceiptMIcon aria-hidden='true'/>:<OfficeMIcon aria-hidden='true'/>}
                <h2>Раздел не подключён</h2>
                <p>{operations?'История банковских операций недоступна в этой демоверсии.'
                    :'Для этого раздела нужны данные банковских систем. Сейчас доступна новостная аналитика.'}</p>
                <Button view='primary' size={48} href={analyticsHref}>Открыть новостную аналитику</Button>
            </section>)}
    </div>;
}
