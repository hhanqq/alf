"""Holdout-ранк на ноябрьских данных прода: выбор сюжетов, вход для слепой разметки,
замер формулы vs learned-ранкера на свежих парах (вне обучения CatBoost).

Данные: alf/bench/holdout-work/{x_news.json,x_profiles.json} — выгрузка прода 19–28.11
(scripts/holdout_export.py, только чтение). Профили — 14 компаний benchmark-v4,
роли — до двух самых частых на компанию. Метки — два независимых прохода
rubric_link.md (Devin-субагенты), сведение как в bench_labels (agree → значение,
расхождение → min).

  python -m scripts.holdout_rank_lab build   # выборка + входы разметки
  python -m scripts.holdout_rank_lab score   # embeddings + formula/learned + nDCG
"""

import argparse
import asyncio
import json
import math
import sys
from collections import Counter, defaultdict
from datetime import datetime, timezone
from pathlib import Path

import numpy as np

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from app.embed import Embedder  # noqa: E402
from app.learned import LearnedRanker, extract as learned_extract  # noqa: E402
from app.priority import feed_priority, priority_reasons  # noqa: E402
from app.ranker import news_text, parse_time  # noqa: E402
from app.scoring import ScoreInput, score  # noqa: E402
from app.taxonomy import canonical_role  # noqa: E402
from scripts.bench import ndcg, product_feed  # noqa: E402

HERE = Path(__file__).resolve().parents[1]
WORKSPACE = HERE.parent.parent
WORK = WORKSPACE / "alf" / "bench" / "holdout-work" / "holdout-rank"
BENCH_V4 = WORKSPACE / "alf" / "ml" / "bench" / "benchmark-v4.json"
TOP_NEWS_PER_DAY = 3
MAX_ROLES_PER_COMPANY = 2
TOP_K = 5


def build() -> None:
    news = json.loads((WORK.parent / "x_news.json").read_text(encoding="utf-8"))
    profiles = {p["company_id"]: p for p in
                json.loads((WORK.parent / "x_profiles.json").read_text(encoding="utf-8"))}
    v4 = json.loads(BENCH_V4.read_text(encoding="utf-8"))

    # --- сюжеты: представитель = новость с max (importance, published); до TOP_NEWS_PER_DAY в день
    by_story = defaultdict(list)
    for n in news:
        by_story[n.get("story_id") or n["id"]].append(n)
    reps = []
    for sid, items in by_story.items():
        rep = max(items, key=lambda n: (float(n.get("importance") or 0), n["published_at"]))
        reps.append(rep)
    reps.sort(key=lambda n: n["published_at"], reverse=True)
    per_day, picked = Counter(), []
    for n in reps:
        day = n["published_at"][:10]
        if per_day[day] < TOP_NEWS_PER_DAY:
            per_day[day] += 1
            picked.append(n)
    picked = picked[:30]
    nid_of = {f"N{i + 1}": n["id"] for i, n in enumerate(picked)}
    code_of = {v: k for k, v in nid_of.items()}

    # --- компании и роли из v4
    role_count = defaultdict(Counter)
    for row in v4["rank"]:
        role_count[row["company_id"]][row["role"]] += 1
    cases = []
    missing = []
    for cid, counter in sorted(role_count.items()):
        if cid not in profiles:
            missing.append(cid)
            continue
        for role, _ in counter.most_common(MAX_ROLES_PER_COMPANY):
            cases.append({"company_id": cid, "role": role})
    if missing:
        print("нет профиля в x_profiles:", missing)

    (WORK / "label-input").mkdir(parents=True, exist_ok=True)
    meta = {"news": [{"code": code_of[n["id"]], "id": n["id"], "story_id": n.get("story_id"),
                      "title": n["title"], "published_at": n["published_at"]} for n in picked],
            "cases": cases, "nid_of": nid_of}
    (WORK / "meta.json").write_text(json.dumps(meta, ensure_ascii=False, indent=1), encoding="utf-8")

    for cid in sorted({c["company_id"] for c in cases}):
        p = profiles[cid]
        f = p["features"]
        roles = sorted({c["role"] for c in cases if c["company_id"] == cid})
        lines = [f"ПРОФИЛЬ КОМПАНИИ {cid}", p["profile_text"], "",
                 "Структурные признаки:",
                 f"- ОКВЭД: {f.get('okved_name')} (код {f.get('okved_code')}, раздел {f.get('okved_section_name')})",
                 f"- Продукты банка: {', '.join(f.get('products') or []) or 'нет'}",
                 f"- Страны ФТС: {', '.join(f.get('fts_countries') or []) or 'нет'}",
                 f"- Получатели платежей: {json.dumps(f.get('payment_recipients'), ensure_ascii=False)}",
                 f"- Отправители платежей: {json.dumps(f.get('payment_senders'), ensure_ascii=False)}",
                 f"- Работники: {f.get('workers')}; регион: {f.get('region')} ({f.get('city')})",
                 f"- Выручка: {f.get('revenue_rub')}; возраст компании: {f.get('age')}",
                 f"- Факторы экспозиции: {', '.join(sorted({x.get('factor') for x in f.get('exposures') or []}))}",
                 "", f"РОЛИ ДЛЯ ОЦЕНКИ: {', '.join(roles)}", "", "НОВОСТИ:"]
        for n in picked:
            body = (n.get("body") or "").strip()
            text = (n.get("summary") or "").strip()
            if body and body != text:
                text = f"{text} {body[:1200]}".strip()
            lines.append(f"[{code_of[n['id']]}] {n['title']}\n  {text}")
        (WORK / "label-input" / f"{cid}.txt").write_text("\n".join(lines), encoding="utf-8")

    print(f"news={len(picked)} cases={len(cases)} companies={len({c['company_id'] for c in cases})}")
    print("workdir:", WORK)


