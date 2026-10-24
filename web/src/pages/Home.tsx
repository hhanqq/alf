import { ReactNode, useEffect, useState } from 'react';

import { Amount } from '@alfalab/core-components/amount';
import { Badge } from '@alfalab/core-components/badge';
import { Button } from '@alfalab/core-components/button';
import { CircularProgressBar } from '@alfalab/core-components/circular-progress-bar';
import { Gap } from '@alfalab/core-components/gap';
import { Circle } from '@alfalab/core-components/icon-view/circle';
import { SuperEllipse } from '@alfalab/core-components/icon-view/super-ellipse';
import { PureCell } from '@alfalab/core-components/pure-cell';
import { Status } from '@alfalab/core-components/status';
import { Tab, Tabs } from '@alfalab/core-components/tabs';
import { Typography, Text } from '@alfalab/core-components/typography';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';
import { NavigationChatMIcon } from '@alfalab/icons-glyph/NavigationChatMIcon';
import { OfficeMIcon } from '@alfalab/icons-glyph/OfficeMIcon';
import { ChartLineAscMIcon } from '@alfalab/icons-glyph/ChartLineAscMIcon';
import { ArrowDownMIcon } from '@alfalab/icons-glyph/ArrowDownMIcon';
import { ArrowUpMIcon } from '@alfalab/icons-glyph/ArrowUpMIcon';
import { ChevronRightMIcon } from '@alfalab/icons-glyph/ChevronRightMIcon';
import { LightningMIcon } from '@alfalab/icons-glyph/LightningMIcon';
import { DocumentCheckmarkMIcon } from '@alfalab/icons-glyph/DocumentCheckmarkMIcon';
import { BookOpenCheckMIcon } from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import { MagnifierMIcon } from '@alfalab/icons-glyph/MagnifierMIcon';

import { useSession } from '../App';
import { api, FeedItem } from '../api';
import { Market } from '../components/Market';
import { ActionButton, EventIcon } from '../components/Page';
import { capitalize, EVENT_TYPES, fmtDateTime, fmtNum } from '../format';

/** Почему событие важно — главный фактор и его причина из профиля. */
export function whyLine(item: FeedItem): string {
    const m = item.relevance.matched[0];
    if (m) return `${capitalize(m.title)}: ${m.reasons[0]}`;
    return item.relevance.reasons[0] ?? 'Близко к профилю вашей компании';
}

