"""Обучение learned-ранкера на всех gold-парах (v3 + v4-dev), group-CV по новости.

Данные: benchmark-v3.json (34 кейса) + v4-dev slice benchmark-v4.json (55 кейсов),
фичи — frozen rank-v7.2-geo.json (enrichment + cosine), тот же код пути, что и
ltr_diagnostic, но роли собираются из данных, не из константы.

Модели: LogisticRegression, HistGradientBoosting, CatBoost (Logloss + YetiRank).
Честная оценка: GroupKFold по nid; дополнительно cross-benchmark
(train v3 → test v4-dev и наоборот) — проверка генерализации на другой разметке.

Метрики: pair AUC / P / R; симуляция ленты по кейсу — model score как единый
ранжир с admission по порогу (без link-gate и MIN_SCORE формулы):
precision/recall/nDCG@5 против формулы на тех же кейсах.

  python -m scripts.train_ltr [--frozen rank-v7.2-geo.json]
"""
import argparse
import json
import sys
from collections import defaultdict
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np
from sklearn.ensemble import HistGradientBoostingClassifier
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import roc_auc_score
from sklearn.model_selection import GroupKFold

from app.scoring import ScoreInput
from app import scoring as S
from app.ranker import parse_time
from scripts.bench import BENCH, ndcg
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab, SEM

LINKS = ["direct", "conditional", "none"]


def collect(lab: Lab, source: str, roles: list[str]):
    """Все размеченные пары кейсов → (features, grade, meta)."""
    rows = []
    for c in lab.cases:
        cid, role = c["company_id"], T_canonical(c["role"])
        grades = {int(k): g for k, g in (c.get("grades") or {}).items()}
        pool = set(c.get("pool") or []) | set(grades)
        for nid in pool:
            if nid not in lab.ranked or str(nid) not in lab.frozen["cosine"].get(cid, {}):
                continue
            g = grades.get(nid)
            if g is None:
                continue
            n = lab.news[nid]
            cos = lab.frozen["cosine"][cid][str(nid)]
            e = lab.ranked[nid]["enrichment"]
            inp = ScoreInput(e, cos, float(n.get("trust") or 1), parse_time(n["published_at"]))
            b, admitted = S.score(inp, lab.profiles[cid], role, lab.as_of, SEM)
            comp = b["components"]
            age_h = max(0.0, (lab.as_of - parse_time(n["published_at"])).total_seconds() / 3600)
            rec = S.recency_of(age_h)
            geo = e.get("geography") or {}
            x = [comp["factor"], comp["sector"], comp["geo"], comp["semantic"], comp["importance"],
                 comp["trust"], comp["recency"], float(admitted), cos, float(n.get("trust") or 1), rec,
                 float(e.get("importance") or 0), len(e.get("factors") or []), len(e.get("markets") or []),
                 len(e.get("countries") or []), len(e.get("key_facts") or []),
                 float(e.get("effective_date") is not None),
                 len(geo.get("region_codes") or []),
                 float((geo.get("scope") or "") == "limited"),
                 float((geo.get("scope") or "") == "federal")]
            x += [1.0 if b["link"] == l else 0.0 for l in LINKS]
            x += [1.0 if role == r else 0.0 for r in roles]
            rows.append({"x": x, "grade": int(g), "rel": int(g >= 1),
                         "case": c["id"], "nid": nid, "cid": cid, "role": role,
                         "score": b["score"], "admitted": admitted, "link": b["link"],
                         "source": source, "roles": roles})
    return rows


def T_canonical(role: str) -> str:
    from app.taxonomy import canonical_role
    return canonical_role(role)


def case_metrics(order, grades):
    rel = [n for n, g in grades.items() if g >= 1]
    hits = [n for n in order if grades.get(n, 0) >= 1]
    ideal = sorted(grades.values(), reverse=True)
    return {"precision": len(hits) / len(order) if order else 0.0,
            "recall": len(hits) / len(rel) if rel else 1.0,
            "ndcg@5": ndcg([grades[n] for n in order], ideal, 5)}


