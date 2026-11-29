import {Button} from '@alfalab/core-components/button';
import {useCallback,useEffect,useId,useLayoutEffect,useMemo,useRef,useState} from 'react';
import {createPortal} from 'react-dom';
import {IconButton} from '@alfalab/core-components/icon-button';
import {BellMIcon} from '@alfalab/icons-glyph/BellMIcon';
import {CrossMIcon} from '@alfalab/icons-glyph/CrossMIcon';
import {DocumentMIcon} from '@alfalab/icons-glyph/DocumentMIcon';
import {CalendarLineMIcon} from '@alfalab/icons-glyph/CalendarLineMIcon';
import {NavigationChatMIcon as ChatMIcon} from '@alfalab/icons-glyph/NavigationChatMIcon';
import {NavigationNewsMIcon as NewspaperMIcon} from '@alfalab/icons-glyph/NavigationNewsMIcon';
import {CheckmarkMIcon} from '@alfalab/icons-glyph/CheckmarkMIcon';
import {useSession} from '../App';
import {api} from '../api';
import {CALENDAR_EVENTS} from '../calendar-data';
import {isReminderDue,reminderTime} from '../calendar-utils';
import {useCalendarReminders} from '../use-calendar-reminders';
import {REPORT_NOTIFICATIONS_CHANGED_EVENT,preparedReportNotifications,readPreparedReport,reportNotificationScope} from '../report-notifications';
import {importantNewsNotifications,isUnreadNotification,mergeCenterNotifications,notificationReadKey,notificationScope,notificationVersion,parseReadNotifications,type CenterNotification} from '../notification-center-model';
import type {ReportSnapshot} from '../report-snapshot';
import {buildReportBrief,hasReportContent} from '../report-brief';
import './notification-center.css';

const dateLabel=(at:string)=>new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}).format(new Date(at));

