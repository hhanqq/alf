import { useEffect, useState } from 'react';
import './subscriptions.css';

export interface SubscriptionArticle {
    id: number;
    title: string;
    summary: string;
    source: string;
    url: string;
    published: string;
}

export function SubscriptionFeed({
    load,
    article = 0,
}: {
    load: (before: number, article: number) => Promise<SubscriptionArticle[]>;
    article?: number;
}) {
    const [focus, setFocus] = useState(article);
    const [before, setBefore] = useState(0);
    const [items, setItems] = useState<SubscriptionArticle[]>([]);
    const [busy, setBusy] = useState(true);
    const [more, setMore] = useState(false);
    const [error, setError] = useState('');
    const [revision, setRevision] = useState(0);
    useEffect(() => {
        let active = true;
        setBusy(true);
        setError('');
        load(before, focus)
            .then((rows) => {
                if (active) {
                    setItems((previous) => (before ? [...previous, ...rows] : rows));
                    setMore(rows.length === 30);
                }
            })
            .catch((e) => {
                if (active) setError(e.message);
            })
            .finally(() => {
                if (active) setBusy(false);
            });
        return () => {
            active = false;
        };
    }, [load, before, focus, revision]);
    return (
        <section className='sub-feed' aria-label='Новости по подпискам'>
            {focus > 0 ? (
                <button onClick={() => setFocus(0)}>Все новости по подпискам</button>
            ) : (
                <button
                    disabled={busy}
                    onClick={() => {
                        setBefore(0);
                        setRevision((n) => n + 1);
                    }}
                >
                    Обновить ленту
                </button>
            )}
            {items.map((item) => (
                <article key={item.id}>
                    <small>
                        {item.source} · {new Date(item.published).toLocaleDateString('ru-RU')}
                    </small>
                    <h3>{item.title}</h3>
                    {item.summary && <p>{item.summary}</p>}
                    {/^https?:\/\//i.test(item.url) && (
                        <a href={item.url} target='_blank' rel='noreferrer'>
                            Читать в источнике
                        </a>
                    )}
                </article>
            ))}
            {busy && <p role='status'>Загружаем новости…</p>}
            {error && (
                <p role='alert'>
                    {error} <button onClick={() => setRevision((n) => n + 1)}>Повторить</button>
                </p>
            )}
            {!busy && !error && !items.length && (
                <p>
                    {focus
                        ? 'Публикация больше не входит в ваши подписки.'
                        : 'Здесь появятся новые публикации по вашим подпискам.'}
                </p>
            )}
            {!error && more && (
                <button disabled={busy} onClick={() => setBefore(items[items.length - 1].id)}>
                    Ещё новости
                </button>
            )}
        </section>
    );
}
