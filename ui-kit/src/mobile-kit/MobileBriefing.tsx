import { useLayoutEffect, useRef, useState } from 'react';
import { BookmarkLine20Icon } from '@alfalab/icons-glyph-26/BookmarkLine20Icon';
import { Bookmark20Icon } from '@alfalab/icons-glyph-26/Bookmark20Icon';
import { DropLine20Icon } from '@alfalab/icons-glyph-26/DropLine20Icon';
import { BuildingLine20Icon } from '@alfalab/icons-glyph-26/BuildingLine20Icon';
import { ChevronLeft, ChevronRight, DocumentIcon, DocumentsIcon, SearchIcon, ServicesIcon } from '../icons';
import { SourceLogo } from '../components/SourceLogo';
import { CompanyHeader, MobileButton, MobileDock, MobileFrame, MobilePanel, MobileRow, TopicRail } from './primitives';
import { briefingSignals, type BriefingSignal } from './briefing-data';
import './briefing.css';

type Page = 'home' | 'events' | 'saved' | 'detail' | 'sources' | 'profile';
type Route = { page: Page; signal: BriefingSignal; trigger?: string };
export type BriefingScenario = 'ready' | 'unknown' | 'long' | 'empty' | 'error' | 'loading';

const dockItems = [
    { id: 'home', label: 'Сводка', icon: <ServicesIcon /> },
    { id: 'events', label: 'События', icon: <DocumentsIcon /> },
    { id: 'saved', label: 'Сохранённое', icon: <BookmarkLine20Icon /> },
];
const topicIcons = { rate: <DocumentIcon />, oil: <DropLine20Icon />, supply: <BuildingLine20Icon /> };
const company = 'Оптовая торговля топливом';
const role = 'Руководитель казначейства';
const missingImpact = 'Влияние на расходы пока неизвестно.';
const missingCondition = 'Нет данных о том, как рассчитывается процент по кредиту.';

function storyIcon(signal: BriefingSignal) {
    return topicIcons[signal.id as keyof typeof topicIcons];
}

function SourceStrip({ signal, onClick }: { signal: BriefingSignal; onClick: () => void }) {
    return <button className="mb-source-strip" onClick={onClick}>
        <span>Источники · {signal.sources.length}</span>
        <span className="mb-logo-stack" aria-hidden="true">{signal.sources.map(source =>
            <SourceLogo key={source.url} source={source.publisher} url={source.url} size={22} />)}</span>
        <ChevronRight aria-hidden="true" />
    </button>;
}

function SourceCards({ signal }: { signal: BriefingSignal }) {
    return <MobilePanel><div className="mb-sources">
        {signal.sources.map((source, index) => <details key={source.url} open={index === 0 || undefined}>
            <summary>
                <SourceLogo source={source.publisher} url={source.url} size={34} />
                <span><strong>{source.publisher}</strong><small>{source.date} 2026</small></span>
                <ChevronRight aria-hidden="true" />
            </summary>
            <div className="mb-source-body"><h3>{source.title}</h3><p>{source.evidence}</p>
                <a href={source.url} target="_blank" rel="noreferrer">Открыть публикацию <span aria-hidden="true">↗</span></a>
            </div>
        </details>)}
    </div></MobilePanel>;
}

