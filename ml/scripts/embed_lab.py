"""Сравнение моделей эмбеддингов без LLM и без записи в Qdrant.

Для модели по адресу TEI (--embeddings) считает:
- retrieval — гибридный поиск по аналитике как у QdrantAnalytics: BM25-выдача берётся из Qdrant только на чтение
  (от модели не зависит), dense-часть — по векторам этой модели в памяти, слияние RRF (k, DENSE_MIN, PREFETCH —
  как в app/analytics.py); метрики — как в разделе retrieval бенчмарка (nDCG@6, recall_direct@6), плюс dense отдельно;
- dedup — разделимость пар склейки по косинусу заголовка и лида (news_text): AUC, сколько дублей и не-дублей выше
  порогов; пороги STORY_SIM у каждой модели свои, поэтому сравнивается AUC и порог при полном охвате дублей;
- rank — косинусы новость × профиль для пула замороженного прогона (--frozen): пишет копию файла с косинусами этой
  модели (bench/frozen/<имя>-<модель>.json) для rank_lab и квантили косинусов для пересчёта SemanticRange.

  python -m scripts.embed_lab --embeddings http://embeddings --frozen rank-<время>.json
"""
import argparse
import asyncio
import json
from pathlib import Path

import httpx
import numpy as np

from app.analytics import COLLECTION, QdrantAnalytics, TEXT_FIELD, chunk_text
from app.config import Settings
from app.qdrant import Qdrant
from app.ranker import news_text
from scripts.bench import BENCH, CachedEmbedder, mean, ndcg


def auc(pos: list[float], neg: list[float]) -> float:
    if not pos or not neg:
        return float("nan")
    return round(sum((p > n) + 0.5 * (p == n) for p in pos for n in neg) / (len(pos) * len(neg)), 3)


async def retrieval(emb: CachedEmbedder, q: Qdrant, data: dict, rrf_k: int) -> dict:
    res = await q.req("POST", f"/collections/{COLLECTION}/points/scroll", {"limit": 2000, "with_payload": True})
    chunks = [{k: v for k, v in p["payload"].items() if k not in ("embedded", TEXT_FIELD)} for p in res["points"]]
    version = chunks[0]["version"]
    by_ref = {c["ref"]: c for c in chunks}
    vecs = await emb.embed([chunk_text(c) for c in chunks])

    def grade(c, rel):
        text = " ".join(c["content"].split())
        return max((r["grade"] for r in rel if c["doc_id"] == r["doc_id"] and r["quote"] in text), default=0)

    rows = []
    for case in data["retrieval"]:
        rel = case["relevant"] if case.get("status") != "pending" else case.get("proposal", case["relevant"])
        qv = (await emb.embed([case["query"]]))[0]
        sims = vecs @ qv
        dense = [chunks[i]["ref"] for i in np.argsort(-sims) if sims[i] >= QdrantAnalytics.DENSE_MIN][:QdrantAnalytics.PREFETCH]
        bm = await q.query(COLLECTION, {"query": {"text": case["query"]}, "using": TEXT_FIELD,
                                        "filter": {"must": [{"key": "version", "match": {"value": version}}]},
                                        "limit": QdrantAnalytics.PREFETCH, "with_payload": ["ref"]})
        bm25 = [h["payload"]["ref"] for h in bm]
        score: dict[str, float] = {}
        for lst in (bm25, dense):
            for rank, ref in enumerate(lst, 1):
                score[ref] = score.get(ref, 0.0) + 1.0 / (rrf_k + rank)
        for ref in score:
            if set(by_ref[ref].get("doc_factors") or []) & set(case["factors"]):
                score[ref] += 0.0005
        hybrid = sorted(score, key=lambda r: -score[r])[:6]
        all_g = [grade(c, rel) for c in chunks]
        direct = [r for r in rel if r["grade"] == 2]

        def metrics(refs):
            top = [by_ref[r] for r in refs[:6]]
            texts = [(c["doc_id"], " ".join(c["content"].split())) for c in top]
            rec = (sum(any(d == r["doc_id"] and r["quote"] in t for d, t in texts) for r in direct) / len(direct)
                   if direct else 1.0)
            return round(ndcg([grade(c, rel) for c in top], all_g, 6), 3), round(rec, 3)

        h, d = metrics(hybrid), metrics([chunks[i]["ref"] for i in np.argsort(-sims)])
        rows.append({"id": case["id"], "hybrid_ndcg@6": h[0], "hybrid_recall@6": h[1], "dense_ndcg@6": d[0],
                     "dense_recall@6": d[1]})
    return {k: mean(r[k] for r in rows) for k in ("hybrid_ndcg@6", "hybrid_recall@6", "dense_ndcg@6", "dense_recall@6")} \
        | {"chunks": len(chunks), "rows": rows}


