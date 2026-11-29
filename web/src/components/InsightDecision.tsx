import type {ReactNode} from 'react';
import {interleaveOutcomes} from './outcome-order';
import { ExclamationCircleSIcon } from '@alfalab/icons-glyph/ExclamationCircleSIcon';
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import {sourceContentLabel} from "./source-content";
import {isEmptyBankNotice} from './bank-assessment';
import { InformationCircleSIcon } from '@alfalab/icons-glyph/InformationCircleSIcon';
import { BankMIcon } from '@alfalab/icons-glyph/BankMIcon';
import { Claim, FeedItem, InsightView, Source } from '../api';
import { fmtDay, isWebLink } from '../format';
import {ClarifiableText, type ClarifyGap} from './ClarifiableText';
import { Claims, CompactClaims, EventFacts, CiteFn } from './Claims';
import '../insight-decision.css';

export const SOURCE_MATERIAL_TYPES: Record<Source['kind'], string> = {
    news: 'Новостная публикация',
    analytics: 'Аналитический материал банка',
    forecast: 'Прогноз банка',
    market: 'Рыночные данные',
    counterparty: 'Данные контрагента',
    feature: 'Данные профиля компании',
};

type DecisionProps = { view: InsightView; item: FeedItem; cite: CiteFn; onCite: (n: number) => void; onClarify?: ClarifyGap };

/** Связывает только уже переданные утверждения и факторы. Не рассчитывает новое влияние. */
export function InsightDecision({ view, item, cite, onCite, onClarify, visibleSections=3, compact=false, metricImpact, renderAfter }: DecisionProps & {visibleSections?:number;compact?:boolean;metricImpact?:ReactNode;renderAfter?: (claim: Claim) => ReactNode}) {
    const ins = view.insight;
    const factors = item.relevance.matched;
    const outcomes = interleaveOutcomes(ins.risks, ins.opportunities);

    return <div className='insight-decision decision-scan'>
        <div className='decision-summary-grid'>
            {compact && visibleSections >= 2 && ins.why_it_matters.length > 0 ? <details className='reading-event-facts' open>
                <summary>Факты публикации</summary>
                <EventFacts claims={ins.what_happened} cite={cite} onCite={onCite} />
            </details> : <section className='decision-summary-fact' aria-labelledby='decision-event-title'>
                <h3 id='decision-event-title'>Что произошло</h3>
                <EventFacts claims={ins.what_happened} cite={cite} onCite={onCite} />
            </section>}
            {metricImpact}
            {visibleSections >= 2 && outcomes.length > 0 && <section className='decision-outcomes' aria-label='Риски и возможности'>
                <header className='decision-outcomes-heading'>
                    <h3>Риски и возможности</h3>
                    <div className='decision-outcomes-counts'>
                        {compact ? <>
                            <span className='decision-outcome-label' data-tone='risk'>
                                <ExclamationCircleSIcon aria-hidden='true' /><span className='sr-only'>Риски: </span>{ins.risks.length}
                            </span>
                            <span className='decision-outcome-label' data-tone='opportunity'>
                                <ChartLineAscMIcon aria-hidden='true' /><span className='sr-only'>Возможности: </span>{ins.opportunities.length}
                            </span>
                        </> : <><span>Риски: {ins.risks.length}</span><span>Возможности: {ins.opportunities.length}</span></>}
                    </div>
                </header>
                <Claims claims={outcomes.map(outcome=>outcome.claim)} cite={cite} onCite={onCite} onClarify={onClarify} renderAfter={renderAfter}
                    outcomeTone={index=>outcomes[index].kind}
                    renderLabel={index=>{
                        const kind = outcomes[index].kind;
                        return <><span className='decision-outcome-label' data-tone={kind}>
                            {kind === 'risk' ? 'Риск' : 'Возможность'}
                        </span>{view.assessment_outcome_kinds?.includes(kind) && <span>Из предварительной оценки</span>}</>;
                    }}/>
                {ins.opportunities.length === 0 && <p className="decision-muted">Источники пока не подтверждают возможность для компании.</p>}
                {ins.risks.length === 0 && <p className="decision-muted">Источники пока не подтверждают риск для компании.</p>}
            </section>}
            {visibleSections>=2&&<section className='decision-summary-impact' aria-labelledby='decision-impact-title'>
                <h3 id='decision-impact-title'>Значение для компании</h3>
                {compact ? <CompactClaims claims={ins.why_it_matters} cite={cite} onCite={onCite} onClarify={onClarify} renderAfter={renderAfter} limit={1} moreLabel='Другие выводы' />
                    : <Claims claims={ins.why_it_matters} cite={cite} onCite={onCite} onClarify={onClarify} renderAfter={renderAfter} />}
            </section>}
        </div>
        {visibleSections>=3&&<><details className='u5-factor-details decision-relevance-details'>
            <summary><span>Почему касается компании</span>{factors.length > 0 && <span className='decision-factor-tags'>{factors.map(factor => <span key={factor.factor}>{factor.title}</span>)}</span>}</summary>
            {factors.length ? <ul className='decision-factor-list'>{factors.map(factor => {
                const source = view.sources[factor.ref];
                const sourceNumber = cite(factor.ref);
                return <li key={factor.factor}><strong>{factor.title}</strong>
                    {factor.reasons.map((reason, index) => <p key={index}>{reason}</p>)}
                    <div className='decision-factor-source'>{source ? <>
                        Основание: {source.title}{sourceNumber !== null && <button className='cite' type='button' aria-label={`Источник ${sourceNumber}`} onClick={() => onCite(sourceNumber)}>{sourceNumber}</button>}
                    </> : <>Профиль компании. Исходные данные не переданы.</>}</div>
                </li>;
            })}</ul> : item.relevance.reasons.length ? <ul className='decision-reasons'>{item.relevance.reasons.map((reason, index) => <li key={index}>{reason}</li>)}</ul> : <p className='decision-muted'>Связь с компанией не объяснена в ответе.</p>}
        </details></>}
    </div>;
}

