import './news-impact.css';

export type ImpactTone = 'opportunity' | 'risk' | 'mixed' | 'unknown';
type ImpactClaim = {text:string;sources:string[]};
export type ImpactAnalysis = {
    insight:{model:string;risks:ImpactClaim[];opportunities:ImpactClaim[]};
    sources:Record<string,unknown>;
};
export type NewsImpactValue = {
    tone:ImpactTone;
    label:string;
    explanation:string;
    risks:string[];
    opportunities:string[];
};
const unknown=(label:string,explanation:string):NewsImpactValue=>({tone:'unknown',label,explanation,risks:[],opportunities:[]});

/** A summary of the company analysis, not headline sentiment or a probability score. */
export function getNewsImpact(view?:ImpactAnalysis, state:'loading'|'missing'|'error'='missing'):NewsImpactValue {
    if(!view)return state==='loading'
        ?unknown('Проверяем влияние','Читаем готовый разбор для выбранной компании.')
        :state==='error'?unknown('Оценка недоступна','Не удалось прочитать готовый разбор. Откройте событие, чтобы повторить загрузку.')
        :unknown('Влияние ещё не оценено','Подготовьте разбор, чтобы увидеть риски и возможности для компании.');
    if(/stub|mock|demo/i.test(view.insight.model))return unknown('Влияние ещё не оценено','Разбор собран по шаблону. Его недостаточно для оценки этой новости; выводы требуют проверки.');
    const risks=view.insight.risks.filter(claim=>claim.text.trim());
    const opportunities=view.insight.opportunities.filter(claim=>claim.text.trim());
    if(!risks.length&&!opportunities.length)return unknown('Влияние не определено','В разборе не выделены риски или возможности. Это не означает, что событие нейтрально.');
    // Never turn partial/missing evidence into an apparently positive assessment.
    if([...risks,...opportunities].some(claim=>!claim.sources.length||claim.sources.some(ref=>!view.sources[ref])))return unknown('Недостаточно оснований','Для части выводов недоступны источники. Цветовая оценка пока не показана.');
    const tone:ImpactTone=risks.length&&opportunities.length?'mixed':risks.length?'risk':'opportunity';
    return {tone,label:tone==='mixed'?'Риски и возможности':tone==='risk'?'Есть риски':'Есть возможности',explanation:'По готовому разбору для вашей компании. Это возможные последствия, а не гарантия результата.',risks:risks.map(claim=>claim.text),opportunities:opportunities.map(claim=>claim.text)};
}

export function NewsImpact({value}:{value:NewsImpactValue}) {
    return <details className='news-impact' data-impact={value.tone}>
        <summary><svg className='news-impact-icon' viewBox='0 0 20 20' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.6' strokeLinecap='round' strokeLinejoin='round'>
            {value.tone==='opportunity'?<path d='M4 14 9 9l3 3 4-8m-5 0h5v5'/>:value.tone==='risk'?<path d='m4 6 5 5 3-3 4 8m-5 0h5v-5'/>:value.tone==='mixed'?<path d='M6 16V4m-3 3 3-3 3 3m5-3v12m-3-3 3 3 3-3'/>:<><circle cx='10' cy='10' r='7'/><path d='M10 9v5m0-8v.1'/></>}
        </svg><span>{value.label}</span><svg className='news-impact-chevron' viewBox='0 0 16 16' aria-hidden='true'><path d='m4 6 4 4 4-4' fill='none' stroke='currentColor' strokeWidth='1.5'/></svg></summary>
        <div className='news-impact-details'><p>{value.explanation}</p>
            {!!value.risks.length&&<div><h3>Риски</h3><ul>{value.risks.map((text,index)=><li key={index}>{text}</li>)}</ul></div>}
            {!!value.opportunities.length&&<div><h3>Возможности</h3><ul>{value.opportunities.map((text,index)=><li key={index}>{text}</li>)}</ul></div>}
        </div>
    </details>;
}
