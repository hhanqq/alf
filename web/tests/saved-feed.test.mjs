import assert from 'node:assert/strict';
import test from 'node:test';
import {api} from '../src/api.ts';

test('Saved events are fetched by ID across pages, independent of recommendations', async t => {
    const ids = Array.from({length: 105}, (_, i) => 500 + i);
    const batches = [];
    const {signal} = new AbortController();
    t.mock.method(globalThis, 'fetch', async (path, init) => {
        const query = new URL(path, 'http://localhost').searchParams;
        assert.equal(init.signal, signal);
        const batch = query.getAll('story_id').map(Number);
        batches.push(batch);
        return Response.json(batch.map(story_id => ({story_id})));
    });
    assert.deepEqual(await api.savedFeed([], signal), []);
    const items = await api.savedFeed(ids, signal);
    assert.deepEqual(items.map(item => item.story_id), ids);
    assert.deepEqual(batches, [ids.slice(0, 100), ids.slice(100)]);
});
