import { useEffect, useRef } from 'react';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';

import './welcome.css';
import { greeting } from './greeting';

/** The video shows a translucent card and a rotating red/gold disc at 11–13s.
 * Our brief greeting appears only after a successful explicit sign-in. */
export function Welcome({name,onDone}:{name:string;onDone:()=>void}) {
    const done=useRef(onDone);done.current=onDone;
    useEffect(()=>{
        const reduced=window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        const timer=window.setTimeout(()=>done.current(),reduced?900:2800);
        const escape=(event:KeyboardEvent)=>{if(event.key==='Escape')done.current();};
        window.addEventListener('keydown',escape);
        return()=>{window.clearTimeout(timer);window.removeEventListener('keydown',escape);};
    },[]);
    return <div className='u5-welcome-screen'><header><div className='u5-welcome-brand'><span><AlfaBankLogoMIcon width={25} height={25}/></span>Альфа-Бизнес</div></header><div className='u5-welcome-glass' role='status'>
        <div className='u5-coin-scene' aria-hidden='true'><div className='u5-coin'>
            {Array.from({length:9},(_,index)=><span key={index} className='u5-coin-layer' style={{transform:`translateZ(${index-4}px)`}}/>)}
            <span className='u5-coin-face'><AlfaBankLogoMIcon width={64} height={64}/></span>
        </div></div><h1>{greeting()}{name?<>,<br/>{name}</>:null}</h1><p>Ваш бизнес — в центре внимания</p>
    </div></div>;
}