export function MobileBriefing({ scenario = 'ready', initialPage = 'home' }: {
    scenario?: BriefingScenario; initialPage?: 'home' | 'detail' | 'sources';
}) {
    const [base, ...rest] = briefingSignals;
    const lead = scenario === 'long' ? { ...base, title: 'Банк России сохранил ключевую ставку на уровне 14% годовых на октябрьском заседании совета директоров' } : base;
    const signals = [lead, ...rest];
    const [trail, setTrail] = useState<Route[]>(() => (initialPage === 'home'
        ? [{ page: 'home', signal: lead }]
        : [{ page: 'home', signal: lead }, { page: initialPage, signal: lead }]));
    const [saved, setSaved] = useState<string[]>([]);
    const [query, setQuery] = useState('');
    const [retried, setRetried] = useState(false);
    const view = useRef<HTMLDivElement>(null);
    const focusAfter = useRef<string | null>(null);
    const route = trail[trail.length - 1];
    const signal = route.signal;
    const isUnknown = scenario === 'unknown' && signal.id === base.id;
    const state = retried ? 'ready' : scenario;
    const hasData = state !== 'error' && state !== 'empty' && state !== 'loading';
    const primaryPage = dockItems.some(item => item.id === route.page);
    const isSaved = saved.includes(signal.id);

    useLayoutEffect(() => {
        if (focusAfter.current === null) return;
        const controls = view.current?.querySelectorAll<HTMLElement>('button, a, input');
        const target = Array.from(controls ?? []).find(el => (el.getAttribute('aria-label') || el.textContent) === focusAfter.current);
        (target ?? view.current?.querySelector<HTMLElement>('h1'))?.focus();
        focusAfter.current = null;
    }, [trail]);

    function open(page: Page, item = signal) {
        const active = document.activeElement;
        const trigger = active?.getAttribute('aria-label') || active?.textContent || '';
        focusAfter.current = '';
        setTrail(previous => [...previous, { page, signal: item, trigger }]);
    }
    function back() {
        focusAfter.current = route.trigger || '';
        setTrail(previous => previous.slice(0, -1));
    }
    function selectTab(id: string) {
        if (route.page === id) return;
        focusAfter.current = '';
        setQuery('');
        setTrail([{ page: id as Page, signal: lead }]);
    }
    function toggleSave() {
        setSaved(previous => previous.includes(signal.id) ? previous.filter(id => id !== signal.id) : [...previous, signal.id]);
    }
    const evidence = <SourceStrip signal={signal} onClick={() => open('sources')} />;
    const items = (route.page === 'saved' ? signals.filter(item => saved.includes(item.id)) : signals)
        .filter(item => (item.title + ' ' + item.topic).toLocaleLowerCase('ru').includes(query.trim().toLocaleLowerCase('ru')));
    const title = { home: 'Новостная сводка', events: 'Все события', saved: 'Сохранённое', detail: 'Разбор влияния', sources: 'Источники', profile: 'Контекст сводки' }[route.page];

    return <div ref={view} className="mb-preview"><MobileFrame>
        <CompanyHeader company={company} role={role} initials="Т" onContext={route.page === 'profile' ? undefined : () => open('profile')}
            action={{ label: 'Найти событие', icon: <SearchIcon />, onClick: () => {
                if (route.page === 'events') view.current?.querySelector('input')?.focus();
                else { selectTab('events'); focusAfter.current = 'Поиск по событиям'; }
            } }} />
        <main className="mk-content mb-content">
            {!primaryPage && <button className="mb-back" onClick={back}><ChevronLeft aria-hidden="true" />Назад</button>}
            <div className="mb-page-heading">
                <h1 tabIndex={-1}>{title}</h1>
                <p>{route.page === 'profile' ? 'Данные демонстрационного профиля' : '23–26 октября 2026 · Архив'}</p>
            </div>
            {primaryPage && route.page !== 'saved' && !hasData ? <MobilePanel><div className="mb-copy" role={state === 'error' ? 'alert' : 'status'}>
                <h2>{state === 'error' ? 'Сводка не загрузилась' : state === 'loading' ? 'Собираем сводку' : 'За период нет событий'}</h2>
                <p>{state === 'error' ? 'Не удалось получить подборку для компании.' : state === 'loading' ? 'Сопоставляем публикации с профилем компании.' : 'В выбранном периоде для компании пока нет подходящих публикаций.'}</p>
                {state === 'error' && <MobileButton onClick={() => setRetried(true)}>Повторить</MobileButton>}
            </div></MobilePanel> : route.page === 'home' ? <>
                <MobilePanel accent="lavender" className="mb-lead" footer={evidence}>
                    <div className="mb-hero">
                        <div className="mb-meta"><span>Главное для компании</span><span>Банк России · 23 окт.</span></div>
                        <div className="mb-headline"><h2>{signal.title}</h2>
                            <img src="/assets/ui5/market-rate-object.webp" alt="" width="94" height="94" /></div>
                        <div className="mb-impact"><h3>{isUnknown ? missingImpact : signal.impact}</h3>
                            <p>{isUnknown ? missingCondition : signal.condition}</p></div>
                        <div className="mb-actions"><MobileButton onClick={() => open('detail')}>Открыть разбор</MobileButton>
                            <MobileButton kind="secondary" icon={isSaved ? <Bookmark20Icon /> : <BookmarkLine20Icon />} pressed={isSaved} onClick={toggleSave}>
                                {isSaved ? 'Сохранено' : 'Сохранить'}
                            </MobileButton></div>
                    </div>
                </MobilePanel>
                <section className="mb-topics"><h2>Ещё для компании</h2>
                    <TopicRail items={rest.map((item, index) => ({ id: item.id, title: item.shortTitle, caption: item.topic,
                        tone: index === 0 ? 'sky' : 'mint', art: storyIcon(item) }))}
                        onSelect={id => { const item = rest.find(option => option.id === id); if (item) open('detail', item); }} />
                </section>
            </> : route.page === 'profile' ? <MobilePanel><div className="mb-copy">
                <h2>{company}</h2><p>В учебном сценарии используется обезличенная компания U_26030 и роль «{role}».</p>
                <h3>Что учитывает сводка</h3><p>В профиле указаны оптовая торговля моторным топливом, кредит и лизинг. Тип процентной ставки и суммы выплат неизвестны.</p>
            </div></MobilePanel> : route.page === 'detail' ? <>
                <MobilePanel accent="lavender" footer={evidence}><div className="mb-copy"><span className="mb-small">{signal.topic}</span>
                    <h2>{signal.title}</h2><p className="mb-detail-impact">{isUnknown ? missingImpact : signal.impact}</p>
                    <p>{isUnknown ? missingCondition : signal.condition}</p></div></MobilePanel>
                <MobilePanel><div className="mb-copy">
                    <h3>Почему в вашей сводке</h3><p>{signal.basis}</p>
                    <h3>Что проверить</h3><p>{signal.check}</p>
                </div></MobilePanel>
                <MobileButton kind="secondary" pressed={isSaved} icon={isSaved ? <Bookmark20Icon /> : <BookmarkLine20Icon />} onClick={toggleSave}>{isSaved ? 'Сохранено' : 'Сохранить разбор'}</MobileButton>
            </> : route.page === 'sources' ? <>
                <h2 className="mb-source-event">{signal.title}</h2><SourceCards signal={signal} />
            </> : <>
                {route.page === 'events' && <label className="mb-search"><SearchIcon aria-hidden="true" />
                    <input type="search" aria-label="Поиск по событиям" placeholder="Поиск по событиям" value={query} onChange={event => setQuery(event.target.value)} /></label>}
                <MobilePanel>{items.length ? items.map(item => <MobileRow key={item.id} icon={storyIcon(item)} title={item.title}
                    description={item.topic + ' · ' + item.sources[0].date} onClick={() => open('detail', item)} />)
                    : <div className="mb-copy" role="status"><h2>{route.page === 'saved' ? 'Пока ничего не сохранено' : 'Совпадений нет'}</h2>
                        <p>{route.page === 'saved' ? 'Сохраните событие в сводке или в разборе.' : 'Попробуйте другую формулировку.'}</p></div>}</MobilePanel>
            </>}
        </main>
        <MobileDock label="Разделы аналитики" items={dockItems} value={trail[0].page} onChange={selectTab} />
    </MobileFrame></div>;
}
