import { useEffect, useRef, type MouseEvent, type ReactNode } from 'react';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { CoinCoinArrowRightLineExtMIcon } from '@alfalab/icons-glyph/CoinCoinArrowRightLineExtMIcon';
import { ClockLineMIcon } from '@alfalab/icons-glyph/ClockLineMIcon';
import { DotsHorizontalMIcon } from '@alfalab/icons-glyph/DotsHorizontalMIcon';
import { BellMIcon } from '@alfalab/icons-glyph/BellMIcon';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { SettingsLineMIcon } from '@alfalab/icons-glyph/SettingsLineMIcon';
import { bankItems, analyticsItems, secondaryAnalyticsItems, bankMenuSettingsHref } from './BankShell';

const moreItems = [
    ...analyticsItems.filter(item => ['analytics','news','saved','calendar','report'].includes(item.id)),
    ...secondaryAnalyticsItems,
    {id:'subscriptions', title:'Подписки и уведомления', icon:BellMIcon},
];

interface Props {
    page: string;
    bankPage?: string;
    historyPage: boolean;
    all: boolean;
    overviewHref: string;
    open: boolean;
    onToggle: (open: boolean) => void;
    onRequireCompany: (page: string, title: string) => void;
    backgroundControl: ReactNode;
}

export function MobileAppNavigation({page, bankPage, historyPage, all, overviewHref, open, onToggle, onRequireCompany, backgroundControl}: Props) {
    const panel = useRef<HTMLDialogElement>(null);
    const trigger = useRef<HTMLButtonElement>(null);
    useEffect(() => {
        if (!open || !panel.current) return;
        const dialog = panel.current;
        dialog.showModal();
        const previousOverflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        return () => {
            dialog.close();
            document.body.style.overflow = previousOverflow;
            trigger.current?.focus({preventScroll:true});
        };
    }, [open]);
    function follow(event: MouseEvent<HTMLAnchorElement>, id: string, title: string) {
        onToggle(false);
        if (all) {
            event.preventDefault();
            onRequireCompany(id, title);
        }
    }
    const overview = page === 'analytics' || page === 'companies';
    const payments = page === 'bank' && bankPage === 'payment';
    const operations = page === 'bank' && bankPage === 'operations';
    const moreCurrent = overview || moreItems.some(item => item.id === page) || page === 'bank-material' ||
        (page === 'bank' && !payments && !operations);
    return <>
        <nav className="mobile-app-dock mk-dock" aria-label="Основные разделы">
            <a href="#/" aria-current={page === '' ? 'page' : undefined}><NavigationHomeMIcon aria-hidden="true"/>Главная</a>
            <a href="#/bank/payment" aria-current={payments ? 'page' : undefined}><CoinCoinArrowRightLineExtMIcon className="mk-dock-payment-icon" aria-hidden="true"/>Платежи</a>
            <a href="#/assistant" className="mk-dock-accent" onClick={event=>follow(event,'assistant','Помощник')}
                aria-current={page === 'assistant' && !historyPage ? 'page' : undefined}>
                <span className="mk-dock-accent-icon" aria-hidden="true"><img src="/assets/ui5/assistant-dock-orb.webp" width="48" height="48" alt="" /></span>
                Помощник
            </a>
            <a href="#/assistant?history=1" onClick={event=>follow(event,'assistant?history=1','История диалогов')}
                aria-current={historyPage ? 'page' : undefined}><ClockLineMIcon aria-hidden="true"/>История</a>
            <button type="button" ref={trigger} aria-haspopup="dialog" aria-expanded={open} aria-current={moreCurrent ? 'true' : undefined} onClick={()=>onToggle(true)}><DotsHorizontalMIcon className="mk-dock-more-icon" aria-hidden="true"/>Ещё</button>
        </nav>
        {open && <dialog className="mobile-app-more" ref={panel} aria-labelledby="mobile-more-title"
            onCancel={event=>{event.preventDefault();onToggle(false);}}
            onClick={event=>{if(event.target===panel.current)onToggle(false);}}>
            <div className="mobile-sheet-content">
                <header><h2 id="mobile-more-title">Все разделы</h2><button autoFocus type="button" aria-label="Закрыть меню" onClick={()=>onToggle(false)}><CrossMIcon/></button></header>
                <nav aria-label="Инструменты аналитики">{moreItems.map(({id,title,icon:Icon}) => {
                    const isOverview = id === 'analytics';
                    return <a key={id} href={isOverview ? overviewHref : '#/'+id}
                        aria-current={(isOverview ? overview : id===page) ? 'page' : undefined}
                        onClick={event=>isOverview ? onToggle(false) : follow(event,id,title)}>
                        <Icon aria-hidden="true"/>{isOverview ? 'Сводка' : title}
                    </a>;
                })}</nav>
                <details><summary>Разделы банка</summary><nav aria-label="Сервисы банка">{bankItems.filter(item=>item.id!=='payment').map(({id,title,icon:Icon})=>
                    <a key={id} href={'#/bank/'+id} onClick={()=>onToggle(false)}><Icon/>{title}</a>
                )}</nav></details>
                <div className="mobile-sheet-settings"><a href={bankMenuSettingsHref} onClick={()=>onToggle(false)}><SettingsLineMIcon/>Настройки меню</a>{backgroundControl}</div>
            </div>
        </dialog>}
    </>;
}
