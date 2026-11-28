import {canGenerate} from '../runtime-mode';
import {ModeRequirement} from '../components/ModeRequirement';
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { Button } from '@alfalab/core-components/button';
import { useMobileLayout } from '../use-mobile-layout';
import { Checkbox } from '@alfalab/core-components/checkbox';
import { ChevronDownMIcon } from '@alfalab/icons-glyph/ChevronDownMIcon';

import { useSession } from '../App';
import { api, UnauthorizedError, type Claim, type FeedItem, type InsightView, type Profile, type CollectionView, type CollectionTurn } from '../api';
import { isReportPeriodValid, REPORT_FEED_LIMIT, reportDate, reportDay, reportScore, reportWebUrl, selectReportItems } from '../report-utils';
import { displaySourceName } from '../components/SourceLogo';
import {CollectionSelection} from '../components/CollectionSelection';
import {collectionSections} from '../components/CollectionAnswer';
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
        if (!currentSnapshot || changed || building || printing) return;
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
                {(!mobile || currentSnapshot) && <Button size={48} view='secondary' disabled={!currentSnapshot || changed || building || loading || printing} onClick={() => void printReport()}>Печать / PDF</Button>}
                <Button size={40} view='text' disabled={loading || building || discussing} onClick={() => { if (preparedId) window.location.hash = collectionId ? `#/report?collection=${collectionId}` : '#/report'; else void load(); }}>Обновить</Button>
            </div>
            {!live&&<ModeRequirement me={me} onSwitch={openModeSelection}/>}
            {discussionError&&<p className='report-warning' role='alert'>{discussionError}</p>}
            <details className='u5-data-details report-help'><summary>О составе отчёта и PDF</summary><dl className='u5-reference-facts'>
                <div><dt>Материалы</dt><dd>До {REPORT_FEED_LIMIT} событий текущей подборки. При подготовке документа используем готовые разборы. «Обсудить подборку» отдельно запускает общий анализ выбранных материалов.</dd></div>
                <div><dt>Период</dt><dd>Обе даты включены, время — UTC. У некоторых материалов передана дата получения вместо публикации.</dd></div>
                <div><dt>Скачать PDF</dt><dd>Нажмите «Печать / PDF» и выберите «Сохранить в PDF» в окне браузера.</dd></div>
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
        {currentSnapshot ? <>
            {currentSnapshot.failed.length > 0 && <p className='report-warning' role='status'>Не загружено разборов: {currentSnapshot.failed.length}. Публикации включены в отчёт без них. Повторите подготовку или распечатайте доступные материалы.</p>}
            <section className='report-screen-summary' role='status'><div><h2>{changed ? 'Предыдущий отчёт' : 'Отчёт готов'}</h2><p>{reportDate(currentSnapshot.from)} — {reportDate(currentSnapshot.to)} · событий: {currentSnapshot.items.length}</p></div><a href='#/news'>К событиям →</a></section>
            {Object.values(currentSnapshot.insights).some(view => /stub/i.test(view.insight.model ?? '')) && <p className='report-muted report-demo-note'>В отчёте есть разборы по шаблону. Их выводы требуют проверки.</p>}
            <details className='report-preview-details'><summary>Посмотреть отчёт</summary><ReportDocument snapshot={currentSnapshot} prefix='report-screen' /></details>
            {createPortal(<div id='analytics-report-print'><ReportDocument snapshot={currentSnapshot} prefix='report-print' print /></div>, document.body)}
        </> : null}
    </div>;
}

