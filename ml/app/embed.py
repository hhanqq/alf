"""Клиент Text Embeddings Inference с моделью BAAI/bge-m3 (1024, до 8192 токенов).

bge-m3 не требует префиксов query/passage, векторы нормализованы: косинус — скалярное произведение.
Векторы хранятся там, где используются: профили — в app/vectors.py, новости — в индексе сюжетов,
фрагменты аналитики — в индексе аналитики. Сам клиент ничего не кэширует.
"""

import asyncio

import httpx
import numpy as np

BATCH = 16
MAX_CHARS = 16000  # ~4000–4500 токенов bge-m3; дальше режет сам TEI (--max-batch-tokens 4096, truncate)


class Embedder:
    def __init__(self, url: str, client: httpx.AsyncClient | None = None):
        self.url = url.rstrip("/")
        self.http = client or httpx.AsyncClient(timeout=300)
        self.sem = asyncio.Semaphore(2)  # TEI на CPU всё равно считает по очереди

    async def embed(self, texts: list[str]) -> np.ndarray:
        if not texts:
            return np.zeros((0, 0), dtype=np.float32)
        texts = [t[:MAX_CHARS] or " " for t in texts]
        out = []
        for i in range(0, len(texts), BATCH):
            batch = texts[i:i + BATCH]
            async with self.sem:
                r = await self.http.post(self.url + "/embed", json={"inputs": batch, "normalize": True, "truncate": True})
            r.raise_for_status()
            vecs = r.json()
            if len(vecs) != len(batch):
                raise RuntimeError(f"embeddings: got {len(vecs)} vectors for {len(batch)} inputs")
            out.extend(vecs)
        return np.asarray(out, dtype=np.float32)

    async def health(self) -> bool:
        try:
            r = await self.http.get(self.url + "/health", timeout=3)
            return r.status_code == 200
        except httpx.HTTPError:
            return False
