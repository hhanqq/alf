import {useEffect,useMemo,useState} from 'react';
import type {User} from '../api';
import {getHomeBriefing,type BriefingItem} from './HomeGreeting';

type Visit={scope:string;day:string;startedAt:number;previousAt?:number};
const dayKey=(date:Date)=>`${date.getFullYear()}-${date.getMonth()+1}-${date.getDate()}`;
function readVisit(scope:string,now:Date):Visit {
    const day=dayKey(now),startedAt=now.getTime();
    try{
        const current:Visit=JSON.parse(sessionStorage.getItem(scope+':session')??'null');
        if(current?.scope===scope&&current.day===day&&Number.isFinite(current.startedAt)&&current.startedAt<=startedAt&&(!current.previousAt||Number.isFinite(current.previousAt)&&current.previousAt<=current.startedAt))return current;
    }catch{/* Storage may be unavailable; today/overnight states still work. */}
    let previousAt:number|undefined;
    try{const value=Number(localStorage.getItem(scope+':last-visit'));if(Number.isFinite(value)&&value>0&&value<startedAt)previousAt=value;}catch{/* No cross-visit comparison on this device. */}
    return {scope,day,startedAt,previousAt};
}

/** One baseline per tab/day; only timestamps, scoped by user, company, role and mode. */
export function useHomeBriefing(me:Pick<User,'id'|'company_id'|'role'|'mode'>,items:BriefingItem[]) {
    const [now,setNow]=useState(()=>new Date());
    const scope=`alfa-ui5:home-briefing:v2:${me.id}:${me.company_id}:${me.role}:${me.mode ?? ''}`,day=dayKey(now);
    const visit=useMemo(()=>readVisit(scope,now),[scope,day]);
    useEffect(()=>{
        const tick=()=>setNow(new Date());const timer=window.setInterval(tick,60_000);
        const visible=()=>{if(document.visibilityState==='visible')tick();};
        window.addEventListener('focus',tick);document.addEventListener('visibilitychange',visible);
        return()=>{window.clearInterval(timer);window.removeEventListener('focus',tick);document.removeEventListener('visibilitychange',visible);};
    },[]);
    useEffect(()=>{
        setNow(new Date());
        try{sessionStorage.setItem(scope+':session',JSON.stringify(visit));}catch{/* Optional local memory. */}
        try{const key=scope+':last-visit';if (!(Number(localStorage.getItem(key))>=visit.startedAt)) localStorage.setItem(key,String(visit.startedAt));}catch{/* Optional local memory. */}
    },[scope,visit]);
    const firstVisitToday=visit.previousAt===undefined||dayKey(new Date(visit.previousAt))!==day;
    const briefing = useMemo(() => getHomeBriefing({items, now, previousVisitAt:visit.previousAt, firstVisitToday}),
        [items, now, visit.previousAt, firstVisitToday]);
    return {now, briefing, previousVisitAt:visit.previousAt};
}
