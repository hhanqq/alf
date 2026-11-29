import { Button } from '@alfalab/core-components/button';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { useId, type ReactNode } from 'react';
import type { PromoOffer, PromoOfferId } from './offers';
import './promo-card.css';

const art = import.meta.glob<string>('./art/*.webp', { eager: true, query: '?url', import: 'default' });

export function PromoCard({ id, offer, compact = false, label, children }: { label?: string; children?: ReactNode; id: PromoOfferId; offer: PromoOffer; compact?: boolean }) {
    const titleId = useId();
    const action = offer.action ?? 'Узнать условия';

    return (
        <article className={`promo-card${compact ? ' promo-card--compact' : ''}`} aria-labelledby={titleId}>
            <div className='promo-card__content'>
                {label && <small>{label}</small>}
                <h2 id={titleId}>{offer.title}</h2>
                <div className='promo-card__body'>
                    <img className='promo-card__art' alt='' src={art[`./art/${id}.webp`]} decoding='async' loading={compact ? 'eager' : 'lazy'} />
                    <div className='promo-card__details'>
                        <p>{offer.description}</p>
                        {offer.payment && <p className="analysis-offer-payment">{offer.payment}</p>}
                        <Button
                            className='promo-card__action'
                            href={offer.href}
                            target='_blank'
                            rel='noreferrer'
                            aria-label={`${action} — ${offer.title}`}
                            view='text'
                            size={40}
                            rightAddons={<ChevronRightMIcon width={18} height={18} aria-hidden='true' />}
                        >
                            {action}
                        </Button>
                    </div>
                </div>
                {children}
            </div>
        </article>
    );
}
