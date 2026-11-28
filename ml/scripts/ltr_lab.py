"""H-R2-lite: learned reranker на имеющихся слабых метках (без новой разметки).

Датасет: все допущенные пары (nid, company, role) из case_feed на frozen
v4-dev. Признаки — компоненты скоринга + поля enrichment + (опционально)
слабые сигналы judge15/listwise/linkcheck/frida из кэшей bench/lab.

Цели:
- gold: grade из ranks-кейсов (только для оценки и для ceiling-диагностики);
- weak: композит judge→listwise→linkcheck (реалистичная цель для прода).

Модель: HistGradientBoostingClassifier (grade>=1),_groupKFold по кейсам.
Выдача: product_feed, где priority = предсказанная вероятность (scores
оставляем для выбора представителя и admission — admission не трогаем).

  python -m scripts.ltr_lab [--out bench/lab]
"""
import argparse
import json
from pathlib import Path

import numpy as np
from sklearn.ensemble import HistGradientBoostingClassifier
from sklearn.model_selection import GroupKFold

from app.priority import feed_priority, priority_reasons
from app.ranker import parse_time
from app import scoring as S
from scripts.bench import BENCH, product_feed
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.link_check_lab import case_feed, case_metrics, aggregate, FROZEN

LINK_RANK = {"direct": 2, "indirect": 1, "none": 0}
EVENT_TYPES = ["regulation", "finance", "market", "tech", "social", "other"]
STAGES = ["decision", "proposal", "forecast", "observation", "retrospective", "other"]
GEO_SCOPES = ["local", "regional", "federal", "international", "limited", "unknown"]


