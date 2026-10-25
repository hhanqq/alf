import { FormEvent, useEffect, useRef, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { Input } from '@alfalab/core-components/input';
import { PureCell } from '@alfalab/core-components/pure-cell';
import { Typography, Text } from '@alfalab/core-components/typography';
import { Spinner } from '@alfalab/core-components/spinner';

import { Brand } from '../App';
import { api, User } from '../api';

/** Окно авторизации: тестовые логин и пароль для жюри указаны в README. */
export function Login({ onLogin, notice }: { notice?: string; onLogin: (login: string, password: string) => Promise<void> }) {
    const [users, setUsers] = useState<User[] | null>(null);
    const [login, setLogin] = useState('');
    const [password, setPassword] = useState('');
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const passwordRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        api.users()
            .then(setUsers)
            .catch(() => setUsers([]));
    }, []);

    const submit = async (e: FormEvent) => {
        e.preventDefault();
        if (!login.trim() || !password) {
            setError('Введите логин и пароль');
            return;
        }
        setBusy(true);
        setError(null);
        try {
            await onLogin(login.trim(), password);
        } catch (err) {
            setError((err as Error).message);
            setBusy(false);
        }
    };

    const companies = new Map<string, User[]>();
    for (const u of users ?? []) companies.set(u.company_id, [...(companies.get(u.company_id) ?? []), u]);

    return (
        <div className='login'>
            <div className='login-box'>
                <Brand />
                <Gap size={24} />
                <div className='login-grid'>
                <section className='hero login-hero' aria-label='О сервисе'>
                    <div>
                        <Text view='primary-medium' className='hero-muted' tag='div'>
                            Новости для бизнеса
                        </Text>
                        <Gap size={8} />
                        <Typography.Title tag='div' view='small' font='styrene' color='primary-inverted'>
                            Что в новостях важно именно вашей компании
                        </Typography.Title>
                        <Gap size={12} />
                        <Text view='primary-medium' className='hero-muted' tag='p' defaultMargins={false}>
                            Главные события, их связь с вашей компанией и разбор по источникам.
                        </Text>
                    </div>
                </section>
                <div className='card'>
                    <Typography.Title tag='h1' view='xsmall' font='styrene'>
                        Вход в интернет-банк
                    </Typography.Title>
                    <Gap size={16} />
                    {notice && <p className='login-session-notice' role='status'>{notice}</p>}
                    <form onSubmit={submit} noValidate={true}>
                        <Input
                            block={true}
                            size={56}
                            label='Логин'
                            value={login}
                            autoComplete='username'
                            onChange={(_, { value }) => setLogin(value)}
                        />
                        <Gap size={12} />
                        <Input
                            block={true}
                            size={56}
                            label='Пароль'
                            type='password'
                            value={password}
                            ref={passwordRef}
                            autoComplete='current-password'
                            onChange={(_, { value }) => setPassword(value)}
                            error={error ?? undefined}
                        />
                        <Gap size={16} />
                        <Button view='primary' size={56} block={true} type='submit' loading={busy}>
                            Войти
                        </Button>
                    </form>
                </div>
                </div>
                <Gap size={32} />
                <Typography.Title tag='h2' view='xsmall' font='styrene'>
                    Демо-пользователи
                </Typography.Title>
                <Text view='primary-small' color='secondary' tag='p' defaultMargins={false}>
                    Нажмите на пользователя, чтобы подставить логин. Пароль для всех демо-учёток — в README, раздел
                    «Тестовые учётные записи». Компании обезличены и показаны по виду деятельности; у одной компании
                    несколько людей с разными ролями, у каждого своя лента.
                </Text>
                <Gap size={12} />
                {!users && <Spinner preset={24} visible={true} />}
                <div className='login-users'>
                {[...companies.values()].map((list) => (
                    <div className='card login-company' key={list[0].company_id}>
                        <Text view='primary-small' color='secondary' tag='div' style={{ padding: 'var(--gap-8) 0 0' }}>
                            {list[0].company}, {list[0].region}
                        </Text>
                        {list.map((u) => (
                            <PureCell
                                key={u.login}
                                className='u5-login-user'
                                verticalPadding='compact'
                                onClick={() => {
                                    setLogin(u.login);
                                    setError(null);
                                    passwordRef.current?.focus();
                                }}
                            >
                                <PureCell.Content>
                                    <PureCell.Main className='u5-login-user-main'>
                                        <div className='u5-login-user-content'>
                                        <Text view='component-primary' tag='div'>
                                            {u.role_title}
                                        </Text>
                                        <Text className='u5-login-user-login' view='primary-small' color='secondary' style={{ fontFamily: 'monospace' }}>
                                            {u.login}
                                        </Text>
                                        </div>
                                    </PureCell.Main>
                                </PureCell.Content>
                            </PureCell>
                        ))}
                    </div>
                ))}
                </div>
            </div>
        </div>
    );
}
