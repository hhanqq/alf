import { useState } from 'react';

import { Gap } from '@alfalab/core-components/gap';
import { SuperEllipse } from '@alfalab/core-components/icon-view/super-ellipse';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
import { PureCell } from '@alfalab/core-components/pure-cell';
import { Space } from '@alfalab/core-components/space';
import { Status } from '@alfalab/core-components/status';
import { Tab, Tabs } from '@alfalab/core-components/tabs';
import { Typography, Text } from '@alfalab/core-components/typography';
import { NavigationNewsMIcon } from '@alfalab/icons-glyph/NavigationNewsMIcon';

import { useSession } from '../App';
import { FeedItem } from '../api';
import { InsightPanel } from '../components/InsightPanel';
import { EventIcon, PageHeader } from '../components/Page';
import { EVENT_TYPES, fmtDateTime } from '../format';

const FILTERS: { id: string; title: string; match: (f: FeedItem) => boolean }[] = [
    { id: 'all', title: 'Все', match: () => true },
    { id: 'new', title: 'Без разбора', match: (f) => !f.insight_id },
    { id: 'ready', title: 'С разбором', match: (f) => Boolean(f.insight_id) },
];

export function News({ storyId }: { storyId?: number }) {
    const { me, feed } = useSession();
    const [filter, setFilter] = useState('all');
    // Разбор платный: сам по себе открывается только готовый. Новый запускает клик по событию.
    const selected = feed.find((f) => f.story_id === storyId) ?? feed.find((f) => f.insight_id);
    const visible = feed.filter(FILTERS.find((f) => f.id === filter)!.match);

    return (
        <>
            <PageHeader
                title='Новости для бизнеса'
                subtitle={`Отобраны для роли «${me.role_title}» по профилю компании. Лента обновляется каждые 10 минут.`}
            />
            <Tabs
                selectedId={filter}
                onChange={(_, { selectedId }) => setFilter(String(selectedId))}
                textStyle='headline-xsmall'
                size='l'
                className='home-tabs'
            >
                {FILTERS.map((f) => (
                    <Tab key={f.id} id={f.id} title={f.title} rightAddons={<span className='tab-count'>{feed.filter(f.match).length}</span>} />
                ))}
            </Tabs>
            <Gap size={20} />
            <div className='news-layout'>
                <section className='card feed' aria-label='Персональная лента'>
                    {visible.length === 0 && (
                        <Text view='primary-medium' color='secondary' tag='div' style={{ padding: 'var(--gap-12)' }}>
                            {feed.length === 0
                                ? 'Подходящих событий пока не было. Лента обновляется каждые 10 минут.'
                                : 'В этом фильтре событий нет.'}
                        </Text>
                    )}
                    {visible.map((it) => (
                        <a
                            key={it.story_id}
                            className='feed-item'
                            href={`#/news/${it.story_id}`}
                            aria-current={it.story_id === selected?.story_id ? 'true' : undefined}
                        >
                            <PureCell verticalPadding='none' horizontalPadding='none'>
                                <PureCell.Graphics verticalAlign='top'>
                                    <SuperEllipse size={48} backgroundColor='var(--color-light-base-bg-secondary)'>
                                        <EventIcon type={it.event_type} />
                                    </SuperEllipse>
                                </PureCell.Graphics>
                                <PureCell.Content>
                                    <PureCell.Main>
                                        <Text view='primary-small' color='secondary' tag='div'>
                                            {EVENT_TYPES[it.event_type] ?? 'Событие'} · {fmtDateTime(it.published_at)}
                                        </Text>
                                        <Text view='component-primary' weight='medium' tag='div'>
                                            {it.title}
                                        </Text>
                                        <Text view='primary-small' color='secondary' tag='div'>
                                            {it.source}
                                            {it.sources > 1 ? `, публикаций: ${it.sources}` : ''}
                                        </Text>
                                        <Gap size={8} />
                                        <Space direction='horizontal' size={6} wrap={true}>
                                            {it.insight_id ? (
                                                <Status color='green' view='soft' size={20} shape='rounded'>
                                                    разбор готов
                                                </Status>
                                            ) : (
                                                <Status color='orange' view='soft' size={20} shape='rounded'>
                                                    ждёт разбора
                                                </Status>
                                            )}
                                            {it.relevance.matched.slice(0, 2).map((m) => (
                                                <Status key={m.factor} color='grey' view='soft' uppercase={false} size={20} shape='rounded'>
                                                    {m.title}
                                                </Status>
                                            ))}
                                        </Space>
                                        <Gap size={8} />
                                        <ProgressBar value={Math.round(Math.min(1, it.score) * 100)} view='accent' size={4} />
                                    </PureCell.Main>
                                </PureCell.Content>
                            </PureCell>
                        </a>
                    ))}
                </section>
                <div>
                    {selected ? (
                        <InsightPanel key={selected.story_id} item={selected} />
                    ) : (
                        <section className='card thread thread-empty'>
                            <SuperEllipse size={64} backgroundColor='var(--color-light-base-bg-secondary)'>
                                <NavigationNewsMIcon />
                            </SuperEllipse>
                            <Gap size={16} />
                            <Typography.Title tag='h2' view='xsmall' font='styrene'>
                                Выберите событие
                            </Typography.Title>
                            <Gap size={8} />
                            <Text view='primary-medium' color='secondary' tag='p' defaultMargins={false}>
                                Откройте событие из ленты: сервис разберёт, что оно значит для вашей компании, с
                                источниками и позицией Альфа-Банка. Готовые разборы открываются сразу.
                            </Text>
                        </section>
                    )}
                </div>
            </div>
        </>
    );
}
