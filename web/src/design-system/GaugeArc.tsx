import {useId} from 'react';

export type GaugeCategory = 'opportunity'|'mixed'|'risk'|'unknown';
const arc='M 20 160 A 140 140 0 0 1 300 160';

/** Shared geometry from the Alfa reference. A category has no numeric risk score. */
export function GaugeArc({progress=0,category}:{progress?:number;category?:GaugeCategory}) {
    const id=useId().replace(/:/g,'');
    const categorical=category!==undefined;
    const position=category==='opportunity'?1/6:category==='risk'?5/6:1/2;
    const angle=Math.PI-position*Math.PI;
    const colour=category==='opportunity'?'#5a9c70':category==='risk'?'#d7675b':'#c39a42';
    const shown=Math.max(0,Math.min(100,progress));
    return <svg viewBox='0 0 320 182' aria-hidden='true'>
        <defs><linearGradient id={id} x1='0' y1={categorical?'0':'1'} x2='1' y2='0'>
            {categorical?<><stop stopColor='#6cb57e'/><stop offset='.5' stopColor='#d8b15b'/><stop offset='1' stopColor='#df786c'/></>:<><stop stopColor='#cc864d'/><stop offset='1' stopColor='#da777d'/></>}
        </linearGradient></defs>
        <path d={arc} pathLength='100' fill='none' stroke='#efedf0' strokeWidth='5' strokeLinecap='round'/>
        {category!=='unknown'&&<path className='u5-gauge-track' d={arc} pathLength='100' fill='none' stroke={`url(#${id})`} strokeWidth='5' strokeLinecap='round' strokeDasharray={`${categorical?100:shown} 100`} opacity={categorical||shown>0?1:0}/>}
        {(categorical?[1/6,1/2,5/6]:[1/4,1/2,3/4]).map((step,index)=>{
            const a=Math.PI-step*Math.PI;
            return <circle className='u5-gauge-point' key={step} cx={160+140*Math.cos(a)} cy={160-140*Math.sin(a)} r='5' fill={categorical?category==='unknown'?'#d6d3da':['#6cb57e','#d8b15b','#df786c'][index]:step*100<=shown?'#c98f70':'#e2dfdb'} stroke='white' strokeWidth='4'/>;
        })}
        {categorical&&category!=='unknown'&&<circle cx={160+140*Math.cos(angle)} cy={160-140*Math.sin(angle)} r='8' fill={colour} stroke='white' strokeWidth='4'/>}
    </svg>;
}
