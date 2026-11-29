import { Button } from '@alfalab/core-components/button';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { useId, type ReactNode } from 'react';
import type { PromoOffer, PromoOfferId } from './offers';
import './promo-card.css';

const art = import.meta.glob<string>('./art/*.webp', { eager: true, query: '?url', import: 'default' });

export function PromoCard({ id, offer, compact = false, children }: { children?: ReactNode; id: PromoOfferId; offer: PromoOffer; compact?: boolean }) {
    const titleId = useId();
    const action = offer.action ?? 'Узнать условия';
    const payment = offer.payment?.replace('₽/мес.', '₽/\u2060мес.');
    const description = [offer.description, payment].filter(Boolean).join(' ');

    return (
        <article className={`promo-card${compact ? ' promo-card--compact' : ''}`} aria-labelledby={titleId} data-offer={id}>
            <div className='promo-card__content'>
                <h2 id={titleId}>{offer.title}</h2>
                <div className='promo-card__body'>
                    <div className='promo-card__details'><p>{description}</p></div>
                    <Button
                        className='promo-card__action'
                        href={offer.href}
                        target='_blank'
                        rel='noreferrer'
                        aria-label={`${action} — ${offer.title}`}
                        view='text'
                        size={32}
                    >
                        <span className='promo-card__action-label'>
                            {action}
                            <ChevronRightMIcon width={16} height={16} aria-hidden='true' />
                        </span>
                    </Button>
                    <img className='promo-card__art' alt='' src={art[`./art/${id}.webp`]} decoding='async' loading={compact ? 'eager' : 'lazy'} />
                </div>
                {children}
            </div>
        </article>
    );
}
