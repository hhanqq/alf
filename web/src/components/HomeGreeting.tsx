import {greeting} from './greeting';
import {ButtonDesktop} from '@alfalab/core-components/button/desktop';
import './home-greeting.css';

export type BriefingItem={story_id:number;published_at:string;is_manual?:boolean};
export type BriefingRange={kind:'overnight'|'returning'|'today';startAt:number;endAt:number};
export type HomeBriefing={state:'empty'|'overnight'|'returning'|'today';text:string;count:number;range?:BriefingRange};
const events=(count:number)=>{const last=count%10,lastTwo=count%100;return last===1&&lastTwo!==11?'событие':last>=2&&last<=4&&(lastTwo<12||lastTwo>14)?'события':'событий';};
const newEvents=(count:number)=>`${events(count)==='событие'?'новое':'новых'} ${events(count)}`;
export function inBriefingRange(item:BriefingItem,range:BriefingRange){const time=Date.parse(item.published_at);return !item.is_manual&&Number.isFinite(time)&&time>range.startAt&&time<=range.endAt;}
export function briefingHref(value:HomeBriefing){
    if(!value.count||!value.range)return '#/news';
    const {kind,startAt,endAt}=value.range;
    return `#/news?${new URLSearchParams({briefing:kind,from:String(startAt),to:String(endAt)})}`;
}
export function parseBriefingRange(query:string):BriefingRange|undefined {
    const params=new URLSearchParams(query),kind=params.get('briefing'),startAt=Number(params.get('from')),endAt=Number(params.get('to'));
    if(!['overnight','returning','today'].includes(kind??'')||!params.has('from')||!params.has('to')||!Number.isSafeInteger(startAt)||!Number.isSafeInteger(endAt)||startAt<0||endAt<=startAt||endAt>8.64e15)return undefined;
    return {kind:kind as BriefingRange['kind'],startAt,endAt};
}
export function personalGreetingName(displayName:string,roleTitle:string):string|undefined {
    const name=displayName.trim().replace(/\s+/g,' ');
    if(!name||name.toLocaleLowerCase('ru')===roleTitle.trim().toLocaleLowerCase('ru')||/^(собственник|владелец|генеральный директор|финансовый директор|финдиректор|главный бухгалтер|казначей|руководитель(?: .+)?|коммерческий директор|hr-директор|представитель компании|owner|ceo|cfo|treasurer)$/i.test(name))return undefined;
    return name;
}
/** Counts only available publications; never claims that nothing happened in the world. */
export function getHomeBriefing({items,now,previousVisitAt,firstVisitToday}:{items:BriefingItem[];now:Date;previousVisitAt?:number;firstVisitToday:boolean}):HomeBriefing {
    if(!items.length)return {state:'empty',text:'Подборка новостей пока пуста',count:0};
    const end=now.getTime();
    const publications=[...new Map(items.map(item=>[item.story_id,item])).values()];
    const countSince=(start:number)=>publications.filter(item=>inBriefingRange(item,{kind:'today',startAt:start,endAt:end})).length;
    if(firstVisitToday&&now.getHours()>=5&&now.getHours()<12){
        const night=new Date(now);night.setDate(night.getDate()-1);night.setHours(22,0,0,0);
        const startAt=Math.max(night.getTime(),previousVisitAt??0),count=countSince(startAt);
        return {state:'overnight',count,text:count?`За ночь — ${count} ${newEvents(count)} в подборке`:'За ночь новых событий в подборке нет',range:{kind:'overnight',startAt,endAt:end}};
    }
    if(previousVisitAt!==undefined&&previousVisitAt<end){
        const count=countSince(previousVisitAt);
        return {state:'returning',count,text:count?`С прошлого визита — ${count} ${newEvents(count)}`:'С прошлого визита — без новых событий',range:{kind:'returning',startAt:previousVisitAt,endAt:end}};
    }
    const today=new Date(now);today.setHours(0,0,0,0);const count=countSince(today.getTime()-1);
    return {state:'today',count,text:count?`Сегодня в подборке — ${count} ${events(count)}`:'Сегодня новых событий в подборке нет',range:{kind:'today',startAt:today.getTime()-1,endAt:end}};
}

export function HomeGreeting({name,briefing,now=new Date(),updating=false,onRefresh,showEmptyAction=true}:{showEmptyAction?:boolean;name?:string;briefing:HomeBriefing;now?:Date;updating?:boolean;onRefresh?:()=>void}) {
    return <header className='home-greeting'>
        <h2>{greeting(now)}{name?`, ${name}`:''}</h2>
        <div className='home-greeting-briefing'><h1 tabIndex={-1} aria-live='polite' aria-atomic='true'>{updating?'Обновляем подборку событий…':briefing.text}</h1>
            {briefing.state==='empty'&&!showEmptyAction?null:briefing.state==='empty'&&onRefresh?<ButtonDesktop className='home-greeting-action' view='outlined' shape='rounded' size={40} loading={updating} onClick={onRefresh}>Обновить</ButtonDesktop>:<ButtonDesktop className='home-greeting-action' view='outlined' shape='rounded' size={40} href={briefingHref(briefing)} disabled={updating} aria-label={briefing.count?'Посмотреть новые события':'Открыть всю подборку'}>{briefing.count?'Посмотреть':'Вся подборка'}</ButtonDesktop>}
        </div>
    </header>;
}