/** Заголовок и подпись строки списка. В PureCell.Text проп value — значение справа, а не подпись. */
export function CellTitle({ title, subtitle }: { title: string; subtitle?: string }) {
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


const TABS = [
    { id: 'summary', title: 'Сводка' },
    { id: 'market', title: 'Рынок' },
    { id: 'payments', title: 'Контрагенты' },
];

export function Home() {
    const { me, profile, feed } = useSession();
    const [tab, setTab] = useState('summary');
    const top = feed[0];
    const fresh = feed.filter((f) => !f.insight_id).length;
    const ready = feed.length - fresh;
    const confirmed = feed.filter((f) => f.sources > 1).length;
    const mainExposure = profile.exposures[0];
    const onMain = mainExposure
        ? feed.filter((f) => f.relevance.matched.some((m) => m.factor === mainExposure.factor)).length
        : 0;

    return (
        <>
            <h1 className='sr-only'>Главная</h1>
            <div className='actions'>
                <ActionButton href='#/news' icon={<NavigationNewsMIcon />}>
                    Новости для бизнеса
                </ActionButton>
                {top && (
                    <ActionButton href={`#/news/${top.story_id}`} icon={<NavigationChatMIcon />}>
                        Спросить аналитику
                    </ActionButton>
                )}
                <ActionButton href='#/profile' icon={<OfficeMIcon />}>
                    Профиль компании
                </ActionButton>
                <ActionButton href='#/metrics' icon={<ChartLineAscMIcon />}>
                    Качество сервиса
                </ActionButton>
            </div>
            <Gap size={16} />

            <section className='hero' aria-label='Сводка влияния новостей'>
                <div className='hero-summary'>
                    <Text view='primary-medium' className='hero-muted' tag='div'>
                        Событий под ваш профиль
                    </Text>
                    <div className='hero-number'>
                        {feed.length}
                        <span> в ленте</span>
                    </div>
                    <Text view='primary-small' className='hero-muted' tag='div'>
                        Отобраны для роли «{me.role_title}» из {profile.exposures.length} факторов чувствительности
                    </Text>
                    <Gap size={16} />
                    <div className='hero-chips'>
                        {profile.exposures.slice(0, 3).map((e) => (
                            <span className='hero-chip' key={e.factor}>
                                {capitalize(e.title)}
                            </span>
                        ))}
                        {profile.exposures.length > 3 && (
                            <span className='hero-chip hero-chip-more'>+{profile.exposures.length - 3}</span>
                        )}
                    </div>
                    <Gap size={16} />
                    <Status color='green' view='contrast' size={24} shape='rounded'>
                        профиль компании построен
                    </Status>
                    <div className='hero-tiles'>
                        <a className='hero-tile' href='#/profile'>
                            <OfficeMIcon />
                            <Text view='primary-small' tag='div'>
                                Как мы видим компанию
                            </Text>
                        </a>
                        <a className='hero-tile' href='#/metrics'>
                            <BookOpenCheckMIcon />
                            <Text view='primary-small' tag='div'>
                                Как отбираем события
                            </Text>
                        </a>
                    </div>
                </div>

                <div className='hero-panel'>
                    <Typography.Title tag='h2' view='xsmall' font='styrene' color='primary-inverted'>
                        Что в работе
                    </Typography.Title>
                    <Gap size={8} />
                    <HeroRow href='#/news' icon={<LightningMIcon />} title='Новые события без разбора' count={fresh} />
                    <HeroRow href='#/news' icon={<DocumentCheckmarkMIcon />} title='Готовые разборы' count={ready} muted={true} />
                    <HeroRow
                        href='#/news'
                        icon={<MagnifierMIcon />}
                        title='Подтверждены несколькими источниками'
                        count={confirmed}
                        muted={true}
                    />
                    {mainExposure && (
                        <HeroRow
                            href='#/profile'
                            icon={<ChartLineAscMIcon />}
                            title={`Про главный фактор: ${mainExposure.title}`}
                            count={onMain}
                            muted={true}
                        />
                    )}
                </div>

                {top ? (
                    <a className='hero-promo' href={`#/news/${top.story_id}`}>
                        <Status color='red' view='contrast' size={20} shape='rounded'>
                            главное сегодня
                        </Status>
                        <Gap size={12} />
                        <Text view='primary-large' weight='medium' tag='div' className='clamp-3'>
                            {top.title}
                        </Text>
                        <Gap size={8} />
                        <Text view='primary-small' tag='div' className='hero-muted clamp-3'>
                            {whyLine(top)}
                        </Text>
                        <span className='hero-promo-art' aria-hidden='true'>
                            <EventIcon type={top.event_type} />
                        </span>
                        <span className='hero-promo-cta'>
                            {top.insight_id ? 'Открыть разбор' : 'Разобрать с AI'}
                            <ChevronRightMIcon />
                        </span>
                    </a>
                ) : (
                    <div className='hero-promo'>
                        <Text view='primary-medium' tag='div'>
                            Подходящих событий пока нет. Лента обновляется каждые 10 минут.
                        </Text>
                    </div>
                )}

                <div className='hero-links'>
                    <a href='#/profile'>Профиль компании</a>
                    <a href='#/news'>Все события</a>
                </div>
            </section>

            <Gap size={32} />
            <Tabs
                selectedId={tab}
                onChange={(_, { selectedId }) => setTab(String(selectedId))}
                textStyle='headline-small'
                size='xl'
                className='home-tabs'
            >
                {TABS.map((t) => (
                    <Tab key={t.id} id={t.id} title={t.title} />
                ))}
            </Tabs>
            <Gap size={20} />

            {tab === 'summary' && (
                <div className='widgets'>
                    <ActiveInsights feed={feed} />
                    <SensitivityGauge />
                    <Rates />
                    <Stories feed={feed} />
                </div>
            )}
            {tab === 'market' && (
                <section className='card'>
                    <Market currencies={profile.features.assumed_currencies} />
                    <Gap size={12} />
                    <Text view='primary-small' color='secondary' tag='div'>
                        Данные Банка России и прогнозы из аналитики Альфа-Банка. Валюты подобраны по странам внешней
                        торговли компании.
                    </Text>
                </section>
            )}
            {tab === 'payments' && <Payments />}
        </>
    );
}

function HeroRow(props: { href: string; icon: ReactNode; title: string; count: number; muted?: boolean }) {
    return (
        <a className='hero-row' href={props.href}>
            <span className='hero-row-icon'>{props.icon}</span>
            <Text view='primary-medium' className='hero-row-title'>
                {props.title}
            </Text>
            {props.count > 0 && (
                <Badge
                    view='count'
                    content={props.count}
                    size='l'
                    className={props.muted ? 'hero-row-count-muted' : undefined}
                />
            )}
            <ChevronRightMIcon className='hero-row-chevron' />
        </a>
    );
}

/** Аналог «Активных заявок»: события ленты с готовностью разбора и значимостью. */
function ActiveInsights({ feed }: { feed: FeedItem[] }) {
    const list = feed.slice(0, 4);
    return (
        <section className='card widget widget-main'>
            <div className='widget-head'>
                <Typography.Title tag='h2' view='xsmall' font='styrene'>
                    Разборы для вас
                </Typography.Title>
                <Text view='primary-large' color='secondary'>
                    {feed.length}
                </Text>
            </div>
            <Gap size={8} />
            {list.length === 0 && (
                <Text view='primary-small' color='secondary' tag='p'>
                    Пока нет событий для вашей компании. Лента обновляется каждые 10 минут.
                </Text>
            )}
            {list.map((it) => {
                const pct = Math.round(it.score * 100);
                return (
                    <PureCell key={it.story_id} verticalPadding='default' href={`#/news/${it.story_id}`}>
                        <PureCell.Graphics verticalAlign='top'>
                            <SuperEllipse size={48} backgroundColor='var(--color-light-base-bg-secondary)'>
                                <EventIcon type={it.event_type} />
                            </SuperEllipse>
                        </PureCell.Graphics>
                        <PureCell.Content>
                            <PureCell.Main>
                                <Text view='primary-small' color='secondary' tag='div'>
                                    {EVENT_TYPES[it.event_type] ?? 'Событие'}
                                </Text>
                                <Text view='component-primary' weight='medium' tag='div' className='clamp-2'>
                                    {it.title}
                                </Text>
                                <Gap size={8} />
                                {it.insight_id ? (
                                    <Status color='green' view='soft' size={20} shape='rounded'>
                                        разбор готов
                                    </Status>
                                ) : (
                                    <Status color='orange' view='soft' size={20} shape='rounded'>
                                        ждёт разбора
                                    </Status>
                                )}
                            </PureCell.Main>
                            <PureCell.Addon verticalAlign='center'>
                                <div className='score-ring'>
                                    <CircularProgressBar
                                        value={pct}
                                        size={48}
                                        title={String(pct)}
                                        view='negative'
                                        progressStrokeColor='var(--color-light-accent-primary)'
                                    />
                                    <Text view='primary-small' color='secondary' tag='div'>
                                        значимость
                                    </Text>
                                </div>
                            </PureCell.Addon>
                        </PureCell.Content>
                    </PureCell>
                );
            })}
            <Gap size={8} />
            <Button view='secondary' size={40} href='#/news' block={true}>
                Вся лента
            </Button>
        </section>
    );
}

/** Аналог «Индикатора риска»: насколько бизнес чувствителен к внешним событиям по профилю. */
function SensitivityGauge() {
    const { profile } = useSession();
    const main = profile.exposures[0];
    const w = main?.weight ?? 0;
    const level = w >= 0.7 ? 'Высокая' : w >= 0.4 ? 'Средняя' : 'Низкая';
    // Полукруг: угол от 180° (слева) до 0° (справа).
    const angle = Math.PI * (1 - Math.min(Math.max(w, 0), 1));
    const nx = 100 + 62 * Math.cos(angle);
    const ny = 100 - 62 * Math.sin(angle);
    return (
        <section className='card widget widget-gauge'>
            <Typography.Title tag='h2' view='xsmall' font='styrene'>
                Чувствительность к событиям
            </Typography.Title>
            <Gap size={12} />
            <svg viewBox='0 0 200 112' className='gauge' role='img' aria-label={`Чувствительность: ${level}`}>
                <defs>
                    <linearGradient id='gauge-grad' x1='0' x2='1' y1='0' y2='0'>
                        <stop offset='0' stopColor='#2fc26b' />
                        <stop offset='0.5' stopColor='#f7b500' />
                        <stop offset='1' stopColor='#ef3124' />
                    </linearGradient>
                </defs>
                <path d='M 20 100 A 80 80 0 0 1 180 100' fill='none' stroke='url(#gauge-grad)' strokeWidth='14' strokeLinecap='round' />
                <line x1='100' y1='100' x2={nx} y2={ny} stroke='var(--color-light-text-primary)' strokeWidth='4' strokeLinecap='round' />
                <circle cx='100' cy='100' r='7' fill='var(--color-light-text-primary)' />
            </svg>
            <Text view='primary-large' weight='medium' tag='div' className='center'>
                {level}
            </Text>
            <Text view='primary-small' color='secondary' tag='div' className='center'>
                {main ? `Сильнее всего: ${main.title}` : 'Факторы не определены'}
            </Text>
            <Gap size={12} />
            <Button view='transparent' size={32} href='#/profile' rightAddons={<ChevronRightMIcon />} block={true}>
                Из чего складывается
            </Button>
        </section>
    );
}

const RATE_ROWS: { id: string; title: string; unit: string }[] = [
    { id: 'key_rate', title: 'Ключевая ставка', unit: '%' },
    { id: 'usd_rub', title: 'USD', unit: '₽' },
    { id: 'eur_rub', title: 'EUR', unit: '₽' },
    { id: 'cny_rub', title: 'CNY', unit: '₽' },
];

/** Аналог «Конвертации»: ставка и курсы Банка России с изменением за месяц. */
function Rates() {
    const [rows, setRows] = useState<{ id: string; last: number; delta: number }[] | null>(null);
    useEffect(() => {
        let alive = true;
        Promise.all(
            RATE_ROWS.map(async (r) => {
                const pts = (await api.market(r.id, 30)).market.points;
                if (!pts.length) return null;
                return { id: r.id, last: pts[pts.length - 1].value, delta: pts[pts.length - 1].value - pts[0].value };
            }),
        )
            .then((d) => alive && setRows(d.filter((x): x is NonNullable<typeof x> => x !== null)))
            .catch(() => alive && setRows([]));
        return () => {
            alive = false;
        };
    }, []);

    return (
        <section className='card widget widget-rates'>
            <Typography.Title tag='h2' view='xsmall' font='styrene'>
                Ставка и курсы ЦБ
            </Typography.Title>
            <Gap size={8} />
            <div className='rates-head'>
                <Text view='primary-small' color='secondary'>
                    Показатель
                </Text>
                <Text view='primary-small' color='secondary'>
                    Сейчас
                </Text>
                <Text view='primary-small' color='secondary'>
                    За месяц
                </Text>
            </div>
            {rows?.length === 0 && (
                <Text view='primary-small' color='secondary' tag='div'>
                    Данные ЦБ ещё не загружены
                </Text>
            )}
            {rows?.map((r) => {
                const meta = RATE_ROWS.find((x) => x.id === r.id)!;
                return (
                    <div className='rates-row' key={r.id}>
                        <Text view='primary-medium' weight='medium'>
                            {meta.title}
                        </Text>
                        <Text view='primary-medium'>
                            {fmtNum(r.last)} {meta.unit}
                        </Text>
                        <Text
                            view='primary-small'
                            className={r.delta > 0 ? 'delta-up' : r.delta < 0 ? 'delta-down' : undefined}
                        >
                            {r.delta > 0 ? '+' : ''}
                            {fmtNum(r.delta)}
                        </Text>
                    </div>
                );
            })}
            <Gap size={8} />
            <Text view='primary-small' color='tertiary' tag='div'>
                Официальные данные Банка России
            </Text>
        </section>
    );
}

/** Истории как в Альфа-Бизнесе: вертикальные карточки в красной рамке, здесь — сюжеты ленты. */
function Stories({ feed }: { feed: FeedItem[] }) {
    const list = feed.slice(0, 6);
    if (!list.length) return null;
    return (
        <section className='widget-stories' aria-label='Сюжеты дня'>
            <Typography.Title tag='h2' view='xsmall' font='styrene'>
                Сюжеты дня
            </Typography.Title>
            <Gap size={12} />
            <div className='stories'>
                {list.map((it, i) => (
                    <a key={it.story_id} className={`story story-${i % 4}`} href={`#/news/${it.story_id}`}>
                        <span className='story-inner'>
                            <span className='story-icon'><EventIcon type={it.event_type} /></span>
                            <span className='story-text'>{capitalize(it.relevance.matched[0]?.title ?? EVENT_TYPES[it.event_type] ?? 'Событие')}</span>
                            <span className='story-date'>{fmtDateTime(it.published_at)}</span>
                        </span>
                    </a>
                ))}
            </div>
        </section>
    );
}

/** Крупнейшие контрагенты по агрегированным платежам кейса. */
function Payments() {
    const { profile } = useSession();
    const f = profile.features;
    const payments = [
        ...f.payment_recipients.slice(0, 4).map((c) => ({ who: `Получатель платежей ${c.id}`, what: c.okved_name, sum: -c.amount_rub / 12 })),
        ...f.payment_senders.slice(0, 3).map((c) => ({ who: `Отправитель платежей ${c.id}`, what: c.okved_name, sum: c.amount_rub / 12 })),
    ];
    return (
        <section className='card'>
            <Typography.Title tag='h2' view='xsmall' font='styrene'>
                Крупнейшие контрагенты по платежам
            </Typography.Title>
            <Text view='primary-small' color='secondary' tag='div'>
                Среднемесячный объём по агрегированным платежам кейса. Тип отношений (поставка, продажа, услуги) по
                платежам не известен
            </Text>
            <Gap size={8} />
            {payments.length === 0 && (
                <Text view='primary-small' color='secondary'>
                    Платежей нет
                </Text>
            )}
            {payments.map((p) => (
                <PureCell key={p.who} verticalPadding='default'>
                    <PureCell.Graphics verticalAlign='center'>
                        <Circle
                            size={40}
                            backgroundColor={
                                p.sum < 0
                                    ? 'var(--color-light-neutral-translucent-100)'
                                    : 'var(--color-light-status-muted-positive)'
                            }
                        >
                            {p.sum < 0 ? <ArrowUpMIcon /> : <ArrowDownMIcon />}
                        </Circle>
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
            ))}
        </section>
    );
}
