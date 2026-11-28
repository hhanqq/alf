"""Комбинации слабых сигналов релевантности на frozen v4-dev — всё из кэшей, без LLM.

Сигналы (все уже посчитаны lab-скриптами):
- judge15: grade 0/1/2 по (nid, company, role), топ-15 ленты;
- listwise: grade 0/1/2 по топ-15 ленты одним вызовом на кейс;
- linkcheck: link direct/indirect/none по топ-10 ленты;
- frida: score 0..1 по (nid, company, role).

Варианты: priority += wj*judge + wl*listwise + link_bonus + wf*frida, product_feed.
Плюс каскадная сортировка головы: (link_rank, judge, listwise) лексикографически.

  python -m scripts.combo_lab [--out bench/lab]
"""
import argparse
import itertools
import json
from pathlib import Path

from scripts.bench import BENCH, product_feed
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.link_check_lab import case_feed, case_metrics, aggregate, FROZEN

LINK_RANK = {"direct": 2, "indirect": 1, "none": 0}


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default="bench/lab")
    ap.add_argument("--link", default="v1",
                    choices=["v1", "v2", "v3", "maj", "min", "max", "sum2", "sum3"],
                    help="какой набор link-вердиктов использовать; maj/min/max/sumN — ансамбль v1+v2+v3")
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    cases = list(lab.cases)

    lw_v = json.loads((BENCH / "lab/listwise-verdicts.json").read_text(encoding="utf-8"))
    jd_v = json.loads((BENCH / "lab/judge15-verdicts.json").read_text(encoding="utf-8"))
    link_files = {"v1": "linkcheck-verdicts.json", "v2": "linkcheck-verdicts-v2.json",
                  "v3": "linkcheck-verdicts-v3.json"}
    if args.link in link_files:
        lk_v = json.loads((BENCH / "lab" / link_files[args.link]).read_text(encoding="utf-8"))
    else:
        # ансамбль: свести вердикты v1+v2+v3 по правилу args.link
        caches = [json.loads((BENCH / "lab" / f).read_text(encoding="utf-8"))
                  for f in link_files.values()]
        ordv = {"none": 0, "indirect": 1, "direct": 2}
        from collections import Counter
        lk_v = {}
        keys = set().union(*[set(c) for c in caches])
        for ks in keys:
            vals = [c.get(ks, {}).get("link") for c in caches]
            vals = [v for v in vals if v in ordv]
            if not vals:
                continue
            if args.link == "min":
                link = min(vals, key=lambda v: ordv[v])
            elif args.link == "max":
                link = max(vals, key=lambda v: ordv[v])
            elif args.link in ("sum2", "sum3"):
                s = sum(ordv[v] for v in vals)
                hi, lo = (4, 2) if args.link == "sum2" else (5, 3)
                link = "direct" if s >= hi else ("indirect" if s >= lo else "none")
            else:
                cnt = Counter(vals)
                top = max(cnt.values())
                link = max((v for v, n in cnt.items() if n == top), key=lambda v: ordv[v])
            lk_v[ks] = {"link": link}
    fr_v = json.loads((BENCH / "lab/frida-wide-score.json").read_text(encoding="utf-8")) \
        if (BENCH / "lab/frida-wide-score.json").exists() else {}

    feeds, ctxs, cands = {}, {}, {}
    for c in cases:
        feed, ctx = case_feed(lab, c)
        feeds[c["id"]], ctxs[c["id"]] = feed, ctx
        cands[c["id"]] = feed[:15]

    def lw_grade(cid_case, nid):
        g = ((lw_v.get(cid_case) or {}).get(str(nid)) or {}).get("grade")
        return int(g) if isinstance(g, int) else 0

    def jd_grade(nid, cid, role):
        v = jd_v.get(f"{nid}|{cid}|{role}") or {}
        try:
            return int(v.get("grade"))
        except (TypeError, ValueError):
            return 0

    def link_of(nid, cid, role):
        return LINK_RANK.get(((lk_v.get(f"{nid}|{cid}|{role}") or {}).get("link")), 0)

    def frida_of(nid, cid, role):
        s = (fr_v.get(f"{nid}|{cid}|{role}") or {}).get("score")
        return float(s) if isinstance(s, (int, float)) else 0.0

    def sig(case, nid):
        cid, role = case["company_id"], case["role"]
        return {"judge": jd_grade(nid, cid, role), "listwise": lw_grade(case["id"], nid),
                "link": link_of(nid, cid, role), "frida": frida_of(nid, cid, role)}

    signals = {c["id"]: {nid: sig(c, nid) for nid in cands[c["id"]]} for c in cases}

    variants = {"base": None}
    # бонусные комбинации: judge × listwise × link(direct only) × frida
    for wj, wl, lb, wf in itertools.product((0.0, 0.1, 0.2), (0.0, 0.1), (0.0, 0.3), (0.0, 0.1)):
        if not (wj or wl or lb or wf):
            continue
        name = f"j{wj}_l{wl}_k{lb}_f{wf}"
        variants[name] = ("bonus", wj, wl, lb, wf)
    # каскадная сортировка головы по топ-15
    variants["cascade_lk_j_lw"] = "cascade"
    variants["cascade_j_lw"] = "cascade_jlw"

    rows = {k: [] for k in variants}
    for c in cases:
        cid, role = c["company_id"], c["role"]
        feed, ctx = feeds[c["id"]], ctxs[c["id"]]
        grades = {int(k): g for k, g in c["grades"].items()}
        checked = set(cands[c["id"]])
        scores, priorities, roots, published_at = ctx
        for name, mode in variants.items():
            if mode is None:
                f = feed
            elif mode == "cascade":
                def k_(n):
                    s = signals[c["id"]].get(n) or {}
                    return (-(s.get("link") or 0), -(s.get("judge") or 0),
                            -(s.get("listwise") or 0), feed.index(n))
                head = sorted((n for n in feed if n in checked), key=k_)
                f = head + [n for n in feed if n not in checked]
            elif mode == "cascade_jlw":
                def k_(n):
                    s = signals[c["id"]].get(n) or {}
                    return (-(s.get("judge") or 0), -(s.get("listwise") or 0), feed.index(n))
                head = sorted((n for n in feed if n in checked), key=k_)
                f = head + [n for n in feed if n not in checked]
            else:
                _, wj, wl, lb, wf = mode
                adj = {}
                for nid, p in priorities.items():
                    s = signals[c["id"]].get(nid) or {}
                    adj[nid] = p + wj * s.get("judge", 0) + wl * s.get("listwise", 0) \
                        + lb * (1.0 if s.get("link") == 2 else 0.5 if s.get("link") == 1 else 0.0) \
                        + wf * s.get("frida", 0.0)
                f = product_feed(scores, adj, roots, published_at)
            rows[name].append({"id": c["id"], **case_metrics(f, grades, lab.news)})

    report = {"cases": len(cases), "signals": {"listwise": len(lw_v), "judge": len(jd_v),
                                              "link": len(lk_v), "frida": len(fr_v)},
              "metrics": {}}
    for name, rs in rows.items():
        report["metrics"][name] = aggregate(rs)
    Path(args.out).mkdir(parents=True, exist_ok=True)
    out = Path(args.out) / f"combo-report-link-{args.link}.json"
    out.write_text(json.dumps(report, ensure_ascii=False, indent=1), encoding="utf-8")
    top = sorted(report["metrics"].items(), key=lambda kv: -(kv[1].get("ndcg@5") or 0))[:15]
    for name, m in top:
        print(f"{name:28s} nDCG@5={m.get('ndcg@5')}  P={m.get('precision')}  "
              f"R={m.get('recall')}  none={m.get('none_in_feed_share')}")
    print("→", out)


if __name__ == "__main__":
    main()
