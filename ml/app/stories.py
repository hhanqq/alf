"""Индекс недавних новостей для склейки публикаций в сюжеты: поиск кандидатов в окне и хранение новостей.

Решение «дубль или нет» принимает app/dedup.py; индекс только находит похожие новости и запоминает новые.
StoryIndex — в памяти: после рестарта пуст, его восстанавливает пересчёт ленты при старте pipeline.
QdrantStories — коллекция news в Qdrant: переживает рестарт, дубли с новостями до него находятся сразу.
"""

import time
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone

import numpy as np

from .qdrant import DENSE, Qdrant

NEWS_COLLECTION = "news"


@dataclass
class Indexed:
    id: int
    root: int  # первая новость сюжета
    published: datetime
    vec: np.ndarray
    text: str  # заголовок, лид и доступное тело для проверки дубля LLM


@dataclass
class Candidate:
    id: int
    root: int
    score: float
    text: str


class StoryIndex:
    def __init__(self, window: timedelta):
        self.window = window
        self.items: list[Indexed] = []

    async def candidates(self, news_id: int, published: datetime, vec: np.ndarray, min_sim: float,
                         k: int) -> list[Candidate]:
        """Ближайшие новости в окне сюжета (не дальше window от этой в любую сторону: pipeline берёт свежие новости
        первыми, и более ранняя публикация приходит позже), косинус ≥ min_sim, лучшие первыми. Окно — как проверка
        |Δ| ≤ 72 ч в backend."""
        horizon = datetime.now(timezone.utc) - 2 * self.window
        self.items = [x for x in self.items if x.published > horizon]
        start, end = published - self.window, published + self.window
        out = [Candidate(x.id, x.root, float(np.dot(vec, x.vec)), x.text)
               for x in self.items if x.id != news_id and start <= x.published <= end]
        out = [c for c in out if c.score >= min_sim]
        out.sort(key=lambda c: -c.score)
        return out[:k]

    async def vectors(self, ids: list[int]) -> dict[int, np.ndarray]:
        """Сохранённые векторы новостей: при пересчёте ленты новость не эмбеддится повторно."""
        want = set(ids)
        return {x.id: x.vec for x in self.items if x.id in want}

    async def add(self, news_id: int, root: int, published: datetime, vec: np.ndarray, text: str) -> None:
        self.items = [x for x in self.items if x.id != news_id]
        self.items.append(Indexed(news_id, root or news_id, published, vec, text))

    async def size(self) -> int:
        return len(self.items)


class QdrantStories(StoryIndex):
    """То же поведение, но точки — в Qdrant: id точки — id новости, payload — дата, первая новость сюжета, текст."""

    def __init__(self, qdrant: Qdrant, window: timedelta):
        super().__init__(window)
        self.q = qdrant
        self.cleaned = 0.0

    async def candidates(self, news_id: int, published: datetime, vec: np.ndarray, min_sim: float,
                         k: int) -> list[Candidate]:
        ts = published.timestamp()
        hits = await self.q.query(NEWS_COLLECTION, {
            "query": vec.tolist(), "using": DENSE, "limit": k, "score_threshold": min_sim,
            "with_payload": ["root", "text"],
            "filter": {"must": [{"key": "published", "range": {"gte": ts - self.window.total_seconds(),
                                                                 "lte": ts + self.window.total_seconds()}}],
                       "must_not": [{"has_id": [news_id]}]},
        })
        return [Candidate(int(h["id"]), int(h["payload"]["root"]), float(h["score"]), h["payload"].get("text", ""))
                for h in hits]

    async def vectors(self, ids: list[int]) -> dict[int, np.ndarray]:
        out = {}
        for p in await self.q.retrieve(NEWS_COLLECTION, list(ids)):
            v = (p.get("vector") or {}).get(DENSE)
            if v is not None:
                out[int(p["id"])] = np.asarray(v, dtype=np.float32)
        return out

    async def add(self, news_id: int, root: int, published: datetime, vec: np.ndarray, text: str) -> None:
        await self.q.upsert(NEWS_COLLECTION, [{"id": news_id, "vector": {DENSE: vec.tolist()},
                                               "payload": {"root": root or news_id, "published": published.timestamp(),
                                                           "text": text}}])
        if time.monotonic() - self.cleaned > 3600:  # старше двух окон дубли не ищем — точки не нужны
            self.cleaned = time.monotonic()
            horizon = datetime.now(timezone.utc).timestamp() - 2 * self.window.total_seconds()
            await self.q.delete(NEWS_COLLECTION, {"must": [{"key": "published", "range": {"lt": horizon}}]})

    async def size(self) -> int:
        return await self.q.count(NEWS_COLLECTION)
