import {useRef,useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsResearchForm} from '../components/NewsResearchForm';
import {AssistantQuestionForm} from '../components/AssistantQuestionForm';
import {ResearchCandidateCard} from '../components/ResearchCandidateCard';
const meta={id:'project-news-research',title:'Проектные компоненты/Разбор по описанию',parameters:{layout:'fullscreen',docs:{description:{component:'Одно поле объединяет описание новости и вопрос. Подсказка и однострочный текст выровнены по вертикальному центру. С третьей строки поле растёт, кнопка находится внизу справа. Длинный запрос прокручивается внутри после 11 строк на широком экране и после 6 на мобильном при достаточной высоте окна.'}}}} satisfies Meta;
export default meta;
type Story=StoryObj<typeof meta>;
export const Research:Story={name:'Разобрать новость · запрос поиска',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm onSubmit={async()=>{throw new Error('Демонстрация: поиск выполняется приложением. Форма сохраняет ваш запрос для повтора.');}}/></div>};
export const Multiline:Story={name:'Запрос на четыре строки',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm initialQuery={'Слышал о новой инициативе Еврокомиссии.\nКакие отрасли она может затронуть?\nКак это отразится на моём бизнесе?\nНайди подтверждённые источники и объясни влияние.'} onSubmit={async()=>{}}/></div>};
export const Overflow:Story={name:'Длинный запрос · прокрутка внутри',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm initialQuery={Array.from({length:15},(_,index)=>`Пункт запроса ${index+1}`).join('\n')} onSubmit={async()=>{}}/></div>};
export const AssistantQuestion:Story={
    name:'Вопрос в диалоге',
    render:function QuestionExample(){
        const inputRef=useRef<HTMLTextAreaElement>(null);
        const [value,setValue]=useState('');
        const [submitted,setSubmitted]=useState(false);
        return <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}>
            <AssistantQuestionForm inputRef={inputRef} value={value} onChange={setValue} onSubmit={event=>{event.preventDefault();setSubmitted(true);setValue('');}}
                label='Вопрос по выбранному событию' placeholder='Что хотите узнать об этом событии?' sendLabel='Отправить вопрос' disabled={false} busy={false}/>
            {submitted&&<p role='status'>Вопрос принят</p>}
        </div>;
    },
};
export const Pending:Story={name:'Поиск · поле заблокировано',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm initialQuery='Найди новости об изменении ключевой ставки и объясни влияние на компанию.' onSubmit={()=>new Promise<void>(()=>{})}/></div>};
export const Disabled:Story={name:'Поле недоступно',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm disabled onSubmit={async()=>{}}/></div>};
export const Results:Story={
    name:'Результаты поиска',
    render:()=> <div style={{padding:16,maxWidth:820,background:'#f6f3fa'}}>
        <div className='assistant-research-candidates'>
            <ResearchCandidateCard source='auto.rambler.ru' url='https://auto.rambler.ru/'
                title='Импорт новых легковых автомобилей в Россию вырос на 16%'
                publishedAt={{value:'2026-11-26',label:'26 ноября'}} verdict='related'
                reason='В статье есть данные о поставках новых автомобилей.'
                excerpt='В материале обсуждается изменение объёма импорта.' partial onChoose={()=>{}}/>
            <ResearchCandidateCard source='РБК' url='https://www.rbc.ru/' title='Статистика поставок автомобилей на российский рынок'
                verdict='match' onChoose={()=>{}}/>
        </div>
    </div>,
};
