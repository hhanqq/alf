import test from 'node:test';
import assert from 'node:assert/strict';
import {bankResearchExcerpt} from '../src/components/bank-research.ts';

const thought='Банк обращает внимание, что устойчивая инфляция поднялась в диапазон 5–6% против прежних 4–5%: временный шок со стороны предложения переходит в устойчивые цены, что требует более жёсткой политики.';
test('Rejects the dependent first bullet and selects an exact complete source quotation',()=>{
 const dependent='Во-первых, динамика промышленности идет по гораздо более слабой траектории, и мы ожидаем нулевой рост по итогам текущего года (см. Рис.5).';
 assert.equal(bankResearchExcerpt([dependent,thought]),thought);
 assert.equal(bankResearchExcerpt([dependent]),undefined);
});
test('Preserves negations, conditions and decimal numbers',()=>{
 const quote='Если ставка останется на уровне 14,0%, стоимость финансирования компании не снизится до пересмотра условий договора.';
 assert.equal(bankResearchExcerpt([quote]),quote);
});
test('Does not promote a table, heading or incomplete passage into a bank conclusion',()=>{
 for(const input of ['Табл.1: Основные показатели\n| Инфляция | 7,5% |','Ключевая ставка ЦБ РФ\nСтавка без изменения на 14,0%, риторика стала жестче','Прогноз сохраняется при выполнении нескольких условий, в том числе…','Промышленное производство продолжит расти при условии '+ 'сохранения спроса '.repeat(20)+'.']){
  assert.equal(bankResearchExcerpt([input]),undefined);
 }
});
test('Does not remove figure references to manufacture a complete quote',()=>{
 assert.equal(bankResearchExcerpt(['Банк ожидает стабилизации промышленного производства в следующем квартале (см. рис. 5).']),undefined);
});
test('Skips a pronoun that refers to a previous passage; keeps paragraph boundaries',()=>{
 assert.equal(bankResearchExcerpt(['Это свидетельствует о повышении инфляционного давления на экономику страны.\n'+thought]),thought);
 assert.equal(bankResearchExcerpt(['Длинный заголовок, который нельзя смешивать с банковским утверждением\n'+thought]),thought);
});
test('Only normalizes whitespace, retaining the quotation as a continuous source passage',()=>{
 const source=thought.replace('что устойчивая','что   устойчивая');
 const quote=bankResearchExcerpt([source]);
 assert.equal(quote,thought);
 assert.ok(source.replace(/\s+/g,' ').includes(quote));
});
