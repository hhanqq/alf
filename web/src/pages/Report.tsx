import {canGenerate} from '../runtime-mode';
import {ModeRequirement} from '../components/ModeRequirement';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { useMobileLayout } from '../use-mobile-layout';
import { Checkbox } from '@alfalab/core-components/checkbox';

import { useSession } from '../App';
import { api, UnauthorizedError, type FeedItem, type InsightView, type Profile, type CollectionView, type CollectionTurn } from '../api';
import { isReportPeriodValid, REPORT_FEED_LIMIT, reportDate, reportDay, selectReportItems } from '../report-utils';
import {CollectionSelection} from '../components/CollectionSelection';
import {ReportBrief} from '../components/ReportBrief';
import { buildReportBrief, REPORT_ANALYSIS_LIMIT } from '../report-brief';
import {collectionCount,collectionHref,newRequestId,sameStorySet} from '../collection';
import { readPreparedReport, rememberPreparedReport, reportNotificationScope } from '../report-notifications';
import '../collection.css';
import '../report.css';
import '../profile-report.css';
import '../secondary-scanability.css';

type ReportDataset = {
    key: string;
    items: FeedItem[];
    profile: Profile;
    loadedAt: string;
    profileWarning: string | null;
};
type ReportSnapshot = {
    key: string;
    company: string;
    companyId: string;
    role: string;
    from: string;
    to: string;
    readyOnly: boolean;
    loadedAt: string;
    preparedAt: string;
    profile: Profile;
    profileWarning: string | null;
    received: number;
    invalidDates: number;
    items: FeedItem[];
    insights: Record<number, InsightView>;
    failed: number[];
    synthesis?: CollectionTurn;
    datasetItems?: FeedItem[];
    excludedIds?: number[];
    collectionContext?: { id: number; title: string; story_ids: number[]; created_at: string; updated_at: string };
};

const errorText = (error: unknown) => error instanceof Error ? error.message : 'Не удалось получить данные';