async def dedup(emb: CachedEmbedder, data: dict, news: dict) -> dict:
    pos, neg = [], []
    for c in data["dedup"]:
        same = c["same"] if c.get("status") != "pending" else c.get("proposal", {}).get("same", c["same"])
        va, vb = await emb.embed([news_text(news[c["a"]]), news_text(news[c["b"]])])
        (pos if same else neg).append(float(va @ vb))
    full = min(pos)  # порог, при котором все дубли — кандидаты
    return {"auc": auc(pos, neg), "dups": len(pos), "non_dups": len(neg),
            "dup_cos_min": round(full, 3), "dup_cos_median": round(float(np.median(pos)), 3),
            "non_dup_cos_median": round(float(np.median(neg)), 3),
            "non_dups_above_full_recall_threshold": sum(n >= full for n in neg),
            "at_0.70": {"dups": sum(p >= 0.70 for p in pos), "non_dups": sum(n >= 0.70 for n in neg)}}


async def rank_cosines(emb: CachedEmbedder, data: dict, news: dict, frozen: str, model: str) -> dict:
    f = json.loads((BENCH / "frozen" / frozen).read_text(encoding="utf-8"))
    ids = [int(i) for i in f["news"]]
    nv = await emb.embed([news_text(news[i]) for i in ids])
    pv = await emb.embed([p["text"] for p in data["profiles"]])
    cos = {p["company_id"]: {str(i): round(float(v @ pvec), 6) for i, v in zip(ids, nv)}
           for p, pvec in zip(data["profiles"], pv)}
    allc = np.array([x for d in cos.values() for x in d.values()])
    out = {**f, "embeddings": model, "cosine": cos}
    slug = model.split("/")[-1]
    path = BENCH / "frozen" / f"{Path(frozen).stem}-{slug}.json"
    path.write_text(json.dumps(out, ensure_ascii=False), encoding="utf-8")
    return {"file": path.name, "quantiles": {str(qq): round(float(np.quantile(allc, qq)), 4)
                                             for qq in (0.1, 0.25, 0.5, 0.75, 0.9, 0.95, 0.99)}}


async def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--embeddings", required=True)
    ap.add_argument("--frozen", default="")
    ap.add_argument("--file", default="benchmark-v3.json")
    args = ap.parse_args()
    s = Settings()
    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    news = {n["id"]: n for n in data["news"]}
    emb = CachedEmbedder(args.embeddings, BENCH / "cache")
    emb.http = httpx.AsyncClient(timeout=600)  # модель без ONNX на CPU отвечает медленнее, чем ждёт сервис
    async with httpx.AsyncClient() as h:
        model = (await h.get(args.embeddings + "/info", timeout=10)).json().get("model_id", "?")
    out = {"model": model}
    out["retrieval"] = await retrieval(emb, Qdrant(s.qdrant_url, s.qdrant_api_key), data, s.rrf_k)
    out["dedup"] = await dedup(emb, data, news)
    if args.frozen:
        out["rank"] = await rank_cosines(emb, data, news, args.frozen, model)
    emb.save()
    print(json.dumps({k: ({kk: vv for kk, vv in v.items() if kk != "rows"} if isinstance(v, dict) else v)
                      for k, v in out.items()}, ensure_ascii=False, indent=1))
    (BENCH / "lab").mkdir(exist_ok=True)
    (BENCH / "lab" / f"embed-{model.split('/')[-1]}.json").write_text(json.dumps(out, ensure_ascii=False, indent=1),
                                                                     encoding="utf-8")


if __name__ == "__main__":
    asyncio.run(main())
