import test from 'node:test';
import assert from 'node:assert/strict';
import {clarificationGaps} from '../src/components/clarification-gaps.ts';

test('Inserts an action after the stated business gap while leaving the cited text intact', () => {
    const text = 'У вас есть связи с Грузией, но направление и валюта в данных не указаны; если расчёты идут в EUR, стоит сверить договор. Доступен только фрагмент публикации.';
    const [link, extra] = clarificationGaps(text);
    assert.equal(link.gap.subject, 'Направление торговли и валюта расчётов');
    assert(text.slice(0, link.end).endsWith('в данных не указаны'));
    assert.equal(extra, undefined);
});

test('Detects gaps in credit terms, a delivery route, stock and a counterparty profile', () => {
    for (const [text, subject] of [
        ['Не знаем условий ваших договоров: суммы, ставки и сроки кредитов.', 'Условия финансирования'],
        ['Изменение может повлиять на тарифы, но данных о ваших текущих маршрутах нет.', 'Маршрут и условия доставки'],
        ['Неизвестны объёмы запасов топлива и возможности их пополнения.', 'Запасы и пополнение'],
        ['Поступления от одного отправителя платежей, отрасль которого в данных не указана.', 'Деятельность контрагента'],
        ['Валюта расчётов неизвестна.', 'Валюта расчётов'],
    ]) assert.equal(clarificationGaps(text)[0]?.gap.subject, subject, text);
});

test('Keeps limits in news sources and hypothetical conditions free of input buttons', () => {
    for (const text of [
        'В новости не указаны объёмы запасов топлива.',
        'Стоимость кредита не раскрыта в доступном фрагменте.',
        'Полный текст недоступен. Данных для вывода недостаточно.',
        'Если расчёты идут в евро, изменится сумма платежа.',
    ]) assert.deepEqual(clarificationGaps(text), [], text);
    const check = 'Сверьте валюту и направление платежа.';
    assert.deepEqual(clarificationGaps(check), []);
    assert.equal(clarificationGaps(check, true)[0].gap.subject,'Направление торговли и валюта расчётов');
});
