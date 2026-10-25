import type { Profile } from './api';
import { calendarRelevance, type BusinessCalendarEvent } from './calendar-data';
import type { KeyFact } from './components/KeyFacts';

// Editorial display copy for the verified schedule. Full descriptions remain in EventDetails and ICS.
const PUBLICATION: Record<string, { value: string; note: string }> = {
    'cbr-household-credit-2026-10': { value: 'Данные о кредитах населению', note: 'По состоянию на 1 октября' },
    'cbr-fx-monthly-2026-10': { value: 'Средние курсы валют за октябрь', note: 'Данные за месяц, не прогноз курса' },
    'cbr-policy-summary-2026-11': { value: 'Аргументы решения ЦБ и прогноз', note: 'После заседания 23 октября' },
    'cbr-corporate-rates-2026-09': { value: 'Средние ставки по кредитам бизнесу', note: 'За сентябрь · не условия вашего договора' },
    'cbr-goods-trade-2026-09': { value: 'Внешняя торговля товарами', note: 'За сентябрь · по платёжному балансу' },
    'cbr-settlement-currencies-2026-09': { value: 'Валюты расчётов за сентябрь', note: 'Не подтверждает доступность платёжного маршрута' },
    'cbr-key-rate-2026-12': { value: 'Решение по ключевой ставке', note: 'Решение ещё неизвестно · пресс-конференция в 15:00 мск' },
    'cbr-policy-summary-2026-12': { value: 'Аргументы декабрьского решения ЦБ', note: 'После заседания 18 декабря' },
};
export function calendarFacts(event: BusinessCalendarEvent, profile: Profile): KeyFact[] {
    const original = PUBLICATION[event.id] ?? { value: event.title, note: event.description };
    const publication = event.status === 'cancelled' ? { value: event.title, note: 'Событие отменено' } : event.status === 'date-tbc' ? { value: event.title, note: 'Дата уточняется у источника' } : event.result ? { value: original.value, note: 'Результат опубликован · ссылка ниже' } : original;
    const known = Boolean(calendarRelevance(event, profile));
    let meaning = { value: 'Связь не подтверждена', note: 'В профиле недостаточно данных. Событие из общего расписания.' };
    if (known && event.topic === 'rates') meaning = profile.features.products.some(p => ['loan', 'leasing'].includes(p))
        ? { value: 'Условия финансирования', note: 'Зависимость ваших платежей от ставки нужно проверить.' }
        : { value: 'Условия размещения средств', note: 'В профиле есть депозиты. Текущие условия нужно проверить.' };
    if (known && event.topic === 'demand') meaning = { value: 'Ориентир для плана продаж', note: /^46\./.test(profile.features.okved_code) ? 'Возможная связь с заказами клиентов — требует проверки.' : 'Общая статистика не описывает продажи компании.' };
    if (known && ['trade', 'currency'].includes(event.topic)) meaning = { value: 'Контекст внешней торговли', note: 'Данные ФТС не подтверждают текущие валюты и маршруты.' };
    return [{ label: event.result ? 'Публикация' : event.status === 'cancelled' ? 'Отмена' : 'Что выйдет', ...publication }, { label: 'Для вашего бизнеса', ...meaning, emphasis: known }];
}

export type CalendarStep = { when: 'До публикации' | 'После публикации'; text: string };
const STEPS: Record<string, [string, string]> = {
    'cbr-household-credit-2026-10': ['Соберите продажи, средний чек и допущения плана.', 'Сравните динамику кредитования с планом спроса.'],
    'cbr-fx-monthly-2026-10': ['Проверьте валюты и даты платежей по договорам.', 'Сравните курсы с валютными допущениями бюджета.'],
    'cbr-policy-summary-2026-11': ['Подготовьте допущения плана по ставке и инфляции.', 'Сравните их с обновлёнными предпосылками ЦБ.'],
    'cbr-corporate-rates-2026-09': ['Соберите ставки, сроки и комиссии по кредитам.', 'Сравните только сопоставимые сроки и виды кредитов.'],
    'cbr-goods-trade-2026-09': ['Проверьте условия и сроки ближайших поставок.', 'Сопоставьте динамику со своими товарами и направлениями.'],
    'cbr-settlement-currencies-2026-09': ['Проверьте валюты контрактов и способы расчёта.', 'Уточните у банка условия по своим направлениям.'],
    'cbr-key-rate-2026-12': ['Проверьте, есть ли плавающая ставка и когда её пересматривают.', 'Подготовьте сценарии финансового плана при разных ставках.'],
    'cbr-policy-summary-2026-12': ['Подготовьте текущие допущения финансового плана.', 'Проверьте аргументы ЦБ перед обновлением плана.'],
};
export function calendarSteps(event: BusinessCalendarEvent, profile: Profile): CalendarStep[] {
    const products = profile.features.products;
    const values = event.topic === 'rates' && event.id !== 'cbr-corporate-rates-2026-09' && !products.some(p => ['loan', 'leasing'].includes(p)) && products.includes('deposit')
        ? ['Проверьте сроки депозитов и потребность в средствах.', 'Сравните новые условия размещения с текущими.']
        : STEPS[event.id] ?? event.checks;
    return values.map((text, index) => ({ when: index === 0 || (event.id === 'cbr-key-rate-2026-12' && products.some(p => ['loan', 'leasing'].includes(p))) ? 'До публикации' : 'После публикации', text }));
}
