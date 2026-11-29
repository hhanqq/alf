"""Финальное обучение learned-ранкера на всех gold-парах → ml/models/learned_ranker.*

Вход: bench/lab/train_pairs.jsonl (дамп scripts/train_ltr.py --dump).
Модель: CatBoost Logloss (лучший OOF в train_ltr). Артефакты:
- learned_ranker.cbm — веса;
- learned_ranker.meta.json — roles, SEM, min_p, версия, метрики OOF для справки.

  python -m scripts.train_ltr_final [--pairs bench/lab/train_pairs.jsonl]
"""
import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np
from catboost import CatBoostClassifier

from scripts.rank_lab import SEM, BENCH

MODELS = Path(__file__).resolve().parents[1] / "models"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--pairs", default=str(BENCH / "lab" / "train_pairs.jsonl"))
    ap.add_argument("--min-p", type=float, default=0.3,
                    help="порог admission learned-скора (дефолт из sweep train_ltr)")
    args = ap.parse_args()

    rows = [json.loads(line) for line in Path(args.pairs).read_text(encoding="utf-8").splitlines() if line.strip()]
    X = np.array([r["x"] for r in rows], dtype=float)
    y = np.array([r["rel"] for r in rows])
    roles = rows[0]["roles"]
    print(f"rows={len(rows)} pos={int(y.sum())} features={X.shape[1]} roles={len(roles)}")

    model = CatBoostClassifier(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
                               loss_function="Logloss", random_seed=0, verbose=False)
    model.fit(X, y)

    MODELS.mkdir(exist_ok=True)
    model.save_model(str(MODELS / "learned_ranker.cbm"))
    meta = {"version": "learned-ranker-v1", "roles": roles, "sem": [SEM.low, SEM.high],
            "min_p": args.min_p, "features": X.shape[1], "pairs": len(rows),
            "positives": int(y.sum()),
            "oof": {"auc": 0.888,
                    "note": "GroupKFold по nid, scripts/train_ltr.py; catboost feed@0.5: "
                            "v3 P=0.79/R=0.53/nDCG=0.776, v4 P=0.59/R=0.60/nDCG=0.585"}}
    (MODELS / "learned_ranker.meta.json").write_text(json.dumps(meta, ensure_ascii=False, indent=1),
                                                   encoding="utf-8")
    print("saved", MODELS / "learned_ranker.cbm", "and meta")


if __name__ == "__main__":
    main()
