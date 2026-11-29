import type {ReactNode} from 'react';
import type {Claim, InsightView, QuickAssessment} from '../../api';
import {promoOffers, type PromoOfferId} from './offers';
import {PromoCard} from './PromoCard';

export function confirmedInsightOffer(view: InsightView, assessment?: QuickAssessment) {
    const applied = view.applied_context ?? [];
    const current = view.current_context ?? [];
    if (!applied.length && assessment && (assessment.relation_status !== 'confirmed' || assessment.uncertainty)) return;
    if (view.feedback_reason === 'not_relevant' || applied.length !== current.length ||
        applied.some((fact,i) => current[i].ref !== fact.ref)) return;
    const ins = view.insight;
    return [ins.why_it_matters,ins.risks,ins.opportunities,ins.actions].flatMap(block=>block ?? []).find(c=>c.paid_solution);
}

export function AnalysisOffer({claim, onSource, compact = false, fallback = null}: {claim?: Claim; onSource?: (ref:string)=>void; compact?: boolean; fallback?: ReactNode}) {
    const match = claim?.paid_solution;
    if (!match || !Object.hasOwn(promoOffers,match.product_id) || !Array.isArray(match.company) || !match.company.length ||
        ![...match.company,match.event].every(p=>p && typeof p.ref==='string' && typeof p.quote==='string' && p.quote.trim())) return fallback;
    const id = match.product_id as PromoOfferId;
    const offer = promoOffers[id];
    if (!offer.payment || !offer.condition) return fallback;
    return <PromoCard id={id} offer={offer} compact={compact} label="Платный продукт Альфа-Банка">
        <p className="analysis-offer-condition"><strong>Факт о компании</strong> · {match.company[0].quote}</p>
        <details className="analysis-offer-basis"><summary>Почему предложен этот продукт</summary>
            <p>{claim.text}</p>
            {onSource && <button type="button" className="u5-text-button" onClick={()=>onSource(match.company[0].ref)}>Основание</button>}
            {[...match.company.slice(1),match.event].map((proof,i)=><p key={i}>
                <strong>{i===match.company.length-1?'Публикация':'Факт о компании'}</strong> · {proof.quote}
                {onSource && <> <button type="button" className="u5-text-button" onClick={()=>onSource(proof.ref)}>Основание</button></>}
            </p>)}
        </details>
    </PromoCard>;
}
