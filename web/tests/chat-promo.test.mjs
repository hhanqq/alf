import test from 'node:test';
import assert from 'node:assert/strict';
import {hasChatTradeContext, selectChatPromo} from '../src/components/promo/chat-promo.ts';

const payment = 'Через две недели платим поставщику в юанях. Что стоит проверить?';

test('trade follow-ups use the submitted action, including the three mockup choices', () => {
    assert.equal(hasChatTradeContext(payment), true);
    assert.equal(selectChatPromo(payment), 'international-transfer');
    assert.equal(selectChatPromo(payment.replace('?', '')), 'international-transfer');
    assert.equal(selectChatPromo('Платим поставщику в рублях, что проверить?'), undefined);
    assert.equal(selectChatPromo('Уже оплатили поставщику в юанях'), undefined);
    assert.equal(selectChatPromo('Подготовить документы', payment), 'currency-control');
    assert.equal(selectChatPromo('Купить валюту к оплате', payment), 'conversion');
    assert.equal(selectChatPromo('Оценить влияние курса', payment), undefined);
    assert.equal(selectChatPromo('Как подготовить документы для валютного контроля по импортному контракту?'), 'currency-control');
    assert.equal(selectChatPromo('Как купить валюту к оплате по импортному контракту?'), 'conversion');
    assert.equal(selectChatPromo('Как оценить влияние курса на стоимость платежа по импортному контракту?'), undefined);
});

test('recognises independently phrased requests for a supported operation', () => {
    for (const question of [
        'Подскажите, какие документы нужны по импортному контракту?',
        'Как оформить справку для валютного контроля?',
        'Проверить комплект документов по инвойсу',
    ]) assert.equal(selectChatPromo(question), 'currency-control', question);
    for (const question of [
        'Нам надо докупить юани к пятнице',
        'Доллары нужно купить к дате оплаты',
        'Как обменять рубли на евро?',
    ]) assert.equal(selectChatPromo(question), 'conversion', question);
});

test('a previous trade topic does not turn unrelated, analytical or declined jobs into offers', () => {
    for (const question of [
        'Подготовить документы для найма сотрудника',
        'Мы не хотим покупать валюту',
        'Валюту покупать не будем',
        'Как покупка валюты повлияет на маржу?',
        'Мы уже купили юани',
        'Хотим купить оборудование за евро',
        'Нужно купить валюту и подготовить документы по импортному контракту',
        'Хочу',
    ]) assert.equal(selectChatPromo(question, payment), undefined, question);
    assert.equal(selectChatPromo('Подготовить документы'), undefined);
    assert.equal(hasChatTradeContext('Что происходит с курсом юаня?'), false);
    assert.equal(hasChatTradeContext('Как определить маржу поставщика?'), false);
});

import catalog from '../../contracts/paid-products.json' with {type: 'json'};

