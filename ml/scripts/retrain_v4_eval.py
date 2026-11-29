"""Оценка augment-фичей: +n_currencies + event_type one-hot (x: 34 -> 50).

Сравнение на ОДНИХ И ТЕХ ЖЕ строках: M34 (x[:,:34]) vs M50 (x целиком).
Протоколы как в retrain_v3_eval: NEWCODES2, TEMPORAL2, HOLDOUT-609.

  python -m scripts.retrain_v4_eval
"""
import json
import sys
from collections import defaultdict
from pathlib import Path

import numpy as np
from catboost import CatBoostClassifier
from sklearn.metrics import roc_auc_score

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

from scripts.bench import ndcg  # noqa: E402
from scripts.rank_lab import BENCH  # noqa: E402
from scripts.holdout_rank_lab import WORK  # noqa: E402
from scripts.feat_aug_v4 import build_enrich, aug_row  # noqa: E402

PARAMS = dict(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
              loss_function="Logloss", random_seed=0, verbose=False)

V4D = BENCH / "lab" / "train_pairs_v4d.jsonl"
HOLD = WORK / "holdout-features.jsonl"
HOLD_AUG = WORK / "holdout-features-aug.jsonl"
X_NEWS = WORK.parent / "x_news_full.json"


def load(p):
    return [json.loads(l) for l in p.read_text(encoding="utf-8").splitlines() if l.strip()]


def feed_ndcg(rows, pred, thr=0.1):
    by = defaultdict(list)
    for r, p in zip(rows, pred):
        by[r["case"]].append((r, float(p)))
    vals, prec, rec = [], [], []
    for items in by.values():
        admitted = [(r, p) for r, p in items if p >= thr]
        order = [r["nid"] for r, _ in sorted(admitted, key=lambda t: -t[1])]
        grades = {r["nid"]: r["grade"] for r, _ in items}
        ideal = sorted(grades.values(), reverse=True)
        vals.append(ndcg([grades.get(n, 0) for n in order], ideal, 5))
        hits = [g for g in (grades.get(n, 0) for n in order) if g >= 1]
        prec.append(len(hits) / len(order) if order else 0.0)
        pos = sum(1 for g in grades.values() if g >= 1)
        rec.append(min(1.0, len(hits) / pos) if pos else 1.0)
    return {"ndcg@5": round(float(np.mean(vals)), 4),
            "precision": round(float(np.mean(prec)), 4),
            "recall": round(float(np.mean(rec)), 4)}


def eval_model(name, model, te, tag, aug_te):
    """te — базовые строки (x 34), aug_te — аугментированные (x 50)."""
    res = {}
    for tagx, rows, getx in (("M34", te, lambda r: r["x"][:34]),
                             ("M50", aug_te, lambda r: r["x"])):
        X = np.array([getx(r) for r in rows], dtype=float)
        p = model.predict_proba(X)[:, 1]
        y = np.array([1 if r["grade"] >= 1 else 0 for r in rows])
        auc = roc_auc_score(y, p) if len(set(y)) > 1 else float("nan")
        fd = feed_ndcg(rows, p)
        res[tagx] = (auc, fd)
        print(f"  {tagx} {name:24s} AUC={auc:.3f} {fd} (n={len(rows)})", flush=True)
    return res


def fit(Xa, ya):
    return CatBoostClassifier(**PARAMS).fit(Xa, ya)


