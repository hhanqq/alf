import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsBackdrop,NewsBackdropDetails,getNewsBackdrop,type BackdropItem,type BackdropFilter} from '../components/NewsBackdrop';
import type {ImpactAnalysis} from '../components/NewsImpact';

const meta={title:'Проектные компоненты/Новостной фон',parameters:{layout:'padded',docs:{description:{component:'Индикатор направления влияния для компании за 24 часа. В составе только события с подтверждённой связью с компанией; цвет по определённым последствиям. Неизвестные условия доступны отдельно, непроверенные новости остаются в общей подборке. Счётчики раскрывают события и выводы. Все новости и оценки этих историй — синтетические примеры для проверки UI, не актуальные рекомендации.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const now=new Date('2026-10-25T16:00:00Z');
const analysis=(risks:string[],opportunities:string[],model='storybook-example'):ImpactAnalysis=>({insight:{model,risks:risks.map(text=>({text,sources:['sample']})),opportunities:opportunities.map(text=>({text,sources:['sample']}))},sources:{sample:{}}});
const item=(id:number,title:string,view?:ImpactAnalysis):BackdropItem=>({id,title,publishedAt:'2026-10-25T12:00:00Z',href:'#example-analysis',analysis:view});
const risks=item(1,'Демонстрационный сценарий: поставщики пересмотрели условия оплаты',analysis(['Предоплата может увеличить потребность в оборотных средствах.'],[]));
const opportunities=item(2,'Демонстрационный сценарий: появились альтернативные каналы закупки',analysis([],['Дополнительные поставщики могут расширить выбор условий закупки.']));
function Example({items,loading=false,initial=null,error,personal=false,compact=false,href}:{items:BackdropItem[];loading?:boolean;initial?:BackdropFilter|null;error?:string;personal?:boolean;compact?:boolean;href?:string}){
    const [filter,setFilter]=useState<BackdropFilter|null>(initial);
    const value={...getNewsBackdrop(items,now,loading),error,scope:personal?'personal' as const:'loaded' as const};
    if(error&&!value.related)value.label=items.length?'Фон не обновлён':'Фон недоступен';
    return <div style={{maxWidth:900,display:'grid',gap:20,gridTemplateColumns:'minmax(0,1fr)',background:'#f3f4f5',padding:20,borderRadius:20}}><div style={{maxWidth:320}}><NewsBackdrop value={value} activeFilter={filter} onSelect={setFilter} compact={compact} href={href}/></div>{filter&&<NewsBackdropDetails value={value} filter={filter} onFilter={setFilter} onClose={()=>setFilter(null)} onRetry={()=>{}}/>}</div>;
}
export const Opportunity:Story={name:'Есть возможности',render:()=> <Example items={[opportunities]}/>};
export const Risk:Story={name:'Есть риски',render:()=> <Example items={[risks]}/>};
export const Mixed:Story={name:'Смешанный фон · причины',render:()=> <Example items={[risks,opportunities]} initial='all'/>};
export const Partial:Story={name:'Неполная оценка',render:()=> <Example items={[risks,item(3,'Демонстрационный сценарий: новая публикация без разбора')]}/>};
export const Unassessed:Story={name:'Демо-разбор · без оценки',render:()=> <Example items={[item(4,'Демонстрационный сценарий: шаблонный разбор',analysis(['Шаблонный риск'],[],'rules-stub'))]}/>};
export const Loading:Story={name:'Загрузка готовых разборов',render:()=> <Example loading items={[{...item(5,'Демонстрационный сценарий: готовый разбор загружается'),analysisState:'loading'}]}/>};
export const Failed:Story={name:'Ошибка части разборов',render:()=> <Example initial='all' items={[opportunities,{...item(6,'Демонстрационный сценарий: разбор не загрузился'),analysisState:'error'}]}/>};
export const Empty:Story={name:'Нет публикаций за 24 часа',render:()=> <Example items={[]}/>};
export const EmptyCompact:Story={name:'Компактный фон · открыть пустой состав',render:()=> <Example compact items={[]}/>};
export const RiskCompact:Story={name:'Компактный фон · есть риски',render:()=> <Example compact items={[risks]}/>};

export const CompletePersonalWindow:Story={name:'Вся персональная подборка · 125 событий',render:()=> <Example personal initial='all' items={Array.from({length:125},(_,index)=>item(index+100,`Демонстрационное событие ${index+1}: изменение условий поставок для компании`,index%2?risks.analysis:opportunities.analysis))}/>};
export const NetworkUnavailable:Story={name:'Фон не загрузился · повтор',render:()=> <Example personal initial='all' items={[]} error='Не удалось загрузить новостной фон. Повторите загрузку.'/>};
export const RefreshFailed:Story={name:'Ошибка обновления · предыдущий срез',render:()=> <Example personal initial='all' items={[risks,opportunities]} error='Не удалось обновить фон. Показан предыдущий срез.'/>};

export const ScreenshotPartial:Story={name:'8 оценённых из 21 · разные причины unknown',render:()=> <Example personal items={[
    ...Array.from({length:7},(_,i)=>item(200+i,`Демо: смешанные последствия ${i+1}`,analysis(['Подтверждённый риск для компании.'],['Подтверждённая возможность для компании.']))),
    {...risks,id:207},...Array.from({length:4},(_,i)=>({...item(208+i,`Демо: влияние требует уточнения ${i+1}`,analysis([],[])),relationStatus:'confirmed' as const,uncertainty:'conditions_unknown' as const,missingConditions:['Использует ли компания этот вид оборудования?']})),
    ...Array.from({length:5},(_,i)=>({...item(212+i,`Демо: связь не подтверждена ${i+1}`),relationStatus:'unconfirmed' as const,uncertainty:'relation_unconfirmed' as const})),
    ...Array.from({length:4},(_,i)=>item(217+i,`Демо: связь ещё не проверена ${i+1}`)),
]}/>};
export const SparsePartial:Story={name:'Старый API · 1 подтверждённое из 21',render:()=> <Example personal items={[risks,...Array.from({length:20},(_,i)=>item(300+i,`Демо: данных недостаточно ${i+1}`))]}/>};

const conditions={...item(400,'Демонстрационный сценарий: условия льготы изменились',analysis([],[])),relationStatus:'confirmed' as const,uncertainty:'conditions_unknown' as const,missingConditions:['Есть ли у компании оборудование из перечня льготы?','Когда запланирована покупка?']};
export const RelatedUnknown:Story={name:'Связь подтверждена · уточнить влияние',render:()=> <Example personal initial='unknown' items={[conditions]}/>};
export const RelatedEvidenceUnavailable:Story={name:'Связь подтверждена · недостаточно оснований последствий',render:()=> <Example personal initial='unknown' items={[{...conditions,uncertainty:'evidence_unavailable',missingConditions:[]}]}/>};
export const UnconfirmedRelation:Story={name:'Завершено · связь не подтверждена',render:()=> <Example personal initial='all' items={[{...item(401,'Демо: новость об иной отрасли'),relationStatus:'unconfirmed',uncertainty:'relation_unconfirmed'}]}/>};
export const LegacyUnknown:Story={name:'Старый API · связь ещё не проверена',render:()=> <Example personal initial='all' items={[item(402,'Демо: старая неизвестная оценка')]}/>};
export const RefreshingReady:Story={name:'Обновление · готовый фон сохранён',render:()=> <Example personal loading initial='all' items={[risks,conditions]}/>};

export const EventsLink:Story={name:'Переход к событиям · активный фильтр',render:()=> <Example compact items={[]} href='#/news?backdrop=all'/>};
