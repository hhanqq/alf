import { ReactNode } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Typography, Text } from '@alfalab/core-components/typography';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { PercentMIcon } from '@alfalab/icons-glyph/PercentMIcon';
import { ArrowsRightLeftMIcon } from '@alfalab/icons-glyph/ArrowsRightLeftMIcon';
import { FactoryMIcon } from '@alfalab/icons-glyph/FactoryMIcon';
import { BanknoteMIcon } from '@alfalab/icons-glyph/BanknoteMIcon';
import { DocumentHorizontalMarkMIcon } from '@alfalab/icons-glyph/DocumentHorizontalMarkMIcon';

/** Иконка типа события: та же роль, что у иконок продуктов на главной Альфа-Бизнеса. */
export function EventIcon({ type }: { type: string }) {
    switch (type) {
        case 'monetary_policy':
        case 'markets':
            return <PercentMIcon />;
        case 'fx':
        case 'trade':
            return <ArrowsRightLeftMIcon />;
        case 'industry':
        case 'commodity_prices':
            return <FactoryMIcon />;
        case 'tax':
        case 'budget':
        case 'prices':
            return <BanknoteMIcon />;
        case 'regulation':
        case 'tariffs':
            return <DocumentHorizontalMarkMIcon />;
        default:
            return <NavigationNewsMIcon />;
    }
}

/** Белая кнопка действия из ряда под шапкой, как на главной Альфа-Бизнеса. */
export function ActionButton({ href, icon, children }: { href: string; icon: ReactNode; children: ReactNode }) {
    return (
        <Button view='secondary' size={48} href={href} leftAddons={icon} className='action-button'>
            {children}
        </Button>
    );
}

/** Заголовок раздела: крупный текст, подпись и ряд действий. */
export function PageHeader(props: { title: string; subtitle?: ReactNode; actions?: ReactNode }) {
    return (
        <header className='page-header'>
            <Typography.TitleResponsive tag='h1' view='medium' font='styrene'>
                {props.title}
            </Typography.TitleResponsive>
            {props.subtitle && (
                <Text view='primary-medium' color='secondary' tag='p' defaultMargins={false} className='page-header-sub'>
                    {props.subtitle}
                </Text>
            )}
            {props.actions && <div className='actions'>{props.actions}</div>}
        </header>
    );
}
