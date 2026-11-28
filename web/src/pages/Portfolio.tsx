import {useEffect,useMemo,useState,type ReactNode} from 'react';
import {Button} from '@alfalab/core-components/button';
import {Input} from '@alfalab/core-components/input';
import {Spinner} from '@alfalab/core-components/spinner';
import {ChevronRightMIcon} from '@alfalab/icons-glyph/ChevronRightMIcon';
import {api,type PortfolioFeed} from '../api';
import {useSession} from '../App';
import {displaySourceName,SourceLogo} from '../components/SourceLogo';
import {fmtDateTime} from '../format';
import './portfolio.css';
import {mergeCompanyFeeds} from '../portfolio-feed';
import {SelectField} from '../components/SelectField';
import {useMobileLayout} from '../use-mobile-layout';

const roleTitles:Record<string,string>={owner:'Собственник',ceo:'Генеральный директор',cfo:'Финансовый директор',chief_accountant:'Главный бухгалтер',treasurer:'Казначей',commercial_director:'Коммерческий директор',procurement_head:'Руководитель закупок',logistics_head:'Руководитель логистики',foreign_trade_head:'Руководитель ВЭД',hr_director:'HR-директор',c_level:'Другой руководитель',other:'Другая роль'};
export function Portfolio({onOpenCompany,navigation}:{navigation?:ReactNode;onOpenCompany:(id:string,storyId?:number)=>void}) {
    const {me}=useSession();
    const mobile = useMobileLayout();
    const [value,setValue]=useState<PortfolioFeed|null>(null),[error,setError]=useState(''),[attempt,setAttempt]=useState(0),[busy,setBusy]=useState(true);
    const [query,setQuery]=useState(''),[filter,setFilter]=useState('all'),[count,setCount]=useState(24);
    useEffect(()=>{let active=true;setBusy(true);setError('');api.portfolioFeed().then(next=>{if(active)setValue(next);}).catch(reason=>{if(active)setError((reason as Error).message);}).finally(()=>{if(active)setBusy(false);});return()=>{active=false;};},[attempt,me.id,me.role]);
    const merged=useMemo(()=>value?mergeCompanyFeeds(value):[],[value]);
    const filtered=useMemo(()=>merged.filter(({story,companies})=>(filter==='all'||companies.some(company=>company.id===filter))&&`${story.title} ${story.summary??''} ${story.source}`.toLocaleLowerCase('ru').includes(query.trim().toLocaleLowerCase('ru'))),[merged,query,filter]);
    useEffect(()=>setCount(24),[query,filter]);
    return <div className='portfolio-page'>
        <header className='portfolio-heading'><div>{!mobile && <p>Добрый день</p>}<h1>Новости моих компаний</h1><span>{mobile ? 'События доступных компаний' : 'Общий поток событий с отдельным контекстом каждой компании'}</span></div><Button size={40} view='secondary' loading={busy} onClick={()=>setAttempt(previous=>previous+1)}>Обновить</Button></header>
        {navigation}
        {error&&<div className='portfolio-error' role='alert'><strong>Не удалось обновить общую подборку</strong><p>{error}</p><Button size={40} view='secondary' onClick={()=>setAttempt(previous=>previous+1)}>Повторить</Button></div>}
        <section className='portfolio-controls' aria-label='Фильтры общей подборки'>{mobile ? <label className="mobile-portfolio-company"><span>Компания в подборке</span>
            <SelectField value={filter} onChange={event => setFilter(event.target.value)}>
                <option value="all">Все компании</option>
                {value?.companies.map(company => <option key={company.id} value={company.id}>{company.title}</option>)}
            </SelectField></label> : <div className='portfolio-company-filters' role='group' aria-label='Компания в подборке'><button type='button' aria-pressed={filter==='all'} onClick={()=>setFilter('all')}>Все компании{value&&<span>{value.companies.length}</span>}</button>{value?.companies.map(company=><button key={company.id} type='button' aria-pressed={filter===company.id} onClick={()=>setFilter(company.id)}>{company.title}<span>{company.feed.length}</span></button>)}</div>}<Input block size={48} label='Поиск по новостям' value={query} onChange={(_,data)=>setQuery(data.value)} clear onClear={()=>setQuery('')}/></section>
        <div className='portfolio-meta'><p>{busy&&!value?'Загружаем подборки':!value&&error?'Подборка недоступна':`${filtered.length} уникальных событий`}<span>По дате публикации, новые сверху</span></p><details><summary>Как собрана подборка</summary><p>Объединяем до 100 событий из каждой доступной компании. Одно событие показано один раз. Компании могут относиться к разным группам: общий доступ не доказывает связь между ними.</p><p>Метка компании означает попадание в её персональную подборку, а не подтверждённое влияние. Для проверки откройте разбор нужной компании. Для компаний с другим набором ролей используется доступная роль, она подписана в событии. Профиль и источники используются отдельно; общий денежный эффект не рассчитывается.</p></details></div>
        {busy&&!value?<div className='portfolio-loading' role='status'><Spinner visible preset={24}/><p>Собираем новости доступных компаний</p></div>:<div className='portfolio-stories'>
            {filtered.slice(0,count).map(({story,companies})=><article className='portfolio-story' key={story.story_id}>
                <div className='portfolio-source'><SourceLogo source={story.source} sourceId={story.source_id} url={story.url} size={24}/><span>{displaySourceName({source:story.source,sourceId:story.source_id,url:story.url})}</span><time dateTime={story.published_at}>{fmtDateTime(story.published_at)}</time></div>
                <h2>{story.title}</h2>{story.summary&&story.summary!==story.title&&<p className='portfolio-preview'>{story.summary}</p>}
                <div className='portfolio-story-companies'><span>В подборках компаний · откройте разбор</span>{companies.filter(company=>filter==='all'||company.id===filter).map(company=><button type='button' key={company.id} onClick={()=>onOpenCompany(company.id,story.story_id)}><span><strong>{company.title}</strong><small>{company.item.relevance?.matched?.[0]?.title??'Отобрано по профилю компании'}</small>{company.role&&company.role!==me.role&&<small>Роль отбора: {roleTitles[company.role]??company.role}</small>}</span><ChevronRightMIcon/></button>)}</div>
            </article>)}
            {!filtered.length&&!error&&<div className='portfolio-empty'><h2>{query||filter!=='all'?'Ничего не найдено':'Подборка пока пуста'}</h2><p>{query||filter!=='all'?'Измените запрос или фильтр компаний.':'Обновите подборку или откройте профиль конкретной компании.'}</p>{(query||filter!=='all')&&<Button size={40} view='secondary' onClick={()=>{setQuery('');setFilter('all');}}>Сбросить фильтры</Button>}</div>}
            {filtered.length>count&&<Button block size={48} view='secondary' onClick={()=>setCount(previous=>previous+24)}>Показать ещё · осталось {filtered.length-count}</Button>}
        </div>}
    </div>;
}
