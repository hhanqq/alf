"""H2 (ML_JURY_FINAL_PLAN): ошибки markets классификатора на срезе v4-dev.

Для каждой новости, где эталонные markets_gold отличаются от разметки классификатора,
подменяем markets только у неё (GOLD_IDS) и смотрим, где поменялись:
- допуск сюжета (news_id появился/исчез из scores пары),
- топ-5 ленты и nDCG@5 кейса,
- объяснение связи (link) — через lab._links после feeds().

  python -m scripts.h2_markets_sweep --frozen rank-<время>.json \
      --file benchmark-v4.json --slice v4-dev --out bench/lab/h2-sweep
"""
import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from scripts.bench import BENCH  # noqa: E402
from scripts.bench_v4 import development_slice  # noqa: E402
from scripts.rank_lab import Lab, accepted_markets  # noqa: E402


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", required=True)
    ap.add_argument("--file", default="benchmark-v4.json")
    ap.add_argument("--slice", default="v4-dev")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    data = development_slice(data, args.slice)
    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
    spec = (data.get("spec") or {}).get("jury_v4") or {}
    manifest = json.loads((BENCH / spec["manifest"]).read_text(encoding="utf-8"))
    gold = accepted_markets(data, manifest)
    lab = Lab(data, frozen, gold)

    diff_ids = sorted(nid for nid in lab.ranked
                      if nid in gold
                      and lab.ranked[nid]["enrichment"].get("markets") != gold[nid])
    print(f"новостей с эталонными markets: {len(gold)}, отличаются от разметки: {len(diff_ids)}")

    base_metrics = {c["id"]: c for c in lab.metrics({})["cases"]}
    base_feeds = lab.feeds({})
    base_scores = {k: set(v[1]) for k, v in base_feeds.items()}
    base_links = dict(getattr(lab, "_links", {}))

    out = {"frozen": args.frozen, "file": args.file, "slice": args.slice,
           "as_of": data["as_of"], "diff_ids": diff_ids, "sweeps": []}
    news_by_id = lab.news
    pools = {c["id"]: set(c.get("pool") or []) for c in data["rank"]}

    for nid in diff_ids:
        m = lab.metrics({"GOLD_IDS": [nid]})
        feeds = lab.feeds({"GOLD_IDS": [nid]})
        new_scores = {k: set(v[1]) for k, v in feeds.items()}
        new_links = dict(getattr(lab, "_links", {}))
        rec = {"news_id": nid, "title": news_by_id[nid]["title"][:120],
               "markets_before": lab.ranked[nid]["enrichment"].get("markets"),
               "markets_gold": gold[nid], "cases": []}
        for c in m["cases"]:
            b = base_metrics[c["id"]]
            key = (c["company_id"], c["role"])
            pool = pools.get(c["id"], set())
            admitted_b = nid in base_scores.get(key, set()) and nid in pool
            admitted_a = nid in new_scores.get(key, set()) and nid in pool
            dn = (c.get("all") or {}).get("ndcg@5", 0) - (b.get("all") or {}).get("ndcg@5", 0)
            link_b = (base_links.get(key) or {}).get(nid)
            link_a = (new_links.get(key) or {}).get(nid)
            if admitted_b == admitted_a and abs(dn) < 1e-9 and c.get("top5") == b.get("top5") \
                    and link_b == link_a:
                continue
            rec["cases"].append({
                "id": c["id"], "role": c["role"],
                "admitted": [admitted_b, admitted_a],
                "link": [link_b, link_a],
                "ndcg5_delta": round(dn, 4),
                "top5_before": b.get("top5"), "top5_after": c.get("top5"),
                "in_top5_before": nid in (b.get("top5") or []),
                "in_top5_after": nid in (c.get("top5") or [])})
        if rec["cases"]:
            out["sweeps"].append(rec)
            print(f"  {nid}: {len(rec['cases'])} кейсов изменилось")

    path = Path(args.out)
    path.mkdir(parents=True, exist_ok=True)
    fp = path / f"h2-sweep-{data['as_of'][:10]}.json"
    fp.write_text(json.dumps(out, ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"→ {fp} ({len(out['sweeps'])} новостей с эффектом)")


if __name__ == "__main__":
    main()
