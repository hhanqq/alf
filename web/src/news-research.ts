import type {NewsResearchChoice,NewsResearchResult} from './api';

export const researchPending = (result:NewsResearchResult):boolean => result.status==='searching'||result.status==='checking';
export const researchScopeLabel = (result:NewsResearchResult|null):string => !result ? 'Поиск публикаций'
    : result.search_scope==='web' ? 'Веб-поиск и подключённые публикации' : 'Подключённые публикации';

const ERROR_MESSAGES:Record<string,string>={
    ml_unavailable:'Сервис поиска не ответил. Повторите поиск.',
    search_unavailable:'Веб-поиск сейчас недоступен. Повторите позже или укажите ссылку на публикацию.',
    search_limit:'Исчерпан лимит веб-поиска. Повторите позже.',
    timeout:'Поиск не завершился. Повторите поиск.',
    interrupted:'Поиск прерван перезапуском сервиса. Повторите поиск.',
    internal:'Не удалось сохранить результат поиска. Повторите поиск.',
};
export const researchErrorMessage = (result:NewsResearchResult):string => result.error_message
    || (result.error_reason ? ERROR_MESSAGES[result.error_reason] : '')
    || (result.status==='error' ? 'Не удалось завершить поиск. Повторите попытку.' : '');

export function researchHeading(result:NewsResearchResult):{title:string;detail:string} {
    if(result.status==='searching')return {title:'Ищем публикации',detail:'Результат появится после ответа сервиса поиска.'};
    if(result.status==='checking')return {title:'Проверяем найденные публикации',detail:'Сопоставляем материалы с описанным событием.'};
    if(result.status==='error')return {title:'Поиск не завершён',detail:researchErrorMessage(result)};
    const count=result.matches.length+(result.web_candidates?.length??0);
    if(result.outcome==='not_confirmed'||(result.status==='not_confirmed'&&count>0))return {title:'Описанное событие не подтверждено',detail:'Найденные материалы не подтверждают описание. Уточните участников, место или дату либо укажите ссылку.'};
    if(result.status==='ambiguous'||result.ambiguous||result.outcome==='ambiguous')return {title:'Нужно уточнить публикацию',detail:'Найдено несколько возможных совпадений. Проверьте источники и выберите нужную публикацию.'};
    return count ? {title:'Найдены публикации',detail:'Выберите публикацию, чтобы продолжить разбор.'}
        : {title:'Публикацию не нашли',detail:'Уточните участников, место или примерную дату либо укажите ссылку.'};
}

/** Automatic choice requires the server's confirmed terminal outcome, never just a nonempty list. */
export function automaticResearchChoice(result:NewsResearchResult):NewsResearchChoice|null {
    if(result.status!=='ready'||result.ambiguous||result.outcome==='ambiguous'||result.outcome==='not_confirmed')return null;
    if(result.outcome==='confirmed'&&result.web_candidates?.[0]?.verdict==='match')return {candidate:0};
    if(result.matches.length&&(result.outcome==='confirmed'||(!result.outcome&&result.search_scope==='corpus')))
        return {story_id:result.matches[0].item.story_id};
    return null;
}

function throwIfAborted(signal:AbortSignal):void {
    if(signal.aborted)throw new DOMException('Aborted','AbortError');
}
function delay(ms:number,signal:AbortSignal):Promise<void> {
    throwIfAborted(signal);
    return new Promise((resolve,reject)=>{
        const abort=()=>{clearTimeout(timer);reject(new DOMException('Aborted','AbortError'));};
        const timer=setTimeout(()=>{signal.removeEventListener('abort',abort);resolve();},ms);
        signal.addEventListener('abort',abort,{once:true});
    });
}
/** Only real pending states are polled. A stale/unmounted request never updates UI or selects an item. */
export async function resolveNewsResearch(initial:NewsResearchResult,read:(id:number)=>Promise<NewsResearchResult>,
    {signal,onUpdate,wait=delay,maxPolls=180}:{signal:AbortSignal;onUpdate:(value:NewsResearchResult)=>void;wait?:(ms:number,signal:AbortSignal)=>Promise<void>;maxPolls?:number}):Promise<NewsResearchResult> {
    let result=initial,polls=0;
    throwIfAborted(signal);onUpdate(result);
    while(researchPending(result)){
        if(polls++>=maxPolls)throw new Error('Поиск ещё выполняется. Обновите статус, чтобы получить результат.');
        await wait(1500,signal);throwIfAborted(signal);
        result=await read(result.research_id);throwIfAborted(signal);onUpdate(result);
    }
    return result;
}
