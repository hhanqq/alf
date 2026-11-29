import {Button} from '@alfalab/core-components/button';
import {getNewsImpact,type ImpactAnalysis,type NewsImpactValue,type ImpactTone} from './NewsImpact';
import {assistantHref} from '../news-navigation';
import './news-backdrop.css';

export type BackdropFilter='all'|'risk'|'opportunity'|'unknown';
export type BackdropRelation='confirmed'|'unconfirmed'|'unchecked';
export type BackdropItem={relationStatus?:BackdropRelation;uncertainty?:'relation_unconfirmed'|'conditions_unknown'|'evidence_unavailable'|'';missingConditions?:string[];id:number;title:string;publishedAt:string;href:string;isManual?:boolean;analysis?:ImpactAnalysis;analysisState?:'loading'|'missing'|'error';assessmentKind?:'quick'|'full';evidenceSources?:{ref:string;kind:string;title:string;url?:string;text?:string}[]};
export type BackdropEntry=BackdropItem&{impact:NewsImpactValue};
export type NewsBackdropValue={entries:BackdropEntry[];total:number;related:number;needsClarification:number;unconfirmed:number;unchecked:number;assessed:number;checked?:number;risks:number;opportunities:number;unknown:number;tone:ImpactTone;label:string;loading:boolean;preparing?:boolean;failed:number;error?:string;scope?:'loaded'|'personal'};
const BACKDROP_DAYS=7;
export const BACKDROP_HOURS=BACKDROP_DAYS*24;
export const BACKDROP_PERIOD='За '+BACKDROP_DAYS+' дней';
export const BACKDROP_WINDOW_MS=24*60*60*1000;
export function inBackdropWindow(publishedAt:string,now:Date,isManual=false,windowMs=BACKDROP_WINDOW_MS){
    const time=Date.parse(publishedAt);
    return !isManual&&Number.isFinite(time)&&time<=now.getTime()&&time>now.getTime()-windowMs;
}

export function getBackdropRelation(item:BackdropEntry):BackdropRelation {
    return item.relationStatus??(item.impact.tone==='unknown'?'unchecked':'confirmed');
}
function backdropCountCaption(count:number){
    if(!count)return '';
    const ending=count%100>=11&&count%100<=14?'событиям':count%10===1?'событию':'событиям';
    return `По ${count} ${ending}`;
}

/** Categorical summary of evidenced company analyses. Unknown news never becomes neutral. */
export function getNewsBackdrop(items:BackdropItem[],now:Date,loading=false):NewsBackdropValue {
    const entries=[...new Map(items.filter(item=>inBackdropWindow(item.publishedAt,now,item.isManual,BACKDROP_DAYS*BACKDROP_WINDOW_MS)).map(item=>[item.id,item])).values()]
        .sort((a,b)=>Date.parse(b.publishedAt)-Date.parse(a.publishedAt))
        .map(item=>({...item,impact:getNewsImpact(item.analysis,item.analysisState)}));
    const relatedEntries=entries.filter(item=>getBackdropRelation(item)==='confirmed');
    const risks=relatedEntries.filter(item=>item.impact.risks.length>0).length;
    const opportunities=relatedEntries.filter(item=>item.impact.opportunities.length>0).length;
    const unknown=entries.filter(item=>item.impact.tone==='unknown').length;
    const needsClarification=relatedEntries.filter(item=>item.impact.tone==='unknown').length;
    const assessed=relatedEntries.length-needsClarification;
    const tone:ImpactTone=!assessed?'unknown':risks&&opportunities?'mixed':risks?'risk':'opportunity';
    const preparing=entries.some(item=>item.analysisState==='loading'),failed=entries.filter(item=>item.analysisState==='error').length;
    const label=assessed?(tone==='mixed'?'Смешанный фон':tone==='risk'?'Есть риски':'Есть возможности'):relatedEntries.length?'Влияние уточняется':preparing?'Проверяем новости':loading?'Загружаем фон':failed?'Оценки не готовы':entries.some(item=>getBackdropRelation(item)==='unchecked')?'Связь ещё не проверена':'Пока нет значимых событий';
    return {entries,total:entries.length,related:relatedEntries.length,needsClarification,unconfirmed:entries.filter(item=>getBackdropRelation(item)==='unconfirmed').length,unchecked:entries.filter(item=>getBackdropRelation(item)==='unchecked').length,assessed,risks,opportunities,unknown,tone,label,loading,preparing,failed};
}
const filters:[BackdropFilter,string][]=[['all','Все'],['risk','Риски'],['opportunity','Возможности'],['unknown','Уточнить влияние']];
function backdropNote(value:NewsBackdropValue){
    if(value.error)return value.error;
    if(value.failed)return 'Часть оценок не подготовлена. Обновите фон, чтобы повторить.';
    if(value.preparing)return 'Проверяем связь событий. Готовые результаты уже можно открыть.';
    if(value.loading)return 'Обновляем новостной фон. Готовые результаты уже можно открыть.';
    if(!value.related){
        if(value.unchecked)return value.unconfirmed?'Связь с компанией не подтверждена для проверенных событий. Часть новостей ещё не проверена.':'Связь новостей с компанией ещё не проверена. Это не означает отсутствия рисков.';
        return value.unconfirmed?'Связь событий с компанией не подтверждена. Это не означает отсутствия рисков.':'В подборке нет публикаций за последние 7 дней.';
    }
    return value.needsClarification?'Связь с компанией подтверждена. Для части событий нужно уточнить условия или основания влияния.':'По событиям с подтверждённой связью с компанией.';
}