function ReportDocument({ snapshot, prefix, print = false }: { snapshot: ReportSnapshot; prefix: string; print?: boolean }) {
    const mobile = useMobileLayout();
    const [allExpanded, setAllExpanded] = useState(false);
    const loadedCount = Object.keys(snapshot.insights).length;
    const missingCount = snapshot.items.filter(item => item.insight_id == null).length;
    const stubCount = Object.values(snapshot.insights).filter(view => /stub/i.test(view.insight.model ?? '')).length;
    return <article className='report-document' aria-label='Подготовленный отчёт'>
        <header className='report-document-heading'>
            <span className='report-eyebrow'>Альфа-Бизнес · Новостная аналитика</span>
            <h2>События и влияние на компанию</h2>
            <p className='report-document-company'>{snapshot.company}</p>
            <p>{reportDate(snapshot.from)} — {reportDate(snapshot.to)} · включительно, UTC</p>
            <dl className='report-document-meta'>
                <div><dt>Компания</dt><dd>{snapshot.companyId}</dd></div>
                <div><dt>Контекст отбора</dt><dd>{snapshot.role}</dd></div>
                <div><dt>Материалы получены</dt><dd>{reportDate(snapshot.loadedAt, true)}</dd></div>
                <div><dt>Отчёт подготовлен</dt><dd>{reportDate(snapshot.preparedAt, true)}</dd></div>
            </dl>
        </header>
        {print ? <ReportScope snapshot={snapshot} loadedCount={loadedCount} missingCount={missingCount} stubCount={stubCount} /> : <section className='report-scan-scope' aria-label='Состав отчёта'>
            <dl className='report-scan-counts'><div><dt>События</dt><dd>{snapshot.items.length}</dd></div><div><dt>Разборы</dt><dd>{loadedCount}</dd></div><div><dt>Без разбора</dt><dd>{missingCount + snapshot.failed.length}</dd></div></dl>
            <p className='report-scan-boundary'>Текущая подборка, не полный архив. Приоритет сервиса не означает размер ущерба.</p>
            {snapshot.failed.length > 0 && <p className='report-warning'>Не загружено разборов: {snapshot.failed.length}. Их публикации доступны ниже.</p>}
            {stubCount > 0 && <p className='report-scan-demo'>Требуют проверки · {stubCount} разборов по шаблону</p>}
            <details className='report-scope-details'><summary>Состав, данные и ограничения</summary><ReportScope snapshot={snapshot} loadedCount={loadedCount} missingCount={missingCount} stubCount={stubCount} /></details>
        </section>}
        {snapshot.synthesis&&<ReportCollectionSynthesis turn={snapshot.synthesis} prefix={prefix}/> }
        {print ? <section className='report-contents'><h3>События по приоритету</h3><ol>{snapshot.items.map((item, index) => <li key={item.story_id}><ReportAnchor target={`${prefix}-story-${item.story_id}`} print={print}>{item.title}</ReportAnchor><span> №{index + 1} · оценка {reportScore(item.score)}</span></li>)}</ol></section> : <div className='report-story-list-heading'><h3>События по приоритету</h3><button type='button' aria-expanded={allExpanded} onClick={() => setAllExpanded(!allExpanded)}>{allExpanded ? 'Свернуть все' : 'Раскрыть все'}</button></div>}
        {snapshot.items.map((item, index) => print ? <ReportStory key={item.story_id} item={item} rank={index + 1} view={snapshot.insights[item.story_id]} failed={snapshot.failed.includes(item.story_id)} prefix={prefix} print /> : <details className='report-story-disclosure' key={`${item.story_id}:${allExpanded}`} open={allExpanded}>
            <summary><span className='report-story-index'>{index + 1}</span><span><strong>{item.title}</strong><small>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})} · {reportDate(item.published_at)}</small></span><span className='report-story-state'>{snapshot.insights[item.story_id] ? 'С разбором' : snapshot.failed.includes(item.story_id) ? 'Разбор недоступен' : 'Публикация'}</span><ChevronDownMIcon aria-hidden='true' /></summary>
            <ReportStory item={item} rank={index + 1} view={snapshot.insights[item.story_id]} failed={snapshot.failed.includes(item.story_id)} prefix={prefix} print={false} expandSourceText={mobile} />
        </details>)}
        <footer className='report-document-footer'>Конец отчёта · {snapshot.companyId} · подготовлен {reportDate(snapshot.preparedAt, true)}. Для нового среза вернитесь в сервис и обновите материалы.</footer>
    </article>;
}

