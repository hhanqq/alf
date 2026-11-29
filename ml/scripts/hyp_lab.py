"""Дешёвые гипотезы фильтрации (H1/H5/H6) на frozen-снимке любого бенчмарка.

Для каждой пары (кейс × nid пула) считает S.score → breakdown, применяет вариант
правил и собирает ленту. Метрики — nDCG@5 / precision / recall как feed_sim:
recall считается по всем размеченным релевантным кейса (включая недопущенные).

Варианты:
  base            — link!=none и score>=MIN_SCORE, порядок по score
  macro_<rmw>_<imp> — H1: +ярус link=none с role_weight>=rmw, importance>=imp,
                      domestic; отдельным нижним ярусом после основных
  fonly_<p>       — H5: sector==0 и geo==0 → score *= p (переупорядочивание)
  mkt_<n>         — H6: len(markets)>n → sector=min(sector,0.5), пересчёт score
  комбо           — выбранные комбинации через '+'

  python -m scripts.hyp_lab --file benchmark-holdout.json --frozen rank-20261129-011851.json
"""
import argparse
import json
import sys
from collections import defaultdict
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np

from app import scoring as S
from app.ranker import parse_time
from app.scoring import ScoreInput
from app.taxonomy import ROLE_FACTOR_WEIGHT, ROLE_WEIGHT_POWER, canonical_role
from scripts.bench import BENCH, ndcg
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab, SEM


def pair_rows(lab: Lab):
    """Все размеченные пары всех кейсов → [{case,nid,score,link,comp,e,news}]."""
    rows = []
    for c in lab.cases:
        cid, role = c["company_id"], canonical_role(c["role"])
        grades = {int(k): int(g) for k, g in (c.get("grades") or {}).items()}
        pool = set(c.get("pool") or []) | set(grades)
        for nid in pool:
            if nid not in lab.ranked or str(nid) not in lab.frozen["cosine"].get(cid, {}):
                continue
            if nid not in grades:
                continue
            n = lab.news[nid]
            e = lab.ranked[nid]["enrichment"]
            cos = lab.frozen["cosine"][cid][str(nid)]
            inp = ScoreInput(e, cos, float(n.get("trust") or 1), parse_time(n["published_at"]))
            b, _ = S.score(inp, lab.profiles[cid], role, lab.as_of, SEM)
            rows.append({"case": c["id"], "nid": nid, "cid": cid, "role": role,
                         "grade": grades[nid], "b": b, "e": e, "news": n})
    return rows


def rescore(b: dict, role: str, sector_adj: float | None = None,
            score_mul: float = 1.0) -> float:
    """Пересчёт total из components с поправкой sector и/или множителем."""
    c = b["components"]
    wf, ws, wg, wsem = S.ROLE_WEIGHTS.get(role, S.DEFAULT_WEIGHTS)
    sector = c["sector"] if sector_adj is None else sector_adj
    base = wf * c["factor"] + ws * sector + wg * c["geo"] + wsem * c["semantic"]
    total = min(1.0, base * c["importance"] * c["trust"] * c["recency"])
    if b["link"] == "conditional":
        total *= 1.0  # CONDITIONAL_PENALTY по умолчанию 1.0
    if any(r.startswith("существенное событие для всех компаний") for r in b["reasons"]):
        total = max(total, S.MIN_SCORE)
    return round(total * score_mul, 4)


def role_max_weight(role: str, e: dict) -> float:
    rw = ROLE_FACTOR_WEIGHT.get(role, {})
    return max((rw.get(f, 1.0) ** ROLE_WEIGHT_POWER for f in (e.get("factors") or [])), default=0.0)


def feed_for(rows, spec: str):
    """Возвращает {case: [nids по порядку]} для варианта spec."""
    parts = spec.split("+")
    by_case = defaultdict(list)
    for r in rows:
        by_case[r["case"]].append(r)
    out = {}
    for case, rs in by_case.items():
        main, macro = [], []
        for r in rs:
            b, e, role = r["b"], r["e"], r["role"]
            score = b["score"]
            sector_adj, mul = None, 1.0
            for p in parts:
                if p.startswith("fonly_"):
                    pen = float(p.split("_")[1])
                    if b["components"]["sector"] == 0 and b["components"]["geo"] == 0:
                        mul *= pen
                elif p.startswith("mkt_"):
                    n = int(p.split("_")[1])
                    if len(e.get("markets") or []) > n:
                        sector_adj = min(b["components"]["sector"], 0.5)
            if sector_adj is not None or mul != 1.0:
                score = rescore(b, role, sector_adj, mul)
            admitted = b["link"] != "none" and score >= S.MIN_SCORE
            if admitted:
                main.append((score, r["nid"]))
            elif any(p.startswith("macro_") for p in parts) and b["link"] == "none":
                # H1: role-macro ярус — фоновые макро/отраслевые для роли
                for p in parts:
                    if p.startswith("macro_"):
                        _, rmw, imp = p.split("_")
                        if (role_max_weight(role, e) >= float(rmw)
                                and float(e.get("importance") or 0) >= float(imp)
                                and not (e.get("countries") or [])):
                            macro.append((score, r["nid"]))
                            break
        main.sort(key=lambda t: -t[0])
        macro.sort(key=lambda t: -t[0])
        out[case] = [nid for _, nid in main] + [nid for _, nid in macro]
    return out


def metrics(feeds, rows):
    grades_by_case = defaultdict(dict)
    for r in rows:
        grades_by_case[r["case"]][r["nid"]] = r["grade"]
    mets = []
    for case, feed in feeds.items():
        g = grades_by_case[case]
        order = [n for n in feed if n in g]
        rel = [n for n, x in g.items() if x >= 1]
        hits = [n for n in order if g.get(n, 0) >= 1]
        ideal = sorted(g.values(), reverse=True)
        mets.append({"precision": len(hits) / len(order) if order else 0.0,
                     "recall": len(hits) / len(rel) if rel else 1.0,
                     "ndcg@5": ndcg([g[n] for n in order], ideal, 5)})
    return {k: round(float(np.mean([m[k] for m in mets])), 4) for k in ("precision", "recall", "ndcg@5")}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", required=True)
    ap.add_argument("--frozen", required=True)
    ap.add_argument("--variants", default="base")
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / args.file).read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    rows = pair_rows(lab)
    print(f"{args.file}: кейсов={len(lab.cases)} пар={len(rows)} pos={sum(r['grade'] >= 1 for r in rows)}")

    for spec in args.variants.split(","):
        feeds = feed_for(rows, spec)
        print(f"{spec:40s} {metrics(feeds, rows)}")


if __name__ == "__main__":
    main()
