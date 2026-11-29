import {hasChatTradeContext, type ChatPromo} from './chat-promo';

type Choice = {label: string; question: string};

const paymentChoices = [
    {label: 'Подготовить документы', question: 'Как подготовить документы для валютного контроля по импортному контракту?'},
    {label: 'Купить валюту к оплате', question: 'Как купить валюту к оплате по импортному контракту?'},
    {label: 'Оценить влияние курса', question: 'Как оценить влияние курса на стоимость платежа по импортному контракту?'},
];

const clarifications = [
    {
        topic: /факторинг/u, title: 'Какая у вас сторона сделки?',
        choices: [
            {label: 'Мы поставщик, деньги нужны до оплаты', question: 'Мы поставщик, отгрузили с отсрочкой и хотим получить деньги до оплаты покупателем.'},
            {label: 'Мы покупатель и оплачиваем финансирование', question: 'Мы покупатель, хотим отсрочку по факторингу и по договору сами оплачиваем финансирование.'},
        ],
    },
    {
        topic: /(?:банковск[а-я]* гарант|гаранти[а-я]* (?:банк|по контракту)|(?:нужна|оформить) гаранти[а-я]*[.!?]?\s*$)/u, title: 'Что нужно обеспечить?',
        choices: [
            {label: 'Заявку на тендер', question: 'Нужна банковская гарантия для обеспечения заявки на тендер'},
            {label: 'Таможенный платёж', question: 'Нужна таможенная гарантия для обеспечения пошлины'},
            {label: 'Возмещение НДС', question: 'Нужна гарантия для возмещения НДС в заявительном порядке'},
        ],
    },
    {
        topic: /(?:банковск[а-я]* сопровождени|сопровождени[а-я]* (?:гос)?контракт)/u, title: 'Что указано в контракте?',
        choices: [
            {label: 'Предусмотрено платное расширенное сопровождение', question: 'В нашем контракте предусмотрено платное расширенное банковское сопровождение. Как узнать стоимость?'},
            {label: 'Нужно проверить условия', question: 'Какие условия банковского сопровождения стоит проверить в контракте?'},
        ],
    },
    {
        topic: /(?:валютн.{0,18}(?:риск|хедж)|хеджирован.{0,20}(?:курс|валют)|защит.{0,20}курс)/u, title: 'Что нужно сделать с будущим курсом?',
        choices: [
            {label: 'Зафиксировать курс обмена', question: 'Хотим зафиксировать курс на дату будущего платежа валютным форвардом'},
            {label: 'Защититься от роста курса с помощью опциона', question: 'Хотим купить валютный опцион для защиты от роста курса'},
        ],
    },
    {
        topic: /(?:кредит|финансирован)/u, title: 'Для чего нужны деньги?',
        choices: [
            {label: 'Пополнить запасы', question: 'Нужен оборотный кредит на пополнение запасов'},
            {label: 'Расширить производство', question: 'Нужен инвестиционный кредит на расширение производства'},
            {label: 'Исполнить подписанный контракт', question: 'Нужен кредит на исполнение подписанного контракта'},
        ],
    },
];

const paymentOffers = new Set<ChatPromo>(['currency-control', 'conversion', 'international-transfer']);
const exploratory = /(?:что такое|объясни|прогноз|новост|марж|отказ|не (?:надо|интерес|предлаг|хотим|хочу|нуж)|только бесплат|исключительно без комиссии|платн[а-я ]{0,18} не подходит|без (?:реклам|предложени)|уже (?:есть|оформ|подключ))/u;
const categoryOnly = /^(?:факторинг|банковская гарантия|банковское сопровождение|кредит|финансирование|валютное хеджирование)[.?!]?$/u;
const seekingService = /(?:нуж(?:ен|на|но|ны)|интересует|хочу|хотим|ищем|подобрать|подберите|оформить|подключить|предусмотрен)/u;

export function getChatActions(question: string, promo: ChatPromo | undefined): {title?: string; choices: Choice[]} | undefined {
    if (promo && paymentOffers.has(promo)) {
        return {choices: paymentChoices.filter(choice => choice.question !== question)};
    }
    if (promo) return;
    const text = question.toLowerCase().replaceAll('ё', 'е');
    if (exploratory.test(text)) return;
    if (/платит поставщик|поставщик (?:сам )?(?:оплачивает|платит)|включен[а-я]* в (?:наш )?пакет/u.test(text)) return;
    if (seekingService.test(text) || categoryOnly.test(text.trim())) {
        const clarification = clarifications.find(item => item.topic.test(text));
        if (clarification) return clarification;
    }
    if (question === paymentChoices[2].question || hasChatTradeContext(question)) {
        return {choices: paymentChoices.filter(choice => choice.question !== question)};
    }
}
