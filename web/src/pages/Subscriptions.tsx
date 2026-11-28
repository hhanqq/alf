import { useCallback, useEffect, useState } from 'react';
import { api, type SubscriptionSettings } from '../api';
import { SubscriptionFeed } from '../components/SubscriptionFeed';

export function Subscriptions() {
    const [settings, setSettings] = useState<SubscriptionSettings | null>(null);
    const [name, setName] = useState('');
    const [link, setLink] = useState('');
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);
    const [revision, setRevision] = useState(0);
    const [reload, setReload] = useState(0);
    useEffect(() => {
        let active = true;
        const refresh = () =>
            api
                .subscriptionSettings()
                .then((s) => {
                    if (active) {
                        setSettings(s);
                        if (s.linked) setLink('');
                    }
                })
                .catch((e) => {
                    if (active) setError(e.message);
                });
        void refresh();
        window.addEventListener('focus', refresh);
        return () => {
            active = false;
            window.removeEventListener('focus', refresh);
        };
    }, [reload]);
    const change = async (action: () => Promise<SubscriptionSettings>) => {
        setBusy(true);
        setError('');
        try {
            setSettings(await action());
            setRevision((n) => n + 1);
            setName('');
            setLink('');
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    };
    const connect = async () => {
        setBusy(true);
        setError('');
        try {
            setLink((await api.telegramLink()).url);
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    };
    const load = useCallback((before: number) => api.subscriptionFeed(before), []);
    return (
        <div className='sub-page'>
            <h1>Подписки на новости</h1>
            {error && (
                <p role='alert'>
                    {error}{' '}
                    <button
                        onClick={() => {
                            setError('');
                            setReload((n) => n + 1);
                        }}
                    >
                        Обновить
                    </button>
                </p>
            )}
            {settings ? (
                <>
                    <section>
                        <h2>Конкуренты</h2>
                        <form
                            onSubmit={(e) => {
                                e.preventDefault();
                                void change(() => api.changeCompetitor(name, 'PUT'));
                            }}
                        >
                            <label>
                                Название компании
                                <br />
                                <input
                                    list='competitor-examples'
                                    value={name}
                                    maxLength={100}
                                    onChange={(e) => setName(e.target.value)}
                                    placeholder='Например, Газпром'
                                />
                            </label>
                            <datalist id='competitor-examples'>
                                {settings.suggestions.map((n) => (
                                    <option key={n} value={n} />
                                ))}
                            </datalist>
                            <button className='sub-primary' disabled={busy || name.trim().length < 2}>
                                Подписаться
                            </button>
                        </form>
                        <ul>
                            {settings.names.map((n) => (
                                <li key={n}>
                                    {n}
                                    <button
                                        aria-label={'Отписаться от ' + n}
                                        disabled={busy}
                                        onClick={() => void change(() => api.changeCompetitor(n, 'DELETE'))}
                                    >
                                        Отписаться
                                    </button>
                                </li>
                            ))}
                        </ul>
                    </section>
                    <section>
                        <h2>Ключевые новости</h2>
                        <label>
                            <input
                                type='checkbox'
                                checked={settings.key_news}
                                disabled={busy}
                                onChange={(e) => {
                                    const enabled = e.target.checked;
                                    void change(() => api.changeKeyNews(enabled));
                                }}
                            />{' '}
                            Получать главные новости рынка
                        </label>
                        <p>
                            События, которые влияют на бизнес по всей стране, включая решения по ставке и
                            налогам.
                        </p>
                    </section>
                    <section>
                        <h2>Доставка в Telegram</h2>
                        {settings.linked ? (
                            <div className='sub-actions'>
                                Telegram подключён{' '}
                                <button disabled={busy} onClick={() => void change(api.telegramUnlink)}>
                                    Отключить
                                </button>
                            </div>
                        ) : !settings.available ? (
                            <p>Бот ещё не настроен.</p>
                        ) : link ? (
                            <div className='sub-actions'>
                                <a className='sub-action' href={link} target='_blank' rel='noreferrer'>
                                    Открыть бота и нажать «Старт»
                                </a>
                                <button disabled={busy} onClick={connect}>
                                    Получить новую ссылку
                                </button>
                            </div>
                        ) : (
                            <button disabled={busy} onClick={connect}>
                                Подключить Telegram
                            </button>
                        )}
                    </section>
                    <h2>Новости по подпискам</h2>
                    <SubscriptionFeed key={revision} load={load} />
                </>
            ) : (
                !error && <p>Загружаем настройки…</p>
            )}
        </div>
    );
}
