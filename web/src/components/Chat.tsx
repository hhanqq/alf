import { FormEvent, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { Input } from '@alfalab/core-components/input';
import { Tag } from '@alfalab/core-components/tag';
import { Typography, Text } from '@alfalab/core-components/typography';

import { api, Claim, Source } from '../api';
import { fmtDay, KIND_TITLE } from '../format';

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

/** Уточняющие вопросы к разбору: ответ ML с источниками. */
export function Chat({ insightId }: { insightId: number }) {
    const [messages, setMessages] = useState<Message[]>([]);
    const [question, setQuestion] = useState('');
    const [busy, setBusy] = useState(false);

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
        <section>
            <Typography.Title tag='h3' view='xsmall' font='system'>
                Уточнить
            </Typography.Title>
            <Gap size={12} />
            <div className='chips'>
                {SUGGESTED.map((q) => (
                    <Tag key={q} size={32} view='outlined' shape='rounded' onClick={() => ask(q)} disabled={busy}>
                        {q}
                    </Tag>
                ))}
            </div>
            <Gap size={12} />
            <div className='chat-log'>
                {messages.map((m, i) => (
                    <div key={i} className='chat-log'>
                        <div className='chat-q'>
                            <Text view='primary-medium'>{m.question}</Text>
                        </div>
                        {m.error && (
                            <Text view='primary-small' color='negative'>
                                {m.error}
                            </Text>
                        )}
                        {!m.answer && !m.error && (
                            <Text view='primary-small' color='secondary'>
                                Ищем ответ…
                            </Text>
                        )}
                        {m.answer && (m.claims?.length ?? 0) === 0 && <Text view='primary-medium'>{m.answer}</Text>}
                        {m.claims && m.claims.length > 0 && (
                            <ul className='claims'>
                                {m.claims.map((c, j) => (
                                    <li key={j} className={`claim ${c.kind}`}>
                                        <span className='claim-kind'>{KIND_TITLE[c.kind]}</span>
                                        <Text view='primary-medium' tag='div'>
                                            {c.text}
                                        </Text>
                                        {c.sources
                                            .map((r) => m.sources?.[r])
                                            .filter((s): s is Source => Boolean(s))
                                            .map((s) => (
                                                <Text key={s.ref} view='primary-small' color='secondary' tag='div'>
                                                    {s.title}
                                                    {s.date ? `, ${fmtDay(s.date)}` : ''}
                                                </Text>
                                            ))}
                                    </li>
                                ))}
                            </ul>
                        )}
                    </div>
                ))}
            </div>
            <Gap size={12} />
            <form className='chat-form' onSubmit={submit}>
                <Input
                    block={true}
                    size={48}
                    placeholder='Спросите про курс, ставку, контрагентов или источники'
                    value={question}
                    onChange={(_, { value }) => setQuestion(value)}
                    aria-label='Вопрос'
                />
                <Button view='primary' size={48} type='submit' loading={busy}>
                    Спросить
                </Button>
            </form>
        </section>
    );
}
