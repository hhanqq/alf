import type { Claim, CollectionTurn, FeedItem, InsightView, Source } from './api';
import { overviewImpactCopy } from './components/overview-impact';
import { reportWebUrl } from './report-utils';

type EffectKind = 'risk' | 'opportunity' | 'impact';

export const REPORT_ANALYSIS_LIMIT = 12;

export type ReportEffect = {
    kind: EffectKind;
    metric?: string;
    text: string;
    refs: string[];
};

export type ReportSourceLink = {
    url: string;
    title: string;
};

export type ReportBriefItem = {
    item: FeedItem;
    facts: string[];
    relevance?: string;
    effects: ReportEffect[];
    check?: string;
    condition?: string;
    links: ReportSourceLink[];
};

type ReportSummary = { text: string; links: ReportSourceLink[] };
export type ReportBriefData = { entries: ReportBriefItem[]; selectedCount: number; summary?: ReportSummary };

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

const normalize = (text: string) => text.replace(/\s+/gu, ' ').trim();
const metricFromText = (text: string) => metrics.find(([pattern]) => pattern.test(text))?.[1];
const editorialCheck = /^(?:если\s+.+?,\s+)?(?:проверьте|уточните|сверьте|сопоставьте|сравните|пересчитайте|оцените|запросите|посмотрите)(?=\s|[,.!?:]|$)/iu;

function effectsFromClaims(claims: Claim[] | undefined, kind: EffectKind): ReportEffect[] {
    return (claims ?? []).flatMap(claim => {
        if (claim.product || !claim.text?.trim()) return [];
        const wording = kind === 'impact' ? { value: claim.text } : overviewImpactCopy(kind, claim.text);
        const text = normalize([wording.value, wording.note].filter(Boolean).join(' '));
        return [{ kind, text, metric: metricFromText(text), refs: claim.sources ?? [] }];
    });
}

function bestEffect(effects: ReportEffect[]): ReportEffect | undefined {
    return effects.find(effect => effect.metric && effect.text.length <= 360)
        ?? effects.find(effect => effect.metric)
        ?? effects.find(effect => effect.text.length <= 360)
        ?? effects[0];
}

function usefulCheck(claims: Claim[] | undefined): { text: string; refs: string[] } | undefined {
    for (const claim of claims ?? []) {
        const text = normalize(claim.text ?? '');
        if (claim.product || !editorialCheck.test(text) || /Альфа[ -]?Банк|оформ(?:ить|ите)|заявк[аиу]/iu.test(text)) continue;
        if (text.length <= 285) return { text, refs: claim.sources ?? [] };
        const [action, explanation] = text.split(/:(?=\s)/u, 2);
        // Keep the condition along with the action. Only a trailing explanation may be left in the full analysis.
        if (explanation && action.length <= 285 && !/(?:^|\s)(?:если|только при|при условии)\s/iu.test(explanation)) {
            return { text: action + '.', refs: claim.sources ?? [] };
        }
    }
}

function collectLinks(sources: Record<string, Source> | undefined, refs: string[], original?: ReportSourceLink): ReportSourceLink[] {
    const links = new Map<string, ReportSourceLink>();
    if (original) links.set(original.url, original);
    for (const ref of refs) {
        const source = sources?.[ref];
        const url = reportWebUrl(source?.url);
        if (source && url && !links.has(url)) links.set(url, { url, title: source.title || 'Источник' });
    }
    return [...links.values()].slice(0, 3);
}

function shortClaims(claims: Claim[] | undefined, limit: number) {
    return (claims ?? []).flatMap(claim => {
        const text = normalize(claim.text ?? '');
        return !claim.product && text.length > 0 && text.length <= limit ? [{ ...claim, text }] : [];
    });
}

