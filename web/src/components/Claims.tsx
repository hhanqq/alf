import { ReactNode } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Plate } from '@alfalab/core-components/plate';
import { Space } from '@alfalab/core-components/space';
import { Status } from '@alfalab/core-components/status';
import { Text } from '@alfalab/core-components/typography';
import { CheckmarkCircleMIcon } from '@alfalab/icons-glyph/CheckmarkCircleMIcon';
import { BankMIcon } from '@alfalab/icons-glyph/BankMIcon';
import { MagicWandMIcon } from '@alfalab/icons-glyph/MagicWandMIcon';
import { CheckmarkCircleSIcon } from '@alfalab/icons-glyph/CheckmarkCircleSIcon';
import { BankSIcon } from '@alfalab/icons-glyph/BankSIcon';
import { MagicWandSIcon } from '@alfalab/icons-glyph/MagicWandSIcon';

import { Claim, ClaimKind } from '../api';
import { KIND_TITLE, PRODUCTS } from '../format';

/** Происхождение утверждения: цвет плашки, иконка и подпись. */
const KIND_STYLE: Record<ClaimKind, { icon: ReactNode; color: string; background: string }> = {
    fact: { icon: <CheckmarkCircleMIcon />, color: 'var(--claim-fact)', background: 'var(--claim-fact-bg)' },
    alfa_analytics: { icon: <BankMIcon />, color: 'var(--claim-bank)', background: 'var(--claim-bank-bg)' },
    model: { icon: <MagicWandMIcon />, color: 'var(--claim-ai)', background: 'var(--claim-ai-bg)' },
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
        <Space size={10} fullWidth={true}>
            {props.claims.map((c, i) => {
                const style = KIND_STYLE[c.kind] ?? KIND_STYLE.model;
                return (
                    <Plate
                        key={i}
                        view='custom'
                        background={style.background}
                        borderColor={style.color}
                        rounded={true}
                        limitContentWidth={false}
                        leftAddons={<span style={{ color: style.color, display: 'flex' }}>{style.icon}</span>}
                        title={
                            <Text view='primary-small' weight='bold' style={{ color: style.color }}>
                                {KIND_TITLE[c.kind] ?? c.kind}
                            </Text>
                        }
                        titleView='light'
                        buttons={
                            c.product && PRODUCTS[c.product]
                                ? [
                                      <Button key='m' view='secondary' size={32} onClick={() => props.onProduct?.(c.product!)}>
                                          Обсудить с менеджером: {PRODUCTS[c.product]}
                                      </Button>,
                                  ]
                                : undefined
                        }
                    >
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
                    </Plate>
                );
            })}
        </Space>
    );
}

export function Legend() {
    return (
        <Space direction='horizontal' size={8} wrap={true} aria-label='Обозначения'>
            <Status color='blue' view='soft' uppercase={false} size={24} leftAddons={<CheckmarkCircleSIcon />}>
                Факт из новости или данных
            </Status>
            <Status color='red' view='soft' uppercase={false} size={24} leftAddons={<BankSIcon />}>
                Позиция Альфа-Банка
            </Status>
            <Status color='purple' view='soft' uppercase={false} size={24} leftAddons={<MagicWandSIcon />}>
                Вывод AI на основе фактов и профиля
            </Status>
        </Space>
    );
}
