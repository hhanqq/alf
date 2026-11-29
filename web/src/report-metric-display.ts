import type {MarketPoint} from './api';
import type {ReportComparison, ReportMetricImpact} from './report-brief';
import type {Indicator, Series} from './components/MarketIndicators';
import {reportDay, reportDate} from './report-utils';

export function groupMetricImpacts(rows: ReportMetricImpact[] = []) {
    const groups = new Map<string, ReportMetricImpact[]>();
    for (const row of rows) {
        const group = groups.get(row.event) ?? [];
        group.push(row);
        groups.set(row.event, group);
    }
    return [...groups];
}

export const reportBenchmarkLabels: Record<Indicator, string> = {
    usd_rub: 'Курс доллара, ₽ за 1 USD',
    eur_rub: 'Курс евро, ₽ за 1 EUR',
    cny_rub: 'Курс юаня, ₽ за 1 CNY',
    key_rate: 'Ключевая ставка, %',
};

export function benchmarkIds(rows: ReportMetricImpact[] = []): Indicator[] {
    return [...new Set(rows.flatMap(row => row.benchmark ? [row.benchmark] : []))];
}

export function periodPoints(points: MarketPoint[], from: string, to: string): MarketPoint[] {
    const values = new Map<string, number>();
    for (const point of points) {
        const day = point && typeof point.date === 'string' && reportDay(point.date);
        if (day && day >= from && day <= to && Number.isFinite(point.value)) values.set(day, point.value);
    }
    return [...values].sort(([a], [b]) => a.localeCompare(b)).map(([date, value]) => ({date, value}));
}

export function visibleBenchmarks(rows: ReportMetricImpact[] | undefined, snapshot: {from:string; to:string; benchmarks?:Series[]}) {
    const ids = benchmarkIds(rows);
    if (!Array.isArray(snapshot.benchmarks)) return [];
    return snapshot.benchmarks.flatMap(series => {
        if (!series || !ids.includes(series.id) || !Array.isArray(series.points)) return [];
        const points = periodPoints(series.points, snapshot.from, snapshot.to);
        return points.length ? [{id:series.id, points}] : [];
    });
}

export function benchmarkCaption(points: MarketPoint[]) {
    const format = (p: MarketPoint) => reportDate(p.date) + ' — ' + p.value.toLocaleString('ru-RU', {maximumFractionDigits:4});
    return (points.length > 1 ? [points[0], points[points.length - 1]] : points).map(format).join('  /  ');
}

export function benchmarksForEvent(event: string, rows: ReportMetricImpact[] | undefined, series: Series[]) {
    return series.filter(s => rows?.find(row => row.benchmark === s.id)?.event === event);
}

export function comparisonsForEvent(rows: Pick<ReportMetricImpact, 'comparison'>[]) {
    const comparisons = rows.flatMap(row => row.comparison ? [row.comparison] : []);
    return [...new Map(comparisons.map(comparison => [comparison.title, comparison])).values()];
}

export function comparisonBars(comparison: ReportComparison) {
    const maximum = Math.max(comparison.unit === '%' ? 100 : 0, ...comparison.values.map(point => point.value));
    return comparison.values.map(point => ({
        label: point.label,
        value: point.value.toLocaleString('ru-RU', {maximumFractionDigits:2}),
        share: maximum ? point.value / maximum : 0,
    }));
}
