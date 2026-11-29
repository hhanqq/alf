"""Финальный артефакт learned-ranker-v4: CatBoost на train_pairs_v4d + aug-фичи.

x = 34 базовых + n_currencies + 15 event_type one-hot = 50.
Совпадает с app/learned.extract (prod parity).

  python -m scripts.train_v4_artifact
"""
import json
import sys
from pathlib import Path

import numpy as np
from catboost import CatBoostClassifier

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

from scripts.rank_lab import BENCH  # noqa: E402
from scripts.feat_aug_v4 import build_enrich, aug_row  # noqa: E402

PARAMS = dict(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
              loss_function="Logloss", random_seed=0, verbose=False)

V4D = BENCH / "lab" / "train_pairs_v4d.jsonl"
MODELS = BENCH.parent / "models"
OUT_CBM = MODELS / "learned_ranker_v4.cbm"
OUT_META = MODELS / "learned_ranker_v4.meta.json"


def main():
    emap = build_enrich()
    rows = [aug_row(json.loads(l), emap)
            for l in V4D.read_text(encoding="utf-8").splitlines() if l.strip()]
    X = np.array([r["x"] for r in rows], dtype=float)
    y = np.array([r["rel"] for r in rows])
    print(f"train: {len(rows)} pairs, pos={int(y.sum())}, x dim={X.shape[1]}")
    m = CatBoostClassifier(**PARAMS).fit(X, y)
    m.save_model(str(OUT_CBM))
    roles = rows[0]["roles"]
    meta = {
        "version": "learned-ranker-v4",
        "roles": roles,
        "sem": [0.45, 0.6],
        "min_p": 0.1,
        "features": X.shape[1],
        "pairs": len(rows),
        "positives": int(y.sum()),
        "oof": {
            "auc": None,
            "note": ("train_pairs_v4d + feat_aug_v4 (+n_currencies + event_type one-hot, "
                     "x 34->50). HOLDOUT-609: AUC=0.921 nDCG@5=0.817 thr=0.1 "
                     "(v3-34dim: 0.907/0.765). NEWCODES2/TEMPORAL2 нейтрально. "
                     "extract() в app/learned.py обновлён — prod parity.")
        },
    }
    OUT_META.write_text(json.dumps(meta, ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"saved {OUT_CBM} + {OUT_META}")


if __name__ == "__main__":
    main()
