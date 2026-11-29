"""Интеграция с настоящим Qdrant (≥ 1.20): кэш эмбеддингов, сюжеты, гибридный поиск по аналитике.

Запускается, только если задан QDRANT_URL; коллекции — с префиксом test_, удаляются после теста.
QDRANT_URL=http://localhost:6333 python -m pytest tests/test_qdrant_integration.py
"""

import asyncio
import os
from datetime import datetime, timedelta, timezone

import numpy as np
import pytest

from app import analytics, embed, stories
from app.qdrant import Qdrant

URL = os.environ.get("QDRANT_URL")
pytestmark = pytest.mark.skipif(not URL, reason="QDRANT_URL не задан")


class FakeEmbedder(embed.Embedder):
    """Вектор по ключевым словам: «ставк» и «юан» — разные оси, остальное — третья."""

    def __init__(self):
        self.calls = 0

    async def embed(self, texts):
        self.calls += len(texts)
        out = np.zeros((len(texts), 1024), dtype=np.float32)
        for i, t in enumerate(texts):
            out[i, 0 if "ставк" in t.lower() else 1 if "юан" in t.lower() else 2] = 1
        return out


class Tools:
    def __init__(self, corpus):
        self.corpus = corpus

    async def get(self, name, **_):
        return self.corpus


CORPUS = {"version": "v1", "chunks": [
    {"ref": "chunk:1", "doc_id": "keyrate", "doc_title": "Ключевая ставка", "doc_factors": ["key_rate"],
     "published_on": "2026-09-11", "stale": False, "page": 1, "kind": "text",
     "content": "Банк России сохранил ключевую ставку на уровне 14%. Ожидаем снижения в 2027 году."},
    {"ref": "chunk:2", "doc_id": "bonds", "doc_title": "Облигации", "doc_factors": ["finance"],
     "published_on": "2026-09-14", "stale": False, "page": 2, "kind": "text",
     "content": "Доходности ОФЗ 26238 выросли; рекомендуем длинные выпуски."},
    {"ref": "chunk:3", "doc_id": "fx", "doc_title": "Валюты", "doc_factors": ["fx"],
     "published_on": "2026-09-07", "stale": False, "page": 3, "kind": "text",
     "content": "Курс юаня останется около 12 рублей до конца года."}]}


@pytest.fixture
def q(monkeypatch):
    from app import vectors
    for mod, attr, name in ((vectors, "PROFILES_COLLECTION", "test_profiles"), (stories, "NEWS_COLLECTION", "test_news"),
                            (analytics, "COLLECTION", "test_analytics")):
        monkeypatch.setattr(mod, attr, name)
    async def drop():
        client = Qdrant(URL)  # свой клиент на каждый event loop
        for name in ("test_profiles", "test_news", "test_analytics"):
            await client.req("DELETE", f"/collections/{name}", ok404=True)

    asyncio.run(drop())
    yield lambda: Qdrant(URL)
    asyncio.run(drop())


def test_profiles_survive_restart(q):
    mk = q
    from app.vectors import QdrantProfiles

    async def go():
        q = mk()
        await q.ensure_collection("test_profiles")
        a = np.zeros(1024, dtype=np.float32); a[0] = 1
        await QdrantProfiles(q).put({"h1": ("C1", a)})
        got = await QdrantProfiles(q).get(["h1", "h2"])  # новый процесс: память пуста, вектор — в Qdrant
        return got

    got = asyncio.run(go())
    assert list(got) == ["h1"] and got["h1"][0] == 1


