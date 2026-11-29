import {useEffect, useState, type ReactNode} from 'react';
import {MagnifierMIcon} from '@alfalab/icons-glyph/MagnifierMIcon';
import {NavigationNewsMIcon} from '@alfalab/icons-glyph/NavigationNewsMIcon';
import {DocumentsLinesMIcon} from '@alfalab/icons-glyph/DocumentsLinesMIcon';
import {ChevronRightMIcon} from '@alfalab/icons-glyph/ChevronRightMIcon';
import {greeting} from './greeting';
import './assistant-start.css';

const prompts = [
    {
        label: 'Анализ конкурентов',
        text: 'Что изменилось у прямых конкурентов нашей компании за последние 30 дней? По каждой компании укажи событие, дату и источник. Объясни, как это может повлиять на наш бизнес. Если из профиля неясно, кого считать конкурентами, сначала уточни это у меня.',
    },
    {
        label: 'Обзор отрасли',
        text: 'Выбери до трёх событий в нашей отрасли за последнюю неделю, которые важнее всего для моей роли. По каждому кратко объясни, что произошло, почему это касается нашей компании и за чем следить дальше. Дай ссылки на источники.',
    },
    {
        label: 'Проверка контрагентов',
        text: 'У кого из наших контрагентов за последние 30 дней появились новости, которые могут повлиять на поставки, оплату или исполнение договоров? Для каждого назови событие, приведи источник и предложи один конкретный вопрос для обсуждения с партнёром.',
    },
    {
        label: 'Влияние рынка',
        text: 'Какие изменения курсов валют, ставок или цен на сырьё за последний месяц сильнее всего затрагивают нашу компанию? Покажи, какой показатель изменился и как это может отразиться на расходах, выручке или стоимости кредита. Укажи, каких данных о компании не хватает для оценки.',
    },
    {
        label: 'Приоритеты недели',
        text: 'Учитывая мою роль, профиль компании и последние новости, предложи до трёх действий на ближайшую неделю в порядке важности. Для каждого укажи, почему оно актуально сейчас, с чего начать и на какой источник ты опираешься.',
    },
];

type StartProps = {
    composer: ReactNode;
    notice?: ReactNode;
    disabled: boolean;
    storyHref: string;
    collectionHref?: string;
    showPrompts?: boolean;
    onPrompt: (text: string) => void;
};

export function AssistantStart({composer, notice, disabled, storyHref, collectionHref, showPrompts = true, onPrompt}: StartProps) {
    const [hello, setHello] = useState(() => greeting());
    useEffect(() => {
        const refresh = () => setHello(greeting());
        const timer = window.setInterval(refresh, 60_000);
        window.addEventListener('focus', refresh);
        document.addEventListener('visibilitychange', refresh);
        return () => {
            window.clearInterval(timer);
            window.removeEventListener('focus', refresh);
            document.removeEventListener('visibilitychange', refresh);
        };
    }, []);
    const promptButton = ({label, text}: typeof prompts[number]) => (
        <button type='button' key={label} disabled={disabled} onClick={() => onPrompt(text)}>
            <MagnifierMIcon aria-hidden='true'/><span>{label}</span>
        </button>
    );
    return <div className='assistant-start'>
        <header>
            <h1 id='assistant-title'><span aria-hidden='true'>— </span>{hello}!</h1>
            <p>Помогу разобраться, что новости меняют для вашего бизнеса.</p>
        </header>
        {notice}
        {composer}
        {showPrompts&&<div className='assistant-start-prompts' role='group' aria-label='Быстрые вопросы'>
            {prompts.slice(0, 3).map(promptButton)}
        </div>}
        <div className='assistant-start-panels'>
            <nav aria-label='Разбор новостей'>
                <h2>Разбор новостей</h2>
                <a href={storyHref}><NavigationNewsMIcon aria-hidden='true'/>{collectionHref?'Выбрать новость':'Выбрать события'}<ChevronRightMIcon aria-hidden='true'/></a>
                {collectionHref&&<a href={collectionHref}><DocumentsLinesMIcon aria-hidden='true'/>Выбрать подборку<ChevronRightMIcon aria-hidden='true'/></a>}
            </nav>
            {showPrompts&&<section aria-label='Ещё темы'>
                <h2>Ещё темы</h2>
                {prompts.slice(3).map(promptButton)}
            </section>}
        </div>
    </div>;
}
