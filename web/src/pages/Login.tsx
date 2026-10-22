import { useEffect, useState } from 'react';

import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { Typography, Text } from '@alfalab/core-components/typography';
import { Spinner } from '@alfalab/core-components/spinner';

import { Brand } from '../App';
import { api, User } from '../api';

export function Login({ onLogin }: { onLogin: (login: string) => Promise<void> }) {
    const [users, setUsers] = useState<User[] | null>(null);
    const [busy, setBusy] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        api.users()
            .then(setUsers)
            .catch((e: Error) => setError(e.message));
    }, []);

    const companies = new Map<string, User[]>();
    for (const u of users ?? []) companies.set(u.company_id, [...(companies.get(u.company_id) ?? []), u]);

    return (
        <div className='login'>
            <div className='login-box'>
                <Brand />
                <Gap size={24} />
                <Typography.Title tag='h1' view='large' font='system'>
                    Вход в демо
                </Typography.Title>
                <Gap size={8} />
                <Text view='primary-medium' color='secondary' tag='p' defaultMargins={false}>
                    Выберите пользователя. Компании обезличены и показаны по виду деятельности. У одной компании
                    несколько людей с разными ролями — у каждого своя лента.
                </Text>
                <Gap size={24} />
                {error && (
                    <Text view='primary-medium' color='negative'>
                        {error}
                    </Text>
                )}
                {!users && !error && <Spinner preset={24} visible={true} />}
                {[...companies.values()].map((list) => (
                    <div className='card' key={list[0].company_id} style={{ marginBottom: 'var(--gap-16)' }}>
                        <Text view='primary-medium' weight='medium' tag='div'>
                            {list[0].company}
                        </Text>
                        <Text view='primary-small' color='secondary' tag='div'>
                            {list[0].region}
                        </Text>
                        <Gap size={12} />
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 'var(--gap-8)' }}>
                            {list.map((u) => (
                                <Button
                                    key={u.login}
                                    view='secondary'
                                    size={40}
                                    loading={busy === u.login}
                                    onClick={async () => {
                                        setBusy(u.login);
                                        try {
                                            await onLogin(u.login);
                                        } catch (e) {
                                            setError((e as Error).message);
                                            setBusy(null);
                                        }
                                    }}
                                >
                                    {u.role_title}
                                </Button>
                            ))}
                        </div>
                    </div>
                ))}
            </div>
        </div>
    );
}
