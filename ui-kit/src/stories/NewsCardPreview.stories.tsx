import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsCardPreview} from '../components/NewsCardPreview';
const meta={id:'project-news-card-preview',title:'Проектные компоненты/Короткий пересказ новости',component:NewsCardPreview,parameters:{layout:'padded',docs:{description:{component:'Содержательное описание RSS показывается сразу без генерации. При его отсутствии — короткий пересказ модели: до140символов, новая деталь сверх заголовка, сохранены существенные условия. Текст целиком переносится внутри карточки; анонс не обрезается CSS. Здесь иллюстративный текст для проверки UI, не ответ рабочего ML.'}}},decorators:[Story=><div style={{maxWidth:680,padding:24,borderRadius:18,background:'#f5f4f7',color:'#625a6c'}}><Story/></div>]} satisfies Meta<typeof NewsCardPreview>;
export default meta;type Story=StoryObj<typeof meta>;
export const Ready:Story={args:{status:'ready',summary:'Заказчик может поручить проверку работ сторонней организации. Это строительный контроль, а не проектирование.'}};
export const Mobile:Story={...Ready,parameters:{viewport:{defaultViewport:'mobile1'}},decorators:[Story=><div style={{maxWidth:224}}><Story/></div>]};
export const Preparing:Story={args:{status:'pending'}};
export const Failed:Story={args:{status:'error',onRetry:()=>{}}};
export const Insufficient:Story={args:{status:'insufficient',reason:'title_only',sourceUrl:'https://example.org/article',onRetry:()=>{}}};
export const InvalidLong:Story={args:{status:'ready',summary:'Длинный исходный анонс '.repeat(30),onRetry:()=>{}}};

export const PublisherDescription:Story={args:{status:'ready',origin:'rss',summary:'Заказчик вправе привлечь стороннюю организацию для проверки соответствия выполняемых строительных работ проектной документации. Такая проверка относится к строительному контролю и не является архитектурно-строительным проектированием. Подробности опубликованы в разъяснении Минстроя.'}};
export const LongPublisherSentence:Story={args:{status:'ready',origin:'rss',summary:'Источник поясняет порядок проверки строительных работ, включая возможность привлечения сторонней организации, требования к проверке соответствия проектной документации, распределение ответственности между заказчиком и подрядчиком и необходимые условия проведения строительного контроля.'}};
