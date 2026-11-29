import catalog from '../../../../contracts/paid-products.json';

export type PromoOffer = {title: string; description: string; href: string; action?: string; condition?: string; payment?: string};
export type PromoOfferId = keyof typeof catalog;
export const promoOffers: Record<PromoOfferId,PromoOffer> = catalog;
