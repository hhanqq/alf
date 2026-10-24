import { FormEvent, useEffect, useRef, useState } from 'react';

import { Gap } from '@alfalab/core-components/gap';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Spinner } from '@alfalab/core-components/spinner';
import { Text } from '@alfalab/core-components/typography';
import { ArrowUpMIcon } from '@alfalab/icons-glyph/ArrowUpMIcon';

import { api, Claim, Source } from '../api';
import { Claims, SourceLinks } from './Claims';

const SUGGESTED = [
    'Какой прогноз ключевой ставки у банка?',
    'Как менялся курс юаня за месяц?',
    'Кому компания платит больше всего?',
    'На какие источники опирается вывод?',
];

interface Message {
    question: string;
    answer?: string;
    claims?: Claim[];
    sources?: Record<string, Source>;
    error?: string;
}

/** Уточняющие вопросы к разбору: ветка диалога под ответом и поле ввода, прикреплённое к низу колонки. */
export function Chat({ insightId }: { insightId: number }) {
    const [messages, setMessages] = useState<Message[]>([]);
    const [suggested, setSuggested] = useState(SUGGESTED);
    const [question, setQuestion] = useState('');
    const [busy, setBusy] = useState(false);
    const lastRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        lastRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }, [messages.length]);

    const ask = async (q: string) => {
        if (!q.trim() || busy) return;
        setBusy(true);
        setQuestion('');
        const history = messages
            .filter((m) => m.answer)
            .flatMap((m) => [
                { role: 'user', content: m.question },
                { role: 'assistant', content: m.answer! },
            ]);
        setMessages((prev) => [...prev, { question: q }]);
        try {
            const res = await api.chat(insightId, q, history);
            setMessages((prev) => [
                ...prev.slice(0, -1),
                { question: q, answer: res.response.answer, claims: res.response.claims, sources: res.sources },
            ]);
            if (res.response.suggested_questions?.length) setSuggested(res.response.suggested_questions);
        } catch (e) {
            setMessages((prev) => [...prev.slice(0, -1), { question: q, error: (e as Error).message }]);
        } finally {
            setBusy(false);
        }
    };

    const submit = (e: FormEvent) => {
        e.preventDefault();
        ask(question);
    };

    return (
        <>
            {messages.map((m, i) => (
                <div key={i} className='turn' ref={i === messages.length - 1 ? lastRef : undefined}>
                    <div className='turn-question'>
                        <Text view='primary-medium'>{m.question}</Text>
                    </div>
                    <div className='turn-answer'>
                        {m.error && (
                            <Text view='primary-medium' color='negative' tag='p' defaultMargins={false}>
                                {m.error}
                            </Text>
                        )}
                        {!m.answer && !m.error && (
                            <span className='turn-pending'>
                                <Spinner preset={16} visible={true} />
                                <Text view='primary-small' color='secondary'>
                                    Ищу ответ в данных компании и аналитике банка
                                </Text>
                            </span>
                        )}
                        {/* Текст ответа и утверждения пересказывают одно и то же: при утверждениях показываем их — у них видно происхождение. */}
                        {m.answer && !m.claims?.length && (
                            <Text view='primary-medium' tag='p' defaultMargins={false}>
                                {m.answer}
                            </Text>
                        )}
                        {m.claims && m.claims.length > 0 && <Claims claims={m.claims} cite={() => null} />}
                        {m.sources && (
                            <>
                                <Gap size={12} />
                                <SourceLinks list={Object.values(m.sources)} />
                            </>
                        )}
                    </div>
                </div>
            ))}

            <form className='composer' onSubmit={submit}>
                <div className='composer-suggest' aria-label='Подсказки'>
                    {suggested.map((q) => (
                        <button type='button' key={q} className='suggest' onClick={() => ask(q)} disabled={busy}>
                            {q}
                        </button>
                    ))}
                </div>
                <div className='composer-row'>
                    <input
                        className='composer-input'
                        placeholder='Вопрос по этому событию'
                        value={question}
                        onChange={(e) => setQuestion(e.target.value)}
                        aria-label='Вопрос по разбору'
                    />
                    <IconButton
                        icon={ArrowUpMIcon}
                        view='primary'
                        size={40}
                        type='submit'
                        loading={busy}
                        disabled={busy || !question.trim()}
                        aria-label='Спросить'
                    />
                </div>
            </form>
        </>
    );
}