function briefReportItem(item: FeedItem, view?: InsightView): ReportBriefItem | undefined {
    if (!view?.insight || /stub/i.test(view.insight.model ?? '')) return;
    const insight = view.insight;

    const risks = effectsFromClaims(insight.risks, 'risk');
    const opportunities = effectsFromClaims(insight.opportunities, 'opportunity');
    const risk = bestEffect(risks);
    const opportunity = bestEffect(opportunities);
    const impact = !risk && !opportunity
        ? bestEffect(effectsFromClaims(insight.why_it_matters, 'impact').filter(effect => effect.metric
            && /может|могут|измен|сниж|повыш|выраст|зависит|риск/iu.test(effect.text)))
        : undefined;
    const effects = [risk, opportunity, impact].filter((effect): effect is ReportEffect => Boolean(effect));
    if (!effects.length) return;

    const additional = [...risks, ...opportunities].find(effect => effect.metric && effect.text.length <= 440
        && !effects.some(primary => primary.metric === effect.metric || primary.text === effect.text));
    if (effects.length < 3 && additional) effects.push(additional);
    const facts = shortClaims(insight.what_happened, 245).filter(claim => claim.kind === 'fact').slice(0, 2);
    const relevance = shortClaims(insight.why_it_matters, 320).find(claim => !effects.some(effect => effect.text === claim.text));
    const check = usefulCheck(insight?.actions);
    const condition = (insight.limitations ?? []).map(normalize).find(text => text.length > 0 && text.length <= 260);
    const original = reportWebUrl(item.url) ?? reportWebUrl(view.news?.url);
    const refs = [...facts.flatMap(claim => claim.sources ?? []), ...(relevance?.sources ?? []),
        ...effects.flatMap(effect => effect.refs), ...(check?.refs ?? [])];
    const links = collectLinks(view.sources, refs, original ? { url: original, title: 'Исходная публикация' } : undefined);
    return { item, facts: facts.map(claim => claim.text), relevance: relevance?.text, effects, check: check?.text, condition, links };
}

export function buildReportBrief(items: FeedItem[], insights: Record<number, InsightView>, turn?: CollectionTurn): ReportBriefData {
    const entries: ReportBriefItem[] = [];
    const storyIds = new Set<number>();
    for (const item of items) {
        if (storyIds.has(item.story_id)) continue;
        const entry = briefReportItem(item, insights[item.story_id]);
        if (entry) {
            entries.push(entry);
            storyIds.add(item.story_id);
            if (entries.length === REPORT_ANALYSIS_LIMIT) break;
        }
    }
    const synthesis = shortClaims(turn?.response?.summary, 480)[0];
    const summary = synthesis && { text: synthesis.text, links: collectLinks(turn?.sources, synthesis.sources ?? []) };
    return { entries, summary, selectedCount: items.length };
}

export function briefReportMetrics(items: ReportBriefItem[]): string[] {
    return [...new Set(items.flatMap(item => item.effects.flatMap(effect => effect.metric ? [effect.metric] : [])))].slice(0, 5);
}

export function reportEffectText(effect: ReportEffect, limit: number): { text?: string; shortened: boolean } {
    if (effect.text.length <= limit) return { text: effect.text, shortened: false };
    const first = effect.text.split(/(?<=[.!?])(?=\s+[А-ЯЁA-Z«])/u, 1)[0];
    const qualified = /может|могут|можно|риск|возможн|вероятн|если|зависит/iu.test(first);
    if (first.length <= limit && effect.metric && metricFromText(first) === effect.metric && qualified) {
        return { text: first, shortened: true };
    }
    return { shortened: true };
}

/** Both the measurement copy and the printable copy use the same row styles. */
export function paginateBrief(rows: number[], pageHeight: number, firstHeader: number, nextHeader: number): number[][] {
    const pages: number[][] = [[]];
    let remaining = pageHeight - firstHeader;
    for (const [index, height] of rows.entries()) {
        if (height > remaining && (pages.at(-1)!.length || pages.length === 1)) {
            pages.push([]);
            remaining = pageHeight - nextHeader;
        }
        pages.at(-1)!.push(index);
        remaining -= height;
    }
    return pages;
}
