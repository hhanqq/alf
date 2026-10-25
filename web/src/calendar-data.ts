import type { Profile } from './api';

export type CalendarTopic = 'rates' | 'demand' | 'trade' | 'currency';
export const CALENDAR_TOPICS: Record<CalendarTopic, string> = { rates: 'Ставки и кредиты', demand: 'Потребительский спрос', trade: 'Внешняя торговля', currency: 'Валютный рынок' };
export interface BusinessCalendarEvent {
    id: string; title: string; topic: CalendarTopic; date: string; time?: string;
    description: string; sourceUrl: string; checkedAt: string;
    status: 'scheduled' | 'moved' | 'cancelled' | 'date-tbc'; previousDate?: string;
    result?: { url: string; publishedAt: string; storyId?: number };
    checks: string[];
}
const policy = 'https://www.cbr.ru/dkp/cal_mp/';
const stats = 'https://www.cbr.ru/calendar/';
export const CALENDAR_CHECKED_AT = '2026-10-25';
// Editorial snapshot of official schedules, not generated forecasts. Publication times are Moscow time.
export const CALENDAR_EVENTS: BusinessCalendarEvent[] = [
    { id: 'cbr-household-credit-2026-10', title: 'Кредитование населения', date: '2026-10-30', topic: 'demand', sourceUrl: stats,
        description: 'Банк России опубликует данные о кредитах физическим лицам на 1 октября. Это один из показателей условий потребительского спроса.',
        checks: ['Сопоставить динамику кредитования с допущениями о спросе в плане продаж.', 'Проверить собственные продажи и средний чек: общая статистика не описывает вашу компанию.'] },
    { id: 'cbr-fx-monthly-2026-10', title: 'Курсы валют за октябрь', date: '2026-11-02', topic: 'currency', sourceUrl: stats,
        description: 'Публикация среднемесячных номинальных курсов валют. Это данные за прошедший месяц, а не прогноз курса.',
        checks: ['Подготовить валютные допущения бюджета для сравнения с фактической динамикой.', 'Отдельно проверить валюты и даты расчётов по договорам.'] },
    { id: 'cbr-policy-summary-2026-11', title: 'Почему ЦБ принял решение по ставке', date: '2026-11-05', topic: 'rates', sourceUrl: policy,
        description: 'Резюме обсуждения ключевой ставки и комментарий к среднесрочному прогнозу после заседания 23 октября.',
        checks: ['Посмотреть, какие предпосылки прогноза изменились.', 'Сравнить их со ставкой и инфляцией, заложенными в финансовый план.'] },
    { id: 'cbr-corporate-rates-2026-09', title: 'Ставки по кредитам бизнесу', date: '2026-11-09', topic: 'rates', sourceUrl: stats,
        description: 'Средневзвешенные ставки по кредитам нефинансовым организациям за сентябрь. Рыночные средние не равны условиям вашего договора.',
        checks: ['Собрать условия действующего финансирования: срок, ставка, комиссии.', 'Сравнивать только сопоставимые сроки и виды кредитов.'] },
    { id: 'cbr-goods-trade-2026-09', title: 'Внешняя торговля товарами', date: '2026-11-11', time: '16:00', topic: 'trade', sourceUrl: stats,
        description: 'Данные о внешней торговле России товарами за сентябрь по методологии платёжного баланса.',
        checks: ['Проверить, затрагивает ли динамика ваши товарные группы и направления.', 'Сопоставить её с условиями и сроками ближайших поставок.'] },
    { id: 'cbr-settlement-currencies-2026-09', title: 'Валюты внешнеторговых расчётов', date: '2026-11-16', topic: 'currency', sourceUrl: stats,
        description: 'Валютная структура расчётов по внешнеторговым контрактам за сентябрь. Общая статистика не подтверждает доступность конкретного платёжного маршрута.',
        checks: ['Проверить валюты ближайших контрактов и способы расчёта.', 'Уточнить у банка условия по своим направлениям платежей.'] },
    { id: 'cbr-key-rate-2026-12', title: 'Решение по ключевой ставке', date: '2026-12-18', time: '13:30', topic: 'rates', sourceUrl: policy,
        description: 'Заседание Совета директоров Банка России. Публикация решения запланирована на 13:30 мск, пресс-конференция — на 15:00 мск. Решение ещё не известно.',
        checks: ['Проверить, есть ли в договорах плавающая ставка и когда она пересматривается.', 'Подготовить сценарии финансового плана при разных ставках.'] },
    { id: 'cbr-policy-summary-2026-12', title: 'Итоги обсуждения ставки в декабре', date: '2026-12-30', topic: 'rates', sourceUrl: policy,
        description: 'Резюме обсуждения ключевой ставки после заседания 18 декабря. Итог заседания не подставляется заранее.',
        checks: ['Посмотреть аргументы решения и условия изменения ставки.', 'Обновить предпосылки финансового плана, если появились новые основания.'] },
].map(event => ({ ...event, topic: event.topic as CalendarTopic, status: 'scheduled', checkedAt: CALENDAR_CHECKED_AT }));

/** Explain the evidence; a product flag does not prove current contract terms. */
export function calendarRelevance(event: BusinessCalendarEvent, profile: Profile): string | null {
    const { products, fts_countries, okved_code } = profile.features;
    if (event.topic === 'rates') {
        if (products.includes('loan') || products.includes('leasing')) return 'В профиле есть кредиты или лизинг — стоит проверить зависимость платежей от ставки.';
        if (event.id === 'cbr-corporate-rates-2026-09') return null;
        if (products.includes('deposit')) return 'В профиле есть депозиты — новые условия рынка могут быть полезны при пересмотре размещений.';
    }
    if (['trade','currency'].includes(event.topic) && fts_countries.length) return 'В данных ФТС есть внешняя торговля компании — стоит проверить связь с вашими расчётами.';
    if (event.topic === 'demand' && /^46\./.test(okved_code)) return 'В профиле оптовая торговля. Потребительский спрос может отражаться на заказах клиентов; связь нужно проверить.';
    if (event.topic === 'demand' && /^(45|47|55|56)\./.test(okved_code)) return 'Компания работает в торговле или услугах для потребителей — динамика кредитования даёт контекст спроса.';
    return null;
}

export function preparationFor(event: BusinessCalendarEvent, profile: Profile): string[] {
    const products = profile.features.products;
    if (event.topic === 'rates' && event.id !== 'cbr-corporate-rates-2026-09' && !products.some(product => ['loan','leasing'].includes(product)) && products.includes('deposit')) {
        return ['Проверить сроки окончания депозитов и потребность в свободных средствах.', 'После публикации сравнить доступные условия размещения с текущими.'];
    }
    return event.checks;
}
