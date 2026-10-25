import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsResearchForm} from '../components/NewsResearchForm';
const meta={id:'project-news-research',title:'Проектные компоненты/Разбор по описанию',parameters:{layout:'fullscreen',docs:{description:{component:'Одно поле объединяет описание новости и вопрос. Белая поверхность фиксированной высоты: длинный текст прокручивается внутри. Host сначала находит источники, затем готовит разбор. В историях нет настоящего поиска или LLM-запросов.'}}}} satisfies Meta;
export default meta;
type Story=StoryObj<typeof meta>;
export const Research:Story={name:'Разобрать новость · запрос поиска',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm onSubmit={async()=>{throw new Error('Демонстрация: поиск выполняется приложением. Форма сохраняет ваш запрос для повтора.');}}/></div>};
export const Multiline:Story={name:'Длинный запрос · фиксированная высота',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm initialQuery={'Слышал о новой инициативе Еврокомиссии.\nКакие отрасли она может затронуть?\nКак это отразится на моём бизнесе?\nНайди подтверждённые источники и объясни влияние.'} onSubmit={async()=>{}}/></div>};
export const Pending:Story={name:'Поиск · поле заблокировано',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm initialQuery='Найди новости об изменении ключевой ставки и объясни влияние на компанию.' onSubmit={()=>new Promise<void>(()=>{})}/></div>};
export const Disabled:Story={name:'Поле недоступно',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm disabled onSubmit={async()=>{}}/></div>};
