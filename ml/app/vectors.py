"""Векторы профилей компаний по hash профиля.

Профилей 115, на CPU их эмбеддинги считаются минуты: без хранения рестарт ML не укладывался в 5 минут
/v1/rank. ProfileVectors — в памяти (тесты), QdrantProfiles — коллекция profiles в Qdrant.
"""

import numpy as np

from .qdrant import DENSE, Qdrant, point_id

PROFILES_COLLECTION = "profiles"


class ProfileVectors:
    def __init__(self):
        self.mem: dict[str, np.ndarray] = {}

    async def get(self, hashes: list[str]) -> dict[str, np.ndarray]:
        return {h: self.mem[h] for h in hashes if h in self.mem}

    async def put(self, items: dict[str, tuple[str, np.ndarray]]) -> None:
        """items: hash профиля → (company_id, вектор)."""
        self.mem.update({h: v for h, (_, v) in items.items()})


class QdrantProfiles(ProfileVectors):
    def __init__(self, qdrant: Qdrant):
        super().__init__()
        self.q = qdrant

    async def get(self, hashes: list[str]) -> dict[str, np.ndarray]:
        found = await super().get(hashes)
        ids = {point_id(h): h for h in hashes if h not in found}
        if ids:
            for p in await self.q.retrieve(PROFILES_COLLECTION, list(ids)):
                v = (p.get("vector") or {}).get(DENSE)
                if v is not None:
                    found[ids[p["id"]]] = self.mem[ids[p["id"]]] = np.asarray(v, dtype=np.float32)
        return found

    async def put(self, items: dict[str, tuple[str, np.ndarray]]) -> None:
        await super().put(items)
        await self.q.upsert(PROFILES_COLLECTION, [
            {"id": point_id(h), "vector": {DENSE: v.tolist()}, "payload": {"company_id": cid, "hash": h}}
            for h, (cid, v) in items.items()])
