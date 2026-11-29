"""LEARNED_SCORE регрессия на v3 holdout_time: catboost учится без holdout-новостей,
проверяется на парах, где news.split == 'holdout_time' (временной хвост внутри тех же
34 кейсов). Контаминация: v4-dev в обучении — dev-данные, holdout_time их не содержит.

  python -m scripts.train_ltr_holdout [--frozen rank-v7.2-geo.json]
"""
import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np

from scripts.bench import BENCH
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.train_ltr import collect, feed_sim, agg, T_canonical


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

    rows3 = collect(lab3, "v3", roles)
    rows4 = collect(lab4, "v4", roles)
    split3 = {n["id"]: n.get("split") for n in data3["news"]}
    for r in rows3:
        r["news_split"] = split3.get(r["nid"])
    for r in rows4:
        r["news_split"] = "dev"  # v4-dev не имеет временного сплита

    train = [r for r in rows3 + rows4 if r["news_split"] != "holdout_time"]
    test = [r for r in rows3 if r["news_split"] == "holdout_time"]
    ntr_pos = sum(r["rel"] for r in train)
    nte_pos = sum(r["rel"] for r in test)
    print(f"train={len(train)} (pos={ntr_pos}) test holdout_time={len(test)} (pos={nte_pos})")

    Xtr = np.array([r["x"] for r in train])
    ytr = np.array([r["rel"] for r in train])
    Xte = np.array([r["x"] for r in test])

    from catboost import CatBoostClassifier
    model = CatBoostClassifier(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
                               loss_function="Logloss", random_seed=0, verbose=False)
    model.fit(Xtr, ytr)
    pred = model.predict_proba(Xte)[:, 1]

    # baseline формулы на тех же holdout-парах
    m_formula = agg(feed_sim(test, lambda r: r["score"], lambda r: r["admitted"]))
    m_formula_all = agg(feed_sim(test, lambda r: r["score"]))
    print(f"formula     [{len(test)} пар] {m_formula} | all {m_formula_all}")

    pred_rows = [dict(r, p=float(p)) for r, p in zip(test, pred)]
    for thr in (0.3, 0.5):
        m = agg(feed_sim(pred_rows, lambda r: r["p"], lambda r: r["p"] >= thr))
        print(f"catboost@{thr}  {m}")
    m_all = agg(feed_sim(pred_rows, lambda r: r["p"]))
    print(f"catboost admit-all (порядок) {m_all}")

    # pair-метрики
    from sklearn.metrics import roc_auc_score
    yte = np.array([r["rel"] for r in test])
    try:
        print(f"pair AUC={roc_auc_score(yte, pred):.3f}")
    except ValueError:
        print("pair AUC=nan")


if __name__ == "__main__":
    main()
