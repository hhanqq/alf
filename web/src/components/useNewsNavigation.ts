import {useEffect,useMemo,useState} from 'react';
type NewsNavigation={scope:string;grouping:'topic'|'date';section:string;limit:number;filter:string;query:string;period:string;topic:string};
function read(scope:string,initialFilter:string,initialTopic:string):NewsNavigation {
    const fallback:NewsNavigation={scope,grouping:'topic',section:'all',limit:8,filter:initialFilter,topic:initialTopic,query:'',period:'all'};
    try{
        const value=JSON.parse(sessionStorage.getItem(scope)??'null');
        if(value?.scope===scope&&['topic','date'].includes(value.grouping)&&typeof value.section==='string'&&value.section.length<=160&&Number.isInteger(value.limit)&&value.limit>=8&&value.limit<=104)return {...fallback,grouping:value.grouping,section:value.section,limit:value.limit,filter:['all','new','ready'].includes(value.filter)?value.filter:initialFilter,query:typeof value.query==='string'&&value.query.length<=2000?value.query:'',period:['all','week','month'].includes(value.period)?value.period:'all',topic:typeof value.topic==='string'&&value.topic.length<=100?value.topic:initialTopic};
    }catch{/* Section memory is optional; no cross-company state. */}
    return fallback;
}
/** Remember the selected section when returning from an event in this tab. */
export function useNewsNavigation(scope:string,initialFilter='all',initialTopic='all') {
    const initial=useMemo(()=>read(scope,initialFilter,initialTopic),[scope,initialFilter,initialTopic]);
    const [stored,setStored]=useState(initial);
    const navigation=stored.scope===scope?stored:initial;
    useEffect(()=>{try{sessionStorage.setItem(scope,JSON.stringify(navigation));}catch{/* Navigation remains usable without storage. */}},[scope,navigation]);
    const change=(patch:Partial<Omit<NewsNavigation,'scope'>>)=>setStored({...navigation,...patch});
    return {navigation,change};
}
