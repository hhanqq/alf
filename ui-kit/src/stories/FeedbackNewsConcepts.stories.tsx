import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { Button } from '@alfalab/core-components/button';
import { BankView, InsightState, SourceEvidence } from '../project/components';
import type { Source } from '../project/model';
import { BrandMark } from '../components/primitives';
import { KeyFacts } from '../components/KeyFacts';
import { BankNewsTile, CompanyNewsSignal } from '../components/CompanyNewsSignal';
import { rateSignalExample } from '../components/company-signal-example';
import { ChevronLeft, DocumentIcon, ServicesIcon } from '../icons';
import './feedback-news-concepts.css';

const variants = {
    signal: 'Сигнал на главной',
    brief: 'Сводка для решения',
} as const;
type Variant = keyof typeof variants;
type Scenario = 'ready' | 'long' | 'unknown' | 'empty' | 'error' | 'loading';

const scenarios: Record<Scenario, string> = {
    ready: 'Обычный разбор',
    long: 'Длинный заголовок',
    unknown: 'Связь требует проверки',
    empty: 'Нет значимых событий',
    error: 'Ошибка загрузки',
    loading: 'Загрузка',
};

// The forecast is a dated input from the case. The company represents an anonymized case profile.
const { date, title: event, company, forecast, review, impact, condition } = rateSignalExample;
const longEvent = 'Альфа-Банк повысил прогноз ключевой ставки на конец 2026 года после решения Банка России сохранить её на прежнем уровне';
const unconfirmed = 'Связь с расходами пока не установлена';

function SourceCaption() {
    return <span className="fnc-source-caption">Аналитика Альфа-Банка · <time dateTime={date}>11 сентября 2026</time></span>;
}

function Context() {
    return <div className="fnc-context">
        <span className="fnc-company-mark" aria-hidden="true">Т</span>
        <div><strong>{company}</strong><span>Финансовый директор</span></div>
    </div>;
}

function Entry({ variant, title, unknown, onOpen }: { variant: Variant; title: string; unknown: boolean; onOpen: () => void }) {
    return <CompanyNewsSignal layout={variant} onOpen={onOpen} content={{
        title,
        question: unknown ? 'Стоит ли проверять кредит?' : rateSignalExample.question,
        source: <SourceCaption />,
        summary: forecast,
        reason: unknown ? undefined : rateSignalExample.reason,
        impact: unknown ? unconfirmed : impact,
        condition: unknown ? 'Проверьте, есть ли обязательства с плавающей ставкой.' : condition,
        review,
    }} />;
}

function Detail({ title, unknown, onBack }: { title: string; unknown: boolean; onBack: () => void }) {
    const sourceId = useId();
    const source: Source = {
        id: sourceId,
        kind: 'bank',
        publisher: 'Альфа-Банк',
        title: 'Ключевая ставка ЦБ РФ · обзор от 11 сентября 2026',
        publishedAt: date,
        availability: 'available',
        supports: 'Страница 1 материала кейса. Банк России сохранил ставку на уровне 14%. Альфа-Банк повысил свой прогноз на конец года с 13,5 до 14%.',
        authority: { label: 'Первичный материал по прогнозу', status: 'assessed', topic: 'Прогноз ключевой ставки', reason: 'Материал выпущен командой, которая опубликовала прогноз.', assessedAt: date },
    };
    return <>
        <div className="fnc-detail-heading">
            <Button view="transparent" size={40} leftAddons={<ChevronLeft aria-hidden="true" />} onClick={onBack}>К сводке</Button>
            <SourceCaption />
            <h1 tabIndex={-1} data-preview-heading>{title}</h1>
        </div>
        <div className="fnc-detail-grid">
            <section className="fnc-detail-card">
                <h2>Что это значит для компании</h2>
                <p className="fnc-provenance">Оценка сервиса · условный вывод</p>
                <p className="fnc-detail-impact">{unknown ? unconfirmed : impact}</p>
                <p>{unknown ? 'Подтвердите наличие кредита с плавающей ставкой, чтобы оценить возможное влияние.' : condition}</p>
                <KeyFacts facts={[
                    { label: 'Почему в подборке', value: unknown ? 'Внешний сигнал о стоимости финансирования' : 'В профиле компании указан кредит' },
                    { label: 'Что проверить в договоре', value: review },
                ]} />
            </section>
            <BankView value={{
                text: 'Банк повысил прогноз ключевой ставки на конец 2026 года с 13,5 до 14%.',
                document: 'Обзор «Ключевая ставка ЦБ РФ», 11 сентября 2026 г.',
                asOf: date,
                condition: 'Прогноз отражает позицию банка на 11 сентября 2026 года. Ставка конкретного кредита определяется договором.',
            }} />
            <section className="fnc-detail-card fnc-detail-card--sources">
                <h2>Основания и источники</h2>
                <SourceEvidence source={source} />
            </section>
        </div>
    </>;
}

