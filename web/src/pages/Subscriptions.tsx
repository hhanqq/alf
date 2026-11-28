import { useCallback, useEffect, useRef, useState } from 'react';
import { Button } from '@alfalab/core-components/button';
import { Input } from '@alfalab/core-components/input';
import { Switch } from '@alfalab/core-components/switch';
import { Tag } from '@alfalab/core-components/tag';
import { CrossMIcon } from '@alfalab/icons-glyph/CrossMIcon';
import { MailMIcon } from '@alfalab/icons-glyph/MailMIcon';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';
import { PlusMIcon } from '@alfalab/icons-glyph/PlusMIcon';
import { SendMIcon } from '@alfalab/icons-glyph/SendMIcon';
import { api, type SubscriptionSettings } from '../api';
import { SubscriptionFeed } from '../components/SubscriptionFeed';

const normalize = (s: string) => s.trim().replace(/\s+/g, ' ').toLocaleLowerCase('ru');

export function Subscriptions() {
    const [settings, setSettings] = useState<SubscriptionSettings | null>(null);
    const [query, setQuery] = useState('');
    const [emailDraft, setEmailDraft] = useState<string | null>(null);
    const [link, setLink] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [revision, setRevision] = useState(0);
    const [showAll, setShowAll] = useState(false);
    const [notice, setNotice] = useState('');
    const [section, setSection] = useState('topics');
    const sequence = useRef(0);

    const refresh = useCallback(async () => {
        const id = ++sequence.current;
        try {
            const next = await api.subscriptionSettings();
            if (id !== sequence.current) return;
            setSettings(next);
            if (next.linked) setLink('');
            setError('');
        } catch (e) {
            if (id === sequence.current) setError((e as Error).message);
        }
    }, []);
    useEffect(() => {
        void refresh();
        return () => { sequence.current++; };
    }, [refresh]);
    useEffect(() => {
        if (!link || busy) return;
        window.addEventListener('focus', refresh);
        return () => window.removeEventListener('focus', refresh);
    }, [link, busy, refresh]);

    async function change(action: () => Promise<SubscriptionSettings>, message: string, affectsFeed = false) {
        sequence.current++;
        setBusy(true);
        setError('');
        setNotice('');
        try {
            setSettings(await action());
            setNotice(message);
            if (affectsFeed) setRevision(n => n + 1);
            return true;
        } catch (e) {
            setError((e as Error).message);
            return false;
        } finally {
            setBusy(false);
        }
    }

    async function connect() {
        setBusy(true);
        setError('');
        try {
            setLink((await api.telegramLink()).url);
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    const load = useCallback((before: number) => api.subscriptionFeed(before), []);
    const selected = new Set(settings?.names.map(normalize));
    const term = query.trim().replace(/\s+/g, ' ');
    const options = settings?.suggestions.filter(s => !selected.has(normalize(s)) && normalize(s).includes(normalize(query))) ?? [];
    const valid = Array.from(term).length >= 2 && Array.from(term).length <= 100 && /\p{L}/u.test(term);
    const canAdd = valid && !selected.has(normalize(term));
    const add = async (name: string) => {
        if (await change(() => api.changeCompetitor(name, 'PUT'), 'Подписка добавлена', true)) setQuery('');
    };
    const address = emailDraft ?? settings?.email ?? '';

    return <div className='sub-page utility-page' data-section={section}>
        <header className='u5-page-heading'><div><h1>Подписки на новости</h1><p>Выберите, за чем следить и куда получать новые публикации.</p></div></header>
        <span className='sr-only' role='status'>{notice}</span>
        {error && <div className='sub-error' role='alert'>{error} <Button view='text' size={32} onClick={refresh}>Обновить настройки</Button></div>}
        {!settings && !error && <p role='status'>Загружаем настройки…</p>}
        {settings && <>
            <div className='sub-section-picker' role='group' aria-label='Раздел подписок'>
                {([['topics', 'Темы'], ['channels', 'Доставка'], ['feed', 'Лента']] as const).map(([id, label]) =>
                    <button key={id} type='button' aria-pressed={section === id} onClick={() => setSection(id)}>{label}</button>
                )}
            </div>
            <div className='sub-grid'>
                <section className='sub-card sub-editor' aria-labelledby='sub-topics'>
                    <h2 id='sub-topics'>Какие новости получать</h2>
                    <div className='sub-market'><Switch block checked={settings.key_news} disabled={busy}
                        label='Главные новости рынка' hint='Ставка, налоги и другие события, важные для бизнеса по всей стране.'
                        onChange={(_, {checked}) => void change(() => api.changeKeyNews(checked), checked ? 'Главные новости включены' : 'Главные новости отключены', true)}/></div>
                    <h3 id='sub-phrase-heading'>Компании и ключевые слова</h3>
                    <form className='sub-search' onSubmit={e => { e.preventDefault(); if (canAdd && !busy) void add(term); }}>
                        <Input block size={48} aria-labelledby='sub-phrase-heading' placeholder='Например, ключевая ставка' value={query}
                            maxLength={100} leftAddons={<MagnifierMIcon/>} onChange={(_, {value}) => setQuery(value)} />
                        <Button size={48} view='primary' type='submit' disabled={!canAdd || busy}>Добавить</Button>
                    </form>
                    {term && !canAdd && <p className='sub-muted'>{selected.has(normalize(term)) ? 'Вы уже подписаны на эту фразу.' : 'Введите хотя бы два символа, включая букву.'}</p>}
                    <div className='sub-options'>
                        <h4>{query.trim() ? 'Совпадения в новостях' : 'Из новостей за неделю'}</h4>
                        <div className='sub-tags'>
                            {(showAll || query.trim() ? options : options.slice(0, 6)).map(name =>
                                <Tag key={name} size={32} shape='rounded' view='outlined' disabled={busy} rightAddons={<PlusMIcon/>}
                                    aria-label={`Подписаться на ${name}`} onClick={() => void add(name)}>{name}</Tag>)}
                        </div>
                        {!options.length && !selected.has(normalize(term)) && <p className='sub-muted'>{term ? 'Совпадений среди подсказок нет. Можно добавить свою фразу.' : 'Новых подсказок пока нет. Добавьте своё слово или фразу.'}</p>}
                        {!term && options.length > 6 && <Button size={32} view='text' onClick={() => setShowAll(!showAll)}>{showAll ? 'Свернуть' : 'Показать все'}</Button>}
                    </div>
                    {settings.names.length > 0 && <div className='sub-options'><h4>Вы подписаны</h4><div className='sub-tags'>
                        {settings.names.map(name => <Tag key={name} size={32} shape='rounded' checked disabled={busy} rightAddons={<CrossMIcon/>}
                            aria-label={`Отписаться от ${name}`} onClick={() => void change(() => api.changeCompetitor(name, 'DELETE'), 'Подписка удалена', true)}>{name}</Tag>)}
                    </div></div>}
                </section>
                <section className='sub-card sub-channels' aria-labelledby='sub-channels'>
                    <h2 id='sub-channels'>Куда доставлять</h2>
                    <div className='sub-channel'><span className='sub-mark sub-mark-tg'><SendMIcon/></span><div><h3>Telegram</h3><p>{settings.linked ? 'Бот подключён' : 'Уведомления в личном чате с ботом'}</p></div></div>
                    {settings.linked ? <Button view='secondary' size={40} disabled={busy} onClick={() => void change(api.telegramUnlink, 'Telegram отключён')}>Отключить Telegram</Button>
                        : !settings.available ? <p className='sub-muted'>Бот ещё не настроен.</p>
                        : link ? <div className='sub-actions'><Button view='primary' size={40} href={link} target='_blank' rel='noreferrer'>Открыть бота и нажать «Старт»</Button>
                            <Button view='text' size={32} disabled={busy} onClick={connect}>Новая ссылка</Button></div>
                        : <Button view='secondary' size={40} disabled={busy} onClick={connect}>Подключить Telegram</Button>}
                    <div className='sub-channel sub-channel-email'><span className='sub-mark sub-mark-mail'><MailMIcon/></span><div><h3>Электронная почта</h3><p>Письмо при новой публикации по подписке</p></div></div>
                    {settings.email && emailDraft === null ? <div className='sub-email'>
                        <strong>{settings.email}</strong>
                        <div className='sub-actions'><Button view='secondary' size={32} disabled={busy} onClick={() => setEmailDraft(settings.email)}>Изменить</Button>
                        <Button view='text' size={32} disabled={busy} onClick={() => void change(api.removeSubscriptionEmail, 'Почта отключена')}>Отключить</Button></div>

                    </div> : <form className='sub-email' onSubmit={async e => { e.preventDefault(); if (await change(() => api.saveSubscriptionEmail(address.trim()), 'Адрес сохранён')) setEmailDraft(null); }}>
                        <Input block type='email' size={48} label='Адрес почты' labelView='outer' placeholder='name@company.ru' autoComplete='email' maxLength={254} required value={address} onChange={(_, {value}) => setEmailDraft(value)}/>
                        <div className='sub-actions'><Button type='submit' view='secondary' size={40} disabled={busy || !address.trim()}>Сохранить адрес</Button>
                        {settings.email && <Button view='text' size={32} onClick={() => setEmailDraft(null)}>Отмена</Button>}</div>
                    </form>}
                    {!settings.email_available && <p className='sub-note'>Почтовый сервис ещё не подключён. Адрес можно сохранить заранее.</p>}
                </section>
            </div>
            <SubscriptionFeed key={revision} load={load}/>
        </>}
    </div>;
}
