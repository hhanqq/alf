import {ArrowRightMIcon} from '@alfalab/icons-glyph/ArrowRightMIcon';
import {BankAnalyticsPromo} from './BankNewsSignal';
import './boss-home.css';

export function BossHomeBrief({group, analyticsHref}: {group: boolean; analyticsHref: string}) {
    const cards = group ? [
        {href:'#/bank/accounts', title:'Счета компаний', description:'Реквизиты'},
        {href:'#/bank/statement', title:'Выписки по счетам', description:'Документы'},
    ] : [
        {href:'#/report', title:'Отчёт за период', description:'События и выводы'},
        {href:'#/calendar', title:'Календарь событий', description:'Важные даты'},
        {href:'#/saved', title:'Сохранённое', description:'Ваши материалы'},
    ];
    return <section className='boss-home-brief' aria-label='Новостная аналитика'>
        <BankAnalyticsPromo analyticsHref={analyticsHref} mobile/>
        <div className='boss-story-rail'>
            {cards.map(({href, title, description}) => <a className='boss-story' key={href} href={href}>
                <strong className='boss-story-title'>{title}</strong>
                <span className='boss-story-description'>{description}</span>
                <ArrowRightMIcon aria-hidden='true' className='boss-story-next'/>
            </a>)}
        </div>
    </section>;
}