function FeedbackConcept({ variant, scenario, initialDetail }: { variant: Variant; scenario: Scenario; initialDetail?: boolean }) {
    const [detail, setDetail] = useState(Boolean(initialDetail));
    const [retried, setRetried] = useState(false);
    const root = useRef<HTMLDivElement>(null);
    const focused = useRef(false);
    const state = retried ? 'ready' : scenario;
    const unknown = state === 'unknown';
    const title = state === 'long' ? longEvent : event;
    const failure = state === 'loading' || state === 'error' || state === 'empty';

    function navigate(toDetail: boolean) {
        if (toDetail === detail) return;
        focused.current = true;
        setDetail(toDetail);
    }

    useEffect(() => {
        if (!focused.current) return;
        root.current?.querySelector<HTMLElement>('[data-preview-heading]')?.focus();
    }, [detail]);

    const shell = (children: ReactNode) => <div className="fnc-shell" ref={root}>
        <header className="fnc-header">
            <div className="fnc-brand"><BrandMark onClick={() => navigate(false)} /><strong>Альфа-Бизнес</strong></div>
            <Context />
        </header>
        <div className="fnc-workspace">
            <nav className="fnc-nav" aria-label="Разделы сценария">
                <Button view="transparent" size={40} aria-current={detail ? undefined : 'page'} leftAddons={<ServicesIcon aria-hidden="true" />} onClick={() => navigate(false)}>Главная</Button>
                <Button view="transparent" size={40} aria-current={detail ? 'page' : undefined} disabled={failure} leftAddons={<DocumentIcon aria-hidden="true" />} onClick={() => navigate(true)}>Новостная аналитика</Button>
            </nav>
            <div className="fnc-content">{children}</div>
        </div>
    </div>;

    return shell(detail && !failure ? <Detail title={title} unknown={unknown} onBack={() => navigate(false)} /> : <>
        <div className="fnc-home-heading">
            <h1 tabIndex={-1} data-preview-heading>Обзор бизнеса</h1>
            <p>Сводка на <time dateTime={date}>11 сентября 2026</time></p>
        </div>
        <div className="fnc-section-heading"><h2>Главное для компании</h2></div>
        {failure ? <InsightState state={state} onRetry={state === 'error' ? () => setRetried(true) : undefined} /> : <Entry variant={variant} title={title} unknown={unknown} onOpen={() => navigate(true)} />}
    </>);
}

function Preview({ variant, scenario, initialDetail }: { variant: Variant | 'compare'; scenario: Scenario; initialDetail?: boolean }) {
    if (variant !== 'compare') return <FeedbackConcept key={scenario} variant={variant} scenario={scenario} initialDetail={initialDetail} />;
    return <main className="fnc-comparison" aria-label="Два варианта персональной сводки">
        {(Object.entries(variants) as [Variant, string][]).map(([id, label]) => <section key={id} className="fnc-comparison-item" aria-label={label}>
            <h2 className="fnc-comparison-label">{label}</h2>
            <FeedbackConcept key={scenario} variant={id} scenario={scenario} />
        </section>)}
    </main>;
}

const meta = {
    id: 'project-feedback-news-concepts',
    title: 'Проектные экраны/Варианты по обратной связи',
    component: Preview,
    parameters: { layout: 'fullscreen' },
    argTypes: {
        variant: { control: false },
        initialDetail: { control: false, table: { disable: true } },
        scenario: { name: 'Состояние', control: { type: 'select', labels: scenarios }, options: Object.keys(scenarios) },
    },
    args: { scenario: 'ready' },
} satisfies Meta<typeof Preview>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Comparison: Story = { name: 'Сравнить два варианта', args: { variant: 'compare' } };
export const Signal: Story = { name: variants.signal, args: { variant: 'signal' } };
export const Brief: Story = { name: variants.brief, args: { variant: 'brief' } };
export const Analysis: Story = { name: 'Разбор и источник', args: { variant: 'signal', initialDetail: true } };

export const BankTile: Story = {
    name: 'Новость в банковской сводке',
    args: { variant: 'signal' },
    render: () => <div style={{ maxWidth: 370, padding: 16 }}>
        <BankNewsTile title={event} source={<SourceCaption />} context={condition}
            action="Открыть разбор" href="?id=project-feedback-news-concepts--analysis&viewMode=story" clarifyHref="#/assistant/1?view=chat" />
    </div>,
};
