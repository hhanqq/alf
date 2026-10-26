import {useEffect,useId,useRef,useState,type CSSProperties,type PointerEvent} from 'react';
import './home-market.css';
export type MarketPoint={date:string;value:number};
export type Indicator='key_rate'|'cny_rub'|'eur_rub'|'usd_rub';
export type Series={id:Indicator;points:MarketPoint[];failed?:boolean};
const LABELS: Record<Indicator, { title: string; unit: string }> = {
    key_rate: { title: 'Ключевая ставка', unit: '%' },
    cny_rub: { title: 'Юань', unit: '₽' },
    eur_rub: { title: 'Евро', unit: '₽' },
    usd_rub: { title: 'Доллар', unit: '₽' },
};
const OBJECTS:Record<Indicator,string>={key_rate:'market-rate-object',usd_rub:'market-dollar-object',eur_rub:'market-euro-object',cny_rub:'market-yuan-object'};
const number = (value: number) => new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 }).format(value);
const numericDay = (date: string) => new Date(date).toLocaleDateString('ru-RU', { day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC' });
const fullDay = (date: string) => new Date(date).toLocaleDateString('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
const preciseValue=(value:number,unit:string)=>new Intl.NumberFormat('ru-RU',{minimumFractionDigits:unit==='₽'?2:0,maximumFractionDigits:6}).format(value);

/** The initial view is a compact market snapshot; only the selected series reveals its history. */
export function MarketIndicators({data}:{data:Series[]}) {
    const [selected,setSelected]=useState<Indicator|null>(null);
    const panelId=useId();
    const active=data.find(series=>series.id===selected&&series.points.length>0);
    return <div className='home-market-content'>
        <div className='home-market-series' style={{'--market-columns':Math.min(4,Math.max(1,data.length))} as CSSProperties}>
            {data.map(series=><IndicatorCard key={series.id} series={series} expanded={active?.id===series.id} panelId={panelId} onClick={()=>setSelected(current=>current===series.id?null:series.id)}/>)}
        </div>
        {!data.length&&<p className='home-market-no-chart' role='status'>Показатели пока недоступны.</p>}
        <div id={panelId} hidden={!active} className='home-market-detail' data-indicator={active?.id} role='region' aria-label={active?`Динамика: ${LABELS[active.id].title}`:'Динамика показателя'}>
            {active&&<>
                <div className='home-market-detail-heading'><h3>{LABELS[active.id].title}</h3><span>{fullDay(active.points[0].date)} — {fullDay(active.points.at(-1)!.date)}</span></div>
                {active.points.length>1?<MarketChart key={active.id} points={active.points} title={LABELS[active.id].title} unit={LABELS[active.id].unit}/>:<p className='home-market-no-chart'>{fullDay(active.points[0].date)} — <strong>{preciseValue(active.points[0].value,LABELS[active.id].unit)} {LABELS[active.id].unit}</strong>. Доступно одно значение.</p>}
            </>}
        </div>
    </div>;
}

/** Dates belong beside the source; retain different dates and partial availability. */
export function MarketDataNote({data}:{data:Series[]}) {
    const currencies=data.filter(series=>series.id!=='key_rate'&&series.points.length);
    const dates=[...new Set(currencies.map(series=>series.points.at(-1)!.date.slice(0,10)))];
    const rate=data.find(series=>series.id==='key_rate')?.points.at(-1);
    return <div className='home-market-footer'>
        <p><a href='https://www.cbr.ru/' target='_blank' rel='noopener noreferrer'>Официальные курсы ЦБ</a>{dates.length===1&&<> · на <time dateTime={dates[0]}>{numericDay(dates[0])}</time></>}{dates.length>1&&currencies.map(series=><span key={series.id}> · {LABELS[series.id].title.toLowerCase()} на <time dateTime={series.points.at(-1)!.date}>{numericDay(series.points.at(-1)!.date)}</time></span>)}</p>
        {rate&&<p><span className='home-market-note-separator' aria-hidden='true'>/ </span>Ключевая ставка · на <time dateTime={rate.date}>{numericDay(rate.date)}</time></p>}
    </div>;
}
function IndicatorCard({series,expanded,panelId,onClick}:{series:Series;expanded:boolean;panelId:string;onClick:()=>void}) {
    const {title,unit}=LABELS[series.id];
    const first=series.points[0],last=series.points.at(-1);
    const change=first&&last&&series.points.length>1?series.id==='key_rate'?last.value-first.value:first.value!==0?(last.value/first.value-1)*100:null:null;
    const delta=change===null?'Нет сравнения':Math.abs(change)<.005?'Без изменений':`${change>0?'+':'−'}${number(Math.abs(change))} ${series.id==='key_rate'?'п. п.':'%'}`;
    const object=<img className='home-market-object' src={`/assets/ui5/${OBJECTS[series.id]}.webp`} alt='' aria-hidden='true' width={144} height={144} loading='lazy' decoding='async'/>;
    return <button type='button' className={`home-market-indicator home-market-indicator--${series.id}`} aria-expanded={expanded} aria-controls={panelId} disabled={!last} onClick={onClick}>
        <span className='home-market-indicator-heading'><span className='home-market-indicator-title'>{title}</span><svg viewBox='0 0 16 16' aria-hidden='true'><path d='m4 6 4 4 4-4' fill='none' stroke='currentColor' strokeWidth='1.5' strokeLinecap='round' strokeLinejoin='round'/></svg></span>
        {last?<>
            <strong className='home-market-value'>{number(last.value)} <span>{unit}</span></strong>
            {object}
            <span className='home-market-movement' title={series.points.length>1?`Изменение с ${fullDay(first.date)} по ${fullDay(last.date)}`:'Доступно одно значение'}><span className='home-market-delta'>{delta}</span><span className='home-market-chart-help'>{series.points.length>1?`Изменение с ${fullDay(first.date)} по ${fullDay(last.date)}`:'Доступно одно значение'}. Значение на {numericDay(last.date)}.</span></span>
        </>:<><span className='home-market-unavailable'><strong>Нет данных</strong><span>{series.failed?'Не удалось загрузить':'Нет значений за 90 дней'}</span></span>{object}</>}
    </button>;
}
function MarketChart({points,title,unit}:{points:MarketPoint[];title:string;unit:string}) {
    const plot=useRef<HTMLDivElement>(null),lastIndex=useRef(points.length-1),helpId=useId(),tooltipId=useId();
    const [selection,setSelection]=useState<{index:number;x:number;y:number;width:number;height:number;mode:'pointer'|'keyboard'|'touch'}|null>(null);
    useEffect(()=>{
        const element=plot.current;if(!element)return;
        const initial=element.getBoundingClientRect();let width=initial.width,height=initial.height;
        const observer=new ResizeObserver(([entry])=>{
            if(Math.abs(entry.contentRect.width-width)>.5||Math.abs(entry.contentRect.height-height)>.5){width=entry.contentRect.width;height=entry.contentRect.height;setSelection(null);}
        });
        observer.observe(element);return()=>observer.disconnect();
    },[]);
    const touching=selection?.mode==='touch';
    useEffect(()=>{if(!touching)return;const dismiss=(event:globalThis.PointerEvent)=>{if(!plot.current?.contains(event.target as Node))setSelection(null);};document.addEventListener('pointerdown',dismiss);return()=>document.removeEventListener('pointerdown',dismiss);},[touching]);
    const showing=selection!==null;
    useEffect(()=>{if(!showing)return;const dismiss=(event:KeyboardEvent)=>{if(event.key==='Escape')setSelection(null);};document.addEventListener('keydown',dismiss);return()=>document.removeEventListener('keydown',dismiss);},[showing]);
    const first=points[0],last=points[points.length-1];
    const min=Math.min(...points.map(point=>point.value)),max=Math.max(...points.map(point=>point.value));
    const start=Date.parse(first.date),duration=Date.parse(last.date)-start||1;
    const coordinates=points.map(point=>[8+((Date.parse(point.date)-start)/duration)*584,max===min?54:94-((point.value-min)/(max-min))*80]);
    const d=coordinates.map(([x,y],index)=>`${index?'L':'M'}${x.toFixed(2)},${y.toFixed(2)}`).join(' ');
    const label=`${title}: ${fullDay(first.date)} — ${fullDay(last.date)}, от ${number(first.value)} до ${number(last.value)} ${unit}. Минимум ${number(min)}, максимум ${number(max)} ${unit}.`;
    const selectedIndex=Math.min(selection?.index??lastIndex.current,points.length-1),point=points[selectedIndex],position=coordinates[selectedIndex];
    const selectAtPointer=(event:PointerEvent<HTMLDivElement>)=>{
        const box=event.currentTarget.getBoundingClientRect(),x=Math.min(box.width,Math.max(0,event.clientX-box.left)),y=Math.min(box.height,Math.max(0,event.clientY-box.top));
        const target=x/box.width*600;
        const index=coordinates.reduce((best,coordinate,i)=>Math.abs(coordinate[0]-target)<Math.abs(coordinates[best][0]-target)?i:best,0);
        lastIndex.current=index;
        setSelection({index,x,y,width:box.width,height:box.height,mode:event.pointerType==='touch'?'touch':'pointer'});
    };
    const selectWithKeyboard=(index:number)=>{
        const box=plot.current?.getBoundingClientRect();if(!box)return;
        const [x,y]=coordinates[index];lastIndex.current=index;setSelection({index,x:x/600*box.width,y:y/104*box.height,width:box.width,height:box.height,mode:'keyboard'});
    };
    const tooltipWidth=Math.min(174,(selection?.width??186)-12),tooltipHeight=66;
    const tooltipLeft=selection?Math.max(6,Math.min(selection.width-tooltipWidth-6,selection.x+16+tooltipWidth<=selection.width?selection.x+16:selection.x-tooltipWidth-16)):0;
    const tooltipTop=selection?Math.max(6,Math.min(selection.height-tooltipHeight-6,selection.y-tooltipHeight-12>=6?selection.y-tooltipHeight-12:selection.y+12)):0;
    return <figure className='home-market-chart'>
        <span className='home-market-chart-help' id={helpId}>{label} Для выбора даты используйте стрелки влево и вправо, Home и End. Escape скрывает подсказку.</span>
        <div ref={plot} className='home-market-plot' tabIndex={0} role='slider' aria-label={`${title}: дата на графике`} aria-orientation='horizontal' aria-valuemin={0} aria-valuemax={points.length-1} aria-valuenow={selectedIndex} aria-valuetext={`${fullDay(point.date)}, ${preciseValue(point.value,unit)} ${unit}`} aria-describedby={helpId}
            onPointerMove={selectAtPointer} onPointerDown={selectAtPointer} onPointerLeave={()=>setSelection(current=>current?.mode==='pointer'?null:current)} onPointerCancel={()=>setSelection(null)}
            onFocus={event=>{if(event.currentTarget.matches(':focus-visible'))selectWithKeyboard(selectedIndex);}} onBlur={()=>setSelection(null)}
            onKeyDown={event=>{
                if(event.key==='Escape'){event.preventDefault();setSelection(null);return;}
                const index=event.key==='ArrowLeft'?Math.max(0,selectedIndex-1):event.key==='ArrowRight'?Math.min(points.length-1,selectedIndex+1):event.key==='Home'?0:event.key==='End'?points.length-1:null;
                if(index!==null){event.preventDefault();selectWithKeyboard(index);}
            }}>
            <svg viewBox='0 0 600 104' preserveAspectRatio='none' aria-hidden='true'><path className='home-market-chart-axis' d='M8 94H592'/><path d={d} className='home-market-chart-line'/>{selection&&<path className='home-market-crosshair' d={`M${position[0]} 4V96`}/>}</svg>
            {selection&&<><span className='home-market-point' style={{left:`${position[0]/6}%`,top:`${position[1]/104*100}%`}} aria-hidden='true'/><div className='home-market-tooltip' id={tooltipId} role='tooltip' style={{left:tooltipLeft,top:tooltipTop}}><time dateTime={point.date}>{fullDay(point.date)}</time><strong>{preciseValue(point.value,unit)} <span>{unit}</span></strong></div></>}
        </div>
        <figcaption><time dateTime={first.date}>{numericDay(first.date)}</time><time dateTime={last.date}>{numericDay(last.date)}</time></figcaption>
    </figure>;
}
