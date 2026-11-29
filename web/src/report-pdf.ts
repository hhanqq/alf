import type {Content, ContentText, TDocumentDefinitions} from 'pdfmake/interfaces';
import regularUrl from 'pdfmake/build/fonts/Roboto/Roboto-Regular.ttf?url';
import boldUrl from 'pdfmake/build/fonts/Roboto/Roboto-Medium.ttf?url';
import {hasReportContent, type ReportBriefData} from './report-brief';
import {benchmarkCaption, benchmarksForEvent, comparisonBars, comparisonsForEvent, groupMetricImpacts, reportBenchmarkLabels, visibleBenchmarks} from './report-metric-display';
import {marketCoordinates} from './components/market-coordinates';
import type {ReportSnapshot} from './report-snapshot';
import {reportDay, reportDate, reportPeriodLabel, reportWebUrl} from './report-utils';

const ink = '#22252B';
const muted = '#555E69';
const linkColor = '#22568C';
const title = 'Аналитический отчёт';

function heading(text: string): Content {
    return {text, style: 'heading', headlineLevel: 2};
}

function definition(snapshot: ReportSnapshot, brief: ReportBriefData): TDocumentDefinitions {
    const content: Content[] = [
        {text: title, fontSize: 30, bold: true, lineHeight: 1.06},
        {text: snapshot.company, fontSize: 17, bold: true, margin: [0, 8, 0, 2]},
        {text: [reportPeriodLabel(snapshot), snapshot.role].filter(Boolean).join('   ·   '), color: muted},
    ];

    content.push(heading('Влияние на показатели компании'));
    const benchmarks = visibleBenchmarks(brief.metricImpacts, snapshot);
    const groups = groupMetricImpacts(brief.metricImpacts);
    if (!groups.length) content.push({text:'В выбранных материалах недостаточно данных, чтобы связать событие с конкретным показателем компании.', color:muted});
    for (const [event, rows] of groups) {
        rows.forEach((row, index) => {
            const stack: Content[] = [];
            if (index === 0) stack.push({text:event, bold:true, margin:[0, 10, 0, 5]});
            stack.push(
                {text:[
                    {text:row.metric + ' · ' + row.unit, bold:true},
                    {text:'   ' + (row.status === 'conditional' ? 'Сценарий для проверки' : 'Возможное влияние'), fontSize:9, color:muted},
                ], margin:[0, 1, 0, 3]},
                {text:[row.mechanism, ...row.sourceNumbers.map(n => ({
                    text:' [' + n + ']', fontSize:9, color:linkColor, linkToDestination:'source-' + n,
                }))]},
            );
            if (row.condition) stack.push({text:[{text:'Что проверить. ', bold:true}, row.condition], color:muted, margin:[0, 3, 0, 0]});
            content.push({stack, margin:[0, 4, 0, 7], unbreakable:event.length + row.mechanism.length + row.condition.length < 900});
        });
        for (const comparison of comparisonsForEvent(rows)) {
            const stack: Content[] = [{text:comparison.title + ' · ' + comparison.unit, bold:true, margin:[0, 0, 0, 4]}];
            for (const point of comparisonBars(comparison)) {
                stack.push({text:[point.label + '   ', {text:point.value, bold:true}], fontSize:10, margin:[0, 0, 0, 2]});
                if (comparison.values.length > 1) {
                    stack.push({canvas:[
                        {type:'rect', x:0,y:0,w:235,h:4,color:'#dce4d3'},
                        {type:'rect', x:0,y:0,w:235*point.share,h:4,color:'#477105'},
                    ], margin:[0, 0, 0, 4]});
                }
            }
            if (comparison.note) stack.push({text:comparison.note, color:muted, fontSize:9});
            stack.push({text:comparison.sources.map((source, i) => ({
                text:(i ? '   ·   ' : '') + source.title, link:source.url, color:linkColor,
            })), fontSize:9, margin:[0, 3, 0, 0]});
            content.push({stack, margin:[0, 8, 0, 5], unbreakable:true});
        }
        for (const series of benchmarksForEvent(event, brief.metricImpacts, benchmarks)) {
            const stack: Content[] = [{text:reportBenchmarkLabels[series.id] + ' · Рыночный ориентир', bold:true}];
            if (series.points.length > 1) {
                const points = marketCoordinates(series.points, 360, 48, 3).map(([x,y]) => ({x,y}));
                stack.push({canvas:[{type:'polyline', points, lineWidth:1.5, lineColor:'#477105'}]});
            }
            stack.push({text:[benchmarkCaption(series.points) + ' · ', {text:'Банк России', link:'https://www.cbr.ru/', color:linkColor}], color:muted, fontSize:9});
            content.push({stack, margin:[0, 8, 0, 5], unbreakable:true});
        }
    }

    for (const section of brief.sections) {
        content.push(heading(section.title));
        for (const line of section.lines) {
            const text: Content[] = [];
            if (line.label) text.push({text: line.label + '. ', bold: true});
            text.push(line.text);
            for (const n of line.sourceNumbers) {
                text.push({text: ' [' + n + ']', fontSize: 9, color: linkColor, linkToDestination: 'source-' + n});
            }
            const stack: Content[] = [{text, margin: [0, 5, 0, 2]}];
            for (const condition of line.conditions) {
                stack.push({text: condition, color: muted, margin: [12, 0, 0, 3]});
            }
            // Short findings keep their conditions on the same page. Longer quotations can span pages.
            const length = [line.label, line.text, ...line.conditions].join(' ').length;
            content.push({stack, unbreakable: length <= 900});
        }
    }
    if (brief.sources.length) content.push(heading('Источники'));
    brief.sources.forEach((source, i) => {
        const url = reportWebUrl(source.url);
        const date = source.date && reportDay(source.date) ? reportDate(source.date) : source.date;
        const text: Content[] = [
            {text: '[' + (i + 1) + ']   ', bold: true},
            {text: source.title, bold: true, link: url, color: url ? linkColor : ink},
        ];
        if (date) text.push({text: '   ·   ' + date, color: muted});
        const citation: ContentText & {id: string} = {text, id: 'source-' + (i + 1), fontSize: 10, margin: [0, 6, 0, 1]};
        const entry: Content[] = [citation];
        if (source.detail) entry.push({text: source.detail, fontSize: 10, color: muted});
        content.push({stack:entry, unbreakable:source.title.length < 600});
    });
    return {
        language: 'ru-RU', info: {title, subject: snapshot.company},
        pageSize: 'A4', pageMargins: [44, 53, 44, 48],
        defaultStyle: {font: 'Roboto', fontSize: 11, color: ink, lineHeight: 1.16},
        styles: {heading: {bold: true, fontSize: 17, margin: [0, 15, 0, 3], lineHeight: 1.1}},
        header: {
            text: 'Альфа-Бизнес', color: '#B12721', bold: true, fontSize: 10, margin: [48, 28, 48, 0],
        },
        footer: (page, pages) => ({
            text: page + ' / ' + pages, alignment: 'right', color: muted, fontSize: 9, margin: [48, 14, 48, 0],
        }),
        pageBreakBefore: (node, other) => node.headlineLevel === 2 && other.getFollowingNodesOnPage().length === 0,
        content,
    };
}

export async function downloadReportPdf(snapshot: ReportSnapshot, brief: ReportBriefData, signal?: AbortSignal): Promise<void> {
    signal?.throwIfAborted();
    if (!hasReportContent(brief)) throw new Error('В выбранных материалах нет подтверждённых выводов для отчёта.');
    const {default: pdfMake} = await import('pdfmake/build/pdfmake.min');
    signal?.throwIfAborted();
    pdfMake.setFonts({Roboto: {
        normal: new URL(regularUrl, location.href).href,
        bold: new URL(boldUrl, location.href).href,
    }});
    const blob = await pdfMake.createPdf(definition(snapshot, brief)).getBlob();
    signal?.throwIfAborted();
    const link = document.createElement('a');
    const company = snapshot.company.replace(/[<>:"/\\|?*\u0000-\u001F]/g, ' ').trim().slice(0, 72);
    link.download = [title, company, snapshot.from, snapshot.to !== snapshot.from && snapshot.to].filter(Boolean).join(' — ') + '.pdf';
    link.href = URL.createObjectURL(blob);
    try {
        document.body.appendChild(link);
        link.click();
    } finally {
        link.remove();
        setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
    }
}
