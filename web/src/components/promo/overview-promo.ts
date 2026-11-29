import type { FeedItem, Profile, User } from '../../api';
import { promoOffers, type PromoOffer, type PromoOfferId } from './offers';

type Placement = { id: PromoOfferId; description?: string };

const companyOffers: Record<string, Record<string, Placement>> = {
    U_9250: {
        ceo: { id: 'contract-guarantee', description: 'Обеспечьте заявку на закупку.' },
        cfo: { id: 'rate-option', description: 'Сдержите рост платежей по плавающей ставке.' },
        chief_accountant: { id: 'alfa-security', description: 'Спросите юриста о новых правилах взносов.' },
        procurement_head: { id: 'alfa-security', description: 'Проверьте поставщика материалов.' },
    },
    U_2222: {
        owner: { id: 'working-capital', description: 'Профинансируйте закупку запчастей.' },
        commercial_director: { id: 'supplier-factoring', description: 'Получите деньги за запчасти до оплаты.' },
        procurement_head: { id: 'alfa-security', description: 'Проверьте поставщика запчастей.' },
        foreign_trade_head: { id: 'currency-control', description: 'Оформите документы по импорту.' },
    },
    U_102920: {
        ceo: { id: 'working-capital', description: 'Профинансируйте пополнение запасов.' },
        commercial_director: { id: 'supplier-factoring', description: 'Получите деньги до оплаты торговой сетью.' },
        logistics_head: { id: 'alfa-security', description: 'Проверьте перевозчика или подрядчика.' },
        hr_director: { id: 'alfa-security', description: 'Спросите юриста о выплатах сотрудникам.' },
    },
    U_26030: {
        cfo: { id: 'currency-option', description: 'Защитите платёж за топливо от изменения курса.' },
        treasurer: { id: 'conversion', description: 'Купите валюту к дате платежа.' },
        procurement_head: { id: 'working-capital', description: 'Профинансируйте закупку топлива.' },
        foreign_trade_head: { id: 'currency-control' },
    },
};

const topicOffers: { factors: string[]; offers: PromoOfferId[] }[] = [
    { factors: ['key_rate', 'finance'], offers: ['rate-option', 'refinancing', 'rate-swap', 'working-capital', 'overdraft'] },
    { factors: ['fx'], offers: ['currency-option', 'conversion', 'currency-forward', 'currency-swap'] },
    { factors: ['inflation', 'consumer_demand', 'agro_food', 'oil_fuel', 'metals', 'energy'], offers: ['working-capital', 'overdraft', 'supplier-factoring', 'investment-credit', 'online-acquiring'] },
    { factors: ['logistics'], offers: ['alfa-security', 'letter-of-credit', 'buyer-factoring', 'business-one', 'enhanced-support'] },
    { factors: ['trade_sanctions'], offers: ['international-transfer', 'currency-control', 'customs-guarantee', 'letter-of-credit', 'customs-overdraft'] },
    { factors: ['budget_gov'], offers: ['contract-guarantee', 'contract-credit', 'enhanced-support', 'supplier-factoring'] },
    { factors: ['tax_regulation'], offers: ['vat-guarantee', 'alfa-security'] },
    { factors: ['labor_market'], offers: ['alfa-security', 'payroll'] },
];

const roleAlternatives: Record<string, PromoOfferId[]> = {
    ceo: ['contract-guarantee', 'contract-credit', 'working-capital', 'investment-credit', 'letter-of-credit'],
    owner: ['investment-credit', 'online-acquiring', 'working-capital', 'contract-guarantee', 'business-one'],
    cfo: ['rate-option', 'refinancing', 'rate-swap', 'currency-option', 'currency-forward', 'overdraft', 'contract-credit'],
    chief_accountant: ['vat-guarantee', 'payroll'],
    commercial_director: ['supplier-factoring', 'online-acquiring', 'working-capital'],
    procurement_head: ['buyer-factoring', 'letter-of-credit', 'working-capital', 'customs-guarantee'],
    logistics_head: ['business-one', 'letter-of-credit', 'customs-overdraft'],
    foreign_trade_head: ['international-transfer', 'currency-control', 'customs-guarantee', 'customs-overdraft', 'currency-forward'],
    hr_director: ['payroll'],
    treasurer: ['currency-swap', 'conversion', 'international-transfer', 'overdraft'],
};

export function selectOverviewPromo(
    user: Pick<User, 'company_id' | 'role'>,
    profile: Pick<Profile, 'company_id' | 'features'>,
    top?: Pick<FeedItem, 'factors' | 'assessment'>,
): (PromoOffer & { id: PromoOfferId }) | undefined {
    const placement = companyOffers[user.company_id]?.[user.role];
    if (!placement || profile.company_id !== user.company_id) return;

    const matches = new Set(top?.assessment?.relation_status === 'confirmed'
        ? topicOffers.filter(topic => topic.factors.some(factor => top.factors.includes(factor))).flatMap(topic => topic.offers)
        : []);
    const products = profile.features.products;
    // The profile has product categories but no confirmation of paid enhanced support.
    matches.delete('enhanced-support');
    if (products.includes('salary_project')) matches.delete('payroll');
    if (!products.includes('loan')) {
        matches.delete('rate-option');
        matches.delete('refinancing');
        matches.delete('rate-swap');
    }

    const alternative = matches.has(placement.id) ? undefined : roleAlternatives[user.role]?.find(id => matches.has(id));
    const id = alternative ?? placement.id;
    const offer = promoOffers[id];
    return { ...offer, id, description: alternative ? offer.description : placement.description ?? offer.description };
}
