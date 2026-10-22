import { Amount } from '@alfalab/core-components/amount';
import { Button } from '@alfalab/core-components/button';
import { Gap } from '@alfalab/core-components/gap';
import { PureCell } from '@alfalab/core-components/pure-cell';
import { Typography, Text } from '@alfalab/core-components/typography';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { ArrowDownMIcon } from '@alfalab/icons-glyph/ArrowDownMIcon';
import { ArrowUpMIcon } from '@alfalab/icons-glyph/ArrowUpMIcon';

import { useSession } from '../App';
import { FeedItem } from '../api';
import { capitalize } from '../format';

/** Почему событие важно — главный фактор и его причина из профиля. */
export function whyLine(item: FeedItem): string {
    const m = item.relevance.matched[0];
    if (m) return `${capitalize(m.title)}: ${m.reasons[0]}`;
    return item.relevance.reasons[0] ?? 'Близко к профилю вашей компании';
}

export function Home() {
    const { me, profile, feed } = useSession();
    const f = profile.features;
    const base = Math.max(f.revenue_rub, 1e9);
    // Счета условные (мок интернет-банка); платежи — реальные контрагенты из данных кейса.
    const accounts: [string, number][] = [
        ['Расчётный счёт', base * 0.011],
        ['Транзитный валютный счёт', base * 0.0009],
        ['Депозит', f.products.includes('deposit') ? base * 0.02 : 0],
    ];
    const payments = [
        ...f.suppliers.slice(0, 3).map((c) => ({ who: `Поставщик ${c.id}`, what: c.okved_name, sum: -c.amount_rub / 12 })),
        ...f.customers.slice(0, 2).map((c) => ({ who: `Покупатель ${c.id}`, what: c.okved_name, sum: c.amount_rub / 12 })),
    ];
    const top = feed.slice(0, 3);

    return (
        <>
            <Typography.Title tag='h1' view='medium' font='system'>
                Добрый день
            </Typography.Title>
            <Text view='primary-medium' color='secondary' tag='div'>
                {me.role_title}, {me.company}
            </Text>
            <Gap size={24} />
            <div className='home'>
                <div>
                    <div className='accounts'>
                        {accounts.map(([name, value]) => (
                            <div className='card' key={name}>
                                <Text view='primary-small' color='secondary' tag='div'>
                                    {name}
                                </Text>
                                <Gap size={8} />
                                <Amount
                                    value={Math.round(value) * 100}
                                    minority={100}
                                    currency='RUB'
                                    fontWeight='bold'
                                    view='default'
                                />
                            </div>
                        ))}
                    </div>
                    <Gap size={24} />
                    <section className='card'>
                        <Typography.Title tag='h2' view='xsmall' font='system'>
                            Последние платежи
                        </Typography.Title>
                        <Gap size={8} />
                        {payments.length === 0 && (
                            <Text view='primary-small' color='secondary'>
                                Платежей нет
                            </Text>
                        )}
                        {payments.map((p) => (
                            <div className='list-row' key={p.who}>
                                <PureCell verticalPadding='default'>
                                    <PureCell.Graphics verticalAlign='center'>
                                        {p.sum < 0 ? <ArrowUpMIcon /> : <ArrowDownMIcon />}
                                    </PureCell.Graphics>
                                    <PureCell.Content>
                                        <PureCell.Main>
                                            <CellTitle title={p.who} subtitle={p.what || 'отрасль неизвестна'} />
                                        </PureCell.Main>
                                        <PureCell.Addon verticalAlign='center'>
                                            <Amount
                                                value={Math.round(p.sum) * 100}
                                                minority={100}
                                                currency='RUB'
                                                showPlus={true}
                                                fontWeight='medium'
                                                className={p.sum > 0 ? 'positive' : undefined}
                                            />
                                        </PureCell.Addon>
                                    </PureCell.Content>
                                </PureCell>
                            </div>
                        ))}
                    </section>
                </div>
                <section className='card entry' aria-labelledby='entry-title'>
                    <div style={{ display: 'flex', gap: 'var(--gap-12)', alignItems: 'center' }}>
                        <NavigationNewsMIcon color='var(--color-light-accent-primary)' />
                        <Typography.Title tag='h2' view='xsmall' font='system' color='accent'>
                            <span id='entry-title'>Что важно для вашего бизнеса</span>
                        </Typography.Title>
                    </div>
                    <Gap size={8} />
                    <Text view='primary-small' color='secondary' tag='div'>
                        События, отобранные под профиль компании и вашу роль, с разбором и позицией Альфа-Банка.
                    </Text>
                    <Gap size={8} />
                    {top.length === 0 && (
                        <Text view='primary-small' color='secondary' tag='p'>
                            Пока нет событий для вашей компании. Лента обновляется каждые 10 минут.
                        </Text>
                    )}
                    {top.map((it) => (
                        <div className='list-row' key={it.story_id}>
                            <PureCell verticalPadding='default' href={`#/news/${it.story_id}`}>
                                <PureCell.Content>
                                    <PureCell.Main>
                                        <CellTitle title={it.title} subtitle={whyLine(it)} />
                                    </PureCell.Main>
                                </PureCell.Content>
                            </PureCell>
                        </div>
                    ))}
                    <Gap size={16} />
                    <Button view='primary' size={48} block={true} href='#/news'>
                        Все новости для бизнеса
                    </Button>
                </section>
            </div>
        </>
    );
}

/** Заголовок и подзаголовок строки списка. В PureCell.Text проп value — значение справа, а не подпись. */
function CellTitle({ title, subtitle }: { title: string; subtitle?: string }) {
    return (
        <>
            <Text view='component-primary' tag='div'>
                {title}
            </Text>
            {subtitle && (
                <Text view='primary-small' color='secondary' tag='div'>
                    {subtitle}
                </Text>
            )}
        </>
    );
}
