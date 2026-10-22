import { createContext, useCallback, useContext, useEffect, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Notification } from '@alfalab/core-components/notification';
import { Text } from '@alfalab/core-components/typography';
import { Spinner } from '@alfalab/core-components/spinner';
import { Badge } from '@alfalab/core-components/badge';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { NavigationPaymentMIcon } from '@alfalab/icons-glyph/NavigationPaymentMIcon';
import { DocumentLinesMIcon } from '@alfalab/icons-glyph/DocumentLinesMIcon';
import { UsersGroupMIcon } from '@alfalab/icons-glyph/UsersGroupMIcon';
import { BankMIcon } from '@alfalab/icons-glyph/BankMIcon';
import { RubMIcon } from '@alfalab/icons-glyph/RubMIcon';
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

    return (
        <SessionContext.Provider value={session}>
            <div className='shell'>
                <aside className='sidebar' aria-label='Разделы интернет-банка'>
                    <a className='brand' href='#/' style={{ color: 'inherit', textDecoration: 'none' }}>
                        <span className='brand-mark' aria-hidden='true'>
                            А
                        </span>
                        <Text view='primary-large' weight='bold' color='primary-inverted'>
                            Бизнес
                        </Text>
                        <Text view='primary-small' color='secondary-inverted'>
                            демо
                        </Text>
                    </a>
                    <nav className='menu'>
                        <MenuLink href='#/' current={page === ''} icon={<NavigationHomeMIcon />} title='Главная' />
                        <MenuLink
                            href='#/news'
                            current={page === 'news'}
                            icon={<NavigationNewsMIcon />}
                            title='Новости для бизнеса'
                            className='news'
                            badge={fresh > 0 ? <Badge view='count' content={fresh} size='m' /> : undefined}
                        />
                        <MockItem icon={<BankMIcon />} title='Счета и выписки' />
                        <MockItem icon={<NavigationPaymentMIcon />} title='Платежи' />
                        <MockItem icon={<UsersGroupMIcon />} title='Зарплатный проект' />
                        <MockItem icon={<RubMIcon />} title='Кредиты и гарантии' />
                        <MockItem icon={<DocumentLinesMIcon />} title='ВЭД и валюта' />
                        <MenuLink
                            href='#/profile'
                            current={page === 'profile'}
                            icon={<OfficeMIcon />}
                            title='Профиль компании'
                        />
                        <MenuLink
                            href='#/metrics'
                            current={page === 'metrics'}
                            icon={<ChartLineAscMIcon />}
                            title='Качество сервиса'
                        />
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
                        <Button view='secondary' size={40} rightAddons={<LogOutMIcon />} onClick={logout}>
                            {me.role_title}
                        </Button>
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
                title={note?.title}
                onClose={() => setNote(null)}
                onCloseTimeout={() => setNote(null)}
                autoCloseDelay={4000}
            >
                {note?.text}
            </Notification>
            )}
        </SessionContext.Provider>
    );
}

function MenuLink(props: {
    href: string;
    current: boolean;
    icon: React.ReactNode;
    title: string;
    className?: string;
    badge?: React.ReactNode;
}) {
    return (
        <a
            href={props.href}
            className={`menu-item ${props.className ?? ''}`}
            aria-current={props.current ? 'page' : undefined}
        >
            {props.icon}
            <span className='grow'>{props.title}</span>
            {props.badge}
        </a>
    );
}

function MockItem(props: { icon: React.ReactNode; title: string }) {
    return (
        <span className='menu-item mock' aria-disabled='true' title='В демо не реализовано'>
            {props.icon}
            <span className='grow'>{props.title}</span>
        </span>
    );
}
