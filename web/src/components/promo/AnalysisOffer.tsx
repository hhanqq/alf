import {useId, type ReactNode} from 'react';
import type {Claim} from '../../api';
import {promoOffers, type PromoOfferId} from './offers';
import {PromoCard} from './PromoCard';
import type {EventOffer} from './event-offer';

export function AnalysisOffer({claim, onSource, compact = false, fallback = null}: {claim?: Claim; onSource?: (ref:string)=>void; compact?: boolean; fallback?: ReactNode}) {
    const match = claim?.paid_solution;
    if (!match || !Object.hasOwn(promoOffers,match.product_id) || !Array.isArray(match.company) || !match.company.length ||
        ![...match.company,match.event].every(p=>p && typeof p.ref==='string' && typeof p.quote==='string' && p.quote.trim())) return fallback;
    const id = match.product_id as PromoOfferId;
    const offer = promoOffers[id];
    if (!offer.payment || !offer.condition) return fallback;
    return <PromoCard id={id} offer={offer} compact={compact}>
        <details className="analysis-offer-basis"><summary>Почему предлагаем</summary>
            <p>{claim.text}</p>
            {[...match.company,match.event].map((proof,i)=><p key={i}>
                <strong>{i===match.company.length?'Публикация':'Факт о компании'}</strong> · {proof.quote}
                {onSource && <> <button type="button" className="u5-text-button" onClick={()=>onSource(proof.ref)}>Основание</button></>}
            </p>)}
        </details>
    </PromoCard>;
}

export function EventServiceOffer({match, onSource}: {match: EventOffer; onSource: (ref: string) => void}) {
    const heading = useId();
    const {claim, section, product, newsRef, description} = match;
    return <section className="event-service-offer" aria-labelledby={heading}>
        <h3 id={heading}>Решения Альфа-Банка</h3>
        {description
            ? <PromoCard id={product} offer={{...promoOffers[product], description}} compact>
                <details className="analysis-offer-basis">
                    <summary>Почему предлагаем</summary>
                    <p><strong>{section} · </strong>{claim.text}</p>
                    <button type="button" className="u5-text-button" onClick={() => onSource(newsRef)}>Основание</button>
                </details>
            </PromoCard>
            : <AnalysisOffer claim={claim} onSource={onSource} compact/>}
    </section>;
}