def _read_raw(pattern: str) -> dict:
    out = {}
    for path in sorted((WORK / "labels_raw").glob(pattern)):
        for line in path.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if line.startswith("{"):
                r = json.loads(line)
                out[r["key"]] = r
    return out


def load_labels() -> dict:
    """labels_raw/{a,b}_*.jsonl → {(cid, code, role): grade} + статистика согласия."""
    a = _read_raw("a_*.jsonl")
    b = _read_raw("b_*.jsonl")
    meta = json.loads((WORK / "meta.json").read_text(encoding="utf-8"))
    out, stats = {}, Counter()
    for key, ra in a.items():
        rb = b.get(key)
        if not rb:
            stats["missing_b"] += 1
            continue
        for role in ra.get("grades") or {}:
            ga, gb = int(ra["grades"][role]), int((rb.get("grades") or {}).get(role, 0))
            cid, code = key.split(":")
            g = {"status": "agreed" if ga == gb else "pending", "a": ga, "b": gb,
                 "value": ga if ga == gb else min(ga, gb)}
            stats[g["status"]] += 1
            out[(cid, code, role)] = g
    (WORK / "labels_merged.json").write_text(json.dumps(
        {f"{k[0]}:{k[1]}:{k[2]}": v for k, v in out.items()}, ensure_ascii=False, indent=1), encoding="utf-8")
    print("labels:", dict(stats), "total:", len(out))
    return out


async def embed_all(texts: list[str]) -> np.ndarray:
    emb = Embedder("http://localhost:18181")
    return await emb.embed(texts)


