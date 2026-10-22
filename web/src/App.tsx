import { createContext, ReactNode, useCallback, useContext, useEffect, useState } from 'react';

import { Badge } from '@alfalab/core-components/badge';
import { Button } from '@alfalab/core-components/button';
import { Circle } from '@alfalab/core-components/icon-view/circle';
import { Notification } from '@alfalab/core-components/notification';
import { Spinner } from '@alfalab/core-components/spinner';
import { Text } from '@alfalab/core-components/typography';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { OfficeMIcon } from '@alfalab/icons-glyph/OfficeMIcon';
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import { LogOutMIcon } from '@alfalab/icons-glyph/LogOutMIcon';

import { api, FeedItem, Profile, UnauthorizedError, User } from './api';
import { Login } from './pages/Login';
import { Home } from './pages/Home';
import { News } from './pages/News';
import { CompanyProfile } from './pages/CompanyProfile';
import { Metrics } from './pages/Metrics';

export interface Session {
    me: User;
    profile: Profile;
    feed: FeedItem[];
    reloadFeed: () => Promise<void>;
    notify: (title: string, text?: string) => void;
}

const SessionContext = createContext<Session | null>(null);

export function useSession(): Session {
    const s = useContext(SessionContext);
    if (!s) throw new Error('session is not loaded');
    return s;
}

/** Маршрут из hash: #/news/12 → ['news', '12']. */
function useRoute(): [string, string | undefined] {
    const parse = () => {
        const [, page = '', arg] = window.location.hash.split('/');
        return [page, arg] as [string, string | undefined];
    };
    const [route, setRoute] = useState(parse);
    useEffect(() => {
        const on = () => setRoute(parse());
        window.addEventListener('hashchange', on);
        return () => window.removeEventListener('hashchange', on);
    }, []);
    return route;
}

/** Логотип Альфа-Банка и название продукта — как в шапке интернет-банка. */
export function Brand() {
    return (
        <a className='brand' href='#/'>
            <AlfaBankLogoMIcon width={40} height={40} color='var(--color-light-accent-primary)' />
            <Text view='primary-large' weight='bold'>
                Альфа-Бизнес
            </Text>
        </a>
    );
}

export function App() {
    const [state, setState] = useState<'loading' | 'login' | 'ready'>('loading');
    const [me, setMe] = useState<User | null>(null);
    const [profile, setProfile] = useState<Profile | null>(null);
    const [feed, setFeed] = useState<FeedItem[]>([]);
    const [error, setError] = useState<string | null>(null);
    const [note, setNote] = useState<{ title: string; text?: string } | null>(null);
    const [page, arg] = useRoute();

    const load = useCallback(async () => {
        try {
            const user = await api.me();
            const [p, f] = await Promise.all([api.profile(), api.feed(30)]);
            setMe(user);
            setProfile(p);
            setFeed(f);
            setState('ready');
        } catch (e) {
            if (e instanceof UnauthorizedError) setState('login');
            else setError((e as Error).message);
        }
    }, []);

    useEffect(() => {
        load();
    }, [load]);

    const reloadFeed = useCallback(async () => setFeed(await api.feed(30)), []);
    const notify = useCallback((title: string, text?: string) => setNote({ title, text }), []);

    const logout = async () => {
        await api.logout().catch(() => undefined);
        setMe(null);
        setState('login');
    };

    if (error) {
        return (
            <div className='login'>
                <Text view='primary-medium' color='negative'>
                    {error}
                </Text>
            </div>
        );
    }
    if (state === 'loading') {
        return (
            <div className='login'>
                <Spinner preset={48} visible={true} />
            </div>
        );
    }
    if (state === 'login' || !me || !profile) {
        return (
            <Login
                onLogin={async (login) => {
                    await api.login(login);
                    window.location.hash = '#/';
                    setState('loading');
                    await load();
                }}
            />
        );
    }

    const fresh = feed.filter((f) => !f.insight_id).length;
    const session: Session = { me, profile, feed, reloadFeed, notify };
    const initials = me.role_title
        .split(' ')
        .slice(0, 2)
        .map((w) => w[0])
        .join('')
        .toUpperCase();

    return (
        <SessionContext.Provider value={session}>
            <div className='shell'>
                <aside className='sidebar' aria-label='Разделы интернет-банка'>
                    <Brand />
                    <nav className='menu'>
                        <MenuItem href='#/' current={page === ''} icon={<NavigationHomeMIcon />}>
                            Главная
                        </MenuItem>
                        <MenuItem
                            href='#/news'
                            current={page === 'news'}
                            icon={<NavigationNewsMIcon />}
                            badge={fresh > 0 ? <Badge view='count' content={fresh} size='m' /> : undefined}
                        >
                            Новости для бизнеса
                        </MenuItem>
                        <MenuItem href='#/profile' current={page === 'profile'} icon={<OfficeMIcon />}>
                            Профиль компании
                        </MenuItem>
                        <MenuItem href='#/metrics' current={page === 'metrics'} icon={<ChartLineAscMIcon />}>
                            Качество сервиса
                        </MenuItem>
                    </nav>
                </aside>
                <div className='main'>
                    <header className='topbar'>
                        <div className='topbar-company'>
                            <Text view='primary-medium' weight='bold' tag='div' className='ellipsis'>
                                {me.company}
                            </Text>
                            <Text view='primary-small' color='secondary' tag='div'>
                                {me.region}, {me.company_id}
                            </Text>
                        </div>
                        <div className='topbar-user'>
                            <Circle size={40} backgroundColor='var(--color-light-neutral-translucent-100)'>
                                <Text view='primary-small' weight='bold'>
                                    {initials}
                                </Text>
                            </Circle>
                            <div className='topbar-user-name'>
                                <Text view='primary-small' weight='medium' tag='div'>
                                    {me.role_title}
                                </Text>
                                <Text view='primary-small' color='secondary' tag='div'>
                                    демо-пользователь
                                </Text>
                            </div>
                            <Button view='transparent' size={40} leftAddons={<LogOutMIcon />} onClick={logout}>
                                Сменить
                            </Button>
                        </div>
                    </header>
                    <main className='page'>
                        {page === 'news' && <News storyId={arg ? Number(arg) : undefined} />}
                        {page === 'profile' && <CompanyProfile />}
                        {page === 'metrics' && <Metrics />}
                        {!['news', 'profile', 'metrics'].includes(page) && <Home />}
                    </main>
                </div>
            </div>
            {note && (
                <Notification
                    visible={true}
                    badge='positive-checkmark'
                    title={note.title}
                    onClose={() => setNote(null)}
                    onCloseTimeout={() => setNote(null)}
                    autoCloseDelay={4000}
                >
                    {note.text}
                </Notification>
            )}
        </SessionContext.Provider>
    );
}

/** Пункт меню — кнопка UI-кита: выбранный раздел подсвечен, остальные прозрачные. */
function MenuItem(props: { href: string; current: boolean; icon: ReactNode; badge?: ReactNode; children: ReactNode }) {
    return (
        <Button
            href={props.href}
            view={props.current ? 'secondary' : 'transparent'}
            size={48}
            block={true}
            leftAddons={props.icon}
            rightAddons={props.badge}
            className='menu-item'
            aria-current={props.current ? 'page' : undefined}
        >
            {props.children}
        </Button>
    );
}
