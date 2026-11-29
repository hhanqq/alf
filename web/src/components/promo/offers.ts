export type PromoOffer = {
    title: string;
    description: string;
    href: string;
    action?: string;
};

export const promoOffers = {
    'rate-option': {
        title: 'Процентный опцион',
        description: 'Ограничьте рост расходов по кредиту с плавающей ставкой.',
        href: 'https://alfabank.ru/corporate/ved/hedging/',
    },
    'refinancing': {
        title: 'Рефинансирование корпоративного кредита',
        description: 'Обсудите замену действующего корпоративного кредита.',
        href: 'https://alfabank.ru/corporate/credit/',
    },
    'currency-option': {
        title: 'Валютный опцион',
        description: 'Защитите будущий валютный расчёт от неблагоприятного курса.',
        href: 'https://alfabank.ru/corporate/ved/hedging/',
    },
    'conversion': {
        title: 'Конверсия валюты',
        description: 'Купите или продайте валюту для расчётов. Комиссия по тарифу.',
        href: 'https://alfabank.ru/corporate/ved/conversion/',
    },
    'working-capital': {
        title: 'Оборотный кредит',
        description: 'Профинансируйте следующую закупку или пополните запасы.',
        href: 'https://alfabank.ru/corporate/credit/oborot-credit/',
    },
    'overdraft': {
        title: 'Овердрафт',
        description: 'Закройте кассовый разрыв до поступления оплаты.',
        href: 'https://alfabank.ru/corporate/credit/overdraft/',
    },
    'supplier-factoring': {
        title: 'Факторинг для поставщика',
        description: 'Получите финансирование до оплаты отгрузки покупателем.',
        href: 'https://alfabank.ru/corporate/credit/factoring/',
    },
    'alfa-security': {
        title: 'Альфа-Безопасность',
        description: 'Проверяйте поставщиков и обращайтесь к юристу. Пробный период, затем 702 ₽ в месяц.',
        href: 'https://alfabank.ru/help/t/corp/services/alfa-bezopasnost/upravlenie-podpiskoi/kak-podklyuchit-podpisku-alfa-bezopasnost/',
        action: 'Посмотреть подписку',
    },
    'letter-of-credit': {
        title: 'Аккредитив',
        description: 'Платите поставщику после предоставления документов по сделке.',
        href: 'https://alfabank.ru/corporate/rko/letters-of-credit/',
    },
    'international-transfer': {
        title: 'Международный перевод',
        description: 'Оплатите поставщику за рубежом. Комиссия от 0,16% за платёж.',
        href: 'https://alfabank.ru/corporate/ved/alternative-international-payments/',
    },
    'currency-control': {
        title: 'Валютный контроль',
        description: 'Оформите документы и расчёт по контракту. Комиссия по тарифу.',
        href: 'https://alfabank.ru/corporate/ved/currency_control/',
    },
    'customs-guarantee': {
        title: 'Таможенная гарантия',
        description: 'Предоставьте гарантию банка для обеспечения таможенных платежей.',
        href: 'https://alfabank.ru/corporate/ved/tamojennaya_garantiya/',
    },
    'contract-guarantee': {
        title: 'Банковская гарантия по контракту',
        description: 'Обеспечьте заявку, исполнение контракта или возврат аванса.',
        href: 'https://alfabank.ru/corporate/credit/garanty/',
    },
    'contract-credit': {
        title: 'Кредит на исполнение контракта',
        description: 'Профинансируйте работы и закупки по подписанному контракту.',
        href: 'https://alfabank.ru/corporate/credit/contract-credit/',
    },
    'vat-guarantee': {
        title: 'Гарантия возмещения НДС',
        description: 'Подайте на возмещение НДС в заявительном порядке с гарантией банка.',
        href: 'https://alfabank.ru/corporate/ved/bankovskaya_garantiya/',
    },
    'payroll': {
        title: 'Зарплатный проект',
        description: 'Организуйте выплаты сотрудникам. Подключение 0 ₽, комиссия по договору.',
        href: 'https://alfabank.ru/corporate/salaryproject/',
    },
    'rate-swap': {
        title: 'Процентный своп',
        description: 'Обменяйте плавающие процентные платежи на фиксированные по условиям сделки.',
        href: 'https://alfabank.ru/corporate/ved/hedging/',
    },
    'currency-forward': {
        title: 'Валютный форвард',
        description: 'Зафиксируйте курс на дату будущего валютного расчёта.',
        href: 'https://alfabank.ru/corporate/ved/hedging/',
    },
    'currency-swap': {
        title: 'Валютный своп',
        description: 'Получите валюту на нужный срок с обратным обменом в согласованную дату.',
        href: 'https://alfabank.ru/corporate/financial/conversion/',
    },
    'investment-credit': {
        title: 'Инвестиционный кредит на развитие',
        description: 'Привлеките финансирование на согласованный проект расширения.',
        href: 'https://alfabank.ru/corporate/credit/invest-credit/',
    },
    'online-acquiring': {
        title: 'Интернет-эквайринг',
        description: 'Принимайте оплату на сайте и в приложении. Комиссия по тарифу.',
        href: 'https://alfabank.ru/corporate/payservice/internet-acquiring/',
    },
    'buyer-factoring': {
        title: 'Факторинг для покупателя',
        description: 'Сохраните отсрочку платежа, пока поставщик получает финансирование от банка.',
        href: 'https://alfabank.ru/corporate/credit/factoring/',
    },
    'business-one': {
        title: 'Корпоративная карта Business One',
        description: 'Настройте лимиты рабочих расходов. Обслуживание по условиям пакета.',
        href: 'https://alfabank.ru/corporate/cards/businessonecard/',
    },
    'enhanced-support': {
        title: 'Расширенное банковское сопровождение',
        description: 'Проверяйте документы и платежи по контракту. Платный расширенный вариант.',
        href: 'https://alfabank.ru/corporate/rko/soprovozhdenie-kontraktov-44fz/',
        action: 'Узнать стоимость',
    },
    'customs-overdraft': {
        title: 'Овердрафт к таможенной карте',
        description: 'Оплатите таможенные платежи при временной нехватке средств.',
        href: 'https://alfabank.ru/corporate/ved/tamozhennye_karty/overdraft/',
    },
} satisfies Record<string, PromoOffer>;

export type PromoOfferId = keyof typeof promoOffers;
export const promoOfferIds = Object.keys(promoOffers) as PromoOfferId[];
