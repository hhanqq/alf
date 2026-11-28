import { useEffect, useRef, type MouseEvent, type ReactNode } from 'react';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { NavigationHistoryMIcon } from '@alfalab/icons-glyph/NavigationHistoryMIcon';
import { BurgerMIcon } from '@alfalab/icons-glyph/BurgerMIcon';
import { BellMIcon } from '@alfalab/icons-glyph/BellMIcon';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { SettingsLineMIcon } from '@alfalab/icons-glyph/SettingsLineMIcon';
import { bankItems, analyticsItems, secondaryAnalyticsItems, bankMenuSettingsHref } from './BankShell';

const moreItems = [
    ...analyticsItems.filter(item => ['saved','assistant','calendar','report'].includes(item.id)),
    ...secondaryAnalyticsItems,
    {id:'subscriptions', title:'Подписки и уведомления', icon:BellMIcon},
];

interface Props {
    page: string;
    all: boolean;
    overviewHref: string;
    open: boolean;
    onToggle: (open: boolean) => void;
    onRequireCompany: (page: string, title: string) => void;
    backgroundControl: ReactNode;
}

export function MobileAppNavigation({page, all, overviewHref, open, onToggle, onRequireCompany, backgroundControl}: Props) {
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
    const moreCurrent = moreItems.some(item => item.id === page) || page === 'bank-material';
    return <>
        <nav className="mobile-app-dock mk-dock" aria-label="Основные разделы">
            <a href="#/" aria-current={page === '' || page === 'bank' ? 'page' : undefined}><NavigationHomeMIcon aria-hidden="true"/>Банк</a>
            <a href={overviewHref} aria-current={overview ? 'page' : undefined}><NavigationNewsMIcon aria-hidden="true"/>Сводка</a>
            <a href="#/news" onClick={e=>follow(e,'news','События')} aria-current={page === 'news' ? 'page' : undefined}><NavigationHistoryMIcon aria-hidden="true"/>События</a>
            <button type="button" ref={trigger} aria-haspopup="dialog" aria-expanded={open} aria-current={moreCurrent ? 'true' : undefined} onClick={()=>onToggle(true)}><BurgerMIcon aria-hidden="true"/>Ещё</button>
        </nav>
        {open && <dialog className="mobile-app-more" ref={panel} aria-labelledby="mobile-more-title"
            onCancel={event=>{event.preventDefault();onToggle(false);}}
            onClick={event=>{if(event.target===panel.current)onToggle(false);}}>
            <div className="mobile-sheet-content">
                <header><h2 id="mobile-more-title">Все разделы</h2><button autoFocus type="button" aria-label="Закрыть меню" onClick={()=>onToggle(false)}><CrossMIcon/></button></header>
                <nav aria-label="Инструменты аналитики">{moreItems.map(({id,title,icon:Icon})=>
                    <a key={id} href={'#/'+id} aria-current={id===page?'page':undefined} onClick={e=>follow(e,id,title)}><Icon/>{title}</a>
                )}</nav>
                <details><summary>Разделы банка</summary><nav aria-label="Сервисы банка">{bankItems.map(({id,title,icon:Icon})=>
                    <a key={id} href={'#/bank/'+id} onClick={()=>onToggle(false)}><Icon/>{title}</a>
                )}</nav></details>
                <div className="mobile-sheet-settings"><a href={bankMenuSettingsHref} onClick={()=>onToggle(false)}><SettingsLineMIcon/>Настройки меню</a>{backgroundControl}</div>
            </div>
        </dialog>}
    </>;
}
