"""LTR-ранкер всерьёз: LightGBM lambdarank (group=кейс) и MLP поверх
breakdown-признаков ltr_diagnostic. Цель — beating формулы 0.607 nDCG@5.

Отличия от ltr_diagnostic: цель — градации grade 0/1/2 (не бинарь),
 lambdarank оптимизирует ранжирование внутри кейса напрямую;
 group-CV по nid (новости не пересекают фолды); метка grade как int.

  python -m scripts.ltr_lambdarank --frozen rank-v7.2-geo.json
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
from sklearn.model_selection import GroupKFold
from sklearn.neural_network import MLPClassifier

import lightgbm as lgb

from scripts.bench import BENCH, ndcg
from scripts.bench_v4 import development_slice
from scripts.ltr_diagnostic import features_for
from scripts.rank_lab import Lab


def ndcg5(order_scores: list[tuple[int, float]], grades: dict[int, int]) -> float:
    ideal = sorted(grades.values(), reverse=True)
    return ndcg([grades[n] for n, _ in order_scores], ideal, 5)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", default="rank-v7.2-geo.json")
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
    lab = Lab(data, frozen)

    rows = []  # (case_idx, nid, grade, formula_score, features, news_id_for_group)
    cases = []
    for ci, c in enumerate(lab.cases):
        cid, role = c["company_id"], c["role"]
        grades = {int(k): g for k, g in c["grades"].items()}
        items = []
        for nid in c["pool"]:
            if nid not in lab.ranked or str(nid) not in lab.frozen["cosine"].get(cid, {}):
                continue
            g = grades.get(nid)
            if g is None:
                continue
            x, score, admitted = features_for(lab, nid, cid, role)
            items.append((nid, g, score, x))
        if items:
            cases.append((ci, items))
            for nid, g, score, x in items:
                rows.append({"ci": ci, "nid": nid, "grade": g, "fscore": score, "x": x,
                             "fold": nid})

    X = np.array([r["x"] for r in rows])
    y = np.array([r["grade"] for r in rows])  # 0/1/2 — градации для lambdarank
    yb = (y >= 1).astype(int)
    folds = np.array([r["fold"] for r in rows])
    print(f"pairs={len(y)} grade dist={np.bincount(y)} features={X.shape[1]} cases={len(cases)}")

    gkf = GroupKFold(n_splits=5)
    pred_ltr, pred_mlp, pred_gb = np.zeros(len(y)), np.zeros(len(y)), np.zeros(len(y))
    for tr, te in gkf.split(X, yb, folds):
        # lambdarank: group = размер списка внутри кейса в train-фолде
        case_of = {}
        for i in tr:
            case_of.setdefault(rows[i]["ci"], 0)
            case_of[rows[i]["ci"]] += 1
        order = sorted(case_of)
        group = [case_of[ci] for ci in order]
        # lgb требует group в порядке следования строк — переупорядочим tr по case
        tr_sorted = sorted(tr, key=lambda i: (rows[i]["ci"], rows[i]["nid"]))
        # group должен соответствовать непрерывным блокам ci — строим по ci
        groups_list = []
        counts = defaultdict(int)
        for i in tr_sorted:
            counts[rows[i]["ci"]] += 1
        # порядок ci в tr_sorted может чередоваться — пересортируем по ci
        tr_sorted = sorted(tr, key=lambda i: rows[i]["ci"])
        sizes = [counts[ci] for ci in sorted(counts)]
        # проверка: каждый ci идёт одним блоком после сортировки по ci — да
        params = {"objective": "lambdarank", "metric": "ndcg", "ndcg_eval_at": [5],
                  "label_gain": [0, 1, 3], "learning_rate": 0.05, "num_leaves": 15,
                  "min_data_in_leaf": 10, "feature_fraction": 0.8, "bagging_fraction": 0.8,
                  "bagging_freq": 1, "lambda_l2": 1.0, "verbose": -1, "seed": 0}
        mdl = lgb.train(params, lgb.Dataset(X[tr_sorted], label=y[tr_sorted],
                                            group=sizes, free_raw_data=False),
                        num_boost_round=300)
        # predict на te (порядок не важен)
        pred_ltr[te] = mdl.predict(X[te])
        mlp = MLPClassifier(hidden_layer_sizes=(32,), max_iter=500, random_state=0,
                            early_stopping=True).fit(X[tr], yb[tr])
        pred_mlp[te] = mlp.predict_proba(X[te])[:, 1]
        gb = HistGradientBoostingClassifier(max_iter=200, learning_rate=0.06, max_depth=3,
                                            l2_regularization=1.0, random_state=0).fit(X[tr], yb[tr])
        pred_gb[te] = gb.predict_proba(X[te])[:, 1]

    by_case = defaultdict(list)
    for i, r in enumerate(rows):
        by_case[r["ci"]].append(i)
    res = {"formula": [], "lambdarank": [], "mlp": [], "oracle": []}
    for w in (0.05, 0.1, 0.2, 0.4):
        res[f"formula+{w}*ltr"] = []
    for w in (0.05, 0.1):
        res[f"formula+{w}*mix"] = []
    res["formula+gb.05+ltr.1"] = []
    for ci, idxs in by_case.items():
        grades = {rows[i]["nid"]: rows[i]["grade"] for i in idxs}
        ideal = sorted(grades.values(), reverse=True)
        for name, key in (("formula", lambda i: rows[i]["fscore"]),
                          ("lambdarank", lambda i: pred_ltr[i]),
                          ("mlp", lambda i: pred_mlp[i])):
            order = sorted(idxs, key=lambda i: -key(i))
            res[name].append(ndcg5([(rows[i]["nid"], key(i)) for i in order], grades))
        res["oracle"].append(ndcg(sorted(grades.values(), reverse=True), ideal, 5))
        for w in (0.05, 0.1, 0.2, 0.4):
            order = sorted(idxs, key=lambda i: -(rows[i]["fscore"] + w * pred_ltr[i]))
            res[f"formula+{w}*ltr"].append(ndcg5([(rows[i]["nid"], 0) for i in order], grades))
        # комбо LTR+GBM: среднее двух out-of-fold предсказаний
        for w in (0.05, 0.1):
            order = sorted(idxs, key=lambda i: -(rows[i]["fscore"] + w * (pred_ltr[i] + pred_gb[i]) / 2))
            res[f"formula+{w}*mix"].append(ndcg5([(rows[i]["nid"], 0) for i in order], grades))
        order = sorted(idxs, key=lambda i: -(rows[i]["fscore"] + 0.05 * pred_gb[i] + 0.1 * pred_ltr[i]))
        res["formula+gb.05+ltr.1"].append(ndcg5([(rows[i]["nid"], 0) for i in order], grades))
    for name, xs in res.items():
        print(f"nDCG@5 {name:16s} {np.mean(xs):.4f}")


if __name__ == "__main__":
    main()
