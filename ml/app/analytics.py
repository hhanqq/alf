"""Индекс аналитики Альфа-Банка: корпус из Tool API (analytics_corpus), поиск для агента.

Корпус общий для всех компаний. Версия сверяется не чаще раза в CHECK_EVERY_S; при новой версии индекс
перестраивается, эмбеддинги считаются в фоне (на CPU это минуты), разбор их не ждёт.

QdrantAnalytics — бейзлайн: гибридный поиск в Qdrant 1.20 — dense (bge-m3) и BM25 по полнотекстовому
индексу (числа, даты, тикеры, термины, которые косинус пропускает), слияние RRF. Пока векторы считаются,
работает один BM25: текст попадает в Qdrant сразу при загрузке корпуса.
AnalyticsIndex — без Qdrant (тесты, локальная разработка): косинус в памяти, пока векторов нет — совпадение
основ слов.
"""

import asyncio
import logging
import re
import time

import numpy as np

from .embed import Embedder
from .qdrant import DENSE, Qdrant, point_id
from .tools import Tools

log = logging.getLogger(__name__)

CHECK_EVERY_S = 600
WAIT_FOR_INDEX_S = 20  # сколько разбор ждёт фоновую сборку индекса, прежде чем искать без векторов
COLLECTION = "analytics"
TEXT_FIELD = "text"  # полнотекстовый индекс с BM25: название документа + текст фрагмента

_WORD = re.compile(r"[а-яёa-z0-9]+")


def _stems(text: str) -> set[str]:
    return {w[:6] for w in _WORD.findall(text.lower()) if len(w) > 3}


def chunk_text(c: dict) -> str:
    return f"{c.get('doc_title', '')}. {c.get('content', '')}"


class AnalyticsIndex:
    """Индекс в памяти. Наследники меняют хранение и поиск, сверка версии корпуса — общая."""

    def __init__(self, embedder: Embedder):
        self.embedder = embedder
        self.version = ""  # версия, для которой индекс готов полностью (с векторами)
        self.loaded = ""  # версия загруженного корпуса
        self.checked = 0.0
        self.chunks: list[dict] = []
        self.vecs: np.ndarray | None = None
        self.build: asyncio.Task | None = None
        self.lock = asyncio.Lock()

    @property
    def ready(self) -> bool:
        return bool(self.loaded) and self.version == self.loaded

    def catalog(self) -> list[dict]:
        """Документы корпуса, новые сверху: планировщику — что есть в аналитике, прогнозам — дата документа."""
        docs: dict[str, dict] = {}
        for c in self.chunks:
            docs.setdefault(c.get("doc_id", ""), {
                "doc_id": c.get("doc_id", ""), "title": c.get("doc_title", ""),
                "published_on": c.get("published_on", ""), "factors": c.get("doc_factors") or [],
                "stale": bool(c.get("stale"))})
        return sorted(docs.values(), key=lambda d: d["published_on"], reverse=True)

    async def refresh(self, tools: Tools) -> None:
        """Подтягивает корпус и, если версия новая, перестраивает индекс; векторы — в фоне."""
        async with self.lock:
            if self.chunks and time.monotonic() - self.checked < CHECK_EVERY_S:
                return
            corpus = await tools.get("analytics_corpus") or {"version": "", "chunks": []}
            # Тезисы команды пересказывают распознанные страницы своими словами: в выдаче они дублировали исходный
            # фрагмент и занимали места других. В индекс идёт только текст документов банка.
            version = corpus["version"] + ":no-theses"
            chunks = [c for c in corpus.get("chunks") or [] if c.get("kind") != "thesis"]
            if not chunks or version == self.loaded:
                self.checked = time.monotonic()
                return
            if self.build and not self.build.done():
                return
            # Qdrant обновляет точки на месте: даже частичная загрузка может затронуть прежнюю версию.
            self.loaded = ""
            ready = await self._load(version, chunks)
            self.chunks, self.loaded = chunks, version
            self.checked = time.monotonic()
            self.version = version if ready else ""
            if not ready:
                self.build = asyncio.create_task(self._build(version, chunks))

    async def _load(self, version: str, chunks: list[dict]) -> bool:
        """Подготовка без векторов. True — индекс этой версии уже готов (например, после рестарта)."""
        self.vecs = None
        return False

    async def _build(self, version: str, chunks: list[dict]) -> None:
        t = time.monotonic()
        try:
            vecs = await self.embedder.embed([chunk_text(c) for c in chunks])
            await self._store_vectors(version, chunks, vecs)
        except Exception:
            log.exception("analytics index build")
            self.loaded, self.checked = "", 0.0  # следующий разбор попробует снова
            return
        if version == self.loaded:
            self.version = version
        log.info("analytics index: %d chunks, version %s, %.0fs", len(chunks), version, time.monotonic() - t)

    async def _store_vectors(self, version: str, chunks: list[dict], vecs: np.ndarray) -> None:
        self.vecs = vecs

    async def search(self, tools: Tools, queries: list[str], factors: list[str], k: int = 6,
                     doc_ids: list[str] | None = None, words: list[str] | None = None) -> tuple[list[dict], str]:
        """Лучшие фрагменты по нескольким запросам и способ поиска.

        Фильтры для уточняющего поиска агента: doc_ids — только эти документы, words — фрагмент обязан содержать
        каждое слово (по основе: «дизель» найдёт «дизельное»)."""
        await self.refresh(tools)
        if not self.chunks or not queries:
            return [], "vector"
        if not self.ready and self.build:
            await asyncio.wait({self.build}, timeout=WAIT_FOR_INDEX_S)
        return await self._search(queries, factors, k, doc_ids or [], [w for w in words or [] if w.strip()])

    def _allowed(self, c: dict, doc_ids: list[str], words: list[str]) -> bool:
        if doc_ids and c.get("doc_id") not in doc_ids:
            return False
        stems = _stems(chunk_text(c))
        return all(_stems(w) <= stems for w in words)

    async def _search(self, queries: list[str], factors: list[str], k: int, doc_ids: list[str] = (),
                      words: list[str] = ()) -> tuple[list[dict], str]:
        # Фрагменты документов с факторами события получают небольшую прибавку.
        boost = [0.03 if set(c.get("doc_factors") or []) & set(factors) else 0.0 for c in self.chunks]
        if self.ready and self.vecs is not None:
            q = await self.embedder.embed(queries)
            sims = (self.vecs @ q.T).max(axis=1)
            scored, min_score, mode = [(float(s) + b, c) for s, b, c in zip(sims, boost, self.chunks)], 0.45, "vector"
        else:
            qs = [_stems(q) for q in queries]
            scored = []
            for b, c in zip(boost, self.chunks):
                cs = _stems(chunk_text(c))
                scored.append((max((len(q & cs) / max(1, len(q)) for q in qs), default=0) + b, c))
            min_score, mode = 0.3, "keywords"
        out = [{**c, "score": round(s, 3)} for s, c in scored if s >= min_score and self._allowed(c, doc_ids, words)]
        out.sort(key=lambda c: -c["score"])
        return out[:k], mode