def test_stories(q):
    mk = q
    from app.dedup import DedupConfig, Deduper
    from app.llm import Budget

    class NoLLM:
        configured = False

    async def go():
        q = mk()
        await q.ensure_collection("test_news", float_fields=("published",))
        d = Deduper(stories.QdrantStories(q, timedelta(hours=72)), NoLLM(), Budget(0), [], DedupConfig())
        now = datetime.now(timezone.utc)
        a = np.zeros(1024, dtype=np.float32); a[0] = 1
        b = np.zeros(1024, dtype=np.float32); b[1] = 1
        r1 = await d.assign({"id": 1}, now - timedelta(hours=3), a, "ставка", True)
        r2 = await d.assign({"id": 2}, now, a, "ставка снова", True)  # перепечатка, косинус 1
        r3 = await d.assign({"id": 3}, now, b, "юань", True)  # другое событие
        cands = await d.stories.candidates(9, now, a, 0.7, 3)
        vecs = await d.stories.vectors([1, 3, 404])  # пересчёт ленты берёт векторы отсюда
        d2 = Deduper(stories.QdrantStories(q, timedelta(hours=72)), NoLLM(), Budget(0), [], DedupConfig())
        r5 = await d2.assign({"id": 5}, now, a, "ставка после рестарта", True)
        old = await d2.assign({"id": 6}, now - timedelta(hours=200), b, "старое", False)  # пересчёт ленты
        return r1, r2, r3, r5, old, cands, await d2.stories.size(), vecs

    r1, r2, r3, r5, old, cands, size, vecs = asyncio.run(go())
    assert sorted(vecs) == [1, 3] and vecs[1][0] == 1 and vecs[3][1] == 1
    assert (r1, r2, r3) == (0, 1, 0)
    assert r5 == 1 and old == 0 and size == 5
    assert {c.id for c in cands} == {1, 2} and all(c.root == 1 for c in cands) and cands[0].text


def test_analytics_bm25_then_hybrid(q, monkeypatch):
    mk = q
    monkeypatch.setattr(analytics, "WAIT_FOR_INDEX_S", 0)

    async def go():
        q = mk()
        idx = analytics.QdrantAnalytics(FakeEmbedder(), q)
        await idx.setup()
        tools = Tools(CORPUS)
        await idx.refresh(tools)
        # Пока векторы считаются — BM25: точное совпадение номера выпуска, русская морфология.
        bm25, mode1 = await idx._search(["ОФЗ 26238"], [], 3)
        morph, _ = await idx._search(["ключевой ставки"], [], 3)
        await idx.build
        hybrid, mode2 = await idx.search(tools, ["прогноз ставки"], ["key_rate"])
        # Повторная загрузка той же версии — индекс уже готов, без пересчёта.
        idx2 = analytics.QdrantAnalytics(FakeEmbedder(), q)
        await idx2.refresh(tools)
        return bm25, mode1, morph, hybrid, mode2, idx2.ready

    bm25, mode1, morph, hybrid, mode2, ready2 = asyncio.run(go())
    assert mode1 == "keywords" and bm25[0]["ref"] == "chunk:2"
    assert morph and morph[0]["ref"] == "chunk:1"  # «ключевой ставки» находит «ключевую ставку»
    assert mode2 == "hybrid" and hybrid[0]["ref"] == "chunk:1" and "version" not in hybrid[0]
    assert ready2


@pytest.mark.parametrize(("has_previous_version", "rollback"), [(False, False), (True, False), (True, True)])
def test_analytics_retries_failed_load(q, monkeypatch, has_previous_version, rollback):
    async def go():
        client = q()
        index = analytics.QdrantAnalytics(FakeEmbedder(), client)
        await index.setup()
        if has_previous_version:
            await index.refresh(Tools(dict(CORPUS, version="old")))
            await index.build
            index.checked = 0

        tools = Tools(CORPUS)
        async def unavailable(*args, **kwargs):
            raise ConnectionError("temporary Qdrant outage")

        with monkeypatch.context() as patch:
            # delete идёт после upsert: к этому моменту точки прежней версии уже могли измениться.
            patch.setattr(client, "delete" if rollback else "count", unavailable)
            with pytest.raises(ConnectionError):
                await index.refresh(tools)
        if rollback:
            tools = Tools(dict(CORPUS, version="old"))
        await index.refresh(tools)
        assert not index.ready  # текст загружен, фоновые эмбеддинги ещё не записаны
        hits, mode = await index.search(tools, ["прогноз ставки"], ["key_rate"])
        assert mode == "hybrid" and hits and hits[0]["ref"] == "chunk:1"
        assert index.ready and index.loaded == tools.corpus["version"] + ":no-theses"

    asyncio.run(go())