export type InsightCheck = {text: string; kind: 'context' | 'source'; title?: string};

export function getInsightChecks(view: InsightView, item: FeedItem): InsightCheck[] {
    const ins = view.insight;
    const factors = item.relevance.matched;
    const limitations = [...new Set(ins.limitations.map((text) => text.trim()).filter(text => text && !isEmptyBankNotice(text)))].filter(text=>!(ins.model?.includes('rules-stub')&&/(заглушк|генеративн|rules-stub)/i.test(text))); // Demo mode is already named above the analysis.
    const claims = [ins.what_happened, ins.why_it_matters, ins.risks, ins.opportunities, ins.actions, ins.bank_view].flat();
    const missingRefs = [...new Set(claims.flatMap(claim => claim.sources).filter(ref => !view.sources[ref]))];
    const usedRefs = [...new Set(claims.flatMap(claim => claim.sources))];
    const stale = usedRefs.map(ref => view.sources[ref]).filter(source => source?.stale);
    const bankSources = [...new Set(ins.bank_view.flatMap(claim => claim.sources))]
        .map(ref => view.sources[ref]).filter(source => source && (source.kind === 'analytics' || source.kind === 'forecast'));
    const checks = new Map<string, InsightCheck>();
    const add = (text: string, kind: InsightCheck['kind'], title?: string) => checks.set(text, {text, kind, title});
    for (const text of limitations) {
        if (/(?:^|:\s*)доступ(?:ны|ен) только (?:заголовок|фрагмент|анонс)/iu.test(text)) {
            add(text, 'source', 'Полнота публикации');
        } else if (/^прогноз(?:ы)? Альфа-Банка/iu.test(text)) {
            add(text, 'source', 'Применимость прогноза банка');
        } else {
            add(text, 'context');
        }
    }
    if (missingRefs.length) add('Часть источников недоступна — проверить все выводы по ним не удалось.', 'source', 'Доступность источников');
    if (bankSources.some(source => !source.date)) add('У части материалов банка не указана дата. Неясно, к какому периоду относится оценка.', 'source', 'Дата материалов банка');
    if (stale.length) add(`В разборе использованы устаревшие материалы: ${stale.map(source => source.title).join('; ')}. Их выводы могли измениться.`, 'source', 'Актуальность материалов');
    if (!factors.length && !item.relevance.reasons.length) add('Пока неясно, как событие связано с вашей компанией. Сначала стоит уточнить эту связь, затем рассматривать предложенные действия.', 'context', 'Связь события с компанией');
    return [...checks.values()];
}

