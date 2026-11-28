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
const number = (value: number) => new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 }).format(value);
const numericDay = (date: string) => new Date(date).toLocaleDateString('ru-RU', { day: '2-digit', month: '2-digit', year: 'numeric', timeZone: 'UTC' });
const fullDay = (date: string) => new Date(date).toLocaleDateString('ru-RU', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
const shortDay = (date: string) => new Date(date).toLocaleDateString('ru-RU', { day: 'numeric', month: 'long', timeZone: 'UTC' });
const preciseValue=(value:number,unit:string)=>new Intl.NumberFormat('ru-RU',{minimumFractionDigits:unit==='₽'?2:0,maximumFractionDigits:6}).format(value);

export function MarketIndicators({data}:{data:Series[]}) {
    return <div className='home-market-content'>
        <div className='home-market-series' style={{'--market-columns':Math.min(4,Math.max(1,data.length))} as CSSProperties}>
            {data.map(series=><IndicatorCard key={series.id} series={series}/>)}
        </div>
        {!data.length&&<p className='home-market-no-chart' role='status'>Показатели пока недоступны.</p>}
    </div>;
}

/** Dates belong beside the source; retain different dates and partial availability. */
export function MarketDataNote({data}:{data:Series[]}) {
    const currencies=data.filter(series=>series.id!=='key_rate'&&series.points.length);
    const dates=[...new Set(currencies.map(series=>series.points.at(-1)!.date.slice(0,10)))];
    const rate=data.find(series=>series.id==='key_rate')?.points.at(-1);
    const bounds=data.flatMap(({points})=>points.length>1?[points[0].date.slice(0,10),points.at(-1)!.date.slice(0,10)]:[]).sort();
    const first=bounds[0],last=bounds.at(-1);
    return <div className='home-market-footer'>
        <p><a href='https://www.cbr.ru/' target='_blank' rel='noopener noreferrer'>Официальные курсы ЦБ</a>{dates.length===1&&<> · на <time dateTime={dates[0]}>{numericDay(dates[0])}</time></>}{dates.length>1&&currencies.map(series=><span key={series.id}> · {LABELS[series.id].title.toLowerCase()} на <time dateTime={series.points.at(-1)!.date}>{numericDay(series.points.at(-1)!.date)}</time></span>)}</p>
        {rate&&<p><span className='home-market-note-separator' aria-hidden='true'>/ </span>Ключевая ставка · на <time dateTime={rate.date}>{numericDay(rate.date)}</time></p>}
        {first&&last&&<p className='home-market-period'>Период графиков · {first!==last&&<><time dateTime={first}>{first.slice(0,4)===last.slice(0,4)?shortDay(first):fullDay(first)}</time> — </>}<time dateTime={last}>{fullDay(last)}</time></p>}
    </div>;
}
function IndicatorCard({series}:{series:Series}) {
    const {title,unit}=LABELS[series.id];
    const last=series.points.at(-1);
    return <article className={`home-market-indicator home-market-indicator--${series.id}`}>
        <h3 className='home-market-indicator-title'>{title}</h3>
        {last?<>
            <strong className='home-market-value'>{number(last.value)} <span>{unit}</span></strong>
            {series.points.length>1?<MarketChart points={series.points} title={title} unit={unit}/>
                :<p className='home-market-no-chart'>Доступно одно значение.</p>}
        </>:<div className='home-market-unavailable'><strong>Нет данных</strong><span>{series.failed?'Не удалось загрузить':'Нет значений за 90 дней'}</span></div>}
    </article>;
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
    const tooltipWidth=Math.min(174,(selection?.width??186)-12),tooltipHeight=56;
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
    </figure>;
}
