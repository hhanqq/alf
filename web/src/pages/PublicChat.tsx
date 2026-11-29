import {useEffect, useRef, useState, type FormEvent} from 'react';
import {Button} from '@alfalab/core-components/button';
import {api, type PublicChatExcerpt, type SessionCompany, type User} from '../api';
import {reportWebUrl} from '../report-utils';
import type {RoleChoice} from '../components/RoleSelection';
import './public-chat.css';

interface Props {
    me: User;
    companies: SessionCompany[];
    roles: RoleChoice[];
    pending: boolean;
    error?: string;
    onCompanyChange: (id: string) => void;
    onRoleChange: (role: string) => void;
    onLogout: () => void;
}

interface Turn {
    id: number;
    question: string;
    excerpts: PublicChatExcerpt[];
    matched: boolean;
}

const materialLabels: Record<PublicChatExcerpt['kind'], string> = {
    insight: 'Готовый разбор',
    assessment: 'Предварительная оценка',
    publication: 'Публикация из ленты роли',
    general_publication: 'Общая публикация',
};

const dateFormat = new Intl.DateTimeFormat('ru-RU', {dateStyle: 'medium', timeZone: 'Europe/Moscow'});

export function PublicChat({me, companies, roles, pending, error, onCompanyChange, onRoleChange, onLogout}: Props) {
    const [question, setQuestion] = useState('');
    const [turns, setTurns] = useState<Turn[]>([]);
    const [busy, setBusy] = useState(false);
    const [requestError, setRequestError] = useState('');
    const request = useRef<AbortController>();
    const nextID = useRef(0);
    const latest = useRef<HTMLDivElement>(null);

    useEffect(() => () => {
        const controller = request.current;
        request.current = undefined;
        controller?.abort();
    }, []);
    useEffect(() => {
        if (turns.length) latest.current?.scrollIntoView({block: 'nearest'});
    }, [turns]);

    async function ask(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        const text = question.trim();
        if (!text || request.current) return;

        const controller = new AbortController();
        request.current = controller;
        setBusy(true);
        setRequestError('');
        try {
            const {excerpts, matched} = await api.publicChat(text, controller.signal);
            if (controller.signal.aborted) return;
            const turn = {id: nextID.current++, question: text, excerpts, matched};
            setTurns(previous => [...previous.slice(-19), turn]);
            setQuestion('');
        } catch (reason) {
            if (!controller.signal.aborted) {
                setRequestError(reason instanceof Error ? reason.message : 'Не удалось выполнить поиск.');
            }
        } finally {
            if (request.current === controller) {
                request.current = undefined;
                setBusy(false);
            }
        }
    }

    function cancel() {
        const controller = request.current;
        request.current = undefined;
        controller?.abort();
        setBusy(false);
    }

    return <main className="public-chat ab5-theme">
        <header className="public-chat-header">
            <h1>Чат по готовым материалам</h1>
            <Button type="button" size={40} view="secondary" onClick={onLogout}>Выйти</Button>
        </header>
        <div className="public-chat-context">
            <label>Компания
                <select value={me.company_id} disabled={pending} onChange={event => onCompanyChange(event.target.value)}>
                    {companies.map(company => <option key={company.id} value={company.id}>{company.title}</option>)}
                </select>
            </label>
            <label>Роль
                <select value={me.role} disabled={pending} onChange={event => onRoleChange(event.target.value)}>
                    {roles.map(role => <option key={role.id} value={role.id}>{role.title}</option>)}
                </select>
            </label>
        </div>
        <section className="public-chat-thread" aria-label="Ответы на вопросы" aria-live="polite">
            {turns.length === 0 && <p>Введите тему или вопрос. Чат подберёт готовые материалы за неделю и покажет ссылки на источники.</p>}
            {turns.map(turn => <article key={turn.id} className="public-chat-turn">
                <p className="public-chat-question">{turn.question}</p>
                {turn.excerpts.length === 0 ? <p>За выбранную неделю материалов пока нет.</p> : <>
                    {!turn.matched && <p>По вопросу совпадений нет. Ниже подборка за неделю.</p>}
                    {turn.excerpts[0].kind === 'general_publication' && <p>Для этой роли показываем общие публикации недели.</p>}
                    <ul>{turn.excerpts.map(({title, text, url, date, kind}, index) => {
                        const source = reportWebUrl(url);
                        return <li key={index}>
                            <strong>{title}</strong>
                            {text && text !== title && <p>{text}</p>}
                            <small>{materialLabels[kind]} · <time dateTime={date}>{dateFormat.format(new Date(date))}</time>
                                {source && <> · <a href={source} target="_blank" rel="noopener noreferrer">Источник</a></>}
                            </small>
                        </li>;
                    })}</ul>
                </>}
            </article>)}
            <div ref={latest}/>
        </section>
        {(requestError || error) && <p role="alert" className="public-chat-error">{requestError || error}</p>}
        <form className="public-chat-form" onSubmit={ask}>
            <label htmlFor="public-question">Ваш вопрос</label>
            <textarea id="public-question" value={question} maxLength={500} rows={2} disabled={busy || pending}
                onChange={event => setQuestion(event.target.value)}/>
            {busy ? <Button size={48} view="secondary" type="button" onClick={cancel}>Остановить</Button>
                : <Button size={48} view="primary" type="submit" disabled={pending || !question.trim()}>Отправить</Button>}
        </form>
    </main>;
}
