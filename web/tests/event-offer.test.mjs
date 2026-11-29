import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import test from 'node:test';

registerHooks({
    resolve(specifier, context, next) {
        if (context.parentURL?.endsWith('.ts') && specifier.startsWith('.') && !/\.[a-z]+$/.test(specifier)) {
            return next(`${specifier}.ts`, context);
        }
        return next(specifier, context);
    },
    load(url, context, next) {
        if (url.endsWith('/contracts/paid-products.json')) {
            return {format:'module', source:`export default ${readFileSync(new URL(url), 'utf8')}`, shortCircuit:true};
        }
        return next(url, context);
    },
});

const {eventOffers} = await import('../src/components/promo/event-offer.ts');
const newsRef = 'news:183840';
const companyRef = 'feature:exposure.inflation';
const check = {
    text: 'Сравните плановую потребность в оборотных средствах на закупку рыбопродуктов с фактической. Проверьте доступный лимит по кредитным продуктам и его цену.',
    kind: 'model',
    sources: [newsRef, companyRef],
};
const view = {
    news: {id:183840},
    insight: {model:'analyst', actions:[check]},
    sources:{[newsRef]:{kind:'news'}, [companyRef]:{kind:'feature'}},
};

test('A sourced financing check in a saved analysis gets a clearly conditional offer beside it', () => {
    const [match] = eventOffers(view).values();
    assert.equal(match.claim, check);
    assert.equal(match.product, 'working-capital');
    assert.equal(match.section, 'Что стоит проверить');
    assert.match(match.description, /^Не хватает средств на закупку\?/);
});

test('Unrelated or unsourced financing checks do not show a product', () => {
    assert.equal(eventOffers(view, {relation_status:'unconfirmed'}).size, 0);
    assert.equal(eventOffers({...view, sources:{[newsRef]:{kind:'news'}}}).size, 0);
    assert.equal(eventOffers({...view, feedback_reason:'not_relevant'}).size, 0);
});