function Chevron(){return <svg viewBox='0 0 20 20' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.5'><path d='m7 4 6 6-6 6'/></svg>}

export function NewsBackdrop({value,activeFilter,onSelect,compact=false,href}:{value:NewsBackdropValue;activeFilter:BackdropFilter|null;onSelect:(filter:BackdropFilter)=>void;compact?:boolean;href?:string}) {
    const rows:[BackdropFilter,string,number][]=[['risk','С рисками',value.risks],['opportunity','С возможностями',value.opportunities],...(value.needsClarification?[['unknown','Уточнить влияние',value.needsClarification] as [BackdropFilter,string,number]]:[])];
    const focus = compact && !value.error && value.entries.find(item =>
        getBackdropRelation(item) === 'confirmed' && item.impact.tone !== 'unknown' && item.title.trim(),
    );
    return <section className={`news-backdrop ${compact?'news-backdrop--compact':''}`} aria-label='Новостной фон' data-tone={value.tone} data-focus={focus ? 'true' : undefined} aria-busy={value.loading||value.preparing}>
        {href
            ? <a className='news-backdrop-heading' href={href}><h2>Новостной фон</h2><Chevron/></a>
            : <button className='news-backdrop-heading' type='button' aria-expanded={activeFilter!==null}
                aria-controls='news-backdrop-details' onClick={event=>{
                    event.currentTarget.focus({preventScroll:true});
                    onSelect('all');
                }}><h2>Новостной фон</h2><Chevron/></button>}
        <p className='news-backdrop-period'>{BACKDROP_PERIOD}</p>
        <div className='news-backdrop-gauge'>
            <div className='news-backdrop-scale' aria-hidden='true'>
                <span data-point='opportunity'/>
                <span data-point='mixed'/>
                <span data-point='risk'/>
            </div>
            <div className='news-backdrop-reading' role='status'>
                {!value.error && value.label === 'Пока нет значимых событий'
                    ? <span className='news-backdrop-empty-status'>{value.label}</span>
                    : <strong>{compact&&value.error?'Не удалось обновить':value.label}</strong>}
                {value.related > 0 && <span className={focus ? 'visually-hidden' : undefined}>{backdropCountCaption(value.related)}</span>}
            </div>
        </div>
        {focus && <div className='news-backdrop-focus'>
            <a href={focus.href}><span>{focus.title}</span><Chevron/></a>
        </div>}
        {!compact&&<><div className='news-backdrop-rows'>{rows.map(([filter,label,count])=><button key={filter} type='button' data-category={filter} aria-expanded={activeFilter===filter} aria-controls='news-backdrop-details' onClick={()=>onSelect(filter)}><span><i aria-hidden='true'/>{label}</span><b>{count}</b><Chevron/></button>)}</div>
        <p className='news-backdrop-note' role={value.error||value.failed?'alert':undefined}>{backdropNote(value)}</p></>}
    </section>;
}

export function NewsBackdropDetails({value,filter,onFilter,onClose,onRetry,returnTo}:{value:NewsBackdropValue;filter:BackdropFilter;onFilter:(filter:BackdropFilter)=>void;onClose?:()=>void;onRetry?:()=>void;returnTo?:string}) {
    const entries=value.entries.filter(item=>getBackdropRelation(item)==='confirmed'&&(filter==='all'||filter==='unknown'&&item.impact.tone==='unknown'||filter==='risk'&&item.impact.risks.length||filter==='opportunity'&&item.impact.opportunities.length));
    return <section className='news-backdrop-details' id='news-backdrop-details' aria-labelledby={onClose?'news-backdrop-details-title':undefined} aria-label={onClose?undefined:'События новостного фона'}>
        {onClose && <header><div><h2 id='news-backdrop-details-title' tabIndex={-1}>Что формирует фон</h2><p>{BACKDROP_PERIOD}{value.related > 0 && ` · ${backdropCountCaption(value.related)}`}</p></div><button type='button' onClick={onClose} aria-label='Закрыть состав новостного фона'><svg viewBox='0 0 20 20' aria-hidden='true' fill='none' stroke='currentColor' strokeWidth='1.6'><path d='m5 5 10 10M15 5 5 15'/></svg></button></header>}
        {(onClose || entries.length > 0) && <p className='news-backdrop-note'>{backdropNote(value)}</p>}
        <div className='news-backdrop-filters' role='group' aria-label='Влияние событий'>{filters.filter(([id])=>id!=='unknown'||value.needsClarification>0||filter==='unknown').map(([id,label])=><button key={id} type='button' aria-pressed={filter===id} onClick={()=>onFilter(id)}>{label}</button>)}</div>
        {value.error&&<p className='news-backdrop-retry' role='alert'>{value.error}{onRetry&&<Button type='button' view='secondary' size={40} onClick={onRetry} disabled={value.loading||value.preparing}>Обновить</Button>}</p>}
        {!value.error&&value.failed>0&&<p className='news-backdrop-retry'>Не удалось прочитать разборов: {value.failed}.{onRetry&&<Button type='button' view='secondary' size={40} onClick={onRetry} disabled={value.loading||value.preparing}>Обновить</Button>}</p>}
        {entries.length?<ul className='news-backdrop-events'>{entries.map(item=><li key={item.id}>
            {item.assessmentKind==='quick'&&<small>Предварительная оценка</small>}
            <div className='news-backdrop-event'><span data-impact={item.impact.tone}>{item.impact.tone==='unknown'?'Уточнить влияние':item.impact.label}</span><time dateTime={item.publishedAt}>{new Intl.DateTimeFormat('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}).format(new Date(item.publishedAt))}</time><a href={returnTo?assistantHref(item.id,returnTo):item.href}>{item.title}<Chevron/></a></div>
            {item.impact.tone==='unknown'?<div className='news-backdrop-reason'>{item.impact.explanation}{!!item.missingConditions?.length&&<><br/><b>Что уточнить</b><ul>{item.missingConditions.map((condition,index)=><li key={index}>{condition}</li>)}</ul></>}</div>:<div className='news-backdrop-reasons'>{!!item.impact.risks.length&&<div data-kind='risk'><b>Риски</b><ul>{item.impact.risks.map((text,index)=><li key={index}>{text}</li>)}</ul></div>}{!!item.impact.opportunities.length&&<div data-kind='opportunity'><b>Возможности</b><ul>{item.impact.opportunities.map((text,index)=><li key={index}>{text}</li>)}</ul></div>}</div>}
            {!!item.evidenceSources?.length&&<details><summary>Источники и основание</summary><ul>{item.evidenceSources.map(source=><li key={source.ref}>{source.url&&/^https?:\/\//.test(source.url)?<a href={source.url} target='_blank' rel='noopener noreferrer'>{source.title}</a>:<a href='#/profile'>{source.title}</a>}{source.kind==='feature'&&source.text&&<p>{source.text}</p>}</li>)}</ul></details>}
        </li>)}</ul>:<p className='news-backdrop-empty'>{value.error?'Список не обновлён. Повторите загрузку.':value.preparing?'Проверяем связь новостей с компанией. Готовые результаты появятся здесь.':value.loading?'Обновляем новостной фон.':value.failed?'Часть оценок не подготовлена. Повторите загрузку.':!value.related?backdropNote(value):filter==='unknown'?'Влияние связанных событий определено.':filter==='all'?'Пока нет значимых событий.':'Среди связанных событий таких последствий не выделено.'}</p>}
        <details className='news-backdrop-method'><summary>Как устроена оценка</summary><p>{value.scope==='personal'?'Учитываем все уникальные события персональной подборки компании и выбранной роли за последние 7 дней по дате публикации.':'Учитываем уникальные события из загруженной подборки за последние 7 дней по дате публикации. Это срез подборки, а не всех новостей.'}</p><p>В состав фона входят только события с подтверждённой связью с компанией. Цвет описывает только события с определённым влиянием: зелёный — только возможности, красный — только риски, жёлтый — оба вида последствий. Число связанных событий показано рядом со статусом. Неизвестные последствия не считаются нейтральными и не задают цвет. Условия и недостающие основания доступны в «Уточнить влияние». Если влияние не определено ни для одного события, индикатор серый. Событие с обоими видами последствий входит в обе строки счётчиков.</p><p>Используем предварительные оценки и готовые разборы компании с доступными ссылками на основания. Подробный многошаговый разбор готовится при открытии события. События без подтверждённой связи с компанией в состав фона не входят и остаются в общей подборке. Старые оценки без признака связи учитываем только при определённых последствиях; неизвестное влияние не означает отсутствия связи. Это направление возможного влияния, а не его размер, вероятность или юридический риск. Сила последствий не усредняется.</p></details>
    </section>;
}
