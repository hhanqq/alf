"""Анализ frida-wide-score.json: полное покрытие пула.

Вопрос: находит ли FRIDA-score релевантные новости (grade>=1) НИЖЕ топ-10
ленты, которые LLM link-check не проверял? Плюс nDCG при bonus=alpha*score
по ВСЕМУ пулу (не только топ-10).
"""
import json, sys
sys.path.insert(0, ".")
sys.stdout.reconfigure(encoding="utf-8")
from pathlib import Path

BENCH = Path("bench")
d = json.loads((BENCH / "lab" / "frida-wide-score.json").read_text(encoding="utf-8"))
pairs = json.loads((BENCH / "lab" / "frida-pairs-full.json").read_text(encoding="utf-8"))
grades_map = {p["key"]: p.get("grade") for p in pairs}
for k, v in d.items():
    v["grade"] = grades_map.get(k)
print("pairs scored:", len(d))

# 1) где FRIDA высока по score — а grade?
hi = sorted(d.items(), key=lambda kv: -(kv[1].get("score") or 0))
print("\nTop-15 по FRIDA score:")
for k, v in hi[:15]:
    print(f"  {k} score={v['score']:.2f} grade={v['grade']} llm={v['llm_link']}")

# релевантные ниже топ-10 (нет llm_link => не проверялась LLM)
below = [(k, v) for k, v in d.items() if v["grade"] and v["grade"] >= 1 and not v["llm_link"]]
print(f"\nРелевантных пар всего: {sum(1 for v in d.values() if (v['grade'] or 0) >= 1)}, "
      f"из них без LLM-вердикта (ниже топ-10 или вне проверки): {len(below)}")
scored_below = [(k, v["score"]) for k, v in below if isinstance(v.get("score"), (int, float))]
scored_below.sort(key=lambda x: -x[1])
print("Их FRIDA-score (top-15):")
for k, s in scored_below[:15]:
    print(f"  {k} score={s:.2f} grade={d[k]['grade']}")
import statistics
allscores = [v["score"] for v in d.values() if isinstance(v.get("score"), (int, float))]
print(f"\nscore mean={statistics.mean(allscores):.3f}")

# 2) nDCG: bonus по score на полном пуле
from scripts.bench import BENCH as B, product_feed
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.link_check_lab import case_feed, case_metrics, aggregate, FROZEN

data = development_slice(json.loads((B / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
lab = Lab(data, frozen)
news = lab.news
ctxs = {}
for c in lab.cases:
    feed, ctx = case_feed(lab, c)
    ctxs[c["id"]] = (c, ctx)

# pool scores/priorities из ctx ограничены top-feed — используем feed целиком как есть
for alpha in (0.0, 0.05, 0.1, 0.2):
    rows = []
    for c in lab.cases:
        _, (scores, priorities, roots, pub) = ctxs[c["id"]]
        cid, role = c["company_id"], c["role"]
        pr = dict(priorities)
        for nid in scores:
            v = d.get(f"{nid}|{cid}|{role}")
            if v and isinstance(v.get("score"), (int, float)):
                pr[nid] = pr.get(nid, 0) + alpha * v["score"]
        order = product_feed(scores, pr, roots, pub)
        rows.append(case_metrics(order, {int(n): x for n, x in c["grades"].items()}, news))
    a = aggregate(rows)
    print(f"alpha={alpha}: ndcg@5={a['all_ndcg@5']} ndcg@10={a['all_ndcg@10']} "
          f"prec={a['all_precision']} rec={a['all_recall']}")