/** Preparing/printing reuses existing insights. Only explicit discussion starts collection synthesis. */
export function ReportPage({collectionId}:{collectionId?:number}) {
    const { me, profile: sessionProfile,openModeSelection } = useSession();
    const live=canGenerate(me);
    const mobile=useMobileLayout();
    const sessionKey = reportNotificationScope(me);
    const preparedId = new URLSearchParams(window.location.hash.split('?')[1] ?? '').get('prepared');
    const [dataset, setDataset] = useState<ReportDataset | null>(null);
    const [from, setFrom] = useState('');
    const [to, setTo] = useState('');
    const [readyOnly, setReadyOnly] = useState(false);
    const [loading, setLoading] = useState(true);
    const [building, setBuilding] = useState(false);
    const [progress, setProgress] = useState({ done: 0, total: 0 });
    const [error, setError] = useState<string | null>(null);
    const [snapshotNotice, setSnapshotNotice] = useState('');
    const [snapshot, setSnapshot] = useState<ReportSnapshot | null>(null);
    const [printing, setPrinting] = useState(false);
    const [collection,setCollection]=useState<CollectionView|null>(null),[excluded,setExcluded]=useState<number[]>([]),[discussing,setDiscussing]=useState(false),[includeSynthesis,setIncludeSynthesis]=useState(true),[discussionError,setDiscussionError]=useState('');
    const createAttempt=useRef<{signature:string;id:string}|null>(null);
    const revision = useRef(0);
    const activeKey = useRef(sessionKey);
    activeKey.current = sessionKey;
    const profileRef = useRef(sessionProfile);
    profileRef.current = sessionProfile;

    const load = useCallback(async () => {
        const request = ++revision.current;
        setLoading(true);
        setBuilding(false);
        setDataset(null);
        setSnapshot(null);
        setError(null);setSnapshotNotice('');setCollection(null);setExcluded([]);
        try {
            if (preparedId) {
                const restored = readPreparedReport<ReportSnapshot>(sessionKey, preparedId);
                if (restored && restored.companyId === me.company_id) {
                    const originalItems = restored.datasetItems ?? restored.items;
                    setDataset({ key: sessionKey, items: originalItems, profile: restored.profile, loadedAt: restored.loadedAt, profileWarning: restored.profileWarning });
                    setFrom(restored.from); setTo(restored.to); setReadyOnly(restored.readyOnly);
                    setExcluded(restored.excludedIds ?? originalItems.filter(item => !restored.items.some(selected => selected.story_id === item.story_id)).map(item => item.story_id));
                    setIncludeSynthesis(Boolean(restored.synthesis));
                    if (restored.collectionContext) setCollection({ ...restored.collectionContext, items: restored.items, turns: restored.synthesis ? [restored.synthesis] : [] });
                    setSnapshot(restored);
                    setSnapshotNotice('Открыт подготовленный снимок. Состав и материалы сохранены на момент подготовки в этой вкладке.');
                    return;
                }
                setSnapshotNotice('Этот снимок отчёта недоступен в текущей вкладке или контексте компании. Подготовьте отчёт заново.');
            }
            const savedCollection=collectionId?await api.collection(collectionId):null;
            if(request!==revision.current||activeKey.current!==sessionKey)return;
            const [feedResult, profileResult] = await Promise.allSettled([savedCollection?Promise.resolve(savedCollection.items):api.feed(REPORT_FEED_LIMIT, 'all'), api.profile()]);
            if (request !== revision.current || activeKey.current !== sessionKey) return;
            setCollection(savedCollection);
            if (feedResult.status === 'rejected') throw feedResult.reason;
            if (profileResult.status === 'rejected' && profileResult.reason instanceof UnauthorizedError) throw profileResult.reason;
            const profile = profileResult.status === 'fulfilled' ? profileResult.value : profileRef.current;
            if (profile.company_id !== me.company_id) throw new Error('Контекст компании изменился. Обновите страницу и войдите снова.');
            const items = feedResult.value ?? [];
            const days = items.map(item => reportDay(item.published_at)).filter((day): day is string => day !== null).sort();
            const today = new Date().toISOString().slice(0, 10);
            // Start with the actual available date span, not an assumed business default period.
            setFrom(days[0] ?? today);
            setTo(days[days.length - 1] ?? today);
            setReadyOnly(false);
            setDataset({
                key: sessionKey, items, profile, loadedAt: new Date().toISOString(),
                profileWarning: profileResult.status === 'rejected' ? 'Не удалось повторно получить профиль. Использован профиль текущей сессии; время его обновления неизвестно.' : null,
            });
        } catch (reason) {
            if (request === revision.current && activeKey.current === sessionKey) setError(errorText(reason));
        } finally {
            if (request === revision.current && activeKey.current === sessionKey) setLoading(false);
        }
    }, [sessionKey, me.company_id,collectionId,preparedId]);

    useEffect(() => {
        void load();
        return () => { revision.current += 1; };
    }, [load]);

    const currentDataset = dataset?.key === sessionKey ? dataset : null;
    const validPeriod = isReportPeriodValid(from, to);
    const candidates = useMemo(() => selectReportItems(currentDataset?.items ?? [], from, to, readyOnly), [currentDataset, from, to, readyOnly]);
    const selected=useMemo(()=>candidates.filter(item=>!excluded.includes(item.story_id)),[candidates,excluded]);
    const selectedKey=selected.map(item=>item.story_id).join(',');
    const collectionMatches=Boolean(collection&&sameStorySet(selected.map(item=>item.story_id),collection.story_ids));
    const synthesis=collectionMatches&&includeSynthesis?collection?.turns?.find(turn=>turn.status==='done'&&turn.response):undefined;
    const currentSnapshot = snapshot?.key === sessionKey ? snapshot : null;
    const brief = useMemo(() => currentSnapshot
        ? buildReportBrief(currentSnapshot.items, currentSnapshot.insights, currentSnapshot.synthesis)
        : null, [currentSnapshot]);
    const hasAnalysis = Boolean(brief && (brief.entries.length || brief.summary));
    const changed = currentSnapshot !== null && (currentSnapshot.from !== from || currentSnapshot.to !== to || currentSnapshot.readyOnly !== readyOnly || currentSnapshot.items.map(item=>item.story_id).join(',')!==selectedKey || currentSnapshot.synthesis?.id!==synthesis?.id);
    const preparedCount = selected.filter(item => item.insight_id != null).length;

    async function prepare() {
        if (!currentDataset || !validPeriod || !selected.length || building) return;
        const request = ++revision.current;
        const reportItems = [...selected];
        const existing = reportItems.filter(item => item.insight_id != null);
        const insights: Record<number, InsightView> = {};
        const failed: number[] = [];
        let cursor = 0;
        let completed = 0;
        let denied = false;
        setBuilding(true);
        setSnapshot(null);
        setError(null);
        setProgress({ done: 0, total: existing.length });
        try {
            // Bound parallel GETs so a long report does not overwhelm the running prototype.
            await Promise.all(Array.from({ length: Math.min(4, existing.length) }, async () => {
                while (cursor < existing.length && !denied && request === revision.current && activeKey.current === sessionKey) {
                    const item = existing[cursor++];
                    try {
                        const view = await api.insight(item.insight_id!);
                        if (view.story_id !== item.story_id || view.id !== item.insight_id) throw new Error('Получен разбор другого события');
                        insights[item.story_id] = view;
                    } catch (reason) {
                        if (reason instanceof UnauthorizedError) denied = true;
                        failed.push(item.story_id);
                    }
                    completed += 1;
                    if (request === revision.current && activeKey.current === sessionKey) setProgress({ done: completed, total: existing.length });
                }
            }));
            if (request !== revision.current || activeKey.current !== sessionKey) return;
            if (denied) throw new Error('Сессия истекла. Войдите снова, чтобы получить отчёт своей компании.');
            const prepared: ReportSnapshot = {
                key: sessionKey, company: me.company, companyId: me.company_id, role: me.role_title,
                from, to, readyOnly, loadedAt: currentDataset.loadedAt, preparedAt: new Date().toISOString(),
                profile: currentDataset.profile, profileWarning: currentDataset.profileWarning,
                received: currentDataset.items.length,
                invalidDates: currentDataset.items.filter(item => reportDay(item.published_at) === null).length,
                items: reportItems, insights, failed,synthesis,
                datasetItems: currentDataset.items, excludedIds: [...excluded],
                collectionContext: collection ? { id: collection.id, title: collection.title, story_ids: [...collection.story_ids], created_at: collection.created_at, updated_at: collection.updated_at } : undefined,
            };
            setSnapshot(prepared);
            try {
                rememberPreparedReport(sessionKey, prepared);
                setSnapshotNotice('Снимок доступен в центре уведомлений этой вкладки.');
            } catch {
                setSnapshotNotice('Отчёт готов на этой странице, но сохранить снимок для центра уведомлений не удалось.');
            }
        } catch (reason) {
            if (request === revision.current && activeKey.current === sessionKey) setError(errorText(reason));
        } finally {
            if (request === revision.current && activeKey.current === sessionKey) setBuilding(false);
        }
    }

    async function discuss(){
        if(!selected.length||discussing)return;
        if(collectionMatches&&collection){window.location.hash=collectionHref(collection.id);return;}
        if(!live)return;
        setDiscussing(true);setDiscussionError('');
        const request=revision.current;
        const signature=[...selected].map(item=>item.story_id).sort((a,b)=>a-b).join(',');
        if(createAttempt.current?.signature!==signature)createAttempt.current={signature,id:newRequestId()};
        try{
            const next=await api.createCollection(selected.map(item=>item.story_id),`Общий разбор · ${collectionCount(selected.length)}`,createAttempt.current!.id);
            if(activeKey.current===sessionKey&&request===revision.current)window.location.hash=`${collectionHref(next.id)}&start=1`;
        }catch(reason){if(activeKey.current===sessionKey&&request===revision.current)setDiscussionError(errorText(reason));}
        finally{if(activeKey.current===sessionKey&&request===revision.current)setDiscussing(false);}
    }

    async function printReport() {
        if (!hasAnalysis || changed || building || printing) return;
        setPrinting(true);
        try {
            await document.fonts.ready;
            window.print();
        } finally { setPrinting(false); }
    }

    return <div className='report-page'>
        <header className='report-page-heading'>
            <div>
                <a className='report-back' href='#/analytics'>← К сводке</a>
                <h1>Отчёт за период</h1>
                <p>Выберите события, получите общий вывод и сохраните отчёт.</p>
                <span className='report-company-label'>{me.company}</span>
            </div>
            <img className='report-object' src='/assets/ui5/report-object.png' alt='' aria-hidden='true' onError={event => { event.currentTarget.hidden = true; }} />
        </header>

        <section className='report-controls' aria-label='Параметры отчёта'>
            <div className='report-date-controls'>
                <label>С даты<input type='date' value={from} disabled={loading || building || discussing} aria-describedby='report-period-error' onChange={event => setFrom(event.target.value)} /></label>
                <label>По дату<input type='date' value={to} disabled={loading || building || discussing} aria-invalid={!loading && !validPeriod} aria-describedby='report-period-error' onChange={event => setTo(event.target.value)} /></label>
            </div>
            <span id='report-period-error' className='report-date-error' role='status'>{!loading && !validPeriod ? 'Укажите корректный период: начало не позже окончания.' : ''}</span>
            <Checkbox label='Только с готовым разбором' checked={readyOnly} disabled={loading || building || discussing} onChange={(_, payload) => setReadyOnly(payload.checked)} />
            <div className='report-control-actions'>
                <Button size={48} view='primary' loading={building} disabled={loading || building || discussing || !validPeriod || !selected.length} onClick={() => void prepare()}>Подготовить отчёт</Button>
                {(!mobile || live || collectionMatches) && <Button size={48} view='secondary' loading={discussing} disabled={(!live&&!collectionMatches)||loading||building||discussing||!validPeriod||!selected.length} onClick={()=>void discuss()}>{live?'Обсудить подборку':'Открыть готовую подборку'}</Button>}
                {(!mobile || currentSnapshot) && <Button size={48} view='secondary' disabled={!hasAnalysis || changed || building || loading || printing} onClick={() => void printReport()}>Печать / PDF</Button>}
                <Button size={40} view='text' disabled={loading || building || discussing} onClick={() => { if (preparedId) window.location.hash = collectionId ? `#/report?collection=${collectionId}` : '#/report'; else void load(); }}>Обновить</Button>
            </div>
            {!live&&<ModeRequirement me={me} onSwitch={openModeSelection}/>}
            {discussionError&&<p className='report-warning' role='alert'>{discussionError}</p>}
            <details className='u5-data-details report-help'><summary>О составе отчёта и PDF</summary><dl className='u5-reference-facts'>
                <div><dt>Материалы</dt><dd>В отчёт входят до {REPORT_ANALYSIS_LIMIT} приоритетных событий с готовой оценкой влияния. «Обсудить подборку» запускает общий анализ выбранных материалов.</dd></div>
                <div><dt>Период</dt><dd>Обе даты включены, время — UTC. У некоторых материалов передана дата получения вместо публикации.</dd></div>
                <div><dt>Скачать PDF</dt><dd>В PDF войдут показатели и возможное влияние, существенные условия и ссылки. Нажмите «Печать / PDF» и выберите «Сохранить в PDF».</dd></div>
            </dl></details>
        </section>

        {loading && <section className='report-status' role='status'><h2>Загружаем материалы…</h2></section>}
        {snapshotNotice && <p className='report-warning' role='status'>{snapshotNotice}</p>}
        {error && <section className='report-status report-status--error' role='alert'><h2>Не удалось получить все данные</h2><p>{error}</p><Button size={40} view='secondary' onClick={() => void (currentDataset ? prepare() : load())} disabled={building || loading}>Повторить</Button></section>}
        {currentDataset && !loading && <>
            <section className='report-coverage' aria-label='Состав отчёта'>
                <div><strong>{selected.length}</strong><span>событий</span></div>
                <div><strong>{preparedCount}</strong><span>готовых разборов</span></div>
                <p>Текущая подборка, не полный архив · до {REPORT_FEED_LIMIT} событий</p>
            </section>
            {currentDataset.profileWarning && <p className='report-warning'>{currentDataset.profileWarning}</p>}
        </>}
        {!loading && currentDataset && validPeriod && !candidates.length && <section className='report-status' role='status'><h2>Нет событий за этот период</h2><p>Измените даты{readyOnly ? ' или снимите фильтр готовых разборов' : ''}. Поиск выполняется в текущей подборке.</p></section>}
        {building && <section className='report-status' role='status' aria-live='polite'><h2>Собираем отчёт</h2><p>Получено разборов: {progress.done} из {progress.total}.</p></section>}
        {changed && <p className='report-warning' role='status'>Период или состав изменены. Подготовьте отчёт заново перед печатью.</p>}
        {currentDataset&&!loading&&validPeriod&&candidates.length>0&&<section className='report-selection'>
            <CollectionSelection title='Состав отчёта' items={candidates} value={selected.map(item=>item.story_id)} disabled={building||discussing} onChange={ids=>setExcluded(candidates.filter(item=>!ids.includes(item.story_id)).map(item=>item.story_id))}/>
        </section>}
        {collection&&collection.turns?.some(turn=>turn.status==='done')&&<section className='report-collection-summary'>
            <header><h2>Общий вывод по подборке</h2><Button view='secondary' size={40} href={collectionHref(collection.id)}>Продолжить обсуждение</Button></header>
            {collectionMatches?<><Checkbox label='Включить общий вывод в отчёт' checked={includeSynthesis} onChange={(_,payload)=>setIncludeSynthesis(payload.checked)}/><p className='report-muted'>Основания зафиксированы при создании обсуждения. Материалы не обновляются автоматически.</p></>:<p className='report-warning'>Состав изменён. Общий вывод относится к прежнему набору событий и не войдёт в этот отчёт. Для выбранных событий начните новое обсуждение.</p>}
        </section>}
        {currentSnapshot && brief ? <>
            {currentSnapshot.failed.length > 0 && <p className='report-warning' role='status'>Не загрузилось разборов: {currentSnapshot.failed.length}. Повторите подготовку, чтобы попробовать снова.</p>}
            {hasAnalysis ? <>
                <section className='report-screen-summary' role='status'><div><h2>{changed ? 'Предыдущий отчёт' : 'Отчёт готов'}</h2><p>{reportDate(currentSnapshot.from)} — {reportDate(currentSnapshot.to)} · {brief.entries.length > 0 ? `в отчёте ${brief.entries.length} из ${brief.selectedCount} событий` : 'общий вывод по подборке'}</p></div><a href='#/news'>К событиям →</a></section>
                <details className='report-preview-details'><summary>Посмотреть отчёт</summary><ReportBrief snapshot={currentSnapshot} brief={brief} /></details>
            </> : <section className='report-status' role='status'>
                <h2>Пока нет оценки влияния</h2>
                <p>Выберите даты или события с готовыми разборами, чтобы собрать отчёт.</p>
            </section>}
        </> : null}
    </div>;
}

export const Report = ReportPage;
export default ReportPage;
