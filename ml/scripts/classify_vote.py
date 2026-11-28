"""H-R6: self-consistency классификации — голосование по k прогонам Classifier.

Берёт k lab-файлов classify-patch-*.json (сырые answers), для каждой новости
строит консенсус-enrichment и патчит копию base frozen:

- скаляры (relevant, event_type, impact, event_stage, geography): большинство;
  при ничьей — значение первого прогона;
- importance: медиана;
- списки (factors, okved_*, countries, currencies, commodities, entities,
  key_facts, markets): элементы, встречающиеся минимум в половине прогонов
  (json-нормализация для сравнения).

  python -m scripts.classify_vote --base-rank rank-v7.1-20261127.json \
      --runs classify-patch-rank-v7.4-20261128-102725.json classify-patch-...-r2.json ... \
      --out bench/frozen/rank-v75-vote.json
"""
import argparse
import json
from collections import Counter
from pathlib import Path

from scripts.bench import BENCH

SCALARS = ("relevant", "event_type", "impact", "event_stage", "geography")
LISTS = ("factors", "okved_sections", "okved_divisions", "countries", "currencies",
         "commodities", "entities", "key_facts", "markets")


def key(v):
    return json.dumps(v, ensure_ascii=False, sort_keys=True)


def vote(runs: list[dict]) -> dict:
    out = {}
    for field in SCALARS:
        vals = [r.get(field) for r in runs if field in r]
        if not vals:
            continue
        cnt = Counter(key(v) for v in vals)
        top = cnt.most_common()
        # при ничьей — значение первого прогона
        maxc = top[0][1]
        cands = {k for k, c in top if c == maxc}
        best = next(v for v in vals if key(v) in cands)
        out[field] = best
    imps = [r.get("importance") for r in runs
            if isinstance(r.get("importance"), (int, float))]
    if imps:
        out["importance"] = sorted(imps)[len(imps) // 2]
    for field in LISTS:
        lists = [r.get(field) or [] for r in runs]
        cnt = Counter(key(item) for lst in lists for item in lst)
        need = (len(runs) + 1) // 2  # строгое большинство от числа прогонов
        by_key = {}
        for lst in lists:
            for item in lst:
                by_key.setdefault(key(item), item)
        out[field] = [by_key[k] for k, c in cnt.items() if c >= need]
    return out


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base-rank", required=True)
    ap.add_argument("--runs", nargs="+", required=True, help="lab-файлы classify-patch-*.json")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    runs_answers = []
    for name in args.runs:
        p = BENCH / "lab" / name if not Path(name).is_absolute() else Path(name)
        runs_answers.append(json.loads(p.read_text(encoding="utf-8"))["answers"])

    ids = sorted(set.intersection(*(set(a) for a in runs_answers)))
    voted = {}
    for nid in ids:
        rs = [a[nid] for a in runs_answers]
        meta = {k: rs[0].get(k) for k in ("model", "prompt_version")}
        voted[nid] = {**vote(rs), **meta, "votes": len(rs)}

    lab_path = BENCH / "lab" / f"classify-vote-{len(runs_answers)}-{len(ids)}.json"
    lab_path.write_text(json.dumps({"stats": {"runs": args.runs, "voted": len(voted)},
                                     "answers": voted}, ensure_ascii=False, indent=1),
                        encoding="utf-8")

    frozen = json.loads((BENCH / "frozen" / args.base_rank).read_text(encoding="utf-8"))
    patched = 0
    for nid, e in voted.items():
        item = frozen["news"].get(nid)
        if item is not None:
            item["enrichment"] = e
            patched += 1
    frozen["rank_prompt_version"] = "vote-" + "+".join(Path(r).stem.split("-")[-1] for r in args.runs)
    frozen["created"] = lab_path.stem
    out = Path(args.out)
    if not out.is_absolute():
        out = BENCH / "frozen" / args.out
    out.write_text(json.dumps(frozen, ensure_ascii=False), encoding="utf-8")
    print(f"прогонов: {len(runs_answers)}, новостей: {len(voted)}, пропатчено: {patched} → {out}")


if __name__ == "__main__":
    main()
