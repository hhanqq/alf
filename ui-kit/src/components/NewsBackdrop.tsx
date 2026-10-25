import {GaugeArc} from './GaugeArc';
import {getNewsImpact,type ImpactAnalysis,type NewsImpactValue,type ImpactTone} from './NewsImpact';
import './news-backdrop.css';

export type BackdropFilter='all'|'risk'|'opportunity'|'unknown';
export type BackdropItem={id:number;title:string;publishedAt:string;href:string;isManual?:boolean;analysis?:ImpactAnalysis;analysisState?:'loading'|'missing'|'error';assessmentKind?:'quick'|'full';evidenceSources?:{ref:string;kind:string;title:string;url?:string;text?:string}[]};
export type BackdropEntry=BackdropItem&{impact:NewsImpactValue};
export type NewsBackdropValue={entries:BackdropEntry[];total:number;assessed:number;checked?:number;risks:number;opportunities:number;unknown:number;tone:ImpactTone;label:string;loading:boolean;preparing?:boolean;failed:number;error?:string;scope?:'loaded'|'personal'};
export const BACKDROP_WINDOW_MS=24*60*60*1000;
export function inBackdropWindow(publishedAt:string,now:Date,isManual=false){
    const time=Date.parse(publishedAt);
    return !isManual&&Number.isFinite(time)&&time<=now.getTime()&&time>now.getTime()-BACKDROP_WINDOW_MS;
}