def features(lab: Lab, ctx, nid: int, cid: str, role: str, sig: dict | None = None) -> list[float]:
    scores, priorities, roots, published_at = ctx
    b = lab.components({}).get((nid, cid, role))
    e = lab.ranked[nid]["enrichment"]
    n = lab.news[nid]
    cos = lab.frozen["cosine"][cid][str(nid)]
    c = (b or {}).get("components") or {}
    link = (b or {}).get("link") or "none"
    age_h = max(0.0, (lab.as_of - parse_time(n["published_at"])).total_seconds() / 3600)
    rec = S.recency_of(age_h)
    imp = 0.6 + 0.4 * S.clamp(e.get("importance") or 0)
    sig = sig or {}
    f = [
        scores.get(nid, 0.0), priorities.get(nid, 0.0),
        c.get("factor", 0.0), c.get("sector", 0.0), c.get("geo", 0.0),
        c.get("semantic", 0.0), c.get("trust", 1.0), cos,
        1.0 if link == "direct" else 0.0, 1.0 if link == "indirect" else 0.0,
        imp, rec, age_h / 24.0,
        float(n.get("trust") or 1),
        len(e.get("factors") or []), len(e.get("markets") or []),
        len(e.get("countries") or []), len(e.get("key_facts") or []),
        len(e.get("entities") or []),
    ]
    f += [1.0 if e.get("event_type") == t else 0.0 for t in EVENT_TYPES]
    f += [1.0 if e.get("event_stage") == t else 0.0 for t in STAGES]
    f += [1.0 if (e.get("geography") or {}).get("scope") == g else 0.0 for g in GEO_SCOPES]
    f += [1.0 if priority_reasons(role, e) else 0.0]
    if sig:
        f += [float(sig.get("judge") or 0), float(sig.get("listwise") or 0),
              float(sig.get("link") or 0), float(sig.get("frida") or 0.0)]
    return f


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default="bench/lab")
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    cases = list(lab.cases)

    jd_v = json.loads((BENCH / "lab/judge15-verdicts.json").read_text(encoding="utf-8"))
    lk_v = json.loads((BENCH / "lab/linkcheck-verdicts.json").read_text(encoding="utf-8"))
    fr_v = json.loads((BENCH / "lab/frida-wide-score.json").read_text(encoding="utf-8")) \
        if (BENCH / "lab/frida-wide-score.json").exists() else {}
    lw_v = json.loads((BENCH / "lab/listwise-verdicts.json").read_text(encoding="utf-8"))

    # case_id -> (cid, role)
    case_cr = {c["id"]: (c["company_id"], c["role"]) for c in cases}

    def weak_of(nid, cid, role, case_id):
        j = jd_v.get(f"{nid}|{cid}|{role}") or {}
        l = lk_v.get(f"{nid}|{cid}|{role}") or {}
        fr = fr_v.get(f"{nid}|{cid}|{role}") or {}
        lw = ((lw_v.get(case_id) or {}).get(str(nid)) or {})
        return {"judge": j.get("grade"), "listwise": lw.get("grade"),
                "link": LINK_RANK.get(l.get("link"), 0), "frida": fr.get("score")}

    # Датасет: для каждого кейса — допущенные кандидаты (кормим top-15, как у сигналов)
    rows, ys_gold, ys_weak, groups, meta = [], [], [], [], {}
    feeds, ctxs = {}, {}
    for c in cases:
        feed, ctx = case_feed(lab, c)
        feeds[c["id"]], ctxs[c["id"]] = feed, ctx
        scores = ctx[0]
        cand = [n for n in feed[:15] if n in scores] or feed[:15]
        grades = {int(k): g for k, g in c["grades"].items()}
        for nid in cand:
            if nid not in scores:
                continue
            w = weak_of(nid, c["company_id"], c["role"], c["id"])
            has_weak = any(w[k] not in (None, 0) for k in ("judge", "listwise", "link", "frida"))
            if nid not in grades:
                continue
            meta[(c["id"], nid)] = {"gold": grades[nid], "weak": w}
            rows.append((c["id"], nid, c["company_id"], c["role"], bool(has_weak)))
            ys_gold.append(grades[nid])
            # weak-цель: judge > listwise > link; frida только фича
            wg = w.get("judge") if w.get("judge") is not None else w.get("listwise")
            if wg is None:
                wg = {2: 2, 1: 1, 0: 0}.get(w.get("link"), 0)
            ys_weak.append(int(wg))
            groups.append(c["id"])

    print(f"строк: {len(rows)}, кейсов: {len(cases)}")
    X_base = np.array([features(lab, ctxs[r[0]], r[1], r[2], r[3], {}) for r in rows], dtype=float)
    X_full = np.array([features(lab, ctxs[r[0]], r[1], r[2], r[3],
                                {"judge": meta[(r[0], r[1])]["weak"].get("judge") or 0,
                                 "listwise": meta[(r[0], r[1])]["weak"].get("listwise") or 0,
                                 "link": meta[(r[0], r[1])]["weak"].get("link") or 0,
                                 "frida": meta[(r[0], r[1])]["weak"].get("frida") or 0.0})
                      for r in rows], dtype=float)
    y_gold = np.array(ys_gold)
    y_weak = np.array(ys_weak)
    groups = np.array(groups)

    y_bin_gold = (y_gold >= 1).astype(int)
    y_bin_weak = (y_weak >= 1).astype(int)
    gkf = GroupKFold(n_splits=5)
    pred_gold_on_gold = np.zeros(len(rows))
    pred_weak_on_gold = np.zeros(len(rows))
    pred_full_on_gold = np.zeros(len(rows))
    for tr, te in gkf.split(X_base, y_bin_gold, groups):
        m1 = HistGradientBoostingClassifier(max_iter=200, learning_rate=0.06, max_depth=3,
                                            l2_regularization=1.0, random_state=0)
        m1.fit(X_base[tr], y_bin_gold[tr])
        pred_gold_on_gold[te] = m1.predict_proba(X_base[te])[:, 1]
        m2 = HistGradientBoostingClassifier(max_iter=200, learning_rate=0.06, max_depth=3,
                                            l2_regularization=1.0, random_state=0)
        m2.fit(X_base[tr], y_bin_weak[tr])
        pred_weak_on_gold[te] = m2.predict_proba(X_base[te])[:, 1]
        m3 = HistGradientBoostingClassifier(max_iter=200, learning_rate=0.06, max_depth=3,
                                            l2_regularization=1.0, random_state=0)
        m3.fit(X_full[tr], y_bin_weak[tr])
        pred_full_on_gold[te] = m3.predict_proba(X_full[te])[:, 1]

    # Выдача: priority = предсказание (только для кандидатов из датасета)
    variants = {"base": None, "ltr_gold": pred_gold_on_gold, "ltr_weak": pred_weak_on_gold,
                "ltr_weak_full": pred_full_on_gold}
    pred_map = {(r[0], r[1]): i for i, r in enumerate(rows)}
    rows_out = {k: [] for k in variants}
    for c in cases:
        cid = c["id"]
        feed, ctx = feeds[cid], ctxs[cid]
        scores, priorities, roots, published_at = ctx
        grades = {int(k): g for k, g in c["grades"].items()}
        for name, pred in variants.items():
            if pred is None:
                f = feed
            else:
                adj = dict(priorities)
                for nid in scores:
                    i = pred_map.get((cid, nid))
                    if i is not None:
                        adj[nid] = float(pred[i])
                f = product_feed(scores, adj, roots, published_at)
            rows_out[name].append({"id": cid, **case_metrics(f, grades, lab.news)})

    report = {"rows": len(rows), "cases": len(cases), "metrics": {}}
    for name, rs in rows_out.items():
        report["metrics"][name] = aggregate(rs)
    out = Path(args.out) / "ltr-report.json"
    out.write_text(json.dumps(report, ensure_ascii=False, indent=1), encoding="utf-8")
    for name, m in report["metrics"].items():
        print(f"{name:16s} nDCG@5={m.get('all_ndcg@5')}  P={m.get('all_precision')}  "
              f"R={m.get('all_recall')}  n10={m.get('all_ndcg@10')}")
    print("→", out)


if __name__ == "__main__":
    main()