class QdrantAnalytics(AnalyticsIndex):
    """Индекс в Qdrant: коллекция analytics, точка — фрагмент (id из ref), payload — поля фрагмента."""

    DENSE_MIN = 0.45  # dense-кандидаты ниже этого косинуса в слияние не берутся
    PREFETCH = 20

    def __init__(self, embedder: Embedder, qdrant: Qdrant, rrf_k: int = 60):
        super().__init__(embedder)
        self.q = qdrant
        self.rrf_k = rrf_k  # веса BM25 и векторного поиска равные

    async def setup(self) -> None:
        await self.q.ensure_collection(COLLECTION, text_field=TEXT_FIELD,
                                       keyword_fields=("version", "doc_factors", "doc_id"))

    def _payload(self, version: str, c: dict, embedded: bool) -> dict:
        return {**c, "version": version, "embedded": embedded, TEXT_FIELD: chunk_text(c)}

    async def _load(self, version: str, chunks: list[dict]) -> bool:
        flt = {"must": [{"key": "version", "match": {"value": version}}]}
        done = {"must": flt["must"] + [{"key": "embedded", "match": {"value": True}}]}
        if chunks and await self.q.count(COLLECTION, done) == len(chunks):
            return True  # индекс этой версии уже собран — например, до рестарта ML
        # Текст сразу: BM25 работает, пока считаются векторы. Точки, которых нет в корпусе, удаляются.
        ids = [point_id(c["ref"]) for c in chunks]
        await self.q.upsert(COLLECTION, [{"id": i, "vector": {}, "payload": self._payload(version, c, False)}
                                         for i, c in zip(ids, chunks)])
        await self.q.delete(COLLECTION, {"must_not": [{"has_id": ids}]})
        return False

    async def _store_vectors(self, version: str, chunks: list[dict], vecs: np.ndarray) -> None:
        await self.q.upsert(COLLECTION, [{"id": point_id(c["ref"]), "vector": {DENSE: v.tolist()},
                                          "payload": self._payload(version, c, True)}
                                         for c, v in zip(chunks, vecs)])

    async def _search(self, queries: list[str], factors: list[str], k: int, doc_ids: list[str] = (),
                      words: list[str] = ()) -> tuple[list[dict], str]:
        must = [{"key": "version", "match": {"value": self.loaded}}]
        if doc_ids:
            must.append({"key": "doc_id", "match": {"any": doc_ids}})
        # Полнотекстовый индекс со стеммером: фрагмент обязан содержать каждое слово.
        must += [{"key": TEXT_FIELD, "match": {"text": w}} for w in words]
        flt = {"must": must}
        hybrid = self.ready
        vecs = await self.embedder.embed(queries) if hybrid else [None] * len(queries)

        async def one(text: str, vec) -> list[dict]:
            bm25 = {"query": {"text": text}, "using": TEXT_FIELD, "filter": flt}
            if not hybrid:
                return await self.q.query(COLLECTION, {**bm25, "limit": k, "with_payload": True})
            return await self.q.query(COLLECTION, {
                "prefetch": [{**bm25, "limit": self.PREFETCH},
                             {"query": vec.tolist(), "using": DENSE, "filter": flt, "limit": self.PREFETCH,
                              "score_threshold": self.DENSE_MIN}],
                "query": {"rrf": {"k": self.rrf_k}}, "limit": k, "with_payload": True})

        results = await asyncio.gather(*(one(t, v) for t, v in zip(queries, vecs)))
        best: dict[str, dict] = {}
        for hits in results:
            for h in hits:
                p = h["payload"]
                # RRF-скор — от позиции в списках: при k=60 соседние места различаются на ~0,0003 в каждом списке.
                # Документы по факторам события чуть выше: прибавка — как сдвиг на одно-два места.
                score = h["score"] + (0.0005 if set(p.get("doc_factors") or []) & set(factors) else 0.0)
                if p["ref"] not in best or best[p["ref"]]["score"] < score:
                    chunk = {key: v for key, v in p.items() if key not in ("version", "embedded", TEXT_FIELD)}
                    best[p["ref"]] = {**chunk, "score": round(score, 4)}
        out = sorted(best.values(), key=lambda c: -c["score"])[:k]
        return out, "hybrid" if hybrid else "keywords"
