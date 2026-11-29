import assert from 'node:assert/strict';
import test from 'node:test';
import {overviewLead, overviewPeriod} from '../src/components/overview-period.ts';
import {overviewConditionalEffects, overviewImpactTone, overviewOutcomeFacts} from '../src/components/overview-impact.ts';

const now=Date.parse('2026-11-29T08:00:00Z');
const day=86_400_000;
const briefing={range:{startAt:now-3600_000,endAt:now},text:'С прошлого визита — 1 новое событие'};
const item=(id,age,confirmed)=>({story_id:id,published_at:new Date(now-age).toISOString(),company_signal:confirmed?{risk:'Подтверждено'}:null});
const older=item(1,day,true), fresh=item(2,5*60_000,true);
test('Repeat visit falls back to a confirmed event from the past week',()=>{
    const result=overviewPeriod([older],briefing,now,false,false);
    assert.deepEqual(result.items,[older]);
    assert.equal(result.title,'События за неделю');
    assert.ok(result.range.startAt < Date.parse(older.published_at));
});
test('A confirmed new publication keeps the overview scoped to new stories',()=>{
    const result=overviewPeriod([older,fresh],briefing,now,false,false);
    assert.deepEqual(result.items,[fresh]);assert.equal(result.range,briefing.range);
    assert.equal(result.title,briefing.text);
});
test('Unassessed news remains readable without inventing a signal; manual, future and old news stay out',()=>{
    const recent=item(3,1000,false);
    const result=overviewPeriod([recent,recent,{...older,is_manual:true},item(4,-day,true),item(5,8*day,true)],briefing,now,false,false);
    assert.deepEqual(result.items,[recent]);assert.equal(result.items[0].company_signal,null);
});
test('Saved and archive views use their snapshot and never claim updates since a live visit',()=>{
    assert.equal(overviewPeriod([fresh],briefing,now,true,false).title,'Сохранённая подборка за неделю');
    const archived=item(5,20*day,true);
    const result=overviewPeriod([archived],briefing,now,true,true);
    assert.deepEqual(result.items,[archived]);
    assert.equal(result.title,'Готовые материалы из архива');
    assert.equal(overviewPeriod([],briefing,now,true,true).items.length,0);
});

test('The lead prefers a grounded effect, retains a check-only fallback, then the latest publication', () => {
    const check = {...fresh, company_signal:{checks:['Сверьте срок договора.']}};
    const unassessed = item(3,2000,false);
    const next = {...older, company_signal:{opportunity:'Возможность пересмотра условий.'}};
    assert.equal(overviewLead([check, next, older]), next);
    assert.equal(overviewLead([check, unassessed]), check);
    assert.equal(overviewLead([fresh, older]), fresh);
    assert.equal(overviewLead([unassessed, item(4,day,false)]), unassessed);
    const prepared = {...unassessed, insight_id:11, relevance:{link:'direct'}};
    assert.equal(overviewLead([fresh, prepared]), prepared);
    assert.equal(overviewLead([fresh, {...prepared, assessment:{relation_status:'unconfirmed'}}]), fresh);
    assert.equal(overviewLead([]), undefined);
});

test('The lead presents only available outcomes and derives the surface tone from the same text', () => {
    const risk = 'Риск при продлении договора.';
    const opportunity = 'Возможность при новом заказе.';
    const riskFact = {label:'Риск', tone:'risk', value:risk};
    const opportunityFact = {label:'Возможность', tone:'opportunity', value:opportunity};
    for (const [signal, facts, tone] of [
        [undefined, [], 'unknown'],
        [{risk, opportunity:' '}, [riskFact], 'risk'],
        [{opportunity}, [opportunityFact], 'opportunity'],
        [{risk, opportunity}, [riskFact, opportunityFact], 'mixed'],
    ]) {
        assert.deepEqual(overviewOutcomeFacts(signal), facts);
        assert.equal(overviewImpactTone(signal), tone);
    }
});

test('Reviewed outcome summaries preserve the effect and conditions in the overview only', () => {
    const risk = 'Если компания закупает морепродукты в Дании и пошлина ложится на вашу сторону по договору, пошлина до 35% может увеличить закупочную стоимость партии и потребность в оборотных средствах, что при неизменных отпускных ценах сжимает маржу. Условие — поставка идёт именно из недружественной страны и пошлина ложится на вашу сторону по договору.';
    const opportunity = 'Если ваши закупки идут из Перу и Чили, которые не входят в перечень недружественных стран, а конкуренты закупаются в Дании, их закупочная цена может вырасти сильнее вашей — это шанс укрепить ценовое предложение покупателям. Условие: пошлина действительно не распространяется на ваши поставки, что нужно подтвердить по перечню стран и кодам товаров.';
    const [shortRisk, shortOpportunity] = overviewOutcomeFacts({risk, opportunity}, true);
    assert.equal(shortRisk.value, 'Партии морепродуктов из Дании могут подорожать.');
    assert.match(shortRisk.note, /Если пошлину введут и по договору её платит компания/);
    assert.match(shortOpportunity.note, /Перу и Чили освобождены от пошлины/);
    assert.deepEqual(overviewOutcomeFacts({risk, opportunity}).map(fact => fact.value), [risk, opportunity]);
});

test('An unreviewed outcome only drops standalone background and keeps decisive qualifications', () => {
    const effect = 'Если перевозчик поднимет тариф, расходы на доставку могут вырасти.';
    const source = 'В публикации описан новый порядок работы перевозчиков на этом маршруте.';
    assert.equal(overviewOutcomeFacts({risk: `${source} ${effect}`}, true)[0].value, effect);
    const withQualification = `${source} ${effect} Договор компании может предусматривать фиксированный тариф.`;
    assert.equal(overviewOutcomeFacts({risk:withQualification}, true)[0].value, withQualification);
});

