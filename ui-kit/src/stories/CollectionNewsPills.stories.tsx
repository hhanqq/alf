import type {Meta,StoryObj} from '@storybook/react-vite';
import {CollectionNewsPills,type CollectionNewsItem} from '../components/CollectionNewsPills';
const meta={title:'Проектные компоненты/Новости общего разбора',parameters:{layout:'padded',docs:{description:{component:'Зафиксированные новости в первом вопросе подборки. Компактные таблетки в одну строку; полный заголовок в подсказке по наведению/focus. Сначала три новости, остальные раскрываются кнопкой «Ещё N». Исходные публикации открываются отдельно. Данные историй демонстрационные.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
const items:CollectionNewsItem[]=[
 {story_id:1,title:'Демонстрационная новость о изменении условий международных перевозок',source:'РБК',url:'https://www.rbc.ru/'},
 {story_id:2,title:'Демонстрационная новость о ключевой ставке и стоимости финансирования',source:'ПРАЙМ',url:'https://1prime.ru/'},
 {story_id:3,title:'Демонстрационная новость о спросе на топливо и изменении затрат компаний',source:'Интерфакс',url:'https://www.interfax.ru/'},
];
function Question({news=items}:{news?:CollectionNewsItem[]}){return <div style={{maxWidth:900,padding:18,borderRadius:12,background:'#f3edf8',fontFamily:'Alfa Interface Sans,Arial,sans-serif'}}><span style={{fontSize:11,color:'#8a779a'}}>Вы</span><p style={{fontSize:15,lineHeight:'23px',margin:'5px 0 0'}}>Сделайте общий вывод по этим новостям</p><CollectionNewsPills items={news}/></div>;}
export const ThreeNews:Story={name:'Три новости в вопросе',render:()=> <Question/>};
export const MissingLink:Story={name:'Нет источника или ссылки',render:()=> <Question news={[{story_id:1,title:'Материал добавлен вручную без внешней ссылки',source:'',url:''},{story_id:2,title:'Неподдерживаемая ссылка не становится кнопкой перехода',source:'Добавлено вами',source_id:'manual',url:'javascript:alert(1)'}]}/>};
export const ManyNews:Story={name:'Длинная подборка',render:()=> <Question news={Array.from({length:30},(_,index)=>({...items[index%3],story_id:index+1}))}/>};
export const Narrow:Story={name:'Узкий экран и длинный заголовок',render:()=> <div style={{maxWidth:288}}><Question news={[{...items[0],title:'Демонстрационный длинный заголовок: как изменения условий международных перевозок могут отразиться на поставках и планировании затрат компаний'},items[1],items[2]]}/></div>};

export const TenNews:Story={name:'Десять новостей · свёрнутый список',render:()=> <Question news={Array.from({length:10},(_,index)=>({...items[index%3],story_id:index+1}))}/>};
