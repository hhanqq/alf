export type ClarificationGap = {
    subject: string;
    label: string;
    placeholder: string;
};

const currency = /валют[а-яё]*|номинирован[а-яё]*/iu;
const direction = /направлен[а-яё]*(?:\s+(?:внешней\s+)?(?:торговл[а-яё]*|плат[её]ж[а-яё]*|операци[а-яё]*))?|закупаете ли|импорт\s*(?:\/|или)\s*экспорт/iu;
const prompts: {matches: (text: string) => boolean; gap: ClarificationGap}[] = [
    {matches: text => currency.test(text) && direction.test(text),
        gap: {subject:'Направление торговли и валюта расчётов', label:'направление торговли и валюту расчётов',
            placeholder:'Например, закупаем топливо у поставщика в Грузии и рассчитываемся в лари (GEL)'}},
    {matches: text => currency.test(text),
        gap: {subject:'Валюта расчётов', label:'валюту расчётов',
            placeholder:'Например, расчёты с этим поставщиком идут в евро (EUR)'}},
    {matches: text => /маршрут|способ доставк|пункт пропуска|перевозчик/iu.test(text),
        gap: {subject:'Маршрут и условия доставки', label:'маршрут и условия доставки',
            placeholder:'Например, партия идёт автотранспортом через Верхний Ларс'}},
    {matches: text => /договор[а-яё]*\s+(?:кредит[а-яё]*|лизинг[а-яё]*)|(?:процентн[а-яё]*\s+|тип\s+|вид\s+|базов[а-яё]*\s+)ставк|кредит[а-яё]*|лизинг[а-яё]*|(?:остат[а-яё]*|срок[а-яё]*)\s+долг[а-яё]*/iu.test(text),
        gap: {subject:'Условия финансирования', label:'условия финансирования',
            placeholder:'Например, ставка по оборотному кредиту фиксирована до погашения'}},
    {matches: text => /запас[а-яё]*|остат[а-яё]*\s+(?:сырья|топлива|товар[а-яё]*|материал[а-яё]*)/iu.test(text),
        gap: {subject:'Запасы и пополнение', label:'запасы и сроки пополнения',
            placeholder:'Например, текущих запасов дизтоплива хватит на две недели'}},
    {matches: text => /ассортимент|дол[яеию]\s+[^,.]{0,70}\s+в\s+(?:вашей\s+)?(?:выручке|закупках|продажах)/iu.test(text),
        gap: {subject:'Ассортимент и доля товара', label:'ассортимент или долю товара',
            placeholder:'Например, скумбрия занимает около 10% закупок'}},
    {matches: text => /отрасл[а-яё]*|профил[а-яё]*/iu.test(text) && /контрагент|отправител[а-яё]* платеж[а-яё]*|поставщик/iu.test(text),
        gap: {subject:'Деятельность контрагента', label:'деятельность контрагента',
            placeholder:'Например, этот заказчик обслуживает грузовые автопарки'}},
    {matches: text => direction.test(text),
        gap: {subject:'Направление торговли', label:'направление торговли',
            placeholder:'Например, импортируем материалы из Китая'}},
];

const missing = /не\s+(?:указан(?:а|о|ы)?|раскрыт(?:а|о|ы)?|известн(?:а|о|ы)?|подтвержд[её]н(?:а|о|ы)?|знаем|ясно)(?![а-яё])|неизвестн(?:а|о|ы)?(?![а-яё])|неясно|нет (?:данных|сведений)|недостаточно (?:данных|сведений)|(?:данных|сведений)(?: (?:о|в) [^,]{1,90})? нет|в данных [а-яё ]{0,36}отсутству[а-яё]+/giu;
const external = /(?:в|по) (?:доступн[а-яё]+ |полном )?(?:новост[а-яё]*|фрагмент[а-яё]*|публикаци[а-яё]*|статье|заголовк[а-яё]*|материале)|полный текст|официальн[а-яё]* (?:решени[а-яё]*|публикаци[а-яё]*)/iu;
const prefix = /^(?:не знаем|неясно|не ясно|неизвестно|(?:нет|недостаточно) (?:данных|сведений))$/iu;
const check = /^(?:уточните|сверьте|проверьте),?\s+/iu;

export function clarificationGaps(text: string, allowCheck = false): {end: number; gap: ClarificationGap}[] {
    const links: {end: number; gap: ClarificationGap}[] = [];
    const subjects = new Set<string>();
    for (const clause of text.matchAll(/[^.!?;\n]+/gu)) {
        const content = clause[0];
        const base = clause.index ?? 0;
        for (const marker of content.matchAll(missing)) {
            const start = marker.index ?? 0;
            const after = start + marker[0].length;
            const leading = content.slice(0, start).split(/\s(?:но|однако|поэтому)\s/iu).at(-1) ?? '';
            const following = content.slice(after);
            const startsWithGap = !leading.trim() || prefix.test(marker[0]) && Boolean(following.trim());
            const scope = startsWithGap ? marker[0] + following : leading.slice(-145) + marker[0];
            if (external.test(scope) || /^\s+(?:в|по) (?:доступн[а-яё]+ )?(?:новост|публикаци|фрагмент|статье|заголовк)/iu.test(following)) continue;
            add(scope, base + (startsWithGap ? content.trimEnd().length : after));
        }
        const requested = allowCheck ? content.trimStart().match(check) : null;
        if (requested && !external.test(content)) add(content.trimStart().slice(requested[0].length), base + content.trimEnd().length);
    }
    return links.sort((a, b) => a.end - b.end);

    function add(scope: string, end: number) {
        const gap = prompts.find(prompt => prompt.matches(scope))?.gap;
        if (!gap || subjects.has(gap.subject)) return;
        subjects.add(gap.subject);
        links.push({end, gap});
    }
}