test('A ready analysis fills a check-only preview with sourced conditional effects', () => {
    const item = {story_id:5, news_id:50, insight_id:9, insight_updated_at:'2026-11-29T07:28:16Z',
        company_signal:{checks:['Структура выплат']}, assessment:{relation_status:'confirmed', uncertainty:'conditions_unknown'}};
    const risk = {text:'Расходы могут вырасти, если выплаты превышают базу.',sources:['news:50','feature:profile']};
    const opportunity = {text:'Можно уточнить бюджет при известных тарифах.',sources:['news:50','feature:profile']};
    const view = {id:9, story_id:5, news:{id:50}, created_at:item.insight_updated_at,
        insight:{model:'model-version', risks:[{...risk,text:'Расходы вырастут.'},risk], opportunities:[opportunity]},
        sources:{'news:50':{kind:'news',text:'Публикация о взносах.'},'feature:profile':{kind:'feature',text:'Профиль компании.'}}};
    assert.deepEqual(overviewConditionalEffects(item,view), {risk:risk.text,opportunity:opportunity.text});
    assert.deepEqual(overviewConditionalEffects({...item,company_signal:null,assessment:undefined,relevance:{link:'direct'}},view),
        {risk:risk.text,opportunity:opportunity.text});
    assert.deepEqual(overviewConditionalEffects({...item,assessment:{...item.assessment,relation_status:'unconfirmed'}},view),{});
    assert.deepEqual(overviewConditionalEffects(item,{...view,feedback_reason:'not_relevant'}),{});
    assert.deepEqual(overviewConditionalEffects(item,{...view,news:{id:51}}),{});
    assert.equal(overviewConditionalEffects(item,{...view,sources:{'news:50':view.sources['news:50']}}).risk,undefined);
});

test('Overview prefers a ready analysis with a usable preview to an analysed but inconclusive story', () => {
    const inconclusive = {...fresh, insight_id: 67, company_signal: null, relevance: {link:'direct'}};
    const usable = {...older, insight_id: 79, company_signal: null, relevance: {link:'direct'}};
    assert.equal(overviewLead([inconclusive, usable]), inconclusive);
    assert.equal(overviewLead([inconclusive, usable], item => item.insight_id === 79), usable);
});

test('A ready weekly analysis outranks a newer card with only a preliminary effect', () => {
    const cached = {...older, insight_id: 79, company_signal: null, relevance: {link:'direct'}};
    const result = overviewPeriod([fresh, cached], briefing, now, false, false);
    assert.equal(result.title, 'События за неделю');
    assert.equal(overviewLead(result.items), cached);
});

test('An explicit hour, day, week or last visit never expands to the default window', () => {
    const older = item(101, 10 * day, true);
    const previousEvening = item(102, 2 * day, true);
    const beforeHour = item(103, 2 * 3600_000, true);
    const withinHour = item(104, 30 * 60_000, false);
    const feed = [older, previousEvening, beforeHour, withinHour];
    const choose = (preset, visit) => overviewPeriod(feed, briefing, now, false, false, preset, visit).items;
    assert.deepEqual(choose('hour'), [withinHour]);
    assert.deepEqual(choose('day'), [beforeHour, withinHour]);
    assert.deepEqual(choose('week'), [previousEvening, beforeHour, withinHour]);
    assert.deepEqual(choose('visit', now - 3 * day), [previousEvening, beforeHour, withinHour]);
    assert.deepEqual(choose('visit'), []);
    assert.deepEqual(overviewPeriod([beforeHour], briefing, now, false, false, 'hour').items, []);
});

test('Parts of the day use the latest started interval in the device time zone', () => {
    const local = (day, hours, minutes=0) => new Date(2026, 10, day, hours, minutes);
    const at = (id, day, hour, minute) => ({story_id:id,published_at:local(day,hour,minute).toISOString()});
    const lastEvening = at(201,28,21,59);
    const startNight = at(202,28,22);
    const lateNight = at(203,29,5,59);
    const startMorning = at(204,29,6);
    const lateMorning = at(205,29,11,59);
    const noon = at(206,29,12);
    const startEvening = at(207,29,18);
    const feed = [lastEvening,startNight,lateNight,startMorning,lateMorning,noon,startEvening];
    const choose = (preset, when) => overviewPeriod(feed, briefing, when.getTime(), false, false, preset).items;
    assert.deepEqual(choose('night',local(29,16)),[startNight,lateNight]);
    assert.deepEqual(choose('morning',local(29,9)),[startMorning]);
    assert.deepEqual(choose('morning',local(29,16)),[startMorning,lateMorning]);
    assert.deepEqual(choose('evening',local(29,16)),[lastEvening]);
    assert.deepEqual(choose('evening',local(29,21)),[startEvening]);
});

test('Focus picks grounded risks or opportunities while preserving fallback order', () => {
    const risk = {...fresh, insight_id:12, company_signal:{risk:'Риск по действующему договору.'}};
    const opportunity = {...older, insight_id:13, company_signal:{opportunity:'Возможность при новом заказе.'}};
    const unexplained = {...older, story_id:42, company_signal:{opportunity:'Необоснованная возможность.'}, assessment:{relation_status:'unconfirmed'}};
    assert.equal(overviewLead([risk,opportunity],undefined,'opportunity'),opportunity);
    assert.equal(overviewLead([opportunity,risk],undefined,'risk'),risk);
    assert.equal(overviewLead([risk,unexplained],undefined,'opportunity'),risk);
    assert.equal(overviewLead([risk],undefined,'opportunity'),risk);
});
