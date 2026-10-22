import { Gap } from '@alfalab/core-components/gap';
import { ProgressBar } from '@alfalab/core-components/progress-bar';
import { Status } from '@alfalab/core-components/status';
import { Typography, Text } from '@alfalab/core-components/typography';

import { useSession } from '../App';
import { InsightPanel } from '../components/InsightPanel';
import { fmtDateTime } from '../format';

export function News({ storyId }: { storyId?: number }) {
    const { me, feed } = useSession();
    const selected = feed.find((f) => f.story_id === storyId) ?? feed[0];

    return (
        <div className='news-layout'>
            <section className='card card-flush feed' aria-label='Персональная лента'>
                <div style={{ padding: 'var(--gap-20) var(--gap-20) var(--gap-12)' }}>
                    <Typography.Title tag='h1' view='xsmall' font='system'>
                        Новости для бизнеса
                    </Typography.Title>
                    <Text view='primary-small' color='secondary' tag='div'>
                        Отобраны для роли «{me.role_title}» по профилю компании
                    </Text>
                </div>
                {feed.length === 0 && (
                    <div style={{ padding: 'var(--gap-20)' }}>
                        <Text view='primary-medium' color='secondary'>
                            Подходящих событий пока не было. Лента обновляется каждые 10 минут.
                        </Text>
                    </div>
                )}
                {feed.map((it) => (
                    <button
                        type='button'
                        key={it.story_id}
                        className='feed-item'
                        aria-current={it.story_id === selected?.story_id ? 'true' : undefined}
                        onClick={() => {
                            window.location.hash = `#/news/${it.story_id}`;
                        }}
                    >
                        <Text view='primary-medium' weight='medium' tag='div'>
                            {it.title}
                        </Text>
                        <Gap size={8} />
                        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 'var(--gap-4) var(--gap-12)', alignItems: 'center' }}>
                            <Text view='primary-small' color='secondary'>
                                {it.source}
                            </Text>
                            <Text view='primary-small' color='secondary'>
                                {fmtDateTime(it.published_at)}
                            </Text>
                            {it.sources > 1 && (
                                <Text view='primary-small' color='secondary'>
                                    {it.sources} публикации
                                </Text>
                            )}
                            {it.insight_id && (
                                <Status color='green' view='soft' uppercase={false} size={20}>
                                    Разбор готов
                                </Status>
                            )}
                        </div>
                        {it.relevance.matched.length > 0 && (
                            <>
                                <Gap size={8} />
                                <div className='chips'>
                                    {it.relevance.matched.slice(0, 3).map((m) => (
                                        <Status
                                            key={m.factor}
                                            color='grey'
                                            view='muted-alt'
                                            uppercase={false}
                                            size={24}
                                            shape='rounded'
                                        >
                                            {m.title}
                                        </Status>
                                    ))}
                                </div>
                            </>
                        )}
                        <Gap size={12} />
                        <ProgressBar value={Math.round(Math.min(1, it.score) * 100)} view='accent' size={4} />
                    </button>
                ))}
            </section>
            <div>{selected && <InsightPanel key={selected.story_id} item={selected} />}</div>
        </div>
    );
}
