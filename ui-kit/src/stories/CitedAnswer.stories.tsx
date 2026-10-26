import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {CitedAnswer,getAnswerSourceOrder} from '../components/CitedAnswer';
import {ResponseSources,type ResponseSource} from '../components/ResponseSources';
const meta={id:'project-cited-answer',title:'Проектные компоненты/Связный ответ с источниками',parameters:{layout:'padded',docs:{description:{component:'Показываем готовое поле answer модели; claims не склеиваются в текст. Здесь иллюстративный ответ и источники для проверки интерфейса.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const sources:Record<string,ResponseSource>={
    'chunk:bank':{ref:'chunk:bank',kind:'analytics',title:'Пример отраслевого обзора',date:'2026-09-02',text:'Демонстрационный фрагмент: условия поставок зависят от отраслевых ограничений.',page:1,stale:true},
    'news:event':{ref:'news:event',kind:'news',title:'Демонстрационная публикация об условиях поставок',date:'2026-10-23',text:'В демонстрационном примере опубликовано сообщение об изменении условий поставок.'},
    'news:excerpt':{ref:'news:excerpt',kind:'news',title:'Демонстрационная публикация об условиях поставок',date:'2026-10-23',text:'Второй фрагмент той же демонстрационной публикации.'},
    'feature:company':{ref:'feature:company',kind:'feature',title:'Демонстрационный профиль компании',text:'Для примера используются поставки материалов.'},
};
const answer='В сообщении описано изменение условий поставок [news:event]. В материале Альфа-Банка от 2 сентября 2026 года отмечены отраслевые ограничения; актуальность этого материала требует проверки [chunk:bank]. Для компании это повод уточнить сроки закупок — это вывод сервиса, а не подтверждённая задержка [news:excerpt][feature:company].';
function Example({text=answer,refs=sources}:{text?:string;refs?:Record<string,ResponseSource>}){
    const [active,setActive]=useState<string|null>(null);
    return <article style={{maxWidth:780,fontFamily:'Alfa Interface Sans,Arial,sans-serif'}}><CitedAnswer text={text} sources={refs} panelId='cited-answer-doc' onSource={setActive}/>{!!Object.keys(refs).length&&<ResponseSources sources={refs} order={getAnswerSourceOrder(text)} activeRef={active} onSelect={setActive} panelId='cited-answer-doc'/>}</article>;
}
export const Connected:Story={name:'Связный ответ',render:()=> <Example/>};
export const LongAnswer:Story={name:'Длинный ответ без потери текста',render:()=> <Example text={Array.from({length:12},(_,i)=>`Абзац ${i+1}: сохраняем исходный текст модели, условия и оговорки без нарезки на карточки [news:event].`).join('\n\n')}/>};
export const MissingSource:Story={name:'Источник не приложен',render:()=> <Example text='Модель вернула утверждение [news:missing]. Основание не приложено.' refs={{}}/>};
export const Empty:Story={name:'Пустой ответ',render:()=> <Example text='' refs={{}}/>};
const preparedAnswer=Array.from({length:8},(_,i)=>`Абзац ${i+1}. Это демонстрационный фрагмент готового ответа: полный полученный текст доступен для чтения без искусственного ожидания. Источник сохраняет один номер во всём ответе [news:event].`).join('\n\n');
export const Prepared:Story={name:'Готовый ответ · без искусственной очереди',render:()=> <Example text={preparedAnswer}/>};
export const History:Story={name:'История · весь ответ сразу',render:()=> <Example text={preparedAnswer}/>};