def feed_sim(rows, score_key, admit_key=None):
    """По кейсу: только допущенные пары (admit_key) сортируются по score_key → метрики.
    recall считается по ВСЕМ размеченным релевантным кейса (даже недопущенным)."""
    by_case, full = defaultdict(list), defaultdict(dict)
    for r in rows:
        full[(r["source"], r["case"])][r["nid"]] = r["grade"]
        if admit_key is not None and not admit_key(r):
            continue
        by_case[(r["source"], r["case"])].append(r)
    out = {}
    for key, items in by_case.items():
        all_grades = full[key]
        order = [r["nid"] for r in sorted(items, key=lambda r: -score_key(r))]
        rel = [n for n, g in all_grades.items() if g >= 1]
        hits = [n for n in order if all_grades.get(n, 0) >= 1]
        ideal = sorted(all_grades.values(), reverse=True)
        out[key] = {"precision": len(hits) / len(order) if order else 0.0,
                    "recall": len(hits) / len(rel) if rel else 1.0,
                    "ndcg@5": ndcg([all_grades[n] for n in order if n in all_grades], ideal, 5)}
    return out


def agg(mets):
    return {k: round(float(np.mean([m[k] for m in mets.values()])), 4) for k in ("precision", "recall", "ndcg@5")}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", default="rank-v7.2-geo.json")
    args = ap.parse_args()

    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))

    data3 = json.loads((BENCH / "benchmark-v3.json").read_text(encoding="utf-8"))
    lab3 = Lab(data3, frozen)
    data4 = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    lab4 = Lab(data4, frozen)
    roles = sorted({T_canonical(c["role"]) for c in lab3.cases + lab4.cases})
    datasets = {"v3": collect(lab3, "v3", roles), "v4": collect(lab4, "v4", roles)}

    # дедуп (nid,cid,role): v4 перезаписывает v3 (новее рубрика); считаем конфликты grade
    grade3 = {(r["nid"], r["cid"], r["role"]): r["grade"] for r in datasets["v3"]}
    conflicts = sum(1 for r in datasets["v4"]
                    if (r["nid"], r["cid"], r["role"]) in grade3 and grade3[(r["nid"], r["cid"], r["role"])] != r["grade"])
    merged = {(r["nid"], r["cid"], r["role"]): r for r in datasets["v3"]}
    merged.update({(r["nid"], r["cid"], r["role"]): r for r in datasets["v4"]})
    all_rows = list(merged.values())
    print(f"v3 pairs={len(datasets['v3'])} pos={sum(r['rel'] for r in datasets['v3'])} | "
          f"v4 pairs={len(datasets['v4'])} pos={sum(r['rel'] for r in datasets['v4'])} | "
          f"merged={len(all_rows)} pos={sum(r['rel'] for r in all_rows)} grade_conflicts={conflicts}")

    roles = sorted({r["role"] for r in all_rows})
    nfeat = len(all_rows[0]["x"])
    X = np.array([r["x"] for r in all_rows])
    y = np.array([r["rel"] for r in all_rows])
    grade = np.array([r["grade"] for r in all_rows])
    groups = np.array([r["nid"] for r in all_rows])
    srcs = np.array([r["source"] for r in all_rows])
    print(f"features={nfeat} roles={len(roles)}")

    # --- baseline формулы на тех же парах (с admission формулы) ---
    for src in ("v3", "v4"):
        sub = [r for r in all_rows if r["source"] == src]
        m = feed_sim(sub, lambda r: r["score"], lambda r: r["admitted"])
        print(f"formula [{src}] {agg(m)}")
        m_all = feed_sim(sub, lambda r: r["score"])
        print(f"formula-all [{src}] {agg(m_all)}  (потолок: все пары допущены)")

    # --- GroupKFold на объединённых данных ---
    models = {
        "logreg": lambda: LogisticRegression(max_iter=3000, C=0.5),
        "hgb": lambda: HistGradientBoostingClassifier(max_iter=300, learning_rate=0.05,
                                                    max_depth=3, l2_regularization=1.0,
                                                    random_state=0),
    }
    try:
        from catboost import CatBoostClassifier
        models["catboost"] = lambda: CatBoostClassifier(
            iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
            loss_function="Logloss", random_seed=0, verbose=False)
    except ImportError:
        print("catboost не установлен — пропуск")

    gkf = GroupKFold(n_splits=5)
    oof = {name: np.zeros(len(y)) for name in models}
    for tr, te in gkf.split(X, y, groups):
        for name, mk in models.items():
            m = mk().fit(X[tr], y[tr])
            oof[name][te] = m.predict_proba(X[te])[:, 1]

    # --- catboost YetiRank: pairwise-ранжирование внутри кейса, target=grade ---
    try:
        from catboost import CatBoostRanker, Pool
        case_ids = np.array([f"{r['source']}|{r['case']}" for r in all_rows])
        oof_rank = np.zeros(len(y))
        for tr, te in gkf.split(X, y, groups):
            tr_cases = case_ids[tr]
            # group_id должен быть плотным и сгруппированным внутри fit
            uniq = {c: i for i, c in enumerate(sorted(set(tr_cases)))}
            gid = np.array([uniq[c] for c in tr_cases])
            order = np.argsort(gid, kind="stable")
            rk = CatBoostRanker(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
                                loss_function="YetiRank", random_seed=0, verbose=False)
            rk.fit(X[tr][order], grade[tr][order], group_id=gid[order])
            oof_rank[te] = rk.predict(X[te])
        sub_rows = [dict(r, p=float(s)) for r, s in zip(all_rows, oof_rank)]
        mets = agg(feed_sim(sub_rows, lambda r: r["p"]))
        print(f"yetiRank  nDCG-all v3/v4 combined={mets} (admit-all, только порядок)")
        for src in ("v3", "v4"):
            sub = [r for r in sub_rows if r["source"] == src]
            print(f"  [{src}] {agg(feed_sim(sub, lambda r: r['p']))}")
        # комбо: admission logloss p>=0.5, порядок yetiRank
        oof_cb = oof.get("catboost")
        if oof_cb is not None:
            combo = [dict(r, s=float(s), p=float(pp)) for r, s, pp in zip(all_rows, oof_rank, oof_cb)]
            for thr in (0.3, 0.5):
                for src in ("v3", "v4"):
                    sub = [r for r in combo if r["source"] == src]
                    print(f"  combo admit p>={thr} order=rank [{src}] "
                          f"{agg(feed_sim(sub, lambda r: r['s'], lambda r: r['p'] >= thr))}")
    except ImportError:
        print("catboost ranker недоступен")

    # catboost с категориальными? все признаки числовые (one-hot) — ок.
    for name, pred in oof.items():
        try:
            auc = roc_auc_score(y, pred)
        except ValueError:
            auc = float("nan")
        # pair P/R при пороге 0.5 и при лучшем F1
        p50 = ((pred >= 0.5) & (y == 1)).sum() / max(1, (pred >= 0.5).sum())
        r50 = ((pred >= 0.5) & (y == 1)).sum() / max(1, y.sum())
        # feed-симуляция: score = pred, admission p>=0.5 (как порог формулы)
        pred_rows = [dict(r, p=float(p)) for r, p in zip(all_rows, pred)]
        mets, mets_all = {}, {}
        for src in ("v3", "v4"):
            sub = [r for r in pred_rows if r["source"] == src]
            mets[src] = agg(feed_sim(sub, lambda r: r["p"], lambda r: r["p"] >= 0.5))
            mets_all[src] = agg(feed_sim(sub, lambda r: r["p"]))
        print(f"{name:9s} AUC={auc:.3f} pairP@0.5={p50:.3f} pairR@0.5={r50:.3f} "
              f"feed@0.5 v3={mets['v3']} v4={mets['v4']} | all {mets_all['v4']['ndcg@5']}")
        # sweep порога admission для catboost
        if name == "catboost":
            pred_rows = [dict(r, p=float(p)) for r, p in zip(all_rows, pred)]
            for thr in (0.2, 0.3, 0.7):
                mm = {}
                for src in ("v3", "v4"):
                    sub = [r for r in pred_rows if r["source"] == src]
                    mm[src] = agg(feed_sim(sub, lambda r: r["p"], lambda r: r["p"] >= thr))
                print(f"    catboost thr={thr}: v3={mm['v3']} v4={mm['v4']}")

    # --- cross-benchmark: train v3 → test v4 и наоборот (logreg + лучший gb) ---
    for tr_src, te_src in (("v3", "v4"), ("v4", "v3")):
        tr = np.array([i for i, r in enumerate(all_rows) if r["source"] == tr_src])
        te = np.array([i for i, r in enumerate(all_rows) if r["source"] == te_src])
        for name in ("logreg", "hgb", "catboost"):
            if name not in models:
                continue
            m = models[name]().fit(X[tr], y[tr])
            pred = m.predict_proba(X[te])[:, 1]
            try:
                auc = roc_auc_score(y[te], pred)
            except ValueError:
                auc = float("nan")
            sub = [dict(r, p=float(p)) for r, p in zip((all_rows[i] for i in te), pred)]
            mets = agg(feed_sim(sub, lambda r: r["p"], lambda r: r["p"] >= 0.5))
            print(f"cross {tr_src}->{te_src} {name:9s} AUC={auc:.3f} feed@0.5={mets}")


if __name__ == "__main__":
    main()
