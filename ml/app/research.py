"""Совместимость локального поиска публикации с настоящим ML и bge-m3.

Корпус предоставляет backend по токену запуска. Поиск не создаёт новости и не
подтверждает пользовательский текст; неточный результат всегда требует выбора.
"""

import asyncio
import hashlib
import re
import time

import numpy as np

from .tools import ToolError, Tools


def normalized_title(value: str) -> str:
    return " ".join(re.findall(r"[^\W_]+", value.casefold()))


def select_matches(items: list[dict], scores: list[float], limit: int, exact: bool = False) -> dict:
    best: dict[int, dict] = {}
    for item, score in zip(items, scores):
        if not np.isfinite(score) or score < 0.45:
            continue
        match = {"news_id": item["id"], "story_id": item["story_id"],
                 "score": float(max(0, min(1, score)))}
        previous = best.get(match["story_id"])
        if previous is None or (match["score"], match["news_id"]) > (previous["score"], previous["news_id"]):
            best[match["story_id"]] = match
    matches = sorted(best.values(), key=lambda m: (-m["score"], -m["news_id"]))
    return {"matches": matches[:limit], "ambiguous": not (exact and len(matches) == 1),
            "model": "BAAI/bge-m3"}


class NewsResearch:
    def __init__(self, embedder, stories):
        self.embedder, self.stories = embedder, stories
        self.lock = asyncio.Lock()
        self.items: list[dict] | None = None
        self.checked = 0.0
        self.vectors: dict[str, np.ndarray] = {}

    async def _corpus(self, tools: Tools) -> list[dict]:
        async with self.lock:
            if self.items is not None and time.monotonic() - self.checked < 120:
                return list(self.items)
            corpus = await tools.get("news_corpus")
            if not isinstance(corpus, dict) or not isinstance(corpus.get("items"), list):
                raise ToolError("news_corpus недоступен")
            self.items = [item for item in corpus["items"] if isinstance(item, dict)
                          and isinstance(item.get("id"), int) and item["id"] > 0
                          and isinstance(item.get("story_id"), int) and item["story_id"] > 0
                          and isinstance(item.get("title"), str) and item["title"].strip()]
            self.checked = time.monotonic()
            return list(self.items)

    async def search(self, req: dict) -> dict:
        query = str(req.get("query") or "").strip()
        if not 10 <= len(query) <= 4000:
            raise ValueError("Опишите новость: от 10 до 4000 символов")
        limit = max(1, min(8, int(req.get("limit") or 3)))
        tools = Tools(req["tools"])
        await tools.log_step("plan", "Поиск новости по описанию",
                             "Поиск в подключённых публикациях; описание пользователя не является фактом",
                             model="BAAI/bge-m3")
        items = await self._corpus(tools)
        exact = [item for item in items if normalized_title(item["title"]) == normalized_title(query)]
        if exact:
            result = select_matches(exact, [1.0] * len(exact), limit, exact=True)
        elif not items:
            result = select_matches([], [], limit)
        else:
            texts = [(item["title"] + ". " + (item.get("summary") or ""))[:1200] for item in items]
            keys = [hashlib.sha256(text.encode()).hexdigest() for text in texts]
            async with self.lock:
                # Ранжирование уже хранит векторы этих публикаций в Qdrant.
                stored = await self.stories.vectors([item["id"] for item in items])
                missing: dict[str, str] = {}
                for item, text, key in zip(items, texts, keys):
                    if item["id"] in stored:
                        self.vectors[key] = stored[item["id"]]
                    elif key not in self.vectors:
                        missing[key] = text
                if missing:
                    embedded = await self.embedder.embed(list(missing.values()))
                    for key, vector in zip(missing, embedded):
                        self.vectors[key] = vector
                matrix = np.asarray([self.vectors[key] for key in keys], dtype=np.float32)
                # Корпус меняется: не накапливаем в памяти исчезнувшие публикации.
                keep = set(keys)
                self.vectors = {key: vector for key, vector in self.vectors.items() if key in keep}
            vector = (await self.embedder.embed([query]))[0]
            result = select_matches(items, (matrix @ vector).tolist(), limit)
        await tools.log_step("final", "Поиск завершён",
                             f"Найдено сюжетов: {len(result['matches'])}. "
                             "Наличие похожей публикации не подтверждает все утверждения запроса.",
                             model="BAAI/bge-m3")
        return result
