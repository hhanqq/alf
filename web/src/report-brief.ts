import type {Claim, CollectionTurn, FeedItem, InsightView, Source} from './api';
import {overviewImpactCopy} from './components/overview-impact';
import {reportWebUrl} from './report-utils';

const metrics: [RegExp, string][] = [
    [/закуп\p{L}*\s+(?:запчаст|детал)/iu, 'Закупки запчастей'],
    [/спрос\p{L}*\s+на\s+(?:запчаст|узл|детал)/iu, 'Спрос на запчасти'],
    [/закупочн\p{L}*\s+цен|стоимост\p{L}*\s+закуп|затрат\p{L}*\s+на\s+закуп|цен\p{L}*\s+у\s+поставщик/iu, 'Стоимость закупок'],
    [/себестоимост/iu, 'Себестоимость'],
    [/марж|рентабельност/iu, 'Маржа и рентабельность'],
    [/выруч/iu, 'Выручка'],
    [/прибыл/iu, 'Прибыль'],
    [/денежн\p{L}*\s+поток|кассов\p{L}*\s+разрыв|ликвидност/iu, 'Денежный поток'],
    [/стоимост\p{L}*\s+(?:долг|финансирован|за[её]м|кредит)|обслуживан\p{L}*\s+(?:долг|кредит)|процентн\p{L}*\s+(?:расход|плат[её]ж)|плат[её]ж\p{L}*\s+по\s+кредит/iu, 'Стоимость кредита'],
    [/доходност\p{L}*\s+депозит|доход\p{L}*\s+(?:по|от)\s+(?:вклад|депозит|размещен)/iu, 'Доход от размещения средств'],
    [/срок\p{L}*\s+(?:платеж|платёж|расч[её]т)|задерж\p{L}*\s+(?:платеж|платёж|расч[её]т)|задерж\p{L}*\s+(?:(?:валютн|международн)\p{L}*\s+)?перевод/iu, 'Сроки платежей'],
    [/срок\p{L}*\s+(?:доставк|поставок|поставки)|задерж\p{L}*\s+(?:постав|достав)/iu, 'Сроки поставок'],
    [/стоимост\p{L}*\s+(?:доставк|перевозок|логистик)|расход\p{L}*\s+на\s+(?:доставк|логистик|перевозк)/iu, 'Расходы на логистику'],
    [/оборачиваемост|складск\p{L}*\s+запас|товарн\p{L}*\s+запас/iu, 'Запасы'],
    [/клиентск\p{L}*\s+баз|баз\p{L}*\s+клиент/iu, 'Клиентская база'],
    [/объ[её]м\p{L}*\s+продаж|выраст\p{L}*\s+продаж|сниз\p{L}*\s+продаж|количеств\p{L}*\s+заказ/iu, 'Продажи и заказы'],
    [/валютн\p{L}*\s+(?:расход|переоценк|издержк)|стоимост\p{L}*\s+валютн\p{L}*\s+(?:плат|расч)/iu, 'Стоимость валютных расчётов'],
    [/расход\p{L}*\s+на\s+топлив|стоимост\p{L}*\s+топлив|цен\p{L}*\s+на\s+(?:топлив|дизел)/iu, 'Расходы на топливо'],
    [/налогов\p{L}*\s+нагрузк|сумм\p{L}*\s+налог|налогов\p{L}*\s+плат[её]ж/iu, 'Налоговые платежи'],
    [/фонд\p{L}*\s+оплат|зарплат|расход\p{L}*\s+на\s+персонал/iu, 'Расходы на персонал'],
    [/закупочн\p{L}*\s+активност|объ[её]м\p{L}*\s+закуп/iu, 'Объём закупок'],
    [/спрос/iu, 'Спрос'],
    [/издержк|расход|затрат/iu, 'Расходы'],
];

export type PeriodClaim = {label: string; text: string; refs: string[]};
export type ReportBriefItem = {
    item: FeedItem;
    conclusions: PeriodClaim[];
    conditions: string[];
    checks: string[];
    details: PeriodClaim[];
    sources: Record<string, Source>;
    links: {title: string; url: string}[];
    status?: string;
    metrics: string[];
};
export type ReportBriefData = {entries: ReportBriefItem[]; summary: PeriodClaim[]; summaryConditions: string[]; summarySources: Record<string, Source>};