function ReportScope({ snapshot, loadedCount, missingCount, stubCount }: { snapshot: ReportSnapshot; loadedCount: number; missingCount: number; stubCount: number }) {
    return <section className='report-document-scope'>
        <h3>Состав и ограничения</h3>
        <dl className='u5-reference-facts report-scope-facts'>
            <div><dt>Что включено</dt><dd>Включено событий: {snapshot.items.length}. Доступных разборов: {loadedCount}. Без готового разбора: {missingCount}. Не удалось получить разбор: {snapshot.failed.length}.
                {snapshot.readyOnly && <p>Фильтр оставляет только события с готовым разбором.</p>}
                {snapshot.invalidDates > 0 && <p>Не включены материалы без корректной даты: {snapshot.invalidDates}.</p>}
            </dd></div>
            <div><dt>Охват и даты</dt><dd>Отбор выполнен по полученной персональной ленте ({snapshot.received} из не более {REPORT_FEED_LIMIT} событий), затем — по периоду. Это не полный архив публикаций. В материалах указана дата публикации или получения; дата самого события может отличаться.</dd></div>
            <div><dt>Порядок событий</dt><dd>Порядок соответствует оценке приоритета сервиса на момент получения ленты. Она не означает вероятность события, достоверность источника или размер возможного ущерба. Готовые разборы могут быть созданы раньше среза; дата каждого указана отдельно.</dd></div>
            <div><dt>Контекст компании</dt><dd>Профиль: {snapshot.profile.features.okved_name || 'Вид деятельности не указан'}{snapshot.profile.features.region ? `; ${snapshot.profile.features.region}` : ''}. Платёжные связи не доказывают поставки, страна ФТС не определяет валютную экспозицию. Дополнительные сведения, договоры и точный финансовый эффект этим отчётом не устанавливаются.
                {snapshot.profileWarning && <p>{snapshot.profileWarning}</p>}
            </dd></div>
            <div><dt>Перед решением</dt><dd>Советы помогают проверить условия и принять решение. Они не выполняют операции и не гарантируют результат. Авторитетность издателей отдельно не проверена.</dd></div>
        </dl>
        {stubCount > 0 && <p className='report-warning'>В {stubCount} разборах выводы собраны по шаблонам и требуют проверки. Они не подтверждают качество генеративной аналитики.</p>}
    </section>;
}

