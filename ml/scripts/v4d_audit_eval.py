"""Аудит train_pairs_v4d: стратифицированное обучение catboost по источникам,
честная оценка на holdout-источниках (holdout-rank = ноябрьские 29 сюжетов,
benchmark-holdout = 48 событий), которые НЕ входят в обучающие подмножества A–C.

Подмножества:
  A = v3+v4 (gold, дедуп v4>v3) — эквивалент продовой модели
  B = A + subagent-new
  C = B + subagent-new2
  D = C + holdout-rank + benchmark-holdout (всё) — для ноября in-sample, только OOF/holdout_time

Тесты:
  - holdout-rank rows, benchmark-holdout rows (ноябрь, честно для A/B/C)
  - holdout_time v3: строки source=v3, чей nid имеет split=holdout_time в benchmark-v3
  - GroupKFold OOF по nid внутри каждого train-подмножества (auc)

Плюс: YetiRank на grade для лучшего подмножества (order=rank, admit по logloss p).

  python -m scripts.v4d_audit_eval [--pairs bench/lab/train_pairs_v4d.jsonl]
"""
import argparse
import json
import sys
from collections import defaultdict
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

import numpy as np
from sklearn.metrics import roc_auc_score
from sklearn.model_selection import GroupKFold

from scripts.bench import BENCH
from scripts.train_ltr import feed_sim, agg

GOLD = {"v3", "v4"}
SUB1 = {"subagent-new"}
SUB2 = {"subagent-new2"}
NOVEL = {"holdout-rank", "benchmark-holdout"}


def load(path):
    rows = [json.loads(l) for l in Path(path).read_text(encoding="utf-8").splitlines() if l.strip()]
    # дедуп (nid,cid,role): gold v4 > v3; остальные источники уникальны, но страхуемся
    pri = {"v4": 3, "v3": 2, "holdout-rank": 2, "benchmark-holdout": 2,
           "subagent-new": 1, "subagent-new2": 1}
    best = {}
    n_raw = 0
    for line in Path(path).read_text(encoding="utf-8").splitlines():
        if not line.strip():
            continue
        n_raw += 1
        r = json.loads(line)
        k = (r["nid"], r["cid"], r["role"])
        if k not in best or pri.get(r["source"], 0) >= pri.get(best[k]["source"], 0):
            best[k] = r
    rows = list(best.values())
    return rows, n_raw


def split_holdout_time(rows):
    data3 = json.loads((BENCH / "benchmark-v3.json").read_text(encoding="utf-8"))
    sp = {n["id"]: n.get("split") for n in data3["news"]}
    return {r["nid"] for r in rows if r["source"] == "v3" and sp.get(r["nid"]) == "holdout_time"}