const scenarios = {
    'rate-option': ['Хотим купить процентный опцион', 'Как ограничить рост платежей по кредиту с плавающей ставкой?'],
    'refinancing': ['Нужны условия рефинансирования нашего кредита', 'Как заменить старый кредит новым кредитом с меньшими процентами?'],
    'currency-option': ['Хотим купить валютный опцион для защиты от роста курса', 'Хотим получить право купить валюту по согласованному курсу без обязательства.'],
    'conversion': ['Как купить валюту к оплате по импортному контракту?', 'Нужно обменять рубли на юани к отгрузке'],
    'working-capital': ['Нужен оборотный кредит на пополнение запасов', 'Нам нужны деньги на закупку сырья для следующей партии', 'Хотим пополнить оборотные средства, чтобы закупить новую партию'],
    'overdraft': ['Узнать условия овердрафта', 'Чем закрыть кассовый разрыв до поступления денег от клиента?'],
    'supplier-factoring': ['Мы поставщик, отгрузили с отсрочкой и хотим получить деньги до оплаты покупателем.', 'Факторинг для поставщика'],
    'alfa-security': ['Условия Альфа-Безопасности', 'Мне нужно проверить нового контрагента перед подписанием договора'],
    'letter-of-credit': ['Хочу открыть покрытый аккредитив', 'Хотим заплатить поставщику только после предоставления отгрузочных документов.'],
    'international-transfer': [payment, 'Как перевести деньги поставщику за рубеж?'],
    'currency-control': ['Как подготовить документы для валютного контроля по импортному контракту?', 'Какие документы нужно приложить к инвойсу?'],
    'customs-guarantee': ['Нужна таможенная гарантия для обеспечения пошлины', 'Как обеспечить уплату таможенных платежей гарантией банка?'],
    'contract-guarantee': ['Нужна банковская гарантия для обеспечения заявки на тендер', 'Предстоит обеспечить возврат аванса по госконтракту'],
    'contract-credit': ['Нужен кредит на исполнение подписанного контракта', 'Как профинансировать работы по заключенному госконтракту?'],
    'vat-guarantee': ['Нужна гарантия для возмещения НДС в заявительном порядке', 'Хотим возместить НДС в заявительном порядке'],
    'payroll': ['Что стоит подключить зарплатный проект?', 'Нужно перечислять зарплаты сотрудникам по единому реестру'],
    'rate-swap': ['Хотим заключить процентный своп', 'Хотим заменить плавающие процентные платежи фиксированными.'],
    'currency-forward': ['Хотим зафиксировать курс на дату будущего платежа валютным форвардом', 'Как закрепить курс к дате оплаты?'],
    'currency-swap': ['Нужен валютный своп', 'Получить юани на неделю с обратным обменом на рубли'],
    'investment-credit': ['Нужен инвестиционный кредит на расширение производства', 'Ищем финансирование на модернизацию производственной линии'],
    'online-acquiring': ['Нужно подключить интернет-эквайринг', 'Как принимать оплату картами в нашем интернет-магазине онлайн?', 'Клиенты хотят расплачиваться картой в нашем интернет-магазине. Как это подключить?'],
    'buyer-factoring': ['Мы покупатель, хотим отсрочку по факторингу и по договору сами оплачиваем финансирование.', 'Мы покупатель, хотим сохранить отсрочку, а поставщику заплатить сразу. Комиссию платим мы.'],
    'business-one': ['Хочу заказать карту Business One', 'Как завести карты для командировочных расходов сотрудников?'],
    'enhanced-support': ['В нашем контракте предусмотрено платное расширенное банковское сопровождение. Как узнать стоимость?', 'Контракт требует расширенного банковского сопровождения. Комиссия согласована.'],
    'customs-overdraft': ['Хотим овердрафт к таможенной карте', 'На таможенную пошлину до завтра не хватает денег, что делать?'],
};

test('every catalogue entry has both direct and independently phrased eligible scenarios', () => {
    assert.deepEqual(Object.keys(scenarios).sort(), Object.keys(catalog).sort());
    for (const [id, variants] of Object.entries(scenarios)) {
        for (const question of variants) assert.equal(selectChatPromo(question), id, question);
    }
});

test('commercial terms and the prior request determine whether a product is eligible', () => {
    for (const question of [
        'Только бесплатно. Хочу подключить зарплатный проект.',
        'Хочу факторинг для покупателя, комиссию платит поставщик.',
        'Хочу платное расширенное сопровождение, но в госконтракте этого условия нет',
        'Хотим факторинг для покупателя',
        'Не хватает сотрудников для проекта',
        'Не хватает таможенных документов',
        'Интересуют условия платного расширенного сопровождения по госконтракту',
        'Нужна только банковская гарантия',
        'Хотим факторинг',
        'Интересуют условия расширенного банковского сопровождения по госконтракту',
        'В нашем контракте предусмотрено расширенное сопровождение, размер оплаты еще не подтвержден.',
        'Заказчик хочет обычное бесплатное сопровождение контракта',
        'Хочу интернет-эквайринг и корпоративную карту',
        'В прошлом году оформили овердрафт, теперь обсуждаем рынок.',
        'Что такое факторинг для поставщика?',
        'Каков прогноз по отгрузкам с отсрочкой и потребности в деньгах?',
    ]) assert.equal(selectChatPromo(question), undefined, question);

    assert.equal(selectChatPromo('Комиссию платим мы', 'Мы покупатель, хотим факторинг'), 'buyer-factoring');
    assert.equal(selectChatPromo('Какие условия?', 'Нам нужен инвестиционный кредит'), 'investment-credit');
    assert.equal(selectChatPromo('Мы покупатель', 'Мы хотим факторинг'), undefined);
    assert.equal(selectChatPromo('Мы покупатель', 'Хотим факторинг, комиссию платим мы.'), 'buyer-factoring');
    assert.equal(selectChatPromo('Мы поставщик', 'Мы хотим факторинг'), 'supplier-factoring');
    assert.equal(selectChatPromo('Какие условия?', 'Только бесплатно. Нужен оборотный кредит.'), undefined);
    assert.equal(selectChatPromo('Купить валюту к оплате', 'У нас заседание совета директоров'), 'conversion');
});