function ReportStory({ item, rank, view, failed, prefix, print, expandSourceText = false }: { item: FeedItem; rank: number; view?: InsightView; failed: boolean; prefix: string; print: boolean; expandSourceText?: boolean }) {
    const blocks: { title: string; claims: Claim[] }[] = view ? [
        { title: 'Что произошло', claims: view.insight.what_happened ?? [] },
        { title: 'Почему это важно для компании', claims: view.insight.why_it_matters ?? [] },
        { title: 'Что можно сделать', claims: view.insight.actions ?? [] },
        { title: 'Возможные риски', claims: view.insight.risks ?? [] },
        { title: 'Возможности', claims: view.insight.opportunities ?? [] },
        { title: 'Банковская аналитика в разборе', claims: view.insight.bank_view ?? [] },
    ] : [];
    const refs = [...new Set(blocks.flatMap(block => block.claims.flatMap(claim => claim.sources ?? [])))];
    const sourceMap = view?.sources ?? {};
    const url = reportWebUrl(item.url);
    const reasons = item.relevance?.reasons ?? [];
    return <section className='report-story' id={`${prefix}-story-${item.story_id}`} tabIndex={-1}>
        {print && <header><span className='report-eyebrow'>Событие {rank} · оценка приоритета {reportScore(item.score)}</span><h3>{item.title}</h3><p className='report-muted'>{displaySourceName({source:item.source,sourceId:item.source_id,url:item.url})} · публикация / получение {reportDate(item.published_at, true)}</p></header>}
        {item.summary && <p className='report-story-summary'>{item.summary}</p>}
        {reasons.length > 0 && <div className='report-relevance'><h4>Почему отобрано</h4><ul>{reasons.map((reason, index) => <li key={index}>{reason}</li>)}</ul></div>}
        {url && <p className='report-publication-link'><a href={url} target={print ? undefined : '_blank'} rel='noreferrer'>Исходная публикация</a><span className='report-url'>{url}</span></p>}
        {!view ? <p className='report-warning'>{failed ? 'Готовый разбор не удалось получить. Приведены только доступные сведения исходной публикации и причины отбора.' : 'Готового разбора в полученной ленте нет. Приведены исходные сведения; новые выводы автоматически не создавались.'}</p> : <>
            <p className='report-analysis-date'>Разбор №{view.id} · подготовлен {reportDate(view.created_at, true)}. Дата создания разбора не доказывает актуальность его последствий на сегодня.</p>
            {blocks.filter(block => block.claims.length > 0).map(block => <section className='report-claim-block' key={block.title}><h4>{block.title}</h4><ul>{block.claims.map((claim, index) => <li key={index}><span className={`report-claim-origin report-claim-origin--${claim.kind}`}>{claim.kind === 'fact' ? 'По источникам' : claim.kind === 'alfa_analytics' ? 'Банковский материал' : claim.kind === 'model' ? 'Вывод сервиса' : 'Происхождение не указано'}</span><p>{claim.text}</p><span className='report-claim-refs'>{claim.sources?.length ? [...new Set(claim.sources)].map(ref => <ReportAnchor key={ref} target={`${prefix}-story-${item.story_id}-source-${refs.indexOf(ref) + 1}`} print={print}>[{refs.indexOf(ref) + 1}]</ReportAnchor>) : 'Подтверждающие ссылки для этого тезиса не переданы'}</span></li>)}</ul></section>)}
            {!view.insight.bank_view?.length && <p className='report-muted'>В доступном разборе нет отдельной оценки банка. Выводы сервиса не являются официальной позицией банка.</p>}
            {Boolean(view.insight.limitations?.length) && <section className='report-limitations'><h4>Ограничения разбора</h4><ul>{view.insight.limitations.map((limitation, index) => <li key={index}>{limitation}</li>)}</ul></section>}
            {Boolean(view.validation?.problems?.length) && <section className='report-limitations'><h4>Замечания проверки</h4><ul>{view.validation.problems.map((problem, index) => <li key={index}>{problem}</li>)}</ul></section>}
            <section className='report-sources'><h4>Основания и источники</h4>{refs.length ? <ol>{refs.map((ref, index) => {
                const source = sourceMap[ref];
                const sourceUrl = reportWebUrl(source?.url);
                const sourceText = source?.text ? source.kind === 'news' ? displaySourceName({source:source.text}) : source.text : '';
                return <li key={ref} id={`${prefix}-story-${item.story_id}-source-${index + 1}`} tabIndex={-1}>
                    <ReportSourceDisclosure print={print} title={source?.title ?? `Источник ${ref} не получен`}>
                    {source && <><p>{source.kind === 'analytics' ? 'Банковская аналитика' : source.kind === 'forecast' ? 'Прогноз' : source.kind === 'news' ? 'Публикация' : source.kind === 'market' ? 'Рыночные данные' : 'Контекст компании'} · {reportDate(source.date)}{source.page != null ? ` · страница ${source.page}` : ''}</p>{source.stale && <p>Материал помечен как устаревший. Сохраняющиеся последствия требуют отдельной проверки.</p>}{sourceText && <blockquote>{!expandSourceText && sourceText.length > 600 ? `${sourceText.slice(0, 600)}…` : sourceText}</blockquote>}{sourceUrl && <a className='report-source-url' href={sourceUrl} target={print ? undefined : '_blank'} rel='noreferrer'>{sourceUrl}</a>}</>}
                    {!source && <p>Содержание основания недоступно; ссылка в разборе сама по себе его не подтверждает.</p>}
                    </ReportSourceDisclosure>
                </li>;
            })}</ol> : <p>Для утверждений этого разбора ссылки не переданы.</p>}</section>
            {!print && <a className='report-open-insight' href={`#/assistant/${item.story_id}`}>Открыть разбор в сервисе →</a>}
        </>}
    </section>;
}

