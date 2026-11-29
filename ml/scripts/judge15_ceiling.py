"""Потолок каскада «широкий пул → LLM-фильтр»: judge-вердикты vs gold на проверенных
топ-15, симуляция фильтров grade>=1 / grade==2 / ансамбль, oracle-границы precision/recall.

  python -m scripts.judge15_ceiling
"""
import json
import sys
from collections import Counter
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from scripts.bench import BENCH, mean, product_feed  # noqa: E402
from scripts.bench_v4 import development_slice  # noqa: E402
from scripts.rank_lab import Lab  # noqa: E402
from scripts.link_check_lab import case_feed, FROZEN  # noqa: E402

VERDICTS = {
    "deepseek": BENCH / "lab" / "judge15-verdicts.json",
    "glm": BENCH / "lab" / "judge15-verdicts-glm.json",
    "kimi": BENCH / "lab" / "judge15-verdicts-kimi.json",
}


def metrics(feed, grades, news):
    g = {int(k): v for k, v in grades.items()}
    order = [n for n in feed if n in g]
    rel = [n for n, x in g.items() if x >= 1]
    hits = [n for n in order if g[n] >= 1]
    return {"precision": len(hits) / len(order) if order else 0.0,
            "recall": len(hits) / len(rel) if rel else 1.0,
            "feed": len(order), "rel": len(rel), "hits": len(hits)}


def main() -> None:
    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    verdicts = {tag: json.loads(p.read_text(encoding="utf-8")) for tag, p in VERDICTS.items()}

    def grade_of(v, nid, cid, role):
        raw = (v or {}).get("|".join(map(str, (nid, cid, role))))
        try:
            return int(raw["grade"])
        except (TypeError, KeyError, ValueError):
            return None

    cases = []
    for c in lab.cases:
        feed, _ = case_feed(lab, c)
        cases.append((c, feed))

    # --- 1. Согласие судьи с gold на проверенных парах ---
    print("== judge vs gold (проверенные топ-15, все кейсы) ==")
    for tag, v in verdicts.items():
        conf = Counter()
        for c, feed in cases:
            cid, role = c["company_id"], c["role"]
            grades = {int(k): g for k, g in c["grades"].items()}
            for nid in feed[:15]:
                j = grade_of(v, nid, cid, role)
                gold = grades.get(nid)
                if j is None or gold is None:
                    continue
                conf[(j >= 1, gold >= 1)] += 1
        tp = conf[(True, True)]; fp = conf[(True, False)]; fn = conf[(False, True)]; tn = conf[(False, False)]
        prec = tp / (tp + fp) if tp + fp else 0
        rec = tp / (tp + fn) if tp + fn else 0
        print(f"{tag:9s} n={sum(conf.values())}  judge>=1: P={prec:.3f} R={rec:.3f}  "
              f"(tp={tp} fp={fp} fn={fn} tn={tn})")
    # ансамбль: среднее grade >=1.5 (т.е. ≥2 из 3 судей)
    conf = Counter()
    for c, feed in cases:
        cid, role = c["company_id"], c["role"]
        grades = {int(k): g for k, g in c["grades"].items()}
        for nid in feed[:15]:
            gs = [grade_of(v, nid, cid, role) for v in verdicts.values()]
            gs = [g for g in gs if g is not None]
            gold = grades.get(nid)
            if len(gs) < 3 or gold is None:
                continue
            j = sum(gs) / 3
            conf[(j >= 1.0, gold >= 1)] += 1
    tp = conf[(True, True)]; fp = conf[(True, False)]; fn = conf[(False, True)]
    print(f"{'ens>=1':9s} n={sum(conf.values())}  P={tp/(tp+fp):.3f} R={tp/(tp+fn):.3f}  (tp={tp} fp={fp} fn={fn})")
    conf = Counter()
    for c, feed in cases:
        cid, role = c["company_id"], c["role"]
        grades = {int(k): g for k, g in c["grades"].items()}
        for nid in feed[:15]:
            gs = [grade_of(v, nid, cid, role) for v in verdicts.values()]
            gs = [g for g in gs if g is not None]
            gold = grades.get(nid)
            if len(gs) < 3 or gold is None:
                continue
            j = sum(gs) / 3
            conf[(j >= 1.5, gold >= 1)] += 1
    tp = conf[(True, True)]; fp = conf[(True, False)]; fn = conf[(False, True)]
    print(f"{'ens>=1.5':9s} n={sum(conf.values())}  P={tp/(tp+fp):.3f} R={tp/(tp+fn):.3f}  (tp={tp} fp={fp} fn={fn})")

    # --- 2. Симуляция каскада: фильтр проверенной головы, хвост как есть ---
    print("\n== каскад: голова top-15 фильтруется судьёй, хвост без изменений ==")
    for tag, v in list(verdicts.items()) + [("ens_avg", None)]:
        for thr_name, thr in (("g>=1", 1), ("g>=2", 2)):
            rows = []
            for c, feed in cases:
                cid, role = c["company_id"], c["role"]
                head, tail = feed[:15], feed[15:]
                if tag == "ens_avg":
                    def gv(n):
                        gs = [grade_of(x, n, cid, role) for x in verdicts.values()]
                        gs = [g for g in gs if g is not None]
                        return (sum(gs) / len(gs)) if gs else 0.0
                    keep = [n for n in head if gv(n) >= thr]
                else:
                    keep = [n for n in head if (grade_of(v, n, cid, role) or 0) >= thr]
                rows.append(metrics(keep + tail, c["grades"], lab.news))
            p, r = mean(x["precision"] for x in rows), mean(x["recall"] for x in rows)
            print(f"{tag:9s} {thr_name:5s} P={p:.3f} R={r:.3f}")

    # --- 3. Oracle-границы ---
    print("\n== oracle ==")
    rows_base, rows_perf = [], []
    for c, feed in cases:
        grades = {int(k): g for k, g in c["grades"].items()}
        rows_base.append(metrics(feed, grades, lab.news))
        # идеальный фильтр: из ленты только gold>=1, порядок по grade
        perf = sorted([n for n in feed if grades.get(n, 0) >= 1],
                      key=lambda n: -grades[n])
        rows_perf.append(metrics(perf, grades, lab.news))
    print(f"base feed : P={mean(x['precision'] for x in rows_base):.3f} R={mean(x['recall'] for x in rows_base):.3f}")
    print(f"oracle filt: P={mean(x['precision'] for x in rows_perf):.3f} R={mean(x['recall'] for x in rows_perf):.3f}")

    # --- 4. Потолок recall текущей выдачи: gold-релевантные вне ленты ---
    lost = in_feed = 0
    for c, feed in cases:
        fs = set(feed)
        for nid_s, g in c["grades"].items():
            if int(g) >= 1:
                if int(nid_s) in fs:
                    in_feed += 1
                else:
                    lost += 1
    print(f"\ngold>=1 в пуле: {in_feed + lost}, в ленте: {in_feed}, потеряно порогом/связью: {lost}")


if __name__ == "__main__":
    main()
