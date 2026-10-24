"""Qdrant (≥ 1.20) по REST: кэш эмбеддингов, индекс аналитики с гибридным поиском, индекс сюжетов.

Коллекции:
- embeddings — кэш векторов bge-m3 по хэшу текста (переживает рестарт, на CPU это минуты счёта);
- analytics — фрагменты аналитики банка: вектор dense + полнотекстовый индекс BM25 на content
  (Qdrant 1.20 считает BM25 сам по payload, без sparse-модели); поиск — RRF двух prefetch;
- news — новости для склейки в сюжеты: вектор, дата публикации, первая новость сюжета.
"""

import logging
import uuid

import httpx

log = logging.getLogger(__name__)

DIM = 1024
DENSE = "dense"


def point_id(key: str) -> str:
    """Стабильный UUID из строкового ключа: Qdrant принимает id только как число или UUID."""
    return str(uuid.uuid5(uuid.NAMESPACE_URL, key))


class QdrantError(Exception):
    pass


class Qdrant:
    def __init__(self, url: str, api_key: str = "", client: httpx.AsyncClient | None = None):
        self.url = url.rstrip("/")
        headers = {"api-key": api_key} if api_key else {}
        self.http = client or httpx.AsyncClient(timeout=60, headers=headers)

    async def req(self, method: str, path: str, body=None, ok404: bool = False):
        try:
            r = await self.http.request(method, self.url + path, json=body)
        except (httpx.ReadError, httpx.RemoteProtocolError):
            # Qdrant закрыл простаивавшее keep-alive соединение — один повтор на новом.
            r = await self.http.request(method, self.url + path, json=body)
        if ok404 and r.status_code == 404:
            return None
        if r.status_code >= 300:
            raise QdrantError(f"qdrant {method} {path}: {r.status_code} {r.text[:300]}")
        return r.json().get("result")

    async def ensure_collection(self, name: str, text_field: str | None = None, keyword_fields=(),
                                float_fields=()) -> None:
        if await self.req("GET", f"/collections/{name}", ok404=True) is None:
            await self.req("PUT", f"/collections/{name}",
                           {"vectors": {DENSE: {"size": DIM, "distance": "Cosine"}}})
            log.info("qdrant: created collection %s", name)
        for f in keyword_fields:
            await self.req("PUT", f"/collections/{name}/index?wait=true",
                           {"field_name": f, "field_schema": "keyword"})
        for f in float_fields:
            await self.req("PUT", f"/collections/{name}/index?wait=true",
                           {"field_name": f, "field_schema": "float"})
        if text_field:
            await self.ensure_text_index(name, text_field)

    async def ensure_text_index(self, name: str, field: str) -> None:
        """Полнотекстовый индекс с BM25 и русским стеммером. Если русский пресет стоп-слов недоступен,
        индекс создаётся без стоп-слов: BM25 и так снижает вес частых слов через IDF."""
        base = {"type": "text", "tokenizer": "word", "lowercase": True, "min_token_len": 2,
                "stemmer": {"type": "snowball", "language": "russian"}, "scoring": {"type": "bm25"}}
        for schema in ({**base, "stopwords": {"languages": ["russian"]}}, base):
            try:
                await self.req("PUT", f"/collections/{name}/index?wait=true",
                               {"field_name": field, "field_schema": schema})
                return
            except QdrantError as e:
                log.warning("qdrant: text index %s.%s %s: %s", name, field,
                            "with stopwords" if "stopwords" in schema else "", e)
        raise QdrantError(f"не удалось создать полнотекстовый индекс {name}.{field}")

    async def upsert(self, name: str, points: list[dict]) -> None:
        for i in range(0, len(points), 256):
            await self.req("PUT", f"/collections/{name}/points?wait=true", {"points": points[i:i + 256]})

    async def update_vectors(self, name: str, points: list[dict]) -> None:
        for i in range(0, len(points), 256):
            await self.req("PUT", f"/collections/{name}/points/vectors?wait=true", {"points": points[i:i + 256]})

    async def retrieve(self, name: str, ids: list[str], with_vector: bool = True) -> list[dict]:
        out = []
        for i in range(0, len(ids), 512):
            out += await self.req("POST", f"/collections/{name}/points",
                                  {"ids": ids[i:i + 512], "with_vector": with_vector, "with_payload": True}) or []
        return out

    async def count(self, name: str, flt: dict | None = None) -> int:
        res = await self.req("POST", f"/collections/{name}/points/count", {"filter": flt, "exact": True})
        return res["count"]

    async def delete(self, name: str, flt: dict) -> None:
        await self.req("POST", f"/collections/{name}/points/delete?wait=true", {"filter": flt})

    async def query(self, name: str, body: dict) -> list[dict]:
        res = await self.req("POST", f"/collections/{name}/points/query", body)
        return res.get("points", []) if isinstance(res, dict) else res

    async def health(self) -> bool:
        try:
            r = await self.http.get(self.url + "/healthz", timeout=3)
            return r.status_code == 200
        except httpx.HTTPError:
            return False
