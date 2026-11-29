"""LTR-диагностика: есть ли сигнал в компонентах скоринга для ранжирования v4-dev?

Признаки на пару (новость, компания, роль) — всё, что доступно в рантайме:
components из S.score breakdown + link + роль + счётчики enrichment + cosine + trust + recency.
Метка — grade кейса (rel = grade>=1). GroupKFold по nid (новости не пересекают фолды).
Сравнение: nDCG@5 формулы vs nDCG@5 LTR vs oracle.

  python -m scripts.ltr_diagnostic --frozen rank-v7.2-geo.json
"""
import argparse, json, sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np
from sklearn.ensemble import HistGradientBoostingClassifier
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import roc_auc_score
from sklearn.model_selection import GroupKFold
from sklearn.inspection import permutation_importance

from app.scoring import ScoreInput
from app import scoring as S
from app.ranker import parse_time
from scripts.bench import BENCH, ndcg
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab, SEM

ROLES = ["c_level", "ceo", "cfo", "chief_accountant", "commercial_director",
         "hr_director", "owner", "procurement_head", "treasurer"]
LINKS = ["direct", "conditional", "none"]


def features_for(lab: Lab, nid: int, cid: str, role: str):
    n = lab.news[nid]
    cos = lab.frozen["cosine"][cid][str(nid)]
    e = lab.ranked[nid]["enrichment"]
    inp = ScoreInput(e, cos, float(n.get("trust") or 1), parse_time(n["published_at"]))
    b, admitted = S.score(inp, lab.profiles[cid], role, lab.as_of, SEM)
    c = b["components"]
    age_h = max(0.0, (lab.as_of - parse_time(n["published_at"])).total_seconds() / 3600)
    rec = S.recency_of(age_h)
    x = [c["factor"], c["sector"], c["geo"], c["semantic"], c["importance"], c["trust"], c["recency"],
         float(admitted), cos, float(n.get("trust") or 1), rec,
         float(e.get("importance") or 0), len(e.get("factors") or []), len(e.get("markets") or []),
         len(e.get("countries") or []), len(e.get("key_facts") or [])]
    x += [1.0 if b["link"] == l else 0.0 for l in LINKS]
    x += [1.0 if role == r else 0.0 for r in ROLES]
    return x, b["score"], admitted


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", default="rank-v7.2-geo.json")
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
    lab = Lab(data, frozen)

    X, y, groups, meta = [], [], [], []
    for c in lab.cases:
        cid, role = c["company_id"], c["role"]
        grades = {int(k): g for k, g in c["grades"].items()}
        for nid in c["pool"]:
            if nid not in lab.ranked or str(nid) not in lab.frozen["cosine"].get(cid, {}):
                continue
            g = grades.get(nid)
            if g is None:
                continue
            x, score, admitted = features_for(lab, nid, cid, role)
            X.append(x)
            y.append(1 if g >= 1 else 0)
            groups.append(nid)
            meta.append((c["id"], nid, score, admitted, g))
    X, y, groups = np.array(X), np.array(y), np.array(groups)
    print(f"pairs={len(y)} pos={y.sum()} features={X.shape[1]}")

    gkf = GroupKFold(n_splits=5)
    pred_lr, pred_gb = np.zeros(len(y)), np.zeros(len(y))
    aucs_lr, aucs_gb = [], []
    for tr, te in gkf.split(X, y, groups):
        lr = LogisticRegression(max_iter=2000, C=1.0).fit(X[tr], y[tr])
        gb = HistGradientBoostingClassifier(max_iter=200, learning_rate=0.06,
                                            max_depth=3, l2_regularization=1.0,
                                            random_state=0).fit(X[tr], y[tr])
        pred_lr[te] = lr.predict_proba(X[te])[:, 1]
        pred_gb[te] = gb.predict_proba(X[te])[:, 1]
        aucs_lr.append(roc_auc_score(y[te], pred_lr[te]))
        aucs_gb.append(roc_auc_score(y[te], pred_gb[te]))
    print(f"AUC logreg={np.mean(aucs_lr):.3f}±{np.std(aucs_lr):.3f}  "
          f"GBM={np.mean(aucs_gb):.3f}±{np.std(aucs_gb):.3f}")

    # nDCG@5: формула vs LR vs GBM внутри каждого кейса
    from collections import defaultdict
    by_case = defaultdict(list)
    for i, (cid_, nid, score, admitted, g) in enumerate(meta):
        by_case[cid_].append((i, nid, score, admitted, g))
    res = {"formula": [], "lr": [], "gb": [], "oracle": []}
    for cid_, items in by_case.items():
        grades = {nid: g for _, nid, _, _, g in items}
        ideal = sorted(grades.values(), reverse=True)
        for name, key in (("formula", lambda i: meta[i][2]),
                          ("lr", lambda i: pred_lr[i]),
                          ("gb", lambda i: pred_gb[i])):
            order = sorted(items, key=lambda t: -key(t[0]))
            res[name].append(ndcg([grades[o[1]] for o in order], ideal, 5))
        res["oracle"].append(ndcg(sorted(grades.values(), reverse=True), ideal, 5))
    for name, xs in res.items():
        print(f"nDCG@5 {name:8s} {np.mean(xs):.4f}")

    # ансамбль: формула + w * предсказание LTR (оба нормированы в своей шкале)
    for w in (0.05, 0.1, 0.2, 0.4):
        ens = []
        for cid_, items in by_case.items():
            grades = {nid: g for _, nid, _, _, g in items}
            ideal = sorted(grades.values(), reverse=True)
            order = sorted(items, key=lambda t: -(t[2] + w * pred_gb[t[0]]))
            ens.append(ndcg([grades[o[1]] for o in order], ideal, 5))
        print(f"nDCG@5 formula+{w}*gb {np.mean(ens):.4f}")

    # важность GBM на всех данных (in-sample, для ориентира)
    gb_full = HistGradientBoostingClassifier(max_iter=200, learning_rate=0.06, max_depth=3,
                                             l2_regularization=1.0, random_state=0).fit(X, y)
    imp = permutation_importance(gb_full, X, y, n_repeats=5, random_state=0, scoring="roc_auc")
    names = (["factor", "sector", "geo", "semantic", "importance_c", "trust_c", "recency_c",
              "admitted", "cosine", "trust", "recency", "importance_e", "n_factors", "n_markets",
              "n_countries", "n_facts"] + [f"link_{l}" for l in LINKS] + [f"role_{r}" for r in ROLES])
    order = np.argsort(-imp.importances_mean)
    print("\nfeature importance (AUC drop):")
    for i in order[:15]:
        print(f"  {names[i]:16s} {imp.importances_mean[i]:.4f}")


if __name__ == "__main__":
    main()