def eval_rows(rows, ps, thr=0.3):
    out = {}
    for r, p in zip(rows, ps):
        r["p"] = float(p)
    for name, sub in (("holdout-rank", [r for r in rows if r["source"] == "holdout-rank"]),
                      ("benchmark-holdout", [r for r in rows if r["source"] == "benchmark-holdout"])):
        if not sub:
            continue
        m = agg(feed_sim(sub, lambda r: r["p"], lambda r: r["p"] >= thr))
        m_all = agg(feed_sim(sub, lambda r: r["p"]))
        out[name] = {"p>=%.1f" % thr: m, "admit-all": m_all}
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--pairs", default=str(BENCH / "lab" / "train_pairs_v4d.jsonl"))
    args = ap.parse_args()

    rows, n_raw = load(args.pairs)
    print(f"rows raw={n_raw} dedup={len(rows)}")
    src = defaultdict(lambda: [0, 0])
    for r in rows:
        src[r["source"]][0] += 1
        src[r["source"]][1] += r["rel"]
    for s, (n, p) in sorted(src.items()):
        print(f"  {s:20s} n={n:5d} pos={p:4d} ({p/n:.1%})")

    # кросс-таб link×grade по подозрительным источникам
    for s in ("subagent-new", "subagent-new2", "v3", "v4"):
        ct = defaultdict(lambda: [0, 0])
        for r in rows:
            if r["source"] != s:
                continue
            link = next((l for l in ("direct", "conditional", "none") if r["x"][20 + ("direct conditional none".split().index(l))] > 0.5), "?")
            ct[link][0] += 1
            ct[link][1] += r["rel"]
        print(f"  link×rel [{s}] " + " ".join(f"{k}:{v[1]}/{v[0]}" for k, v in sorted(ct.items())))

    ht_nids = split_holdout_time(rows)
    ht_rows = [r for r in rows if r["nid"] in ht_nids]
    print(f"holdout_time v3 rows={len(ht_rows)} pos={sum(r['rel'] for r in ht_rows)}")
    # holdout_time-новости исключаем из ВСЕХ обучающих подмножеств (иначе тест in-sample)
    train_rows = [r for r in rows if r["nid"] not in ht_nids]

    from catboost import CatBoostClassifier

    def fit(tr):
        m = CatBoostClassifier(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
                               loss_function="Logloss", random_seed=0, verbose=False)
        m.fit(np.array([r["x"] for r in tr]), np.array([r["rel"] for r in tr]))
        return m

    subsets = {
        "A gold v3+v4": [r for r in train_rows if r["source"] in GOLD],
        "B +subagent-new": [r for r in train_rows if r["source"] in GOLD | SUB1],
        "C +subagent-new2": [r for r in train_rows if r["source"] in GOLD | SUB1 | SUB2],
        "D all": [r for r in train_rows if True],
    }
    tests = {
        "novel": [r for r in rows if r["source"] in NOVEL],
        "holdout_time": ht_rows,
    }

    results = {}
    for name, tr in subsets.items():
        model = fit(tr)
        print(f"\n=== train {name}: n={len(tr)} pos={sum(r['rel'] for r in tr)} ===")
        # GroupKFold OOF внутри train
        X = np.array([r["x"] for r in tr]); y = np.array([r["rel"] for r in tr])
        g = np.array([r["nid"] for r in tr])
        oof = np.zeros(len(y))
        for tri, tei in GroupKFold(5).split(X, y, g):
            oof[tei] = fit([tr[i] for i in tri]).predict_proba(X[tei])[:, 1]
        try:
            auc = roc_auc_score(y, oof)
        except ValueError:
            auc = float("nan")
        print(f"  OOF AUC={auc:.3f}")
        res = {"oof_auc": round(float(auc), 3)}
        for tname, te in tests.items():
            if not te:
                continue
            contaminated = name == "D all" and tname == "novel"
            ps = model.predict_proba(np.array([r["x"] for r in te]))[:, 1]
            for r, p in zip(te, ps):
                r["p"] = float(p)
            tag = " (in-sample!)" if contaminated else ""
            for thr in (0.3, 0.5):
                m = agg(feed_sim(te, lambda r: r["p"], lambda r: r["p"] >= thr))
                res[f"{tname}@{thr}"] = m
                print(f"  {tname} p>={thr}{tag}: {m}")
            m_all = agg(feed_sim(te, lambda r: r["p"]))
            res[f"{tname} admit-all"] = m_all
            print(f"  {tname} admit-all{tag}: {m_all}")
            try:
                print(f"    pair AUC={roc_auc_score([r['rel'] for r in te], ps):.3f}")
            except ValueError:
                pass
        results[name] = res

    # YetiRank на grade: train C (лучший честный кандидат по объёму), тест novel+holdout_time
    print("\n=== YetiRank grade: train C, order=rank ===")
    from catboost import CatBoostRanker
    tr = subsets["C +subagent-new2"]
    X = np.array([r["x"] for r in tr]); grade = np.array([r["grade"] for r in tr])
    case_ids = np.array([f"{r['source']}|{r['case']}" for r in tr])
    uniq = {c: i for i, c in enumerate(sorted(set(case_ids)))}
    gid = np.array([uniq[c] for c in case_ids])
    order = np.argsort(gid, kind="stable")
    rk = CatBoostRanker(iterations=400, depth=4, learning_rate=0.05, l2_leaf_reg=3.0,
                        loss_function="YetiRank", random_seed=0, verbose=False)
    rk.fit(X[order], grade[order], group_id=gid[order])
    # admission — logloss-модель C
    proba_model = fit(tr)
    for tname, te in tests.items():
        if not te:
            continue
        rs = rk.predict(np.array([r["x"] for r in te]))
        ps = proba_model.predict_proba(np.array([r["x"] for r in te]))[:, 1]
        for r, s, p in zip(te, rs, ps):
            r["s"], r["p"] = float(s), float(p)
        for thr in (0.3, 0.5):
            m = agg(feed_sim(te, lambda r: r["s"], lambda r: r["p"] >= thr))
            print(f"  {tname} admit p>={thr} order=rank: {m}")
        print(f"  {tname} admit-all order=rank: {agg(feed_sim(te, lambda r: r['s']))}")

    out = BENCH / "lab" / "v4d_audit_eval.json"
    out.write_text(json.dumps(results, ensure_ascii=False, indent=1), encoding="utf-8")
    print("\n→", out)


if __name__ == "__main__":
    main()