async def score_all() -> None:
    meta = json.loads((WORK / "meta.json").read_text(encoding="utf-8"))
    labels = load_labels()
    news_all = {n["id"]: n for n in json.loads((WORK.parent / "x_news.json").read_text(encoding="utf-8"))}
    profiles = {p["company_id"]: p for p in
                json.loads((WORK.parent / "x_profiles.json").read_text(encoding="utf-8"))}
    news = [news_all[i] for i in meta["nid_of"].values()]
    codes = list(meta["nid_of"])
    cids = sorted({c["company_id"] for c in meta["cases"]})

    nvec = await embed_all([news_text(n) for n in news])
    pvec = await embed_all([profiles[c]["profile_text"] for c in cids])
    pvec_of = dict(zip(cids, pvec))

    learned = LearnedRanker()
    sem = learned.sem
    now = datetime.now(timezone.utc)
    roles_order = learned.roles

    grades_of = defaultdict(dict)  # (cid, role) -> {code: grade}
    for (cid, code, role), g in labels.items():
        if g["status"] in ("agreed", "pending"):
            grades_of[(cid, role)][code] = g["value"]

    results = []
    for case in meta["cases"]:
        cid, role = case["company_id"], canonical_role(case["role"])
        feats = profiles[cid]["features"]
        pv = pvec_of[cid]
        pairs = []
        for n, code, nv in zip(news, codes, nvec):
            e = {k: v for k, v in news_all[n["id"]].items() if k != "id"}
            e["relevant"] = True
            cos = float(np.dot(nv, pv))
            pub = parse_time(n["published_at"])
            x, b, admitted = learned_extract(e, cos, 1.0, pub, feats, role, now, sem, roles_order)
            p = learned.predict(x)
            reasons = priority_reasons(role, e)
            pairs.append({"code": code, "nid": n["id"], "story": n.get("story_id") or n["id"],
                          "published": pub, "e": e, "cos": cos,
                          "formula": (b["score"], admitted, feed_priority(b["score"], reasons)),
                          "learned": (p, p >= learned.min_p, feed_priority(p, reasons))})

        feeds = {}
        for model in ("formula", "learned"):
            scores = {q["nid"]: q[model][0] for q in pairs if q[model][1]}
            prios = {q["nid"]: q[model][2] for q in pairs if q[model][1]}
            roots = {q["nid"]: q["story"] for q in pairs}
            pub_at = {q["nid"]: q["published"] for q in pairs}
            feeds[model] = product_feed(scores, prios, roots, pub_at)

        gmap = grades_of.get((cid, case["role"]), {})
        nid2code = {v: k for k, v in meta["nid_of"].items()}
        all_grades = [labels[k]["value"] for k in labels
                      if k[0] == cid and k[2] == case["role"]]
        row = {"case": f"{cid}:{case['role']}", "pool": len(pairs),
               "positives": sum(1 for v in all_grades if v >= 1)}
        for model in ("formula", "learned"):
            feed_codes = [nid2code[n] for n in feeds[model][:TOP_K] if n in nid2code]
            ranked = [gmap.get(c, 0) for c in feed_codes]
            row[model] = {"ndcg": round(ndcg(ranked, all_grades, TOP_K), 3),
                          "top5": feed_codes,
                          "top5_grades": ranked}
        results.append(row)

    agg = {}
    for model in ("formula", "learned"):
        vals = [r[model]["ndcg"] for r in results]
        prec = [sum(1 for g in r[model]["top5_grades"] if g >= 1) / TOP_K for r in results]
        rec = []
        for r in results:
            pos = sum(1 for g in r[model]["top5_grades"] if g >= 1)
            tot = max(1, r["positives"])
            rec.append(min(1.0, pos / tot))
        agg[model] = {"ndcg@5": round(float(np.mean(vals)), 3), "precision@5": round(float(np.mean(prec)), 3),
                      "recall@5": round(float(np.mean(rec)), 3)}
    out = {"as_of": now.isoformat(), "n_news": len(news), "n_cases": len(results),
           "labels_status": dict(Counter(g["status"] for g in labels.values())),
           "aggregate": agg, "cases": results}
    (WORK / "holdout-report.json").write_text(json.dumps(out, ensure_ascii=False, indent=1), encoding="utf-8")
    print(json.dumps(agg, ensure_ascii=False, indent=1))
    wins = sum(1 for r in results if r["learned"]["ndcg"] > r["formula"]["ndcg"])
    losses = sum(1 for r in results if r["learned"]["ndcg"] < r["formula"]["ndcg"])
    print(f"learned vs formula: wins={wins} losses={losses} ties={len(results) - wins - losses}")


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("cmd", choices=["build", "score"])
    args = ap.parse_args()
    if args.cmd == "build":
        build()
    else:
        asyncio.run(score_all())
