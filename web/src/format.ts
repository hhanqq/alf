export const KIND_TITLE = {
    fact: 'Факт',
    alfa_analytics: 'Позиция Альфа-Банка',
    model: 'Оценка сервиса',
} as const;

export const PRODUCTS: Record<string, string> = {
    loan: 'Кредитование и рефинансирование',
    fx_hedge: 'Валютный контроль и хеджирование',
    guarantee: 'Банковские гарантии',
    ved_support: 'Сопровождение ВЭД',
    deposit: 'Депозиты и размещение ликвидности',
    salary_project: 'Зарплатный проект',
};

export const PRODUCT_TITLES: Record<string, string> = {
    loan: 'Кредиты',
    deposit: 'Депозиты',
    leasing: 'Лизинг',
    guarantee: 'Гарантии',
    factoring: 'Факторинг',
    salary_project: 'Зарплатный проект',
    rko: 'РКО',
};

export const EVENT_TYPES: Record<string, string> = {
    monetary_policy: 'Денежно-кредитная политика',
    fx: 'Валютный рынок',
    prices: 'Цены',
    commodity_prices: 'Сырьевые рынки',
    regulation: 'Регулирование',
    tax: 'Налоги',
    trade: 'Внешняя торговля',
    tariffs: 'Тарифы',
    demand: 'Спрос',
    industry: 'Отрасль',
    corporate: 'Компании',
    budget: 'Бюджет',
    labor: 'Рынок труда',
    markets: 'Финансовые рынки',
    other: 'Событие',
};

export const FEEDBACK_REASONS: { value: string; title: string }[] = [
    { value: 'not_relevant', title: 'Не про мой бизнес' },
    { value: 'wrong_facts', title: 'Ошибка в фактах' },
    { value: 'too_generic', title: 'Слишком общо' },
    { value: 'no_bank_view', title: 'Не хватает позиции банка' },
    { value: 'other', title: 'Другое' },
];

export const STEP_KIND: Record<string, string> = {
    plan: 'План',
    tool: 'Инструмент',
    search: 'Поиск',
    llm: 'Модель',
    check: 'Самопроверка',
    final: 'Итог',
};

const num = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 });

export const fmtNum = (v: number) => num.format(v);

export function fmtDateTime(s: string): string {
    return new Date(s).toLocaleString('ru-RU', { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' });
}

/** 2026-09-02 → 2 сентября 2026 */
export function fmtDay(s?: string): string {
    const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s ?? '');
    if (!m) return s ?? '';
    return new Date(+m[1], +m[2] - 1, +m[3]).toLocaleDateString('ru-RU', {
        day: 'numeric',
        month: 'long',
        year: 'numeric',
    });
}

export const isWebLink = (url?: string) => /^https?:\/\//.test(url ?? '');

export const capitalize = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s);
