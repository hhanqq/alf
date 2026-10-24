import { createContext, ReactNode, useCallback, useContext, useEffect, useState } from 'react';

import { Badge } from '@alfalab/core-components/badge';
import { Circle } from '@alfalab/core-components/icon-view/circle';
import { IconButton } from '@alfalab/core-components/icon-button';
import { Notification } from '@alfalab/core-components/notification';
import { Spinner } from '@alfalab/core-components/spinner';
import { Status } from '@alfalab/core-components/status';
import { Text } from '@alfalab/core-components/typography';
import { AlfaBankLogoMIcon } from '@alfalab/icons-logotype/AlfaBankLogoMIcon';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { NavigationChatMIcon } from '@alfalab/icons-glyph/NavigationChatMIcon';
import { OfficeMIcon } from '@alfalab/icons-glyph/OfficeMIcon';
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import { BellMIcon } from '@alfalab/icons-glyph/BellMIcon';
import { LogOutMIcon } from '@alfalab/icons-glyph/LogOutMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';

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

/** Логотип как в Альфа-Бизнесе: белая «А» на красной плашке и название продукта. */
export function Brand() {
    return (
        <a className='brand' href='#/'>
            <span className='brand-mark'>
                <AlfaBankLogoMIcon width={28} height={28} color='#fff' />
            </span>
            <Text view='primary-large' weight='bold'>
                Альфа-Бизнес
            </Text>
        </a>
    );
}

/** Инициалы для аватара: первые буквы двух первых слов. */
function initialsOf(s: string): string {
    return s
        .replace(/[«»"]/g, '')
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((w) => w[0])
        .join('')
        .toUpperCase();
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
                onLogin={async (login, password) => {
                    await api.login(login, password);
                    window.location.hash = '#/';
                    setState('loading');
                    await load();
                }}
            />
        );
    }

    const fresh = feed.filter((f) => !f.insight_id).length;
    const session: Session = { me, profile, feed, reloadFeed, notify };
    const chatTarget = feed.find((f) => f.insight_id) ?? feed[0];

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
                            badge={
                                <Status color='red' view='contrast' size={20} shape='rounded'>
                                    новое
                                </Status>
                            }
                        >
                            Новости для бизнеса
                        </MenuItem>
                        <MenuItem href='#/profile' current={page === 'profile'} icon={<OfficeMIcon />}>
                            Профиль компании
                        </MenuItem>
                        <hr className='menu-divider' />
                        <MenuItem href='#/metrics' current={page === 'metrics'} icon={<ChartLineAscMIcon />}>
                            Качество сервиса
                        </MenuItem>
                    </nav>
                    <div className='sidebar-foot'>
                        <BookOpenCheckMIcon color='var(--color-light-text-tertiary)' />
                        <Text view='primary-small' color='tertiary'>
                            Демо на обезличенных данных кейса
                        </Text>
                    </div>
                </aside>
                <div className='main'>
                    <header className='topbar'>
                        <div className='topbar-bell'>
                            <IconButton
                                icon={BellMIcon}
                                size={40}
                                href='#/news'
                                aria-label={`Новые события без разбора: ${fresh}`}
                            />
                            {fresh > 0 && <Badge view='count' content={fresh} size='m' className='topbar-bell-badge' />}
                        </div>
                        <div className='company-switch'>
                            <span className='company-logo' aria-hidden='true'>
                                {initialsOf(me.company)}
                            </span>
                            <div className='company-switch-text'>
                                <Text view='primary-small' weight='medium' tag='div' className='ellipsis'>
                                    {me.company}
                                </Text>
                                <Text view='primary-small' color='secondary' tag='div' className='ellipsis'>
                                    {me.region}
                                </Text>
                            </div>
                        </div>
                        <div className='user-pill'>
                            <Circle size={32} backgroundColor='#fff'>
                                <Text view='primary-small' weight='medium' color='primary'>
                                    {initialsOf(me.role_title)}
                                </Text>
                            </Circle>
                            <Text view='primary-small' weight='medium' className='user-pill-name'>
                                {me.role_title}
                            </Text>
                        </div>
                        <IconButton icon={LogOutMIcon} size={40} onClick={logout} aria-label='Сменить пользователя' />
                    </header>
                    <main className='page'>
                        {page === 'news' && <News storyId={arg ? Number(arg) : undefined} />}
                        {page === 'profile' && <CompanyProfile />}
                        {page === 'metrics' && <Metrics />}
                        {!['news', 'profile', 'metrics'].includes(page) && <Home />}
                    </main>
                </div>
            </div>
            {chatTarget && page !== 'news' && (
                <a className='chat-fab' href={`#/news/${chatTarget.story_id}`} aria-label='Спросить аналитику о главном событии'>
                    <NavigationChatMIcon />
                    {fresh > 0 && <Badge view='count' content={fresh} size='m' className='chat-fab-badge' />}
                </a>
            )}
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

/** Пункт меню как в Альфа-Бизнесе: контурная иконка, текст, выбранный раздел на сером фоне. */
function MenuItem(props: { href: string; current: boolean; icon: ReactNode; badge?: ReactNode; children: ReactNode }) {
    return (
        <a className='menu-item' href={props.href} aria-current={props.current ? 'page' : undefined}>
            <span className='menu-item-icon'>{props.icon}</span>
            <Text view='primary-medium' className='menu-item-text'>
                {props.children}
            </Text>
            {props.badge}
        </a>
    );
}