/** Categorical summary of evidenced company analyses. Unknown news never becomes neutral. */
export function getNewsBackdrop(items:BackdropItem[],now:Date,loading=false):NewsBackdropValue {
    const entries=[...new Map(items.filter(item=>inBackdropWindow(item.publishedAt,now,item.isManual)).map(item=>[item.id,item])).values()]
        .sort((a,b)=>Date.parse(b.publishedAt)-Date.parse(a.publishedAt))
        .map(item=>({...item,impact:getNewsImpact(item.analysis,item.analysisState)}));
    const risks=entries.filter(item=>item.impact.risks.length>0).length;
    const opportunities=entries.filter(item=>item.impact.opportunities.length>0).length;
    const unknown=entries.filter(item=>item.impact.tone==='unknown').length;
    const assessed=entries.length-unknown;
    const tone:ImpactTone=!entries.length||unknown>0||loading?'unknown':risks&&opportunities?'mixed':risks?'risk':'opportunity';
    const label=!entries.length?'Пока нет событий':loading?'Проверяем разборы':!assessed?'Нужна оценка':unknown?'Оценка неполная':tone==='mixed'?'Смешанный фон':tone==='risk'?'Есть риски':'Есть возможности';
    return {entries,total:entries.length,assessed,risks,opportunities,unknown,tone,label,loading,failed:entries.filter(item=>item.analysisState==='error').length};
}
const filters:[BackdropFilter,string][]=[['all','Все'],['risk','Риски'],['opportunity','Возможности'],['unknown','Без оценки']];
function Chevron(){return <svg viewBox='0 0 20 20' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.5'><path d='m7 4 6 6-6 6'/></svg>}

export function NewsBackdrop({value,activeFilter,onSelect}:{value:NewsBackdropValue;activeFilter:BackdropFilter|null;onSelect:(filter:BackdropFilter)=>void}) {
    const rows:[BackdropFilter,string,number][]=[['risk','С рисками',value.risks],['opportunity','С возможностями',value.opportunities],['unknown','Без оценки',value.unknown]];
    return <section className='news-backdrop' aria-label='Новостной фон' data-tone={value.tone} aria-busy={value.loading||value.preparing}>
        <button className='news-backdrop-heading' type='button' aria-expanded={activeFilter!==null} aria-controls='news-backdrop-details' onClick={()=>onSelect('all')}><h2>Новостной фон</h2><Chevron/></button>
        <p className='news-backdrop-period'>За 24 часа · ваша подборка</p>
        <div className='news-backdrop-gauge'>
            <GaugeArc category={value.tone}/>
            <div className='news-backdrop-reading' role='status'>
                <svg viewBox='0 0 24 24' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.7' strokeLinecap='round' strokeLinejoin='round'>{value.tone==='unknown'?<><circle cx='12' cy='12' r='8'/><path d='M12 11v5m0-9h.01'/></>:value.tone==='opportunity'?<path d='m4 17 6-6 4 4 6-10m-6 0h6v6'/>:value.tone==='risk'?<path d='m4 7 6 6 4-4 6 10m-6 0h6v-6'/>:<path d='M7 19V5m-3 3 3-3 3 3m7-3v14m-3-3 3 3 3-3'/>}</svg>
                <strong>{value.label}</strong>
                <span>{value.total?(value.preparing||value.checked===value.total&&value.unknown>0?`Проверено ${value.checked??0} из ${value.total}`:`Оценено ${value.assessed} из ${value.total}`):'За последние 24 часа'}</span>
            </div>
        </div>
        <div className='news-backdrop-rows'>{rows.map(([filter,label,count])=><button key={filter} type='button' data-category={filter} aria-expanded={activeFilter===filter} aria-controls='news-backdrop-details' onClick={()=>onSelect(filter)}><span><i aria-hidden='true'/>{label}</span><b>{count}</b><Chevron/></button>)}</div>
        <p className='news-backdrop-note'>{value.error??(value.failed?'Часть разборов не загрузилась.':value.preparing?'Проверяем новости для вашей компании. Готовые результаты уже можно открыть.':value.loading?'Читаем готовые разборы.':value.unknown?(value.checked===value.total?`Влияние определено для ${value.assessed} из ${value.total}. Для остальных недостаточно оснований.`:'Без оценки — не значит без рисков.'):'По влиянию на вашу компанию.')}</p>
    </section>;
}

export function NewsBackdropDetails({value,filter,onFilter,onClose,onRetry}:{value:NewsBackdropValue;filter:BackdropFilter;onFilter:(filter:BackdropFilter)=>void;onClose:()=>void;onRetry?:()=>void}) {
    const entries=value.entries.filter(item=>filter==='all'||filter==='unknown'&&item.impact.tone==='unknown'||filter==='risk'&&item.impact.risks.length||filter==='opportunity'&&item.impact.opportunities.length);
    return <section className='news-backdrop-details' id='news-backdrop-details' aria-labelledby='news-backdrop-details-title'>
        <header><div><h2 id='news-backdrop-details-title' tabIndex={-1}>Что формирует фон</h2><p>За 24 часа · оценено {value.assessed} из {value.total}</p></div><button type='button' onClick={onClose} aria-label='Закрыть состав новостного фона'><svg viewBox='0 0 20 20' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.6'><path d='m5 5 10 10M15 5 5 15'/></svg></button></header>
        <div className='news-backdrop-filters' role='group' aria-label='Влияние событий'>{filters.map(([id,label])=><button key={id} type='button' aria-pressed={filter===id} onClick={()=>onFilter(id)}>{label}</button>)}</div>
        {value.error&&<p className='news-backdrop-retry' role='alert'>{value.error}{onRetry&&<button type='button' onClick={onRetry} disabled={value.loading||value.preparing}>Обновить</button>}</p>}
        {!value.error&&value.failed>0&&<p className='news-backdrop-retry'>Не удалось прочитать разборов: {value.failed}.{onRetry&&<button type='button' onClick={onRetry} disabled={value.loading||value.preparing}>Обновить</button>}</p>}
        {entries.length?<ul className='news-backdrop-events'>{entries.map(item=><li key={item.id}>
            {item.assessmentKind==='quick'&&<small>Предварительная оценка</small>}
            <div className='news-backdrop-event'><span data-impact={item.impact.tone}>{item.impact.tone==='unknown'?'Без оценки':item.impact.label}</span><time dateTime={item.publishedAt}>{new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}).format(new Date(item.publishedAt))}</time><a href={item.href}>{item.title}<Chevron/></a></div>
            {item.impact.tone==='unknown'?<p className='news-backdrop-reason'>{item.impact.explanation}</p>:<div className='news-backdrop-reasons'>{!!item.impact.risks.length&&<div data-kind='risk'><b>Риски</b><ul>{item.impact.risks.map((text,index)=><li key={index}>{text}</li>)}</ul></div>}{!!item.impact.opportunities.length&&<div data-kind='opportunity'><b>Возможности</b><ul>{item.impact.opportunities.map((text,index)=><li key={index}>{text}</li>)}</ul></div>}</div>}
            {!!item.evidenceSources?.length&&<details><summary>Источники и основание</summary><ul>{item.evidenceSources.map(source=><li key={source.ref}>{source.url&&/^https?:\/\//.test(source.url)?<a href={source.url} target='_blank' rel='noopener noreferrer'>{source.title}</a>:<a href='#/profile'>{source.title}</a>}{source.kind==='feature'&&source.text&&<p>{source.text}</p>}</li>)}</ul></details>}
        </li>)}</ul>:<p className='news-backdrop-empty'>{value.error?'Список событий недоступен. Повторите загрузку.':value.loading?'Читаем готовые разборы.':!value.total?'В подборке нет публикаций за последние 24 часа.':filter==='unknown'?'Все события в этом срезе оценены.':'В готовых разборах таких последствий не выделено.'}</p>}
        <details className='news-backdrop-method'><summary>Как устроена оценка</summary><p>{value.scope==='personal'?'Учитываем все уникальные события персональной подборки компании и выбранной роли за последние 24 часа по дате публикации.':'Учитываем уникальные события из загруженной подборки за последние 24 часа по дате публикации. Это срез подборки, а не всех новостей.'}</p><p>Цвет появляется, когда влияние каждого события оценено: зелёный — только возможности, красный — только риски, жёлтый — присутствуют оба вида последствий. Неполная оценка остаётся серой. Событие с обоими видами последствий входит в обе строки счётчиков.</p><p>Используем предварительные оценки и готовые разборы компании с доступными ссылками на основания. Подробный многошаговый разбор готовится при открытии события. Шаблонные разборы и события без оснований не оцениваем. Это направление возможного влияния, а не его размер, вероятность или юридический риск. Сила последствий не усредняется.</p></details>
    </section>;
}
