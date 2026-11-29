"""Augment learned-фичей: +n_currencies + event_type one-hot (15 типов).

Источник enrichment: x_news_full.json (новые новости) + frozen rank-v7.2-geo
(gold). nid без покрытия -> все новые колонки 0 (в проде event_type всегда
есть, 'other' дефолт — редкий случай).

  python -m scripts.feat_aug_v4
"""
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.stdout.reconfigure(encoding="utf-8")

from app.taxonomy import EVENT_TYPES  # noqa: E402
from scripts.rank_lab import BENCH  # noqa: E402
from scripts.holdout_rank_lab import WORK  # noqa: E402

X_NEWS = WORK.parent / "x_news_full.json"
FROZEN = BENCH / "frozen" / "rank-v7.2-geo.json"

N_CURR = 1
N_ET = len(EVENT_TYPES)
EXTRA = N_CURR + N_ET


def build_enrich():
    """nid -> enrichment dict (формат classifier.output)."""
    m = {}
    for n in json.loads(X_NEWS.read_text(encoding="utf-8")):
        m[n["id"]] = n
    fr = json.loads(FROZEN.read_text(encoding="utf-8"))
    for k, v in fr["news"].items():
        e = v.get("enrichment") or {}
        m.setdefault(int(k), e)
    return m


def aug_row(r, emap):
    e = emap.get(r["nid"]) or {}
    cur = e.get("currencies") or []
    et = e.get("event_type") or ""
    extra = [float(len(cur))] + [1.0 if et == t else 0.0 for t in EVENT_TYPES]
    return {**r, "x": list(r["x"]) + extra}


def aug_file(src: Path, dst: Path, emap):
    rows = [json.loads(l) for l in src.read_text(encoding="utf-8").splitlines() if l.strip()]
    hit = sum(1 for r in rows if r.get("nid") in emap)
    dst.write_text("\n".join(json.dumps(aug_row(r, emap), ensure_ascii=False) for r in rows) + "\n",
                   encoding="utf-8")
    print(f"{src.name}: {len(rows)} rows, enrich coverage {hit} -> {dst.name} (x dim {len(rows[0]['x'])})")


def main():
    emap = build_enrich()
    print(f"enrich map: {len(emap)} news, event_types={len(EVENT_TYPES)}")
    aug_file(BENCH / "lab" / "train_pairs_v2.jsonl",
             BENCH / "lab" / "train_pairs_v2_aug.jsonl", emap)
    for name in ("holdout-new-features", "holdout-new2-features", "holdout-features"):
        aug_file(WORK / f"{name}.jsonl",
                 WORK / f"{name}-aug.jsonl", emap)


if __name__ == "__main__":
    main()
