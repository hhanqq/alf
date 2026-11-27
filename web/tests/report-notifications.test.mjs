import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { stripTypeScriptTypes } from 'node:module';

class TabStorage {
    values = new Map();
    getItem(key) { return this.values.get(key) ?? null; }
    setItem(key, value) { this.values.set(key, String(value)); }
}
async function client(storage) {
    globalThis.sessionStorage = storage;
    const source = (await readFile(new URL('../src/report-notifications.ts', import.meta.url), 'utf8'))
        .replace("from './runtime-mode'", `from '${new URL('../src/runtime-mode.ts', import.meta.url).href}'`);
    const js = stripTypeScriptTypes(source, { mode: 'strip' });
    return import(`data:text/javascript;base64,${Buffer.from(js + '\n// ' + Math.random()).toString('base64')}`);
}
const me = { id: 777, company_id: 'C1', role: 'cfo', mode: 'saved', saved_at: '2026-10-26T10:00:00Z' };
function snapshot(scope, failed = []) {
    const item = { story_id: 7, title: 'Исходная новость', source: 'Источник', published_at: '2026-10-25T10:00:00Z', insight_id: null };
    return {
        key: scope, companyId: 'C1', company: 'Компания', role: 'Финансовый директор',
        from: '2026-10-24', to: '2026-10-26', readyOnly: false,
        preparedAt: '2026-10-26T11:30:00Z', loadedAt: '2026-10-26T11:00:00Z',
        profile: { company_id: 'C1', features: { okved_name: 'Торговля' } }, profileWarning: null,
        items: [item], insights: {}, failed, received: 2, invalidDates: 0,
        datasetItems: [item, { ...item, story_id: 8, title: 'Исключённая новость' }], excludedIds: [8],
    };
}

test('Only a real prepared snapshot creates a notification and edits never rewrite it', async () => {
    const c = await client(new TabStorage()), scope = c.reportNotificationScope(me);
    assert.deepEqual(c.preparedReportNotifications(scope), []);
    const value = snapshot(scope), id = c.rememberPreparedReport(scope, value);
    value.items[0].title = 'Текущий фильтр изменился';
    const saved = c.readPreparedReport(scope, id);
    assert.equal(saved.items[0].title, 'Исходная новость');
    assert.deepEqual(saved.datasetItems.map(item => item.story_id), [7, 8]);
    assert.deepEqual(saved.excludedIds, [8]);
    assert.equal(saved.from, '2026-10-24');
    assert.equal(saved.to, '2026-10-26');
    const n = c.preparedReportNotifications(scope)[0];
    assert.equal(n.title, 'Отчёт готов');
    assert.equal(new URL(n.href, 'https://example.test').hash, `#/report?prepared=${id}`);
    for (const changed of [{ ...me, id: 778 }, { ...me, company_id: 'C2' }, { ...me, role: 'ceo' }, { ...me, mode: 'live' }, { ...me, saved_at: '2026-10-26T12:00:00Z' }]) {
        const other = c.reportNotificationScope(changed);
        assert.equal(c.readPreparedReport(other, id), null);
        assert.deepEqual(c.preparedReportNotifications(other), []);
    }
});

test('Reload restores the exact frozen report and partial preparation is labelled honestly', async () => {
    const storage = new TabStorage(), first = await client(storage), scope = first.reportNotificationScope(me);
    const value = snapshot(scope, [7]);
    value.collectionContext = { id: 19, title: 'Подборка', story_ids: [7], created_at: value.loadedAt, updated_at: value.preparedAt };
    const id = first.rememberPreparedReport(scope, value);
    const reloaded = await client(storage);
    assert.deepEqual(reloaded.readPreparedReport(scope, id), value);
    const n = reloaded.preparedReportNotifications(scope)[0];
    assert.equal(n.title, 'Отчёт подготовлен с пропусками');
    assert.match(n.description, /недоступно разборов: 1/);
    assert.match(n.href, /collection=19/);
});

test('At most three available snapshots are listed, with no dangling notification', async () => {
    const c = await client(new TabStorage()), scope = c.reportNotificationScope(me);
    const first = c.rememberPreparedReport(scope, snapshot(scope));
    const later = Array.from({ length: 3 }, () => c.rememberPreparedReport(scope, snapshot(scope)));
    assert.equal(c.readPreparedReport(scope, first), null);
    assert.deepEqual(c.preparedReportNotifications(scope).map(n => n.id), [...later].reverse());
});

test('Existing analysis, evidence and common synthesis survive reload without a new request', async () => {
    const storage = new TabStorage(), c = await client(storage), scope = c.reportNotificationScope(me), value = snapshot(scope);
    const claim = { text: 'Проверенный вывод с условием.', kind: 'model', sources: ['news:7'] };
    const evidence = 'Полный исходный материал. '.repeat(700);
    value.insights = { '7': { id: 17, story_id: 7, insight: { what_happened: [claim], limitations: ['Условие сохранено.'] }, sources: { 'news:7': { title: 'Статья', text: evidence } } } };
    value.synthesis = { id: 19, status: 'done', created_at: value.preparedAt, response: { claims: [claim], summary: [claim], connections: [], risks: [], opportunities: [], actions: [], limitations: ['Неизвестное условие.'] } };
    const id = c.rememberPreparedReport(scope, value);
    const actual = (await client(storage)).readPreparedReport(scope, id);
    assert.equal(actual.insights['7'].sources['news:7'].text, evidence);
    assert.deepEqual(actual.synthesis.response.summary, [claim]);
    assert.deepEqual(actual.synthesis.response.limitations, ['Неизвестное условие.']);
});

test('Unavailable storage falls back to this page memory and cannot claim persistence after reload', async () => {
    const unavailable = { getItem() { throw new Error('disabled'); }, setItem() { throw new Error('quota'); } };
    const c = await client(unavailable), scope = c.reportNotificationScope(me);
    const id = c.rememberPreparedReport(scope, snapshot(scope));
    assert.ok(c.readPreparedReport(scope, id));
    assert.equal(c.preparedReportNotifications(scope).length, 1);
    const reloaded = await client(unavailable);
    assert.equal(reloaded.readPreparedReport(scope, id), null);
    assert.deepEqual(reloaded.preparedReportNotifications(scope), []);
});

test('Invalid JSON, wrong company, missing printable data and guessed links fail closed', async () => {
    const storage = new TabStorage(), c = await client(storage), scope = c.reportNotificationScope(me);
    const key = `alfa:prepared-reports:v1:${scope}`;
    storage.setItem(key, '{broken');
    assert.deepEqual(c.preparedReportNotifications(scope), []);
    for (const bad of [{ ...snapshot(scope), companyId: 'C2' }, { ...snapshot(scope), insights: { '99': { id: 1, story_id: 99, insight: {} } } }, { key: scope, items: [] }]) {
        assert.throws(() => c.rememberPreparedReport(scope, bad));
        storage.setItem(key, JSON.stringify([{ id: 'report-test', snapshot: bad }]));
        assert.deepEqual((await client(storage)).preparedReportNotifications(scope), []);
    }
    assert.equal(c.readPreparedReport(scope, 'javascript:alert(1)'), null);
});
