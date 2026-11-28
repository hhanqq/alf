"""Ансамбль судей judge15: avg/majority по deepseek+glm+kimi vs одиночные."""
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from scripts.bench import BENCH, product_feed  # noqa: E402
from scripts.bench_v4 import development_slice  # noqa: E402
from scripts.rank_lab import Lab  # noqa: E402
from scripts.link_check_lab import FROZEN, case_feed, case_metrics, aggregate  # noqa: E402

data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
lab = Lab(data, json.loads(FROZEN.read_text(encoding="utf-8")))
V = {}
for tag in ("", "-glm", "-kimi"):
    p = BENCH / "lab" / f"judge15-verdicts{tag}.json"
    if p.exists():
        V[tag] = json.loads(p.read_text(encoding="utf-8"))
        print(tag or "deepseek", len(V[tag]))


def grades_of(key):
    return [int(d[key]["grade"]) for d in V.values()
            if key in d and isinstance(d[key].get("grade"), int)]


def avg(key):
    g = grades_of(key)
    return sum(g) / len(g) if g else None


def maj(key):
    g = grades_of(key)
    if not g:
        return None
    return max(set(g), key=g.count)


rows = {"base": [], "avg_sort": [], "maj_sort": [],
        "ds_sort": [], "glm_sort": [], "kimi_sort": []}
for c in lab.cases:
    cid, role = c["company_id"], c["role"]
    feed, _ = case_feed(lab, c)
    grades = {int(k): x for k, x in c["grades"].items()}
    checked = set(feed[:15])
    rows["base"].append({"id": c["id"], **case_metrics(feed, grades, lab.news)})
    fns = {"avg_sort": avg, "maj_sort": maj,
           "ds_sort": lambda k: (V.get("") or {}).get(k, {}).get("grade"),
           "glm_sort": lambda k: (V.get("-glm") or {}).get(k, {}).get("grade"),
           "kimi_sort": lambda k: (V.get("-kimi") or {}).get(k, {}).get("grade")}
    for name, fn in fns.items():
        head = sorted((n for n in feed if n in checked),
                      key=lambda n: (-(fn(f"{n}|{cid}|{role}") or 0), feed.index(n)))
        f = head + [n for n in feed if n not in checked]
        rows[name].append({"id": c["id"], **case_metrics(f, grades, lab.news)})

for k, v in rows.items():
    a = aggregate(v)
    print(f"{k:10s} ndcg@5={a['all_ndcg@5']} ndcg@10={a['all_ndcg@10']}")
