"""Анализ frida-decomp.json: комбинации атомарных вероятностей vs llm_link + nDCG."""
import json, sys, itertools, statistics
sys.path.insert(0, ".")
sys.stdout.reconfigure(encoding="utf-8")
from pathlib import Path

BENCH = Path("bench")
d = json.loads((BENCH / "lab" / "frida-decomp.json").read_text(encoding="utf-8"))
print("pairs:", len(d))

# 1) разделение по классам для каждой атомарной вероятности и комбинаций
QS = ["sector", "geo", "mechanism"]
def stats(name, fn):
    vals = {}
    for link in ("direct", "indirect", "none"):
        xs = [fn(v) for v in d.values() if v["llm_link"] == link and all(isinstance(v.get(q), (int, float)) for q in QS)]
        vals[link] = statistics.mean(xs) if xs else float("nan")
    print(f"{name:28s} direct={vals['direct']:.3f} indirect={vals['indirect']:.3f} none={vals['none']:.3f}")

for q in QS:
    stats(q, lambda v, q=q: v[q])
stats("min(all)", lambda v: min(v[q] for q in QS))
stats("max(all)", lambda v: max(v[q] for q in QS))
stats("mean(all)", lambda v: statistics.mean(v[q] for q in QS))
stats("sector*geo*mech", lambda v: v["sector"] * v["geo"] * v["mechanism"])
stats("mech*max(s,g)", lambda v: v["mechanism"] * max(v["sector"], v["geo"]))
stats("min(s,g)*mech", lambda v: min(v["sector"], v["geo"]) * v["mechanism"])

# 2) nDCG-тест лучших комбинаций как soft-бонуса к priority (alpha sweep)
from scripts.bench import BENCH as B, product_feed
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.link_check_lab import case_feed, case_metrics, aggregate, FROZEN

data = development_slice(json.loads((B / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
lab = Lab(data, frozen)
news = lab.news
combos = {
    "sector": lambda v: v["sector"],
    "geo": lambda v: v["geo"],
    "mechanism": lambda v: v["mechanism"],
    "min_all": lambda v: min(v[q] for q in QS),
    "max_all": lambda v: max(v[q] for q in QS),
    "mech*max": lambda v: v["mechanism"] * max(v["sector"], v["geo"]),
    "min_sg*mech": lambda v: min(v["sector"], v["geo"]) * v["mechanism"],
}
ctxs = {}
for c in lab.cases:
    feed, ctx = case_feed(lab, c)
    ctxs[c["id"]] = (c, ctx)

for name, fn in combos.items():
    best = (None, -1)
    for alpha in (0.1, 0.2, 0.4, 0.8):
        rows = []
        for c in lab.cases:
            _, (scores, priorities, roots, pub) = ctxs[c["id"]]
            cid, role = c["company_id"], c["role"]
            pr = dict(priorities)
            for nid in scores:
                k = f"{nid}|{cid}|{role}"
                v = d.get(k)
                if v and all(isinstance(v.get(q), (int, float)) for q in QS):
                    pr[nid] = pr.get(nid, 0) + alpha * fn(v)
            order = product_feed(scores, pr, roots, pub)
            rows.append(case_metrics(order, {int(n): x for n, x in c["grades"].items()}, news))
        a = aggregate(rows)
        if a["all_ndcg@5"] > best[1]:
            best = (alpha, a["all_ndcg@5"], a["all_ndcg@10"])
    print(f"{name:14s} best alpha={best[0]} ndcg@5={best[1]} ndcg@10={best[2]}")
