import { Button } from '@alfalab/core-components/button';
import { Text } from '@alfalab/core-components/typography';
import { CheckmarkCircleSIcon } from '@alfalab/icons-glyph/CheckmarkCircleSIcon';
import { BankSIcon } from '@alfalab/icons-glyph/BankSIcon';
import { MagicWandSIcon } from '@alfalab/icons-glyph/MagicWandSIcon';

import { Claim, ClaimKind } from '../api';
import { KIND_TITLE, PRODUCTS } from '../format';

const KIND_ICON: Record<ClaimKind, React.ReactNode> = {
    fact: <CheckmarkCircleSIcon />,
    alfa_analytics: <BankSIcon />,
    model: <MagicWandSIcon />,
};

/** Номер сноски для ссылки на источник; null — источник не подтверждён и не показывается. */
export type CiteFn = (ref: string) => number | null;

export function Claims(props: {
    claims: Claim[];
    cite: CiteFn;
    onCite?: (n: number) => void;
    onProduct?: (product: string) => void;
}) {
    if (!props.claims.length) {
        return (
            <Text view='primary-small' color='secondary'>
                Нет данных.
            </Text>
        );
    }
    return (
        <ul className='claims'>
            {props.claims.map((c, i) => (
                <li className={`claim ${c.kind}`} key={i}>
                    <span className='claim-kind'>
                        {KIND_ICON[c.kind]}
                        {KIND_TITLE[c.kind] ?? c.kind}
                    </span>
                    <Text view='primary-medium'>
                        {c.text}
                        {c.sources.map((ref) => {
                            const n = props.cite(ref);
                            return n === null ? null : (
                                <button
                                    type='button'
                                    className='cite'
                                    key={ref}
                                    aria-label={`Источник ${n}`}
                                    onClick={() => props.onCite?.(n)}
                                >
                                    {n}
                                </button>
                            );
                        })}
                    </Text>
                    {c.product && PRODUCTS[c.product] && (
                        <div
                            style={{
                                display: 'flex',
                                gap: 'var(--gap-12)',
                                alignItems: 'center',
                                justifyContent: 'space-between',
                                marginTop: 'var(--gap-8)',
                                flexWrap: 'wrap',
                            }}
                        >
                            <Text view='primary-small' color='secondary'>
                                Продукт банка: {PRODUCTS[c.product]}
                            </Text>
                            <Button view='secondary' size={32} onClick={() => props.onProduct?.(c.product!)}>
                                Обсудить с менеджером
                            </Button>
                        </div>
                    )}
                </li>
            ))}
        </ul>
    );
}

export function Legend() {
    const items: [string, string][] = [
        ['var(--claim-fact)', 'Факт из новости или данных'],
        ['var(--claim-bank)', 'Позиция Альфа-Банка'],
        ['var(--claim-ai)', 'Вывод AI на основе фактов и профиля'],
    ];
    return (
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 'var(--gap-16)' }} aria-label='Обозначения'>
            {items.map(([color, title]) => (
                <span key={title} style={{ display: 'inline-flex', alignItems: 'center', gap: 'var(--gap-6)' }}>
                    <i className='legend-dot' style={{ background: color }} />
                    <Text view='primary-small' color='secondary'>
                        {title}
                    </Text>
                </span>
            ))}
        </div>
    );
}
