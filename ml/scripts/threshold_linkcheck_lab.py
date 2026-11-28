"""MIN_SCORE ↓ + LINK_CHECK-бонусы: спасает ли link-check шум низкого порога?

Для порогов 0.08–0.15 считаем ленты на frozen rank-v7.2-geo и применяем
продовые бонусы link-check (0.5/0.2/0) к проверенным топ-10 (вердикты из кэша).

  python -m scripts.threshold_linkcheck_lab
"""
import json, sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

from scripts.bench import BENCH, product_feed
from scripts.bench_v4 import development_slice
from scripts.rank_lab import Lab
from scripts.link_check_lab import FROZEN, VERDICTS, aggregate, case_metrics

THRESHOLDS = (0.08, 0.10, 0.12, 0.15)
BONUS = {"direct": 0.5, "indirect": 0.2, "none": 0.0}
TOP = 10


def main():
    data = development_slice(json.loads((BENCH / "benchmark-v4.json").read_text(encoding="utf-8")), "v4-dev")
    frozen = json.loads(FROZEN.read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    verdicts = json.loads(VERDICTS.read_text(encoding="utf-8"))

    for thr in THRESHOLDS:
        v = {"MIN_SCORE": thr}
        feeds = lab.v4_feeds(v)
        rows_base, rows_lc = [], []
        for c in lab.cases:
            cid, role = c["company_id"], c["role"]
            feed_ids, scores = feeds[(cid, role)]
            scores = {nid: scores[nid] for nid in c["pool"] if nid in scores}
            # case_feed-эквивалент: priority как в проде
            from app.priority import feed_priority, priority_reasons
            from app.ranker import parse_time
            priorities = {nid: feed_priority(sc, priority_reasons(role, lab.enrichment(nid, v)))
                          for nid, sc in scores.items()}
            roots = {nid: lab.ranked[nid].get("duplicate_of") or nid for nid in scores}
            published_at = {nid: parse_time(lab.news[nid]["published_at"]) for nid in scores}
            feed = product_feed(scores, priorities, roots, published_at)
            grades = {int(k): g for k, g in c["grades"].items()}
            rows_base.append({"id": c["id"], **case_metrics(feed, grades, lab.news)})

            # link-check: бонус только проверенным топ-10
            checked = set(feed[:TOP])
            adj = {}
            for nid, p in priorities.items():
                key = f"{nid}|{cid}|{role}"
                link = (verdicts.get(key) or {}).get("link")
                adj[nid] = p + (BONUS.get(link, 0.0) if nid in checked else 0.0)
            feed_lc = product_feed(scores, adj, roots, published_at)
            rows_lc.append({"id": c["id"], **case_metrics(feed_lc, grades, lab.news)})

        b, l = aggregate(rows_base), aggregate(rows_lc)
        print(f"MIN_SCORE={thr}: base ndcg@5={b['all_ndcg@5']} prec={b['all_precision']} rec={b['all_recall']} "
              f"none%={b.get('all_none_in_feed_share','?')}")
        print(f"{'':14s} +link ndcg@5={l['all_ndcg@5']} prec={l['all_precision']} rec={l['all_recall']}")


if __name__ == "__main__":
    main()
