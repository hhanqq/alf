import {useState} from 'react';
import type {Meta,StoryObj} from '@storybook/react-vite';
import {CitedAnswer,getAnswerSourceOrder,type CitedClaim} from '../components/CitedAnswer';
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
function Example({text=answer,refs=sources,claims,limitations}:{text?:string;refs?:Record<string,ResponseSource>;claims?:CitedClaim[];limitations?:string[]}){
    const [active,setActive]=useState<string|null>(null);
    return <article style={{maxWidth:780,fontFamily:'Alfa Interface Sans,Arial,sans-serif'}}><CitedAnswer text={text} claims={claims} limitations={limitations} sources={refs} panelId='cited-answer-doc' onSource={setActive}/>{!!Object.keys(refs).length&&<ResponseSources sources={refs} order={getAnswerSourceOrder(text,claims)} activeRef={active} onSelect={setActive} panelId='cited-answer-doc'/>}</article>;
}
export const Connected:Story={name:'Связный ответ',render:()=> <Example/>};
export const LongAnswer:Story={name:'Длинный ответ без потери текста',render:()=> <Example text={Array.from({length:12},(_,i)=>`Абзац ${i+1}: сохраняем исходный текст модели, условия и оговорки без нарезки на карточки [news:event].`).join('\n\n')}/>};
export const MissingSource:Story={name:'Источник не приложен',render:()=> <Example text='Модель вернула утверждение [news:missing]. Основание не приложено.' refs={{}}/>};
export const Empty:Story={name:'Пустой ответ',render:()=> <Example text='' refs={{}}/>};
const preparedAnswer=Array.from({length:8},(_,i)=>`Абзац ${i+1}. Это демонстрационный фрагмент готового ответа: полный полученный текст доступен для чтения без искусственного ожидания. Источник сохраняет один номер во всём ответе [news:event].`).join('\n\n');
export const Prepared:Story={name:'Готовый ответ · без искусственной очереди',render:()=> <Example text={preparedAnswer}/>};
export const History:Story={name:'История · весь ответ сразу',render:()=> <Example text={preparedAnswer}/>};

function SourceContentExample({content_scope='full',content_status='available'}:{content_scope?:string;content_status?:string}) {
    const [active,setActive]=useState<string|null>('news:content');
    const text=content_scope==='full'?Array.from({length:22},(_,index)=>`Абзац ${index+1}. Это демонстрационный полный текст: исходные условия, оговорки и последовательность публикации сохранены без смысловой обрезки.`).join('\n\n'):'Демонстрационный сохранённый фрагмент публикации. Полный текст из этого примера недоступен.';
    return <div style={{maxWidth:780}}><ResponseSources sources={{'news:content':{ref:'news:content',kind:'news',title:'Демонстрационная публикация: доступность исходного текста',date:'2026-10-26',text,content_scope,content_status,content_origin:'web'}}} activeRef={active} onSelect={setActive} panelId='content-example'/></div>;
}
export const FullPublication:Story={name:'Источник · полный текст с прокруткой',render:()=> <SourceContentExample/>};
export const SnippetPublication:Story={name:'Источник · только краткий фрагмент',render:()=> <SourceContentExample content_scope='snippet'/>};
export const RestrictedPublication:Story={name:'Источник · доступ к оригиналу ограничен',render:()=> <SourceContentExample content_scope='partial' content_status='restricted'/>};

const savedClaims: CitedClaim[] = [
    {kind: 'fact', text: 'В публикации описано изменение условий поставки материалов.', sources: ['news:event']},
    {kind: 'model', text: 'Для компании это повод уточнить сроки у поставщика до согласования графика работ.', sources: ['news:event', 'feature:company']},
];
const savedNotes = ['Доступен только фрагмент публикации.'];
export const CheckedSections: Story = {name: 'Ответ по событию с подзаголовками', render: () =>
    <Example text={savedClaims.map(claim => claim.text).join(' ') + '\n\n' + savedNotes[0]} claims={savedClaims} limitations={savedNotes}/>};
