import type {CollectionView} from './api';

export const COLLECTION_INITIAL_QUESTION='Сделайте общий вывод по выбранным событиям: что изменилось для компании, как связаны события, какие есть риски и возможности и что стоит проверить в первую очередь.';
export {newClientId as newRequestId} from './components/client-id';
export const collectionHref=(id?:number)=>id?`#/assistant?collection=${id}`:'#/assistant?select=collection';
export function collectionPeriod(view:Pick<CollectionView,'items'>){
    const dates=view.items.map(item=>Date.parse(item.published_at)).filter(Number.isFinite).sort((a,b)=>a-b);
    if(!dates.length)return 'Дата публикаций не указана';
    const fmt=(time:number)=>new Date(time).toLocaleDateString('ru-RU',{day:'numeric',month:'short',year:'numeric'});
    return dates[0]===dates.at(-1)?fmt(dates[0]):`${fmt(dates[0])} — ${fmt(dates.at(-1)!)}`;
}
export const sameStorySet=(a:number[],b:number[])=>a.length===b.length&&a.every(id=>b.includes(id));

export function collectionCount(count:number){const tail=count%10,pair=count%100;return `${count} ${tail===1&&pair!==11?'событие':tail>=2&&tail<=4&&(pair<12||pair>14)?'события':'событий'}`;}
