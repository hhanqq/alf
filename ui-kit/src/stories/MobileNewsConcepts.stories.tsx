import { useLayoutEffect, useRef, useState, type MouseEvent } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { Button } from '@alfalab/core-components/button';
import { AlfaLogo, ChevronLeft, ChevronRight } from '../icons';
import { SourceLogo } from '../components/SourceLogo';
import { SourceEvidence } from '../project/components';
import { demoCompanies, demoInsights } from '../project/fixtures';
import { dateLabel, type Insight } from '../project/model';
import './mobile-news-concepts.css';

const concepts = {
    lead: 'Главная новость',
    impact: 'Что меняется',
    briefing: 'Сводка дня',
} as const;

type Concept = keyof typeof concepts;
type Scenario = 'ready' | 'long' | 'unknown' | 'empty' | 'error';

const scenarioNames: Record<Scenario, string> = {
    ready: 'Обычная сводка',
    long: 'Длинный заголовок',
    unknown: 'Влияние пока неизвестно',
    empty: 'Пустая сводка',
    error: 'Ошибка обновления',
};

const company = demoCompanies[0];
const [lead, ...otherInsights] = demoInsights.filter((insight) => insight.companyId === company.id);
const impactTitle = 'Деньги на закупки могут понадобиться раньше';
const impactCondition = 'Если новые условия действуют для ваших заказов. Условия договоров пока неизвестны.';

function Publication({ insight }: { insight: Insight }) {
    const source = insight.sources[0];

    return <div className="mnc-publication">
        <SourceLogo source={source.publisher} sourceId="demo" size={20} />
        <span>{source.publisher}</span>
        <time dateTime={source.publishedAt}>{dateLabel(source.publishedAt)}</time>
    </div>;
}

function Impact({ prominent, unknown }: { prominent: boolean; unknown: boolean }) {
    return <div className="mnc-impact" data-unknown={unknown}>
        {prominent && <span className="mnc-impact-label">{unknown ? 'Оценка влияния' : 'Возможное влияние'}</span>}
        <p className="mnc-impact-title">{unknown ? 'Влияние пока неизвестно' : impactTitle}</p>
        <p className="mnc-condition">{unknown ? 'Нужно узнать, затронуло ли изменение ваши заказы.' : impactCondition}</p>
    </div>;
}

