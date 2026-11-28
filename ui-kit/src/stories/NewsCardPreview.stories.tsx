import type {Meta,StoryObj} from '@storybook/react-vite';
import {NewsCardPreview} from '../components/NewsCardPreview';
import {NewsSelectionReason} from '../../../web/src/components/NewsSelectionReason';
import {KeyFacts} from '../components/KeyFacts';
import {SourceLogo} from '../components/SourceLogo';
import '../../../web/src/home-widgets.css';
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

export const SelectionReason:Story={
    name:'Почему в вашей подборке',
    args:{status:'ready'},
    render:()=> <div data-impact='unknown'>
        <div className='home-priority-meta'>
            <div className='home-priority-source'><SourceLogo source='Ведомости' size={28}/><span>Ведомости<time>28 ноября</time></span></div>
            <NewsSelectionReason relevance={{score:0.4,components:{},matched:[],reasons:[
                'событие на рынке «дороги, метро, мосты, инженерные сети»: ваш вид деятельности — Строительство инженерных сооружений',
            ]}}/>
        </div>
        <h2 className='home-priority-title'>К строительству ВСМ Москва — Петербург привлекли более 32 000 специалистов</h2>
        <section className='home-priority-impact'>
            <h4>Как это влияет на компанию</h4>
            <p className='home-priority-impact-note'>Участие компании в проекте пока не установлено.</p>
            <KeyFacts facts={[
                {label:'Риск',value:'Пока не оценён.'},
                {label:'Возможность',value:'Пока не оценена.'},
            ]}/>
        </section>
    </div>,
};

export const Impact:Story={
    name:'Как это влияет на компанию',
    args:{status:'ready'},
    render:()=> <div data-impact='mixed'>
        <div className='home-priority-meta'>
            <div className='home-priority-source'><SourceLogo source='РБК' size={28}/><span>РБК<time>27 ноября</time></span></div>
            <NewsSelectionReason relevance={{score:0.4,components:{},matched:[],reasons:['Подборка учитывает внешнеторговые связи компании.']}}/>
        </div>
        <h2 className='home-priority-title'>Официальный курс доллара поднялся выше ₽82</h2>
        <section className='home-priority-impact'>
            <h4>Как это влияет на компанию</h4>
            <p className='home-priority-impact-note'>Если расчёты компании идут в валюте.</p>
            <KeyFacts facts={[
                {label:'Риск',tone:'risk',value:'Закупки в валюте могут подорожать в рублях.'},
                {label:'Возможность',tone:'opportunity',value:'Валютная выручка может дать больше рублей.'},
            ]}/>
        </section>
    </div>,
};
