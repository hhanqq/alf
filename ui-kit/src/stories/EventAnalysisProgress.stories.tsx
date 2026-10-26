import type {Meta,StoryObj} from '@storybook/react-vite';
import {Spinner} from '@alfalab/core-components/spinner';
import '../components/analysis-progress.css';
const meta={id:'project-event-analysis-progress',title:'Проектные компоненты/Готовность основного разбора',parameters:{layout:'padded',docs:{description:{component:'Состояния по реальным событиям сервера: факты готовы, аналитическая часть ещё обрабатывается; завершение; ошибка после фактов. Фикстуры иллюстративны. Таймеров появления и кнопки раскрыть ещё неготовый результат нет.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
function Report({state}:{state:'processing'|'ready'|'error'}){return <section className='event-analysis' style={{maxWidth:760,fontFamily:'Alfa Interface Sans,Arial,sans-serif'}}><h2>Разбор события · демонстрация</h2><section style={{padding:18,borderRadius:12,background:'#f4f5f7'}}><h3>Что произошло</h3><p>Демонстрационный факт из публикации со ссылкой на источник.</p></section>{state==='ready'&&<><h3>Значение для компании</h3><p>Завершённый и проверенный вывод модели.</p><h3>Что стоит проверить</h3><p>Действия и условия из завершённого разбора.</p></>}{state==='processing'&&<div className='event-analysis-progress' role='status'><Spinner visible preset={24}/><span>Ищу позицию Альфа-Банка в его аналитике</span></div>}{state==='error'&&<p role='alert'>Не удалось завершить аналитическую часть. Полученные факты доступны.</p>}</section>}
export const FactsReady:Story={name:'Факты готовы · анализ идёт',render:()=> <Report state='processing'/>};
export const Ready:Story={name:'Разбор готов · без задержек',render:()=> <Report state='ready'/>};
export const FailedAfterFacts:Story={name:'Ошибка анализа · факты сохранены',render:()=> <Report state='error'/>};
