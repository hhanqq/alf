import { ReactNode } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Text } from '@alfalab/core-components/typography';
import { CheckmarkCircleSIcon } from '@alfalab/icons-glyph/CheckmarkCircleSIcon';
import { BankSIcon } from '@alfalab/icons-glyph/BankSIcon';
import { MagicWandSIcon } from '@alfalab/icons-glyph/MagicWandSIcon';

import { Claim, ClaimKind, Source } from '../api';
import { SourceLogo } from './SourceLogo';
import { fmtDay, isWebLink, KIND_TITLE, PRODUCTS } from '../format';

/** Происхождение утверждения — иконка и подпись; цвет задаёт класс kind в CSS. */
const KIND_ICON: Record<ClaimKind, ReactNode> = {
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
    emptyText?: string;
    renderLabel?: (index: number) => ReactNode;
}) {
    if (!props.claims.length) {
        return (
            <Text view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                {props.emptyText ?? 'Данных для вывода пока нет.'}
            </Text>
        );
    }
    return (
        <ul className='claims'>
            {props.claims.map((c, i) => {
                const origin = <span className='claim-kind'>
                        {KIND_ICON[c.kind] ?? KIND_ICON.model}
                        {KIND_TITLE[c.kind] ?? c.kind}
                    </span>;
                const label = props.renderLabel?.(i);
                return <li key={i} className={`claim ${c.kind}`}>
                    {label ? <div className='claim-heading'>{label}{origin}</div> : origin}
                    <Text view='primary-medium' tag='p' defaultMargins={false}>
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
                        <Button view='secondary' size={32} onClick={() => props.onProduct?.(c.product!)} className='claim-action'>
                            Обсудить с менеджером: {PRODUCTS[c.product]}
                        </Button>
                    )}
                </li>;
            })}
        </ul>
    );
}

/** Keep the first conclusions scannable; all claims and citations remain available. */
export function CompactClaims(props: Parameters<typeof Claims>[0] & {limit?:number; moreLabel?:string}) {
    const {limit=2,moreLabel='Другие выводы',...rest}=props;
    return <><Claims {...rest} claims={props.claims.slice(0,limit)}/>{props.claims.length>limit&&<details className='u5-disclosure'><summary>{moreLabel} · {props.claims.length-limit}</summary><Claims {...rest} claims={props.claims.slice(limit)}/></details>}</>;
}

/** Строка источников под ответом, как в современных AI-ответах: первые несколько, остальные — по «Ещё». */
export function SourceChips(props: { order: string[]; sources: Record<string, Source>; onOpen: (n: number) => void }) {
    const shown = 4;
    if (!props.order.length) return null;
    return (
        <div className='source-chips' aria-label='Источники'>
            {props.order.slice(0, shown).map((ref, i) => {
                const s = props.sources[ref];
                return (
                    <button type='button' key={ref} className={`source-chip ${s.kind}`} onClick={() => props.onOpen(i + 1)}>
                        <span className='source-chip-n'>{i + 1}</span>{['news','analytics','forecast'].includes(s.kind)&&<SourceLogo source={s.kind==='news'?s.title:'Альфа-Банк'} url={s.url} size={20}/>}
                        <span className='source-chip-title'>{s.title}</span>
                        {s.date && <span className='source-chip-meta'>{fmtDay(s.date)}</span>}
                    </button>
                );
            })}
            {props.order.length > shown && (
                <button type='button' className='source-chip source-chip-more' onClick={() => props.onOpen(shown + 1)}>
                    Ещё {props.order.length - shown}
                </button>
            )}
        </div>
    );
}

/** Источники ответа чата: компактные ссылки, без нумерации разбора. */
export function SourceLinks({ list }: { list: Source[] }) {
    const shown = 4;
    if (!list.length) return null;
    return (
        <div className='source-chips'>
            {list.slice(0, shown).map((s) =>
                isWebLink(s.url) ? (
                    <a key={s.ref} className={`source-chip ${s.kind}`} href={s.url} target='_blank' rel='noopener noreferrer'>
                        <span className='source-chip-title'>{s.title}</span>
                        {s.date && <span className='source-chip-meta'>{fmtDay(s.date)}</span>}
                    </a>
                ) : (
                    <span key={s.ref} className={`source-chip ${s.kind}`}>
                        <span className='source-chip-title'>{s.title}</span>
                        {s.date && <span className='source-chip-meta'>{fmtDay(s.date)}</span>}
                    </span>
                ),
            )}
            {list.length > shown && <span className='source-chip source-chip-more'>и ещё {list.length - shown}</span>}
        </div>
    );
}

export function Legend() {
    return (
        <div className='legend' aria-label='Обозначения'>
            {(['fact', 'alfa_analytics', 'model'] as ClaimKind[]).map((k) => (
                <span key={k} className={`legend-item ${k}`}>
                    {KIND_ICON[k]}
                    {k === 'fact' ? 'Факт из новости или данных' : k === 'alfa_analytics' ? 'Позиция Альфа-Банка' : 'Вывод AI'}
                </span>
            ))}
        </div>
    );
}