export function buildReportBrief(items: FeedItem[], insights: Record<number, InsightView>, turn?: CollectionTurn, failed: number[] = []): ReportBriefData {
    const entries: ReportBriefItem[] = [];
    const seen = new Set<number>();
    for (const item of items) {
        if (seen.has(item.story_id)) continue;
        seen.add(item.story_id);
        const loaded = insights[item.story_id];
        const view = loaded?.id === item.insight_id && loaded?.story_id === item.story_id && !/stub|mock|demo/i.test(loaded.insight.model) ? loaded : undefined;
        const assessment = item.assessment;
        const sources = {...view?.sources, ...assessment?.sources};
        const supported = (claims?: Claim[]) => (claims ?? []).filter(claim => claim.text?.trim() && claim.sources?.length && claim.sources.every(ref => sources[ref]));
        const sections = (label: string, claims?: Claim[]): PeriodClaim[] => supported(claims).map(claim => ({label, text: claim.text, refs: claim.sources}));
        const signal = item.company_signal;
        const conclusions: PeriodClaim[] = [];
        const details: PeriodClaim[] = sections('Факт публикации', view?.insight.what_happened);
        const checks = [...(signal?.checks ?? [])];
        const conditions = [...(signal?.conditions ?? [])];
        const links = new Map<string, string>();
        for (const publication of [{url: item.url, title: item.source || 'Публикация'}, ...(signal?.publications ?? [])]) {
            const url = reportWebUrl(publication.url);
            if (url) links.set(url, publication.title);
        }
        // New feeds carry an explicit eligibility decision. Legacy snapshots predate that field.
        const legacy = !('company_signal' in item) && !assessment && view;
        const basis = assessment ?? view?.insight;
        function addEffect(kind: 'risk'|'opportunity', text?: string) {
            if (!text) return;
            const {value, note} = overviewImpactCopy(kind, text);
            const claim = supported(kind === 'risk' ? basis?.risks : basis?.opportunities).find(c => c.text.trim() === text.trim());
            conclusions.push({label: kind === 'risk' ? 'Риск' : 'Возможность', text: [value,note].filter(Boolean).join(' '), refs: claim?.sources ?? []});
        }
        const reasons = assessment ? assessment.relation_basis : view?.insight.why_it_matters;
        if (signal?.conclusion) conclusions.push({label:'Значение для компании', text:signal.conclusion,
            refs:supported(reasons).find(c=>c.text.trim()===signal.conclusion?.trim())?.sources ?? []});
        addEffect('risk', signal?.risk ?? (legacy ? supported(legacy.insight.risks)[0]?.text : undefined));
        addEffect('opportunity', signal?.opportunity ?? (legacy ? supported(legacy.insight.opportunities)[0]?.text : undefined));
        if (legacy) {
            if (!conclusions.length) conclusions.push(...sections('Значение для компании', legacy.insight.why_it_matters).slice(0,1));
            checks.push(...supported(legacy.insight.actions).map(c=>c.text));
            conditions.push(...legacy.insight.limitations ?? []);
        }
        for (const note of view?.insight.limitations ?? []) {
            if (!conditions.includes(note)) details.push({label:'Ограничение разбора', text:note, refs:[]});
        }
        if (signal || legacy) {
            details.push(...sections('Связь с компанией', reasons));
            // Expand the assessment that supplied the period conclusion. A different version cannot add a contrary effect.
            if (assessment?.uncertainty !== 'conditions_unknown') {
                if (legacy || signal?.risk) details.push(...sections('Риск', basis?.risks));
                if (legacy || signal?.opportunity) details.push(...sections('Возможность', basis?.opportunities));
            }
            if (!assessment) details.push(...sections('Что проверить', view?.insight.actions));
            details.push(...sections('Позиция банка', view?.insight.bank_view));
        }
        const status = failed.includes(item.story_id) ? 'Сохранённый разбор не загрузился.'
            : !conclusions.length && !checks.length ? 'Влияние на компанию пока не подтверждено.'
            : assessment ? 'Предварительная оценка влияния.' : undefined;
        const affectedMetrics = new Set<string>();
        for (const claim of conclusions) {
            const metric = metrics.find(([pattern]) => pattern.test(claim.text))?.[1];
            if (metric) affectedMetrics.add(metric);
        }
        entries.push({item, conclusions, checks, conditions, details, status, sources, metrics:[...affectedMetrics], links:Array.from(links, ([url,title])=>({url,title}))});
    }
    const summarySources = turn?.sources ?? {};
    const summary = (turn?.response?.summary ?? []).filter(c => c.text && c.sources?.length && c.sources.every(ref=>summarySources[ref]))
        .map(c=>({label:'Общий вывод', text:c.text, refs:c.sources}));
    return {entries, summary, summaryConditions: summary.length ? turn?.response?.limitations ?? [] : [], summarySources};
}
