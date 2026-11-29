import {useEffect, useMemo, useState} from 'react';
import type {FeedItem, User} from './api';
import {getSourceBrand} from './components/SourceLogo';

export type FeedExclusion = {kind: 'story' | 'source'; key: string; label: string};

export function feedItemSource(item: FeedItem): FeedExclusion | undefined {
    if (item.is_manual) return;
    const brand = getSourceBrand({source: item.source, sourceId: item.source_id, url: item.url});
    if (brand.key === 'demo' || brand.key === 'manual') return;
    if (brand.key !== 'unknown') return {kind: 'source', key: `brand:${brand.key}`, label: brand.name};

    let domain = '';
    try { domain = new URL(item.url).hostname.toLowerCase().replace(/^www\./, ''); } catch {}
    const id = item.source_id?.trim().toLowerCase();
    const label = item.source.trim() || domain || id;
    const key = domain ? `domain:${domain}` : id ? `id:${id}` : label ? `name:${label.toLowerCase()}` : '';
    return key && label ? {kind: 'source', key, label} : undefined;
}

const sameExclusion = (a: FeedExclusion, b: FeedExclusion) => a.kind === b.kind && a.key === b.key;

export function visibleFeedItems(feed: FeedItem[], excluded: FeedExclusion[]) {
    if (!excluded.length) return feed;
    const stories = new Set(excluded.filter(item => item.kind === 'story').map(item => item.key));
    const sources = new Set(excluded.filter(item => item.kind === 'source').map(item => item.key));
    return feed.filter(item => !stories.has(String(item.story_id)) &&
        (!sources.size || !sources.has(feedItemSource(item)?.key ?? '')));
}

function readExclusions(key: string): FeedExclusion[] {
    try {
        const value = JSON.parse(localStorage.getItem(key) ?? '[]');
        return Array.isArray(value) ? value.filter(item =>
            item && (item.kind === 'story' || item.kind === 'source') &&
            typeof item.key === 'string' && typeof item.label === 'string') : [];
    } catch {
        return [];
    }
}

export function useFeedVisibility(user: User | null) {
    const key = user ? `alfa-ui5:feed-exclusions:v1:${user.id}:${user.company_id}` : '';
    const [cache, setCache] = useState<{key: string; items: FeedExclusion[]}>();
    const excluded = useMemo(() => cache?.key === key ? cache.items : key ? readExclusions(key) : [], [cache, key]);

    useEffect(() => {
        if (!key) return;
        function sync(event: StorageEvent) {
            if (event.key === key || event.key === null) setCache({key, items: readExclusions(key)});
        }
        window.addEventListener('storage', sync);
        return () => window.removeEventListener('storage', sync);
    }, [key]);

    function change(item: FeedExclusion, hidden: boolean) {
        if (!key) return;
        const items = excluded.filter(entry => !sameExclusion(entry, item));
        if (hidden) items.push(item);
        try { localStorage.setItem(key, JSON.stringify(items)); } catch {}
        setCache({key, items});
    }

    return {excluded, hide: (item: FeedExclusion) => change(item, true), restore: (item: FeedExclusion) => change(item, false)};
}