def main():
    emap = build_enrich()
    pub = {n["id"]: n.get("published_at", "")[:10]
           for n in json.loads(X_NEWS.read_text(encoding="utf-8"))}

    base = load(V4D)
    aug = [aug_row(r, emap) for r in base]
    assert all(len(r["x"]) == 50 for r in aug)
    hold_base = [r for r in load(HOLD) if r.get("grade") is not None]
    hold_aug = { (r["cid"], r["nid"], r["role"]): aug_row(r, emap)
                 for r in load(HOLD_AUG) }
    hold_aug_rows = [hold_aug[(r["cid"], r["nid"], r["role"])] for r in hold_base]

    gold = [r for r in base if r["source"] not in ("subagent-new", "subagent-new2")]
    new1 = [r for r in base if r["source"] == "subagent-new"]
    new2 = [r for r in base if r["source"] == "subagent-new2"]
    print(f"gold={len(gold)} new1={len(new1)} new2={len(new2)} hold={len(hold_base)}")

    def split_xy(rows, aug_rows):
        return (np.array([r["x"][:34] for r in rows], float),
                np.array([r["x"] for r in aug_rows], float),
                np.array([r["rel"] for r in rows]))

    # ---------- NEWCODES2 ----------
    codes = sorted({str(r["code"]) for r in new2})
    half = len(codes) // 2
    splits = [(set(codes[:half]), set(codes[half:])),
              (set(codes[half:]), set(codes[:half]))]
    print(f"\n=== NEWCODES2 ({len(codes)} codes) ===")
    agg = defaultdict(lambda: defaultdict(list))
    for si, (tr_codes, te_codes) in enumerate(splits):
        tr2 = [r for r in new2 if str(r["code"]) in tr_codes]
        idx = {id(r): i for i, r in enumerate(base)}
        tr2_aug = [aug[idx[id(r)]] for r in tr2]
        te = [r for r in new2 if str(r["code"]) in te_codes]
        te_aug = [aug[idx[id(r)]] for r in te]
        Xg34, Xg50, yg = split_xy(gold, [aug[idx[id(r)]] for r in gold])
        n1_34 = np.array([r["x"][:34] for r in new1], float)
        n1_50 = np.array([aug[idx[id(r)]]["x"] for r in new1], float)
        yn1 = np.array([r["rel"] for r in new1])
        t34 = np.array([r["x"][:34] for r in tr2], float)
        t50 = np.array([r["x"] for r in tr2_aug], float)
        ytr2 = np.array([r["rel"] for r in tr2])
        for name, X34, X50, ya in (
            ("M34_gold+new1+new2h", np.vstack([Xg34, n1_34, t34]),
             np.vstack([Xg50, n1_50, t50]), np.concatenate([yg, yn1, ytr2])),
        ):
            m34 = fit(X34, ya)
            m50 = fit(X50, ya)
            # eval: M34 на te x[:34], M50 на te_aug x[50]
            for m, rows_e, getx, tag in (
                (m34, te, lambda r: r["x"][:34], "M34"),
                (m50, te_aug, lambda r: r["x"], "M50"),
            ):
                X = np.array([getx(r) for r in rows_e], float)
                p = m.predict_proba(X)[:, 1]
                y = np.array([r["rel"] for r in rows_e])
                auc = roc_auc_score(y, p)
                fd = feed_ndcg(rows_e, p)
                agg[tag]["auc"].append(auc)
                for k, v in fd.items():
                    agg[tag][k].append(v)
                print(f"nc{si} {tag} AUC={auc:.3f} {fd}", flush=True)
    print("=== NEWCODES2 среднее ===")
    for tag in ("M34", "M50"):
        d = agg[tag]
        print(f"  {tag}: " + " ".join(f"{k}={np.mean(v):.4f}" for k, v in d.items()))

    # ---------- TEMPORAL2 ----------
    new2_dates = {str(r["code"]): pub.get(r["nid"], "") for r in new2}
    dates = sorted({d for d in new2_dates.values() if d})
    cutoff = dates[-3]
    tr2 = [r for r in new2 if new2_dates[str(r["code"])] < cutoff]
    te_t = [r for r in new2 if new2_dates[str(r["code"])] >= cutoff]
    idx = {id(r): i for i, r in enumerate(base)}
    tr2_aug = [aug[idx[id(r)]] for r in tr2]
    te_t_aug = [aug[idx[id(r)]] for r in te_t]
    print(f"\n=== TEMPORAL2 cutoff={cutoff} train2={len(tr2)} test={len(te_t)} ===")
    Xg34 = np.array([r["x"][:34] for r in gold], float)
    Xg50 = np.array([aug[idx[id(r)]]["x"] for r in gold], float)
    yg = np.array([r["rel"] for r in gold])
    n134 = np.array([r["x"][:34] for r in new1], float)
    n150 = np.array([aug[idx[id(r)]]["x"] for r in new1], float)
    yn1 = np.array([r["rel"] for r in new1])
    t34 = np.array([r["x"][:34] for r in tr2], float)
    t50 = np.array([r["x"] for r in tr2_aug], float)
    ytr2 = np.array([r["rel"] for r in tr2])
    for tag, Xtr, Xte_rows, Xte_get in (
        ("M34", np.vstack([Xg34, n134, t34]), te_t, lambda r: r["x"][:34]),
        ("M50", np.vstack([Xg50, n150, t50]), te_t_aug, lambda r: r["x"]),
    ):
        m = fit(Xtr, np.concatenate([yg, yn1, ytr2]))
        X = np.array([Xte_get(r) for r in Xte_rows], float)
        p = m.predict_proba(X)[:, 1]
        y = np.array([r["rel"] for r in Xte_rows])
        auc = roc_auc_score(y, p)
        for thr in (0.1, 0.5):
            print(f"temp {tag} thr={thr}: AUC={auc:.3f} {feed_ndcg(Xte_rows, p, thr)}", flush=True)

    # ---------- HOLDOUT-609 ----------
    print("\n=== HOLDOUT-609 ===")
    all34 = np.array([r["x"][:34] for r in base], float)
    all50 = np.array([r["x"] for r in aug], float)
    yall = np.array([r["rel"] for r in base])
    m34 = fit(all34, yall)
    m50 = fit(all50, yall)
    for tag, m, rows_e, getx in (
        ("M34", m34, hold_base, lambda r: r["x"][:34]),
        ("M50", m50, hold_aug_rows, lambda r: r["x"]),
    ):
        X = np.array([getx(r) for r in rows_e], float)
        p = m.predict_proba(X)[:, 1]
        y = np.array([1 if r["grade"] >= 1 else 0 for r in rows_e])
        auc = roc_auc_score(y, p)
        print(f"hold {tag} AUC={auc:.3f} thr=0.1 {feed_ndcg(rows_e, p, 0.1)} "
              f"thr=0.5 {feed_ndcg(rows_e, p, 0.5)}", flush=True)


if __name__ == "__main__":
    main()
