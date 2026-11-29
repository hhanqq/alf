import type {Claim, InsightView, QuickAssessment} from '../../api';
import {interleaveOutcomes} from '../outcome-order';
import {selectEventPromo} from './chat-promo';
import {promoOffers, type PromoOfferId} from './offers';

const conditionalCopy: Record<PromoOfferId, string> = {
    'rate-option': 'Плавающая ставка по кредиту? Ограничьте рост платежей.',
    refinancing: 'Дорогой действующий кредит? Сравните условия замены.',
    'currency-option': 'Нужна свобода выбора курса? Купите право на обмен.',
    conversion: 'Не хватает валюты к оплате? Обменяйте её к сроку.',
    'working-capital': 'Не хватает средств на закупку? Пополните оборотные.',
    overdraft: 'Платёж раньше выручки? Закройте временный разрыв.',
    'supplier-factoring': 'Отгрузка с отсрочкой? Получите деньги до оплаты.',
    'alfa-security': 'Сомнения в контрагенте? Проверьте его или спросите юриста.',
    'letter-of-credit': 'Оплата по документам? Согласуйте условия расчёта.',
    'international-transfer': 'Предстоит платёж за рубеж? Уточните маршрут перевода.',
    'currency-control': 'Есть вопросы по документам ВЭД? Проверьте комплект.',
    'customs-guarantee': 'Нужно обеспечение на таможне? Предоставьте гарантию.',
    'contract-guarantee': 'Тендер требует обеспечения? Рассмотрите гарантию.',
    'contract-credit': 'Нужны деньги на исполнение контракта? Запросите кредит.',
    'vat-guarantee': 'Планируете ускорить возмещение НДС? Уточните условия гарантии.',
    payroll: 'Нужно наладить выплаты сотрудникам? Подключите зарплатный проект.',
    'rate-swap': 'Плавающие платежи мешают бюджету? Обсудите фиксированную ставку.',
    'currency-forward': 'Предстоит расчёт в валюте? Зафиксируйте курс к его дате.',
    'currency-swap': 'Нужна валюта временно? Согласуйте обратный обмен.',
    'investment-credit': 'Не хватает средств на модернизацию? Запросите финансирование.',
    'online-acquiring': 'Клиентам нужна оплата на сайте? Добавьте онлайн-платежи.',
    'buyer-factoring': 'Поставщику нужна ранняя оплата? Сохраните свою отсрочку.',
    'business-one': 'Нужен контроль рабочих расходов? Установите лимиты по карте.',
    'enhanced-support': 'Контракт требует расширенного сопровождения? Сверьте документы.',
    'customs-overdraft': 'Не хватает денег на пошлины? Закройте кассовый разрыв.',
};

export type EventOffer = {
    claim: Claim;
    section: 'Риски' | 'Возможности' | 'Значение для компании' | 'Что стоит проверить';
    product: PromoOfferId;
    newsRef: string;
    description?: string;
};

export function eventOffers(view: InsightView, assessment?: QuickAssessment): ReadonlyMap<Claim, EventOffer> {
    const offers = new Map<Claim, EventOffer>();
    const applied = view.applied_context ?? [];
    const current = view.current_context ?? [];
    if (view.feedback_reason === 'not_relevant' || !view.insight.model || /stub|mock|demo|fallback|prefilter/iu.test(view.insight.model) ||
        applied.length !== current.length || applied.some((fact, index) => current[index].ref !== fact.ref) ||
        (!applied.length && assessment?.relation_status === 'unconfirmed')) return offers;

    const newsRef = `news:${view.news.id}`;
    if (view.sources[newsRef]?.kind !== 'news') return offers;

    const ins = view.insight;
    const candidates: Pick<EventOffer, 'claim' | 'section'>[] = [
        ...interleaveOutcomes(ins.risks ?? [], ins.opportunities ?? []).map(({claim, kind}) => ({
            claim, section: kind === 'risk' ? 'Риски' as const : 'Возможности' as const,
        })),
        ...(ins.why_it_matters ?? []).map(claim => ({claim, section: 'Значение для компании' as const})),
        ...(ins.actions ?? []).map(claim => ({claim, section: 'Что стоит проверить' as const})),
    ];
    const canUseVerified = applied.length > 0 || !assessment ||
        (assessment.relation_status === 'confirmed' && !assessment.uncertainty);
    const matched: EventOffer[] = [];
    for (const candidate of candidates) {
        const {claim} = candidate;
        if (claim.kind !== 'model' || !claim.sources.includes(newsRef) || !claim.sources.some(ref =>
            ref.startsWith('feature:') && ref !== 'feature:products' && view.sources[ref]?.kind === 'feature')) continue;

        const match = claim.paid_solution;
        const verifiedProduct = canUseVerified && match?.event?.ref === newsRef &&
            typeof match.event.quote === 'string' && match.event.quote.trim() &&
            Array.isArray(match.company) && match.company.length > 0 &&
            match.company.every(proof => typeof proof?.ref === 'string' && typeof proof.quote === 'string' && proof.quote.trim()) &&
            Object.hasOwn(conditionalCopy, match.product_id) ? match.product_id as PromoOfferId : undefined;
        const product = verifiedProduct ?? selectEventPromo(claim.text);
        if (!product || !promoOffers[product].payment || !promoOffers[product].condition) continue;
        const description = verifiedProduct ? undefined
            : product === 'alfa-security' && /членств.{0,35}сро|консультаци.{0,10}юрист/iu.test(claim.text)
                ? 'Есть вопросы по требованиям к договору? Спросите юриста.'
                : conditionalCopy[product];
        matched.push({...candidate, newsRef, product, description});
    }
    const verifiedProducts = new Set(matched.filter(offer => !offer.description).map(offer => offer.product));
    const repeated = new Set<string>();
    for (const offer of matched) {
        const proof = offer.claim.paid_solution;
        // Repeated phrasings of the same inferred need should only show one offer.
        const basis = offer.description ?? proof?.company.map(p => p.ref + ':' + p.quote.trim()).sort().join('|');
        const key = offer.product + ':' + basis;
        if (repeated.has(key) || (offer.description && verifiedProducts.has(offer.product))) continue;
        repeated.add(key);
        offers.set(offer.claim, offer);
    }
    return offers;
}