/** Неизвестные данные — часть основного ответа, перед источниками и оценкой. */
export function InsightChecks({checks, onClarify, compact = false}: {checks: InsightCheck[]; onClarify?: ClarifyGap; compact?: boolean}) {
    return checks.length > 0 ? <section className='decision-checks' aria-labelledby='decision-checks-title'>
            <div className='decision-section-head'><InformationCircleSIcon aria-hidden='true' /><h3 id='decision-checks-title'>Что пока неизвестно</h3></div>
            {!compact && <p className='decision-checks-intro'>Ниже — что не удалось учесть или подтвердить. Это может повлиять на выводы о вашей компании.</p>}
            <ul>{(compact ? checks.slice(0, 1) : checks).map(({text}) => <li key={text}><ClarifiableText text={text} onClarify={onClarify}/></li>)}</ul>
            {compact && checks.length > 1 && <details><summary>Ещё условий · {checks.length - 1}</summary>
                <ul>{checks.slice(1).map(({text}) => <li key={text}><ClarifiableText text={text} onClarify={onClarify}/></li>)}</ul>
            </details>}
        </section> : null;
}

/** Дата относится к материалу-основанию, а не ко времени генерации ответа. */
export function DatedBankAssessment({ view, cite, onCite, compact=false }: Omit<DecisionProps, 'item'> & { compact?: boolean }) {
    const materials=new Map<string,{sources:Source[];claims:Claim[]}>();
    const otherClaims: Claim[] = [];
    for(const claim of view.insight.bank_view){
        if (!claim.text.trim() || isEmptyBankNotice(claim.text)) continue;
        const sources=claim.sources.map(ref=>view.sources[ref]).filter(source=>source&&(source.kind==='analytics'||source.kind==='forecast'));
        if (claim.kind !== 'alfa_analytics' || !sources.length) {
            otherClaims.push(claim);
            continue;
        }
        // Several cited fragments may belong to the same dated document.
        const key=[...new Set(sources.map(source=>JSON.stringify([source.title,source.date??'',source.url??''])))].sort().join('|');
        const group=materials.get(key);
        if(group){group.claims.push(claim);for(const source of sources)if(!group.sources.some(item=>item.ref===source.ref))group.sources.push(source);}
        else materials.set(key,{sources,claims:[claim]});
    }
    if (!materials.size && !otherClaims.length) return null;
    return <>{materials.size > 0 && <section className='decision-bank' aria-labelledby='decision-bank-title'>
        <div className='decision-section-head'><BankMIcon aria-hidden='true' /><h3 id='decision-bank-title'>{compact ? 'Материалы Альфа-Банка' : 'Оценка Альфа-Банка'}</h3></div>
        {!compact && <p className='decision-muted'>На дату материала. Не оценка вашей компании.</p>}
        {[...materials].map(([key,{sources,claims}]) => <section className='decision-bank-claim' key={key}>
            <header className='decision-bank-material'><h4>{sources[0]?.title??'Материал банка'}</h4><span>{sources[0]?.date?fmtDay(sources[0].date):'Дата не указана'}</span></header>
            {sources.some(source=>source.stale)&&<p className='decision-muted'>Материал помечен как устаревший. Проверьте применимость оценки.</p>}
            <Claims claims={claims} cite={cite} onCite={onCite}/>
        </section>)}
    </section>}
    {otherClaims.length > 0 && <section className='decision-other-claims'>
        <h4>Другие утверждения в ответе</h4>
        <Claims claims={otherClaims} cite={cite} onCite={onCite}
            originLabel={claim => claim.kind === 'alfa_analytics' ? 'Источник оценки не подтверждён' : undefined} />
    </section>}</>;
}

/** Текущий Source API не передаёт рейтинг, оценку авторитетности и результат проверки URL. */
export function SourceMaterialMeta({ source }: { source: Source }) {
    const contentLabel=sourceContentLabel(source);
    const internal = source.kind === 'feature' || source.kind === 'counterparty' || source.kind === 'market';
    return <div className='decision-source-meta'>
        <span className={`decision-material-type decision-material-${source.kind}`}>{SOURCE_MATERIAL_TYPES[source.kind] ?? 'Материал'}</span>
        <span data-assessment-status='assessment_not_provided'>Оценка авторитетности не предоставлена</span>
        {contentLabel && <span data-content-scope={source.content_scope}>{contentLabel}</span>}
        {!contentLabel && !source.text && <span className='decision-source-unavailable'>{internal ? 'Текст основания не передан' : 'Текст материала не передан в разбор'}{isWebLink(source.url) ? '; доступность по ссылке не проверена' : '; внешняя ссылка не передана'}</span>}
        {!contentLabel && source.text && !isWebLink(source.url) && <span>{source.kind === 'feature' || source.kind === 'counterparty' ? 'Данные из контекста компании; внешняя ссылка не передана' : 'Фрагмент доступен; внешняя ссылка не передана'}</span>}
        {!contentLabel && source.text && isWebLink(source.url) && <span>Фрагмент доступен; доступность полного материала по ссылке не проверена</span>}
    </div>;
}
