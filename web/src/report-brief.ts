import type {Claim, CollectionTurn, FeedItem, InsightView, Profile, Source} from './api';
import {overviewImpactCopy} from './components/overview-impact';
import {reviewedCaseImpacts} from './report-reviewed-cases';
import {classifyMetricEffects} from './report-company-metrics';
import {reportWebUrl} from './report-utils';

const metrics: [RegExp, string][] = [
    [/закуп\p{L}*\s+(?:запчаст|детал)/iu, 'Закупки запчастей'],
    [/спрос\p{L}*\s+на\s+(?:запчаст|узл|детал)/iu, 'Спрос на запчасти'],
    [/закупочн\p{L}*\s+цен|стоимост\p{L}*\s+закуп|затрат\p{L}*\s+на\s+закуп|цен\p{L}*\s+у\s+поставщик/iu, 'Стоимость закупок'],
    [/стоимост\p{L}*\s+поставок/iu, 'Стоимость поставок'],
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

export type ReportLine = {label: string; text: string; conditions: string[]; sourceNumbers: number[]};
export type ReportSection = {title: string; lines: ReportLine[]};
export type ReportSource = {title: string; url?: string; date?: string; detail?: string};
export type ReportComparison = {
    title: string;
    unit: string;
    values: {label: string; value: number}[];
    note?: string;
    sources: {title: string; url: string}[];
};
export type ReportMetricImpact = {
    metric: string;
    unit: string;
    benchmark?: 'usd_rub' | 'eur_rub' | 'cny_rub' | 'key_rate';
    comparison?: ReportComparison;
    event: string;
    mechanism: string;
    condition: string;
    status: 'potential' | 'conditional';
    sourceNumbers: number[];
};
export type ReportMetricCandidate = Omit<ReportMetricImpact, 'sourceNumbers'> & {evidence: Source[]};
export type ReportBriefData = {sections: ReportSection[]; sources: ReportSource[]; metricImpacts?: ReportMetricImpact[]};
export const hasReportContent = (brief: ReportBriefData) => brief.sections.length > 0 || Boolean(brief.metricImpacts?.length);

export const REPORT_ANALYSIS_LIMIT = 12;
type Finding = Omit<ReportLine, 'sourceNumbers'> & {section: string; evidence: Source[]; metricImpact?: ReportMetricCandidate};
const clean = (value: string) => value.replace(/\s+/gu, ' ').trim();
// Preserve decimal separators, signs and internal punctuation when comparing claims.
const key = (value: string) => clean(value).toLocaleLowerCase('ru').replace(/ё/gu, 'е').replace(/[.!?]+$/u, '');
const metric = (text: string) => metrics.find(([pattern]) => pattern.test(text))?.[1];
const diagnostic = /не зна(?:ем|ю)|не уверен|неясно|не ясно|не можем (?:сказать|установить|оценить)|нет оснований (?:считать|утверждать)|неизвест|не известн|не (?:указан|раскрыт|подтвержд[её]н|располагаем)|недоста(?:ёт|ет|точно) (?:данных|информации|сведений)|нет (?:данных|информации|сведений)|гипотез|не удалось|нельзя (?:оценить|определить|установить)|только (?:по заголовку|фрагмент)|данных недостаточно/iu;
const speculation = /возможно|вероятно|предполож|по-видимому/iu;
const legacyModel = /stub|mock|demo|fallback|prefilter|(?:^|[/:_-])rules(?:[/:_-]|$)/iu;
const numbers = (value: string) => value.match(/\d+(?:[.,]\d+)?/gu)?.map(n => n.replace(',', '.')) ?? [];
const businessText = (value?: string): value is string => typeof value === 'string' && Boolean(value.trim()) && !diagnostic.test(value) && !speculation.test(value);

function evidenceFor(claim: Claim, sources: Record<string, Source>): Source[] {
    if (!businessText(claim.text) || claim.product || claim.paid_solution || !claim.sources?.length) return [];
    const evidence: Source[] = [];
    for (const ref of new Set(claim.sources)) {
        const source = sources[ref];
        if (!source || typeof source.title !== 'string' || !source.title.trim() || source.ref !== ref ||
            !(source.text?.trim() || reportWebUrl(source.url) || source.date || source.value != null || source.page)) return [];
        evidence.push(source);
    }
    const tokens = new Set(evidence.flatMap(s => numbers([s.title, s.text, s.date, s.value].join(' '))));
    return numbers(claim.text).every(n => tokens.has(n)) ? evidence : [];
}

function hasCompany(evidence: Source[]) {
    return evidence.some(s => (s.kind === 'counterparty' || s.kind === 'feature') && s.text?.trim());
}

function evidenceForCompany(claim: Claim, sources: Record<string, Source>, newsRef: string) {
    const evidence = evidenceFor(claim, sources);
    return hasCompany(evidence) && evidence.some(s => s.ref === newsRef && s.kind === 'news') ? evidence : [];
}

function acceptedView(item: FeedItem, insights: Record<number, InsightView>) {
    const view = insights[item.story_id];
    if (view?.id !== item.insight_id || view?.story_id !== item.story_id || !view.insight?.model || legacyModel.test(view.insight.model)) return;
    if (item.insight_updated_at && item.insight_updated_at !== view.created_at) return;
    return view;
}

// Editorial copies of two verified measurements and one classification. Changed
// periods, figures, comparators or activities always retain the source wording.
const truckMarketMeasurements = [
    'Стоимость поставок грузовых автомобилей из Китая в Россию в октябре 2026 года составила $112 млн — на 22,5% меньше, чем в сентябре, когда был зафиксирован максимальный показатель с начала года.',
    'По итогам января–октября 2026 года поставки достигли $907 млн, что на 46,8% превышает результат за аналогичный период прошлого года.',
];
const partsActivity = '45.31.1 Торговля оптовая автомобильными деталями, узлами и принадлежностями, кроме деятельности агентов';

// An older full analysis may have reliable market measurements and company activity
// even when its proposed direction or settlement currency was rejected by the feed.
// Keep those independent facts scoped to the market and company profile respectively.
function marketFinding(item: FeedItem, view: InsightView): Finding[] {
    const newsRef = 'news:' + item.news_id;
    const scope = view.insight.why_it_matters?.flatMap(claim => evidenceForCompany(claim, view.sources, newsRef))
        .find(source => source.ref === 'feature:okved' && businessText(source.text));
    if (!scope?.text) return [];
    const facts = (view.insight.what_happened ?? []).filter(claim => {
        if (claim.kind !== 'fact' || !/[0-9]/u.test(claim.text) || !/(?:стоимост|объ[её]м|поставк|выручк|продаж|спрос|ставк|цен[аыу]|курс|инфляци|экспорт|импорт|производств)/iu.test(claim.text)) return false;
        const refs = evidenceFor(claim, view.sources);
        return refs.length === 1 && refs[0].ref === newsRef && refs[0].kind === 'news' && Boolean(refs[0].text);
    });
    const statements = [...new Map(facts.map(c => [key(c.text), clean(c.text)])).values()].slice(0, 2);
    if (!statements.length) return [];
    const reviewed = statements.length === 2 && truckMarketMeasurements.every((statement, i) => statement === statements[i]);
    const text = reviewed
        ? 'В октябре 2026 года стоимость поставок грузовиков из Китая в Россию снизилась на 22,5% к сентябрю, до 112 млн долларов. За январь–октябрь 2026 года она выросла на 46,8% год к году, до 907 млн долларов.'
        : statements.join(' ');
    const activity = clean(scope.text);
    const description = activity === partsActivity ? 'Компания торгует автодеталями оптом.' : activity.replace(/^\d+(?:\.\d+)+\s+/u, '');
    const section = metric(text) ?? 'Отраслевые показатели';
    const findings: Finding[] = [
        {section, label:'Динамика рынка', text, conditions:[], evidence:[view.sources[newsRef]]},
        {section, label:'Вид деятельности компании', text:description, conditions:[], evidence:[scope]},
    ];
    if (reviewed && activity === partsActivity && scope.kind === 'feature' && view.feedback_reason !== 'not_relevant') {
        // The two market comparisons do not measure the size of the vehicle fleet
        // or this wholesaler's sales. Compare its own orders only if it serves this segment.
        findings[0].metricImpact = {
            metric: 'Заказы на запчасти для китайских грузовиков', unit: 'заказы',
            event: clean(view.sources[newsRef].title), status: 'conditional',
            mechanism: 'Динамика поставок грузовиков в Россию даёт оптовику повод проверить спрос на детали для этой техники.',
            condition: 'Если вы продаёте такие детали автопаркам или сервисам, сравните число заказов по этим артикулам за сопоставимые периоды.',
            evidence: [view.sources[newsRef], scope],
        };
    }
    // A conditional instruction can stand on its own. Preserve its complete
    // applicability clause; the historical analysis is not evidence of an actual transaction.
    for (const action of view.insight.actions ?? []) {
        const evidence = evidenceForCompany(action, view.sources, newsRef);
        if (!evidence.length || !/^если\s+.{3,180},\s*(?:проверьте|сравните|сопоставьте|сверьте)(?:,?\s+)/iu.test(action.text)) continue;
        const [instruction, explanation] = clean(action.text).split(/:\s+/u, 2);
        if (instruction.length > 260 || (explanation && /(?:если|при условии|только при|кроме случаев)/iu.test(explanation))) continue;
        findings.push({section, label:'Что проверить', text:instruction.replace(/[.!?]*$/u, '.'), conditions:[], evidence});
        break;
    }
    return findings;
}

function findingsFor(item: FeedItem, view?: InsightView): Finding[] {
    const signal = item.company_signal;
    const assessment = item.assessment;
    if (assessment && (!assessment.model || assessment.relation_status !== 'confirmed' || assessment.uncertainty === 'evidence_unavailable'
        || assessment.uncertainty === 'relation_unconfirmed' || legacyModel.test(assessment.model))) return [];
    if (!signal) return !assessment && view ? marketFinding(item, view) : [];
    const basis = assessment ?? view?.insight;
    const sources = assessment?.sources ?? view?.sources;
    if (!basis || !sources) return [];
    const newsRef = 'news:' + item.news_id;
    const conditions = [...new Map((signal.conditions ?? []).map(text => [key(text), clean(text)])).values()].filter(Boolean);
    // Never delete an unknown qualification and keep the outcome that depended on it.
    const safeContext = conditions.every(text => businessText(text));
    const rows: Finding[] = [];
    function append(label: string, text: string | undefined, claims: Claim[] | undefined, qualifiers: string[], topic?: string) {
        if (!businessText(text)) return;
        const claim = claims?.find(c => key(c.text) === key(text));
        if (!claim) return;
        const evidence = evidenceForCompany(claim, sources!, newsRef);
        if (!evidence.length) return;
        const copy = label === 'Риск' || label === 'Возможность'
            ? overviewImpactCopy(label === 'Риск' ? 'risk' : 'opportunity', text) : {value: text};
        const value = clean(copy.value);
        const attached = [...new Map([...(copy.note ? [copy.note] : []), ...qualifiers]
            .filter(q => !key(value).includes(key(q))).map(q => [key(q), q])).values()];
        rows.push({section: topic ?? metric(value) ?? 'Деятельность компании', label, text:value, conditions:attached, evidence});
    }
    const reasons = assessment?.relation_basis ?? view?.insight.why_it_matters;
    if (safeContext) {
        append('Связь с компанией', signal.conclusion, reasons, conditions);
        if (assessment?.uncertainty !== 'conditions_unknown') {
            append('Риск', signal.risk, basis.risks, conditions);
            append('Возможность', signal.opportunity, basis.opportunities, conditions);
        }
    }
    const topic = rows[0]?.section;
    for (const check of signal.checks ?? []) {
        if (!businessText(check)) continue;
        if (assessment?.uncertainty === 'conditions_unknown' && assessment.missing_conditions?.includes(check)) {
            const evidence = (reasons ?? []).flatMap(c => evidenceForCompany(c, sources, newsRef));
            if (evidence.length) rows.push({section:topic ?? metric(check) ?? 'Деятельность компании', label:'Что проверить', text:clean(check), conditions:[], evidence});
        } else if (!assessment && safeContext) {
            append('Что проверить', check, view?.insight.actions, conditions, topic);
        }
    }
    return rows.length || !view || assessment ? rows : marketFinding(item, view);
}

function collectionFindings(turn?: CollectionTurn): Finding[] {
    if (turn?.status !== 'done' || !turn.sources || !turn.response) return [];
    const rows: Finding[] = [];
    // The server adds these provenance notes independently of the claims. Older
    // turns can also hold material business qualifications in this field.
    const serviceNotes = new Set([
        'Основания зафиксированы на дату создания подборки; актуальные условия договоров, планы и ограничения компании следует уточнить перед решением.',
        'Часть утверждений исключена при проверке источников.',
    ]);
    const conditions = [...new Set((turn.response.limitations ?? []).map(clean))].filter(note => note && !serviceNotes.has(note));
    if (conditions.some(note => !businessText(note))) return [];
    for (const claim of [...(turn.response.summary ?? []), ...(turn.response.connections ?? [])]) {
        const evidence = evidenceFor(claim, turn.sources);
        // A period synthesis is a sourced connection. Single news paraphrases belong in the feed.
        if (evidence.filter(s => s.kind === 'news').length < 2 && !(hasCompany(evidence) && evidence.some(s => s.kind === 'news'))) continue;
        rows.push({section:'Выводы за период', label:'', text:clean(claim.text), conditions:conditions.filter(c => !key(claim.text).includes(key(c))), evidence});
    }
    return rows;
}

function sourceDetail(source: Source) {
    if (source.page) return 'Стр. ' + source.page;
    if (reportWebUrl(source.url) || !businessText(source.text)) return;
    const body = clean(source.text);
    const text = source.ref === 'feature:okved' && /^\d+(?:\.\d+)+\s/u.test(body) ? 'ОКВЭД ' + body : body;
    return text.length <= 165 ? text : text.slice(0, 163).replace(/\s+\S*$/u, '') + '…';
}

function buildSections(findings: Finding[], candidates: ReportMetricCandidate[]): ReportBriefData {
    const sections = new Map<string, ReportSection>();
    const sources: ReportSource[] = [];
    const numbers = new Map<string, number>();
    const unique = new Map<string, ReportLine>();

    function references(evidence: Source[]): number[] {
        const refs = new Set<number>();
        for (const source of evidence) {
            const url = reportWebUrl(source.url);
            const title = clean(source.title);
            const detail = sourceDetail(source);
            const identity = url ? [source.kind, url, source.date ?? '']
                : [source.kind, title, source.date ?? '', source.page ?? '', source.text ?? '', source.value ?? ''];
            const id = JSON.stringify(identity);
            let number = numbers.get(id);
            if (number === undefined) {
                number = sources.push({title, url, date:source.date, detail});
                numbers.set(id, number);
            }
            refs.add(number);
        }
        return [...refs];
    }

    for (const finding of findings) {
        const {section, label, text, conditions, evidence} = finding;
        // Scope and qualifications are part of the claim, even when wording matches.
        const identity = JSON.stringify([key(text), conditions.map(key).sort()]);
        let line = unique.get(identity);
        if (!line) {
            line = {label, text, conditions, sourceNumbers:[]};
            unique.set(identity, line);
            if (!sections.has(section)) sections.set(section, {title:section, lines:[]});
            sections.get(section)!.lines.push(line);
        }
        for (const n of references(evidence)) if (!line.sourceNumbers.includes(n)) line.sourceNumbers.push(n);
    }
    const metricImpacts = candidates.map(({evidence, ...impact}) => ({...impact, sourceNumbers:references(evidence)}));
    return {sections:[...sections.values()], sources, ...(metricImpacts.length ? {metricImpacts} : {})};
}

/** Uses the completed analysis shown in the chat, including older analyses without a feed signal. */
export function eventMetricImpacts(item: FeedItem, view: InsightView, profile: Profile): ReportMetricCandidate[] {
    if (view.story_id !== item.story_id || view.news.id !== item.news_id || view.feedback_reason === 'not_relevant'
        || !view.insight.model || legacyModel.test(view.insight.model) || !view.insight.what_happened.length) return [];

    const event = view.applied_context?.length ? {...item, assessment:undefined, company_signal:undefined} : item;
    const rows = findingsFor(event, view);
    const conditions = event.company_signal?.conditions ?? [];
    if (conditions.every(condition => businessText(condition)) && !event.assessment?.uncertainty) {
        for (const [kind, claims] of [['risk', view.insight.risks], ['opportunity', view.insight.opportunities]] as const) {
            for (const claim of claims) {
                const evidence = evidenceForCompany(claim, view.sources, 'news:' + event.news_id);
                if (!evidence.length || rows.some(row => key(row.text) === key(claim.text))) continue;
                const copy = overviewImpactCopy(kind, claim.text);
                const qualifications = [...new Set([...(copy.note ? [copy.note] : []), ...conditions])]
                    .filter(condition => !key(copy.value).includes(key(condition)));
                rows.push({section:'', label:kind === 'risk' ? 'Риск' : 'Возможность', text:copy.value, conditions:qualifications, evidence});
            }
        }
    }
    return metricImpactsFor(event, view, rows, profile);
}

function metricImpactsFor(item: FeedItem, view: InsightView | undefined, rows: Finding[], profile?: Profile): ReportMetricCandidate[] {
    const assessment = item.assessment;
    if (view?.feedback_reason === 'not_relevant' || (assessment && (assessment.relation_status !== 'confirmed'
        || !assessment.model || legacyModel.test(assessment.model) || assessment.uncertainty === 'evidence_unavailable'
        || assessment.uncertainty === 'relation_unconfirmed'))) return [];

    const result: ReportMetricCandidate[] = [];
    for (const row of rows) {
        if (row.metricImpact) result.push(row.metricImpact);
        if (row.label !== 'Риск' && row.label !== 'Возможность') continue;
        const news = row.evidence.find(source => source.ref === 'news:' + item.news_id && source.kind === 'news');
        if (!news?.text?.trim() || !hasCompany(row.evidence)) continue;
        for (const effect of classifyMetricEffects(row.text, row.conditions)) {
            result.push({...effect, event:clean(news.title), evidence:row.evidence});
        }
    }
    // Prefer the analysis when the reviewed scenario addresses the same KPI.
    // More than one effect or condition for a KPI in the actual analysis is retained.
    const fromAnalysis = result.slice();
    for (const candidate of reviewedCaseImpacts(item, profile)) {
        const matching = fromAnalysis.filter(impact => impact.metric === candidate.metric);
        if (matching.length) {
            for (const impact of matching) {
                impact.benchmark ??= candidate.benchmark;
                impact.comparison ??= candidate.comparison;
            }
            continue;
        }
        if (assessment?.uncertainty === 'conditions_unknown') {
            const required = (assessment.missing_conditions ?? []).map(clean).filter(Boolean);
            if (!required.length) continue;
            const missing = required.filter(condition => !key(candidate.condition).includes(key(condition)));
            const notes = missing.map(condition => /[.!?]$/u.test(condition) ? condition : condition + '.');
            result.push({...candidate, condition: [candidate.condition, ...notes].join(' ')});
        } else result.push(candidate);
    }
    const distinct = new Map<string, ReportMetricCandidate>();
    for (const candidate of result) {
        const id = JSON.stringify([candidate.metric, key(candidate.mechanism), key(candidate.condition)]);
        const prior = distinct.get(id);
        if (prior) prior.evidence = [...new Set([...prior.evidence, ...candidate.evidence])];
        else distinct.set(id, candidate);
    }
    return [...distinct.values()];
}

export function buildReportBrief(items: FeedItem[], insights: Record<number, InsightView>, turn?: CollectionTurn, _failed?: number[], profile?: Profile): ReportBriefData {
    const findings = collectionFindings(turn);
    const candidates: ReportMetricCandidate[] = [];
    const seen = new Set<number>();
    let included = 0;
    for (const item of items) {
        if (seen.has(item.story_id)) continue;
        seen.add(item.story_id);
        const view = acceptedView(item, insights);
        const rows = findingsFor(item, view);
        const impacts = metricImpactsFor(item, view, rows, profile);
        if (!rows.length && !impacts.length) continue;
        findings.push(...rows);
        candidates.push(...impacts);
        if (++included === REPORT_ANALYSIS_LIMIT) break;
    }
    return buildSections(findings, candidates);
}
