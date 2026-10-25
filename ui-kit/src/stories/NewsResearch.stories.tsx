import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsResearchForm} from '../components/NewsResearchForm';
const meta={title:'Проектные компоненты/Разбор по описанию',parameters:{layout:'fullscreen',docs:{description:{component:'Пользователь описывает новость своими словами и задаёт вопрос. Host должен сначала найти публикации и источники, затем подготовить разбор. Одно поле объединяет описание и вопрос. Эта история показывает поле ввода и тестовую ошибку; настоящего поиска в ней нет.'}}}} satisfies Meta;
export default meta;
type Story=StoryObj<typeof meta>;
export const Research:Story={name:'Разобрать новость · запрос поиска',render:()=> <div style={{padding:24,maxWidth:820,background:'#f6f3fa'}}><NewsResearchForm onSubmit={async()=>{throw new Error('Демонстрация: поиск выполняется приложением. Форма сохраняет ваш запрос для повтора.');}}/></div>};
