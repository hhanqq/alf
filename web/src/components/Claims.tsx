import { Fragment, ReactNode } from 'react';

import { Text } from '@alfalab/core-components/typography';
import { CheckmarkCircleSIcon } from '@alfalab/icons-glyph/CheckmarkCircleSIcon';
import { BankSIcon } from '@alfalab/icons-glyph/BankSIcon';
import { MagicWandSIcon } from '@alfalab/icons-glyph/MagicWandSIcon';

import { Claim, ClaimKind, Source } from '../api';
import {ClarifiableText, type ClarifyGap} from './ClarifiableText';
import { SourceLogo } from './SourceLogo';
import { eventFactCopy } from './event-fact-copy';
import { fmtDay, isWebLink, KIND_TITLE } from '../format';

/** Происхождение утверждения — иконка и подпись; цвет задаёт класс kind в CSS. */
const KIND_ICON: Record<ClaimKind, ReactNode> = {
    fact: <CheckmarkCircleSIcon />,
    alfa_analytics: <BankSIcon />,
    model: <MagicWandSIcon />,
};

/** Номер сноски для ссылки на источник; null — источник не подтверждён и не показывается. */
export type CiteFn = (ref: string) => number | null;

type CitationProps = { cite: CiteFn; onCite?: (n: number) => void };

function Citations({ sources, cite, onCite }: CitationProps & { sources: string[] }) {
    return <>{sources.map(ref => {
        const n = cite(ref);
        return n === null ? null : <button type='button' className='cite' key={ref}
            aria-label={`Источник ${n}`} onClick={() => onCite?.(n)}>{n}</button>;
    })}</>;
}

/** Keep evidence beside its sentences. A change of origin starts a separate labelled passage. */
export function EventFacts({ claims, cite, onCite }: CitationProps & { claims: Claim[] }) {
    const groups: Claim[][] = [];
    for (const claim of claims) {
        const last = groups.at(-1);
        if (last && claim.kind === 'fact' && last[0].kind === 'fact') last.push(claim);
        else groups.push([claim]);
    }
    if (!groups.length) return <Claims claims={[]} cite={cite}/>;
    return <>{groups.map((group, index) => {
        if (group[0].kind !== 'fact') return <Claims key={index} claims={group} cite={cite} onCite={onCite}/>;
        const passages: {sources: string[]; sentences: string[]}[] = [];
        for (const fact of group) {
            const sources = [...new Set(fact.sources)];
            const previous = passages.at(-1);
            const sameSources = previous && sources.length === previous.sources.length
                && sources.every(ref => previous.sources.includes(ref));
            const passage = sameSources ? previous : {sources, sentences: []};
            if (!sameSources) passages.push(passage);
            let text = eventFactCopy(fact).replace(
                /; полный текст (?:публикации )?недоступен, поэтому факт подтвержд[её]н только на уровне заголовка[.]?$/iu,
                '. Доступен только заголовок.',
            );
            // Older analyses sometimes repeat this same source limitation before giving new details.
            if (passage.sentences.some(sentence => /только (?:на уровне заголовка|заголовок)(?=[\s.,;:]|$)/iu.test(sentence))) {
                text = text.replace(/^Доступен только заголовок(?: публикации)?[.;]\s*(?:полный текст (?:не подтвержд[её]н|недоступен), поэтому\s+)?(\p{L})/iu,
                    (_, firstLetter: string) => firstLetter.toUpperCase());
            }
            if (text && !passage.sentences.includes(text)) passage.sentences.push(text);
        }
        return <ul className='claims' key={index}><li className='claim fact'>
            <span className='claim-kind'>{KIND_ICON.fact}{KIND_TITLE.fact}</span>
            <Text view='primary-medium' tag='p' defaultMargins={false}>{passages.map((passage, i) =>
                <Fragment key={i}>{i > 0 && ' '}{passage.sentences.join(' ')}<Citations sources={passage.sources} cite={cite} onCite={onCite}/></Fragment>
            )}</Text>
        </li></ul>;
    })}</>;
}

export function Claims(props: {
    claims: Claim[];
    cite: CiteFn;
    onCite?: (n: number) => void;
    emptyText?: string;
    onClarify?: ClarifyGap;
    allowCheck?: boolean;
    renderLabel?: (index: number) => ReactNode;
    outcomeTone?: (index: number) => 'risk' | 'opportunity';
    originLabel?: (claim: Claim) => string | undefined;
    renderAfter?: (claim: Claim) => ReactNode;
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
                const originLabel = props.originLabel?.(c);
                const origin = <span className='claim-kind'>
                        {!originLabel && (KIND_ICON[c.kind] ?? KIND_ICON.model)}
                        {originLabel ?? KIND_TITLE[c.kind] ?? c.kind}
                    </span>;
                const label = props.renderLabel?.(i);
                const followup = props.renderAfter?.(c);
                return <Fragment key={i}><li className={`claim ${c.kind}`} data-outcome={props.outcomeTone?.(i)}>
                    {label ? <div className='claim-heading'>{label}{origin}</div> : origin}
                    <Text view='primary-medium' tag='p' defaultMargins={false}>
                        <ClarifiableText text={c.text} onClarify={c.kind === 'alfa_analytics' ? undefined : props.onClarify} allowCheck={props.allowCheck}/>
                        <Citations sources={c.sources} cite={props.cite} onCite={props.onCite}/>
                    </Text>
                </li>{followup && <li className='claim-followup'>{followup}</li>}</Fragment>;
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
