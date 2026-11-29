"""Связка LINK_CHECK + JUDGE_CHECK на v4-dev: оба бонуса поверх формулы.

link-check (top-10, direct 0.5 / indirect 0.2) уже в проде; judge15
(top-15, grade×0.2) — кандидат. Проверяем аддитивность: может, judge
поглощает link-check или они мешают друг другу.

  python -m scripts.judge15_linkcheck_combo [--tag deepseek] [--jw 0.2]
"""
import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from scripts.bench import BENCH, product_feed  # noqa: E402
from scripts.bench_v4 import development_slice  # noqa: E402
from scripts.rank_lab import Lab  # noqa: E402
from scripts.link_check_lab import FROZEN, case_feed, case_metrics, aggregate  # noqa: E402

LINK_BONUS = {"direct": 0.5, "indirect": 0.2, "none": 0.0}


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--tag", default="")
    ap.add_argument("--jw", type=float, default=0.2, help="вес judge grade (0/1/2)")
    ap.add_argument("--top", type=int, default=15)
    args = ap.parse_args()

    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    lab = Lab(data, json.loads(FROZEN.read_text(encoding="utf-8")))
    linkv = json.loads((BENCH / "lab" / "linkcheck-verdicts.json").read_text(encoding="utf-8"))
    suffix = {"deepseek": "", "glm": "-glm", "kimi": "-kimi"}.get(args.tag, args.tag)
    jfile = BENCH / "lab" / f"judge15-verdicts{suffix}.json"
    jv = json.loads(jfile.read_text(encoding="utf-8")) if jfile.exists() else {}
    print(f"judge tag={args.tag or 'deepseek'} verdicts={len(jv)}")

    def link_of(nid, cid, role):
        return (linkv.get(f"{nid}|{cid}|{role}") or {}).get("link")

    def grade_of(nid, cid, role):
        v = jv.get(f"{nid}|{cid}|{role}")
        try:
            return int(v["grade"])
        except (TypeError, KeyError):
            return 0

    rows = {"base": [], "link": [], "judge": [], "link+judge": []}
    for c in lab.cases:
        cid, role = c["company_id"], c["role"]
        feed, (scores, priorities, roots, published_at) = case_feed(lab, c)
        grades = {int(k): g for k, g in c["grades"].items()}
        checked_link = set(feed[:10])
        checked_judge = set(feed[:args.top])

        def build(mode):
            adj = dict(priorities)
            if mode in ("link", "link+judge"):
                for nid in checked_link:
                    adj[nid] = adj.get(nid, 0) + LINK_BONUS.get(link_of(nid, cid, role), 0.0)
            if mode in ("judge", "link+judge"):
                for nid in checked_judge:
                    adj[nid] = adj.get(nid, 0) + args.jw * grade_of(nid, cid, role)
            return product_feed(scores, adj, roots, published_at)

        for name in rows:
            f = feed if name == "base" else build(name)
            rows[name].append({"id": c["id"], **case_metrics(f, grades, lab.news)})

    for name, rs in rows.items():
        a = aggregate(rs)
        print(f"{name:10s} ndcg@5={a['all_ndcg@5']} ndcg@10={a['all_ndcg@10']} "
              f"prec={a['all_precision']} rec={a['all_recall']}")


if __name__ == "__main__":
    main()
