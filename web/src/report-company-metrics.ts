import type {ReportMetricCandidate} from './report-brief';

type MetricRule = {name:string; unit:string; term:RegExp; check:string};
type Effect = Pick<ReportMetricCandidate, 'metric' | 'unit' | 'mechanism' | 'condition' | 'status'>;

// Units describe the internal series to inspect. A market quotation or a number
// in the model's claim cannot supply a measured change in that series.
const rules: MetricRule[] = [
    {name:'Выручка', unit:'₽', term:/выручк[ауи]/iu,
        check:'Сравните продажи по затронутым товарам или договорам за сопоставимые периоды.'},
    {name:'Валовая прибыль', unit:'₽', term:/валов(?:ая|ую|ой) прибыл[ьи]/iu,
        check:'Сопоставьте выручку и себестоимость по тем же продажам.'},
    {name:'Чистая прибыль', unit:'₽', term:/чист(?:ая|ую|ой) прибыл[ьи]/iu,
        check:'Сверьте ожидаемые доходы, расходы и налоги за тот же период.'},
    {name:'Валовая рентабельность продаж', unit:'%', term:/валов(?:ая|ую|ой) рентабельност[ьи]/iu,
        check:'Сравните долю валовой прибыли в выручке по затронутым продажам.'},
    {name:'Себестоимость', unit:'₽', term:/себестоимост[ьи]/iu,
        check:'Выделите затронутую статью затрат и сверьте её с планом на тот же объём.'},
    {name:'Стоимость закупок', unit:'₽', term:/стоимост[ьи] закуп(?:ок|ки)/iu,
        check:'Сверьте стоимость одинаковой корзины по действующим и новым условиям закупки.'},
    {name:'Расходы на логистику', unit:'₽', term:/расход(?:ы|ов) на (?:логистику|перевозку|доставку)/iu,
        check:'Сравните расходы на одном маршруте при том же объёме поставки.'},
    {name:'Расходы на топливо', unit:'₽', term:/расход(?:ы|ов) на топливо/iu,
        check:'Сопоставьте расходы на один и тот же объём топлива.'},
    {name:'Процентные расходы', unit:'₽', term:/процентн(?:ые|ых) расход(?:ы|ов)/iu,
        check:'Сверьте остаток долга, тип ставки и дату её пересмотра по договору.'},
    {name:'Срок поставки', unit:'дни', term:/срок(?:и|ов)? постав(?:ки|ок)/iu,
        check:'Сравните договорную и фактическую даты поставки по затронутым заказам.'},
    {name:'Срок получения оплаты', unit:'дни', term:/срок(?:и|ов)? (?:получения оплаты|оплаты покупател[яе]ми)/iu,
        check:'Сверьте сроки оплаты по договору и поступления по этим счетам.'},
    {name:'Количество заказов', unit:'заказы', term:/количеств[оа] заказов|числ[оа] заказов/iu,
        check:'Сравните число заказов по затронутому ассортименту за сопоставимые периоды.'},
];

const objectVerb = /(?:повыс|повыш|увелич|сниз|сниж|сокра(?:т|щ)|уменьш|измен|меня|удлин|сдви(?:г|н)|замедл|ускор)\p{L}*\s+(?:(?:ожидаем|планов|ваш|общ|совокупн)\p{L}*\s+)*$/iu;
const objectTail = /^\s*(?:$|[,.)]|(?:и|или|по|за|при|на|из-за|вследствие|от|в)\s|(?:вашей\s+компании|компании|сырья|деталей|материалов|продукции)(?=$|[,.)]|\s+(?:по|за|при|на|и|или|в)\s))/iu;
const ownChange = /^\s+(?:(?:ваш|эт)\p{L}*\s+компании\s+|компании\s+)?(?:мож(?:ет|но)|могут|буд(?:ет|ут))?\s*(?:выраст|возраст|снизитс|снизятс|сократитс|сократятс|повыситс|повысятс|увеличитс|увеличатс|уменьшитс|уменьшатс|изменитс|изменятс|раст[её]т|растут)/iu;
const otherOwner = /^\s+(?:(?:крупн|иностранн|основн)\p{L}*\s+)?(?:друг\p{L}*\s+компани|отрасл|по рынку|рынка|сектор|поставщик|конкурент|клиент|покупател|контрагент|импорт[её]р|экспорт[её]р|производител|ритейлер|перевозчик)/iu;
const negative = /(?:^|[^\p{L}])(?:не|нет|без)(?:[^\p{L}]|$)|отсутств|исключ[аеёи]/iu;
const conditional = /(?:^|[^\p{L}])(?:если|при|в случае)(?:[^\p{L}]|$)/iu;

export function classifyMetricEffects(text: string, conditions: string[]): Effect[] {
    // Only explicit consequences of an accepted risk/opportunity enter the map.
    // Conditional clauses, cited market numbers and statements of no effect
    // cannot be reinterpreted as changes to the company's own KPI.
    if (negative.test(text) || /\d/u.test(text)) return [];
    const effects = text.split(/[.!?;]/u).map(sentence =>
        sentence.trim().replace(/^если\s+[^,]+,\s*/iu, '').split(/,?\s+(?:если|при условии|в случае если)\s+/iu)[0]);
    return rules.flatMap(rule => {
        const affected = effects.some(sentence => {
            const match = rule.term.exec(sentence);
            if (!match) return false;
            const after = sentence.slice(match.index + match[0].length);
            if (otherOwner.test(after)) return false;
            return (objectVerb.test(sentence.slice(0, match.index)) && objectTail.test(after)) || ownChange.test(after);
        });
        if (!affected) return [];
        return [{metric:rule.name, unit:rule.unit, mechanism:text, condition:[...conditions, rule.check].join(' '),
            status:conditions.length || conditional.test(text) ? 'conditional' : 'potential'}];
    });
}
