"""Holdout-оценка продового learned-ранкера (models/learned_ranker.cbm) на любом
бенчмарке с rank-кейсами: collect() → predict_many → feed_sim. Без переобучения —
проверка, что модель, обученная на v3+v4-dev, держится на независимом срезе.

  python -m scripts.learned_eval --file benchmark-holdout.json --frozen rank-20261129-011851.json
"""
import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np

from app.learned import LearnedRanker
from scripts.bench import BENCH
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.train_ltr import collect, feed_sim, agg


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", default="benchmark-holdout.json")
    ap.add_argument("--frozen", required=True, help="файл в bench/frozen/")
    ap.add_argument("--out", default="")
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / args.file).read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    ranker = LearnedRanker()
    # one-hot ролей обязан совпадать с обучающим набором — берём из meta модели
    roles = ranker.roles
    rows = collect(lab, "holdout", roles)
    print(f"кейсов={len(lab.cases)} пар с метками={len(rows)} "
          f"(pos={sum(r['rel'] for r in rows)})")

    X = np.array([r["x"] for r in rows])
    ps = ranker.predict_many(X.tolist())
    for r, p in zip(rows, ps):
        r["p"] = float(p)

    results = {}
    case_ids = {c["id"] for c in lab.cases}
    grades_by_case = {}
    for r in rows:
        grades_by_case.setdefault(r["case"], {})[r["nid"]] = r["grade"]

    def with_empty(mets):
        """feed_sim молча выбрасывает кейсы без допущенных пар — возвращаем их с нулём,
        иначе среднее завышено (пустая лента ≠ отсутствующий кейс)."""
        mets = dict(mets)
        for case in case_ids - {k[1] for k in mets}:
            rel = [g for g in grades_by_case.get(case, {}).values() if g >= 1]
            mets[("holdout", case)] = {"precision": 0.0, "recall": 0.0 if rel else 1.0, "ndcg@5": 0.0}
        return mets

    m_formula = agg(with_empty(feed_sim(rows, lambda r: r["score"], lambda r: r["admitted"])))
    m_formula_all = agg(with_empty(feed_sim(rows, lambda r: r["score"])))
    print(f"formula admitted  {m_formula} | admit-all {m_formula_all}")

    for thr in (ranker.min_p, 0.3, 0.5):
        m = agg(with_empty(feed_sim(rows, lambda r: r["p"], lambda r: r["p"] >= thr)))
        results[f"learned@{thr}"] = m
        print(f"learned@{thr}        {m}")
    results["learned_admit_all"] = agg(with_empty(feed_sim(rows, lambda r: r["p"])))
    print(f"learned admit-all  {results['learned_admit_all']}")

    y = np.array([r["rel"] for r in rows])
    try:
        from sklearn.metrics import roc_auc_score
        print(f"pair AUC={roc_auc_score(y, [r['p'] for r in rows]):.3f}")
    except ValueError:
        print("pair AUC=nan")

    if args.out:
        out = Path(args.out)
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text(json.dumps({"file": args.file, "frozen": args.frozen,
                                   "model": ranker.version, "pairs": len(rows),
                                   "metrics": results}, ensure_ascii=False, indent=1),
                       encoding="utf-8")
        print("→", out)


if __name__ == "__main__":
    main()