/** Header-owned, read-only polling continues when the user leaves a long-running analysis. */
export function NotificationCenter({aggregate=false}:{aggregate?:boolean}) {
    const {me}=useSession();
    const scope=notificationScope(me),readKey=notificationReadKey(scope);
    const {reminders,now}=useCalendarReminders();
    const [open,setOpen]=useState(false),[filter,setFilter]=useState<'all'|'unread'>('all');
    const [remote,setRemote]=useState<{scope:string;items:CenterNotification[];loaded:boolean;error:boolean}>({scope,items:[],loaded:false,error:false});
    const [revision,setRevision]=useState(0),[localRevision,setLocalRevision]=useState(0);
    const [read,setRead]=useState(()=>{try{return parseReadNotifications(localStorage.getItem(readKey));}catch{return new Set<string>();}});
    const trigger=useRef<HTMLButtonElement>(null),panel=useRef<HTMLDivElement>(null),heading=useRef<HTMLHeadingElement>(null);
    const panelId=useId(),titleId=useId();
    const [position,setPosition]=useState({top:72,left:16,width:380,maxHeight:480});
    const close=useCallback((restore=false)=>{setOpen(false);if(restore)trigger.current?.focus();},[]);

    useEffect(()=>{
        let timer:number|undefined,active=true,inFlight=false;
        const controller=new AbortController();
        const refresh=async()=>{
            if(!active||aggregate||inFlight||document.visibilityState==='hidden')return;
            inFlight=true;
            const [notifications,backdrop]=await Promise.allSettled([api.notifications(controller.signal),api.backdrop(controller.signal)]);
            if(!active||controller.signal.aborted)return;
            const jobs=notifications.status==='fulfilled'&&notifications.value&&Array.isArray(notifications.value.items)?notifications.value.items:null;
            const news=backdrop.status==='fulfilled'&&backdrop.value&&Array.isArray(backdrop.value.entries)?importantNewsNotifications(backdrop.value.entries):null;
            setRemote(previous=>({scope,loaded:true,error:jobs===null||news===null,
                items:mergeCenterNotifications(jobs??(previous.scope===scope?previous.items.filter(item=>item.kind!=='news'):[]),news??(previous.scope===scope?previous.items.filter(item=>item.kind==='news'):[]))}));
            inFlight=false;
            timer=window.setTimeout(()=>void refresh(),jobs?.some(item=>item.status==='preparing')?5_000:30_000);
        };
        const onVisible=()=>{if(document.visibilityState==='visible'){window.clearTimeout(timer);void refresh();}};
        const onNavigate=()=>{close();window.clearTimeout(timer);void refresh();};
        void refresh();window.addEventListener('focus',onVisible);document.addEventListener('visibilitychange',onVisible);window.addEventListener('hashchange',onNavigate);
        return()=>{active=false;controller.abort();window.clearTimeout(timer);window.removeEventListener('focus',onVisible);document.removeEventListener('visibilitychange',onVisible);window.removeEventListener('hashchange',onNavigate);};
    },[scope,aggregate,me.mode,revision,close]);

    useEffect(()=>{
        const sync=()=>{try{setRead(parseReadNotifications(localStorage.getItem(readKey)));}catch{}setLocalRevision(value=>value+1);};
        window.addEventListener('storage',sync);window.addEventListener(REPORT_NOTIFICATIONS_CHANGED_EVENT,sync);
        return()=>{window.removeEventListener('storage',sync);window.removeEventListener(REPORT_NOTIFICATIONS_CHANGED_EVENT,sync);};
    },[readKey]);
    useLayoutEffect(()=>{
        if(!open)return;
        const locate=()=>{const rect=trigger.current?.getBoundingClientRect();if(!rect)return;const width=Math.min(392,window.innerWidth-24),top=rect.bottom+10;setPosition({top,left:Math.max(12,Math.min(rect.right-width,window.innerWidth-width-12)),width,maxHeight:Math.max(160,window.innerHeight-top-16)});};
        locate();heading.current?.focus();window.addEventListener('resize',locate);window.addEventListener('scroll',locate,true);
        const outside=(event:Event)=>{const target=event.target as Node;if(!panel.current?.contains(target)&&!trigger.current?.contains(target))close();};
        const escape=(event:KeyboardEvent)=>{if(event.key==='Escape'){event.preventDefault();close(true);}};
        document.addEventListener('pointerdown',outside);document.addEventListener('focusin',outside);document.addEventListener('keydown',escape);
        return()=>{window.removeEventListener('resize',locate);window.removeEventListener('scroll',locate,true);document.removeEventListener('pointerdown',outside);document.removeEventListener('focusin',outside);document.removeEventListener('keydown',escape);};
    },[open,close]);

    const downloadRequest = useRef<AbortController>();
    const [downloadingId, setDownloadingId] = useState<string|null>(null);
    const [downloadError, setDownloadError] = useState('');
    useEffect(() => () => downloadRequest.current?.abort(), [scope]);
    const reportScope = reportNotificationScope(me);
    const reports=useMemo(()=>preparedReportNotifications<ReportSnapshot>(reportScope, snapshot =>
        hasReportContent(buildReportBrief(snapshot.items, snapshot.insights, snapshot.synthesis, snapshot.failed, snapshot.profile))).map(item=>({...item,id:`report:${item.id}`,kind:'report' as const,status:'ready' as const})),[reportScope,localRevision]);
    const calendar:CenterNotification[]=CALENDAR_EVENTS.filter(event=>reminders[event.id]&&isReminderDue(event,reminders[event.id],now)).map(event=>({id:`calendar:${event.id}:${reminders[event.id].signature}`,kind:'calendar',status:'ready',title:'Напоминание о событии',description:event.title,occurred_at:new Date(reminderTime(event,reminders[event.id].offset)).toISOString(),href:`#/calendar/${event.id}`}));
    const items=aggregate?[]:mergeCenterNotifications(remote.scope===scope?remote.items:[],reports,calendar);
    const unread=items.filter(item=>isUnreadNotification(item,read)).length;
    const visible=filter==='unread'?items.filter(item=>isUnreadNotification(item,read)):items;
    const markRead=(entries:CenterNotification[])=>{const next=new Set(read);entries.filter(item=>item.status!=='preparing').forEach(item=>next.add(notificationVersion(item)));setRead(next);try{localStorage.setItem(readKey,JSON.stringify([...next].slice(-200)));}catch{/* In-memory marks still work for this session. */}};
    async function downloadReport(item: CenterNotification) {
        if (downloadRequest.current) return;
        const controller = new AbortController();
        downloadRequest.current = controller;
        setDownloadingId(item.id);
        setDownloadError('');
        try {
            const id = new URLSearchParams(item.href.split('?')[1]).get('prepared') ?? '';
            const snapshot = readPreparedReport<ReportSnapshot>(reportScope, id);
            if (!snapshot) {
                setDownloadError('Отчёт больше недоступен в этой вкладке. Подготовьте его заново.');
                return;
            }
            const brief = buildReportBrief(snapshot.items, snapshot.insights, snapshot.synthesis, snapshot.failed, snapshot.profile);
            const {downloadReportPdf} = await import('../report-pdf');
            await downloadReportPdf(snapshot, brief, controller.signal);
            if (!controller.signal.aborted) {
                markRead([item]);
                close(true);
            }
        } catch {
            if (!controller.signal.aborted) setDownloadError('Не удалось скачать PDF. Обновите страницу и нажмите на отчёт ещё раз.');
        } finally {
            downloadRequest.current = undefined;
            if (!controller.signal.aborted) setDownloadingId(null);
        }
    }

    function notificationRow(item: CenterNotification) {
        const Icon = item.kind === 'calendar' ? CalendarLineMIcon : item.kind === 'news' ? NewspaperMIcon : item.kind === 'answer' ? ChatMIcon : DocumentMIcon;
        const unreadItem = isUnreadNotification(item, read);
        const isReport = item.kind === 'report' && item.status === 'ready';
        const content = <>
            <span className={`notification-center-icon kind-${item.kind}`}><Icon aria-hidden='true'/></span>
            <span className='notification-center-copy'>
                <span className='notification-center-item-title'>{item.title}{unreadItem && <span className='notification-center-unread-dot' aria-label='Не прочитано'/>}</span>
                <span className='notification-center-description'>{item.description}</span>
                <span className='notification-center-meta'>
                    {item.status === 'preparing' ? <span className='notification-center-pending'>Готовится</span>
                        : item.status === 'error' ? <span>Нужна повторная попытка</span>
                        : item.context && <span>{downloadingId === item.id ? 'Готовим PDF…' : item.context}</span>}
                    <time dateTime={item.occurred_at}>{dateLabel(item.occurred_at)}</time>
                </span>
            </span>
        </>;
        return <li key={item.id} className={`${unreadItem ? 'is-unread ' : ''}is-${item.status}`}>
            {isReport ? <button className='notification-report-download' type='button' aria-disabled={downloadingId !== null} onClick={() => void downloadReport(item)}>{content}</button>
                : <a href={item.href} onClick={() => {markRead([item]); close();}}>{content}</a>}
        </li>;
    }
    const loading=!aggregate&&(remote.scope!==scope||!remote.loaded);
    const failed=!aggregate&&remote.scope===scope&&remote.error;
    return <div className='notification-center'>
        <span className='notification-center-trigger'><IconButton ref={trigger} icon={BellMIcon} size={40} aria-label={unread?`Уведомления: непрочитано ${unread}`:'Уведомления'} aria-haspopup='dialog' aria-expanded={open} aria-controls={open?panelId:undefined} onClick={()=>{if(!open)setRevision(value=>value+1);setOpen(value=>!value);}}/>{unread>0&&<span className='notification-center-count' aria-hidden='true'>{unread>9?'9+':unread}</span>}</span>
        {open&&createPortal(<div ref={panel} id={panelId} className='notification-center-panel' role='dialog' aria-labelledby={titleId} style={{top:position.top,left:position.left,width:position.width,maxHeight:position.maxHeight}}>
            <header className='notification-center-header'><div><h2 ref={heading} tabIndex={-1} id={titleId}>Уведомления</h2><p>{aggregate?'Мои компании':me.company}</p></div><IconButton icon={CrossMIcon} size={32} aria-label='Закрыть уведомления' onClick={()=>close(true)}/></header>
            {!aggregate&&<div className='notification-center-toolbar'><div role='group' aria-label='Показать уведомления'><button type='button' aria-pressed={filter==='all'} onClick={()=>setFilter('all')}>Все</button><button type='button' aria-pressed={filter==='unread'} onClick={()=>setFilter('unread')}>Непрочитанные{unread>0&&<span>{unread}</span>}</button></div><button type='button' className='notification-center-read-all' disabled={!unread} onClick={()=>markRead(items)} aria-label='Прочитать все уведомления'><CheckmarkMIcon aria-hidden='true'/></button></div>}
            <div className='notification-center-content'>
                {downloadError && <div className='notification-center-error' role='alert'>{downloadError}</div>}
                {failed&&<div className='notification-center-error' role='status'><span>{items.length?'Не удалось обновить список':'Не удалось загрузить уведомления'}</span><Button type='button' view='secondary' size={40} onClick={()=>setRevision(value=>value+1)}>Повторить</Button></div>}
                {aggregate?<div className='notification-center-empty'><BellMIcon aria-hidden='true'/><h3>Уведомления для компании</h3><p>Выберите компанию в шапке, чтобы увидеть готовые разборы и её события.</p></div>:loading&&!items.length?<div className='notification-center-loading' role='status'>Загружаем уведомления…</div>:visible.length?<ul className='notification-center-list'>{visible.map(notificationRow)}</ul>:!failed?<div className='notification-center-empty'><BellMIcon aria-hidden='true'/><h3>{filter==='unread'?'Всё прочитано':'Пока нет уведомлений'}</h3><p>{filter==='unread'?'Новые результаты и важные события появятся здесь.':'Сообщим здесь, когда разбор или отчёт будет готов. Здесь же появятся важные новости и напоминания.'}</p></div>:null}
            </div>
            <a className='notification-center-footer' href='#/subscriptions' onClick={()=>close()}>Настроить подписки на новости</a>
            {!aggregate&&<footer className='notification-center-footer'>Только для выбранной компании и роли</footer>}
        </div>,document.body)}
    </div>;
}
