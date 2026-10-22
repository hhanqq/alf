import { useState } from 'react';

import { Gap } from '@alfalab/core-components/gap';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
import { PureCell } from '@alfalab/core-components/pure-cell';
import { Space } from '@alfalab/core-components/space';
import { Status } from '@alfalab/core-components/status';
import { Tab, Tabs } from '@alfalab/core-components/tabs';
import { Typography, Text } from '@alfalab/core-components/typography';

import { useSession } from '../App';
import { FeedItem } from '../api';
import { InsightPanel } from '../components/InsightPanel';
import { fmtDateTime } from '../format';

const FILTERS: { id: string; title: string; match: (f: FeedItem) => boolean }[] = [
    { id: 'all', title: 'Все', match: () => true },
    { id: 'new', title: 'Без разбора', match: (f) => !f.insight_id },
    { id: 'ready', title: 'С разбором', match: (f) => Boolean(f.insight_id) },
];

export function News({ storyId }: { storyId?: number }) {
    const { me, feed } = useSession();
    const [filter, setFilter] = useState('all');
    const selected = feed.find((f) => f.story_id === storyId) ?? feed[0];
    const visible = feed.filter(FILTERS.find((f) => f.id === filter)!.match);

    return (
        <div className='news-layout'>
            <section className='card card-flush feed' aria-label='Персональная лента'>
                <div style={{ padding: 'var(--gap-20) var(--gap-20) 0' }}>
                    <Typography.Title tag='h1' view='xsmall' font='system'>
                        Новости для бизнеса
                    </Typography.Title>
                    <Text view='primary-small' color='secondary' tag='div'>
                        Отобраны для роли «{me.role_title}» по профилю компании
                    </Text>
                    <Gap size={12} />
                    <Tabs
                        view='secondary'
                        size='xxs'
                        selectedId={filter}
                        onChange={(_, { selectedId }) => setFilter(String(selectedId))}
                    >
                        {FILTERS.map((f) => (
                            <Tab key={f.id} id={f.id} title={`${f.title} ${feed.filter(f.match).length}`} />
                        ))}
                    </Tabs>
                </div>
                <Gap size={8} />
                {visible.length === 0 && (
                    <div style={{ padding: 'var(--gap-20)' }}>
                        <Text view='primary-medium' color='secondary'>
                            {feed.length === 0
                                ? 'Подходящих событий пока не было. Лента обновляется каждые 10 минут.'
                                : 'В этом фильтре событий нет.'}
                        </Text>
                    </div>
                )}
                {visible.map((it) => (
                    <div
                        key={it.story_id}
                        className='feed-item'
                        aria-current={it.story_id === selected?.story_id ? 'true' : undefined}
                    >
                        <PureCell
                            verticalPadding='default'
                            horizontalPadding='both'
                            onClick={() => {
                                window.location.hash = `#/news/${it.story_id}`;
                            }}
                        >
                            <PureCell.Content>
                                <PureCell.Main>
                                    <Text view='component-primary' weight='medium' tag='div'>
                                        {it.title}
                                    </Text>
                                    <Gap size={4} />
                                    <Text view='primary-small' color='secondary' tag='div'>
                                        {it.source}, {fmtDateTime(it.published_at)}
                                        {it.sources > 1 ? `, публикаций: ${it.sources}` : ''}
                                    </Text>
                                    <Gap size={8} />
                                    <Space direction='horizontal' size={6} wrap={true}>
                                        {it.insight_id && (
                                            <Status color='green' view='soft' uppercase={false} size={20}>
                                                Разбор готов
                                            </Status>
                                        )}
                                        {it.relevance.matched.slice(0, 3).map((m) => (
                                            <Status key={m.factor} color='grey' view='muted-alt' uppercase={false} size={20}>
                                                {m.title}
                                            </Status>
                                        ))}
                                    </Space>
                                    <Gap size={8} />
                                    <ProgressBar value={Math.round(Math.min(1, it.score) * 100)} view='accent' size={4} />
                                </PureCell.Main>
                            </PureCell.Content>
                        </PureCell>
                    </div>
                ))}
            </section>
            <div>{selected && <InsightPanel key={selected.story_id} item={selected} />}</div>
        </div>
    );
}