function ReportSourceDisclosure({ print, title, children }: { print: boolean; title: string; children: ReactNode }) {
    return print ? <><strong>{title}</strong>{children}</> : <details className='report-source-details'><summary>{title}</summary>{children}</details>;
}

/** Keep document links inside the page: the host application uses the hash for routing. */
function ReportAnchor({ target, print, children }: { target: string; print: boolean; children: ReactNode }) {
    return <a href={`#${target}`} onClick={print ? undefined : event => {
        event.preventDefault();
        const destination = document.getElementById(target);
        let ancestor = destination?.parentElement;
        while (ancestor) { if (ancestor instanceof HTMLDetailsElement) ancestor.open = true; ancestor = ancestor.parentElement; }
        const sourceDetails = destination?.querySelector('details');
        if (sourceDetails) sourceDetails.open = true;
        destination?.scrollIntoView({ block: 'start' });
        destination?.focus({ preventScroll: true });
    }}>{children}</a>;
}

export const Report = ReportPage;
export default ReportPage;

function ReportCollectionSynthesis({turn,prefix}:{turn:CollectionTurn;prefix:string}){
    const response=turn.response;if(!response)return null;
    const refs=[...new Set((response.claims??[]).flatMap(claim=>claim.sources??[]))],sources=turn.sources??{};
    const shown=new Set(collectionSections.flatMap(([key])=>(response[key]??[]).map(claim=>claim.text)));
    const conditions=(response.claims??[]).filter(claim=>!shown.has(claim.text));
    return <section className='report-collection-print'><h3>Общий вывод по выбранным событиям</h3><p className='report-muted'>Подготовлен {reportDate(turn.created_at,true)}. Вывод модели по зафиксированному набору материалов.</p>
        {collectionSections.filter(([key])=>response[key]?.length).map(([key,title])=><section key={key}><h4>{title}</h4><ul>{response[key].map((claim,index)=><li key={index}>{claim.text} {(claim.sources??[]).map(ref=><a key={ref} href={`#${prefix}-collection-source-${refs.indexOf(ref)+1}`}>[{refs.indexOf(ref)+1}] </a>)}</li>)}</ul></section>)}
        {(conditions.length>0||Boolean(response.limitations?.length))&&<section><h4>Условия и ограничения</h4><ul>{conditions.map((claim,index)=><li key={`claim:${index}`}>{claim.text} {(claim.sources??[]).map(ref=><a key={ref} href={`#${prefix}-collection-source-${refs.indexOf(ref)+1}`}>[{refs.indexOf(ref)+1}] </a>)}</li>)}{response.limitations.map((text,index)=><li key={index}>{text}</li>)}</ul></section>}
        <section className='report-sources'><h4>Источники общего вывода</h4><ol>{refs.map((ref,index)=>{const source=sources[ref],url=reportWebUrl(source?.url);return <li id={`${prefix}-collection-source-${index+1}`} key={ref}><strong>{source?.title??'Источник не приложен'}</strong>{source?.date&&<p>{reportDate(source.date)}</p>}{source?.text&&<blockquote>{source.text.slice(0,1200)}{source.text.length>1200?'…':''}</blockquote>}{url&&<a href={url}>{url}</a>}</li>;})}</ol></section>
    </section>;
}