function MobileConcept({ variant, scenario }: { variant: Concept; scenario: Scenario }) {
    const [opened, setOpened] = useState<Insight | null>(null);
    const [retried, setRetried] = useState(false);
    const heading = useRef<HTMLHeadingElement>(null);
    const returnTarget = useRef<HTMLElement | null>(null);
    const currentScenario = retried ? 'ready' : scenario;
    const unknown = currentScenario === 'unknown';
    const headline = currentScenario === 'long'
        ? 'Поставщик промышленных материалов сокращает отсрочку платежа для новых заказов по договорам с поэтапной поставкой'
        : 'Поставщик сокращает отсрочку платежа';
    const leadEvent = { ...lead, title: headline };
    const compact = variant === 'briefing';

    useLayoutEffect(() => {
        if (opened) heading.current?.focus();
        else if (returnTarget.current) {
            returnTarget.current.focus();
            returnTarget.current = null;
        }
    }, [opened]);

    const open = (insight: Insight, trigger: HTMLElement) => {
        returnTarget.current = trigger;
        setOpened(insight);
    };

    return <div className="mnc-phone" data-concept={variant}>
        <header className="mnc-bank">
            <span className="mnc-bank-mark"><AlfaLogo aria-hidden="true" /></span>
            <div><strong>Альфа-Бизнес</strong><span>{company.name}</span></div>
        </header>

        {opened && <div className="mnc-body mnc-detail">
            <Button view="transparent" size={48} leftAddons={<ChevronLeft aria-hidden="true" />} onClick={() => setOpened(null)}>
                К сводке
            </Button>
            <h1 ref={heading} tabIndex={-1}>{opened.title}</h1>
            <Publication insight={opened} />
            <section className="mnc-detail-section">
                <h2>Почему в вашей подборке</h2>
                <p>{opened.relevance}</p>
            </section>
            <section className="mnc-detail-section">
                <h2>Возможное влияние</h2>
                <p>{unknown && opened.id === lead.id
                    ? 'Влияние пока неизвестно. Нужно выяснить, распространяются ли новые условия на заказы компании.'
                    : opened.chain.find((step) => step.origin === 'inference')?.description ?? opened.summary}</p>
            </section>
            <section className="mnc-detail-section">
                <h2>Что стоит проверить</h2>
                <p>{opened.advice.title}.</p>
                <p className="mnc-condition">{opened.advice.reason}</p>
            </section>
            <section className="mnc-detail-section">
                <h2>Источники</h2>
                {opened.sources.map((source) => (
                    <SourceEvidence key={source.id} source={{ ...source, id: `${variant}-${source.id}` }} />
                ))}
            </section>
        </div>}
        <div className="mnc-body" hidden={opened !== null}>
            <div className="mnc-page-title">
                <h1>{compact ? 'Сводка для компании' : 'Новостная аналитика'}</h1>
                <span>Демо · 24 октября</span>
            </div>

            {currentScenario === 'empty' ? <section className="mnc-state" role="status">
                <h2>Пока нет значимых событий</h2>
                <p>За этот день в подборке для компании ничего не найдено.</p>
            </section> : currentScenario === 'error' ? <section className="mnc-state" role="alert">
                <h2>Сводка не загрузилась</h2>
                <p>Попробуйте загрузить новости ещё раз.</p>
                <Button view="secondary" size={48} onClick={() => setRetried(true)}>Повторить</Button>
            </section> : <>
                <article className="mnc-lead">
                    <div className="mnc-lead-content">
                        <div className="mnc-label">Главное для компании</div>
                        <h2>{headline}</h2>
                        <Publication insight={leadEvent} />
                        <Impact prominent={variant === 'impact'} unknown={unknown} />
                    </div>
                    <div className="mnc-action">
                        <Button block={!compact} view={compact ? 'transparent' : 'primary'} size={48}
                            rightAddons={<ChevronRight aria-hidden="true" />} onClick={(event: MouseEvent<HTMLElement>) => open(leadEvent, event.currentTarget)}>
                            Открыть разбор
                        </Button>
                    </div>
                </article>

                <section className="mnc-more">
                    <h2>{compact ? 'Ещё для компании' : 'Другие события'}</h2>
                    <ul>
                        {otherInsights.map((insight) => <li key={insight.id}>
                            <button type="button" onClick={(event) => open(insight, event.currentTarget)}>
                                <span>
                                    <span className="mnc-more-meta">{insight.id === 'costs' ? 'Закупки' : 'Регулирование'} · <time dateTime={insight.publishedAt}>{dateLabel(insight.publishedAt)}</time></span>
                                    <strong>{insight.title}</strong>
                                </span>
                                <ChevronRight aria-hidden="true" />
                            </button>
                        </li>)}
                    </ul>
                </section>
            </>}
        </div>
    </div>;
}

function ConceptPreview({ variant, scenario }: { variant: Concept | 'compare'; scenario: Scenario }) {
    if (variant !== 'compare') return <main className="mnc-single">
        <MobileConcept key={scenario} variant={variant} scenario={scenario} />
    </main>;

    return <main className="mnc-comparison" aria-label="Сравнение мобильных концептов">
        {(Object.keys(concepts) as Concept[]).map((item) => <section className="mnc-comparison-item" aria-label={concepts[item]} key={item}>
            <p className="mnc-concept-name">{concepts[item]}</p>
            <MobileConcept key={scenario} variant={item} scenario={scenario} />
        </section>)}
    </main>;
}

const meta = {
    id: 'project-mobile-news-concepts',
    title: 'Проектные экраны/Мобильные концепты сводки',
    component: ConceptPreview,
    parameters: { layout: 'fullscreen' },
    argTypes: {
        variant: { control: false, table: { disable: true } },
        scenario: { name: 'Состояние', control: { type: 'select', labels: scenarioNames }, options: Object.keys(scenarioNames) },
    },
    args: { scenario: 'ready' },
} satisfies Meta<typeof ConceptPreview>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Comparison: Story = { name: 'Сравнить три варианта', args: { variant: 'compare' } };
export const Lead: Story = { name: concepts.lead, args: { variant: 'lead' } };
export const ImpactFirst: Story = { name: concepts.impact, args: { variant: 'impact' } };
export const Briefing: Story = { name: concepts.briefing, args: { variant: 'briefing' } };
