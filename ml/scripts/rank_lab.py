"""Эксперименты со скорингом лент без LLM: ответы модели зафиксированы (bench/frozen/rank-*.json — разметка и сюжеты
пула, косинусы новость × профиль), ленты считаются текущим кодом app/scoring.py с подменой параметров.

Два уровня параметров:
- параметры компонент (веса ролей по факторам, позиция фактора, вклад ФТС и общих причин, ресурс деятельности) —
  скоринг пересчитывается с подменой констант модуля app/scoring и таблицы app/taxonomy.ROLE_FACTOR_WEIGHT;
- параметры итога (веса компонент по ролям, важность, доверие, свежесть, порог, штраф условной связи, порядок
  ленты) — итог собирается заново из компонент breakdown, без пересчёта связи.

Метрики — как в разделе rank бенчмарка (nDCG@5/@10, precision, recall по согласованным оценкам) плюс порядок продукта
(ролевой приоритет SQL ленты), разметка связи links и срезы: все ленты, v2 (R*), демо (D*), новые роли, holdout_time.
Подбор — на split=main, проверка — на holdout_time.

  python -m scripts.rank_lab --frozen rank-<время>.json [--grid baseline,recency,threshold,...] [--out bench/lab]
"""
import argparse
import contextlib
import copy
import json
import math
from datetime import datetime

from app import scoring as S
from app import taxonomy as T
from app.priority import feed_priority, priority_reasons
from app.ranker import parse_time
from app.scoring import ScoreInput, SemanticRange
from scripts.bench import BENCH, agreed_value, mean, ndcg

SEM = SemanticRange(0.45, 0.60)
COMPONENT_KEYS = ("ROLE_FACTOR_WEIGHT", "POSITION", "FTS_WEIGHT", "GENERIC_WEIGHT", "ACTIVITY_INPUT_WEIGHT",
                  "COMPANY_WIDE_IMPORTANCE", "SEMANTIC", "CB_DECISION_COMPANY_WIDE", "FACTOR_NORM",
                  "FOREIGN_MACRO_SUBJECT", "CB_SIGNAL_WEIGHT")
SWITCHES = ("CB_DECISION_COMPANY_WIDE", "FACTOR_NORM", "FOREIGN_MACRO_SUBJECT", "CB_SIGNAL_WEIGHT")


@contextlib.contextmanager
def patched(v: dict):
    """Подмена констант скоринга на время расчёта компонент."""
    saved = {"rfw": copy.deepcopy(T.ROLE_FACTOR_WEIGHT), "pos": S.position_weight, "fts": dict(S.FTS_WEIGHT),
             "gen": dict(S.GENERIC_WEIGHT), "act": S.ACTIVITY_INPUT_WEIGHT, "cw": S.COMPANY_WIDE_IMPORTANCE,
             "sw": {k: getattr(S, k) for k in SWITCHES}}
    try:
        for k in SWITCHES:  # переключатели устройства скоринга
            if k in v:
                setattr(S, k, v[k])
        if "ROLE_FACTOR_WEIGHT" in v:
            T.ROLE_FACTOR_WEIGHT.clear()
            T.ROLE_FACTOR_WEIGHT.update(v["ROLE_FACTOR_WEIGHT"])
        if "POSITION" in v:
            pos = v["POSITION"]
            S.position_weight = lambda i: pos[min(i, len(pos) - 1)]
        if "FTS_WEIGHT" in v:
            S.FTS_WEIGHT.clear()
            S.FTS_WEIGHT.update(v["FTS_WEIGHT"])
        if "GENERIC_WEIGHT" in v:
            S.GENERIC_WEIGHT.clear()
            S.GENERIC_WEIGHT.update(v["GENERIC_WEIGHT"])
        if "ACTIVITY_INPUT_WEIGHT" in v:
            S.ACTIVITY_INPUT_WEIGHT = v["ACTIVITY_INPUT_WEIGHT"]
        if "COMPANY_WIDE_IMPORTANCE" in v:
            S.COMPANY_WIDE_IMPORTANCE = v["COMPANY_WIDE_IMPORTANCE"]
        yield
    finally:
        T.ROLE_FACTOR_WEIGHT.clear()
        T.ROLE_FACTOR_WEIGHT.update(saved["rfw"])
        S.position_weight, S.ACTIVITY_INPUT_WEIGHT, S.COMPANY_WIDE_IMPORTANCE = saved["pos"], saved["act"], saved["cw"]
        S.FTS_WEIGHT.clear()
        S.FTS_WEIGHT.update(saved["fts"])
        S.GENERIC_WEIGHT.clear()
        S.GENERIC_WEIGHT.update(saved["gen"])
        for k, x in saved["sw"].items():
            setattr(S, k, x)


class Lab:
    def __init__(self, data: dict, frozen: dict):
        self.data, self.frozen = data, frozen
        self.news = {n["id"]: n for n in data["news"]}
        self.as_of = parse_time(data["as_of"])
        self.profiles = {p["company_id"]: (p["features"] if isinstance(p["features"], dict)
                                           else json.loads(p["features"])) for p in data["profiles"]}
        self.cases = [c for c in data["rank"] if c.get("status") != "dropped"]
        self.pairs = sorted({(c["company_id"], c["role"]) for c in self.cases}
                            | {(cid, r) for cid in (data.get("links") or {})
                               for r in (data.get("spec") or {}).get("demo", {}).get(cid, [])})
        self.ranked = {int(k): v for k, v in frozen["news"].items() if v["status"] == "ranked"}
        self._components: dict[str, dict] = {}

    # --- уровень 1: компоненты и связь (с подменой констант)
    def components(self, v: dict) -> dict:
        key = json.dumps({k: v[k] for k in COMPONENT_KEYS if k in v}, sort_keys=True)
        if key not in self._components:
            sem = SemanticRange(*v.get("SEMANTIC", (SEM.low, SEM.high)))
            out = {}
            with patched(v):
                for nid, rec in self.ranked.items():
                    n = self.news[nid]
                    for cid, role in self.pairs:
                        cos = self.frozen["cosine"][cid][str(nid)]
                        inp = ScoreInput(rec["enrichment"], cos, float(n.get("trust") or 1), parse_time(n["published_at"]))
                        b, _ = S.score(inp, self.profiles[cid], role, self.as_of, sem)
                        if b["link"] != "none":
                            out[(nid, cid, role)] = b
            self._components[key] = out
        return self._components[key]

    # --- уровень 2: итог из компонент
    def total(self, b: dict, nid: int, role: str, v: dict) -> float:
        c = b["components"]
        wf, ws, wg, wsem = (v.get("ROLE_WEIGHTS") or S.ROLE_WEIGHTS).get(T.canonical_role(role), S.DEFAULT_WEIGHTS)
        base = wf * c["factor"] + ws * c["sector"] + wg * c["geo"] + wsem * c["semantic"]
        e = self.ranked[nid]["enrichment"]
        imp_lo = v.get("IMPORTANCE_FLOOR", 0.6)  # как в app/scoring.py
        importance = imp_lo + (1 - imp_lo) * S.clamp(e.get("importance") or 0)
        trust = c["trust"] if v.get("TRUST", True) else 1.0
        age_h = max(0.0, (self.as_of - parse_time(self.news[nid]["published_at"])).total_seconds() / 3600)
        if "RECENCY_FLOOR" in v or "RECENCY_HALF_LIFE_H" in v:  # вариант: постоянная граница и свой полураспад
            floor, hl = v.get("RECENCY_FLOOR", S.RECENCY_FLOOR), v.get("RECENCY_HALF_LIFE_H", S.RECENCY_HALF_LIFE_H)
            recency = floor + (1 - floor) * math.pow(0.5, age_h / hl) if hl else 1.0
        else:
            recency = S.recency_of(age_h)
        total = min(1.0, base * importance * trust * recency)
        if b["link"] == "conditional":
            total *= v.get("CONDITIONAL_PENALTY", 1.0)
        if any(r.startswith("существенное событие для всех компаний") for r in b["reasons"]):
            total = max(total, v.get("MIN_SCORE", S.MIN_SCORE))
        return round(total, 4)

    def feeds(self, v: dict) -> dict:
        comps = self.components(v)
        thr = v.get("MIN_SCORE", S.MIN_SCORE)
        out = {}
        for cid, role in self.pairs:
            scores, links = {}, {}
            for nid in self.ranked:
                b = comps.get((nid, cid, role))
                if b is None:
                    continue
                t = self.total(b, nid, role, v)
                if t >= thr:
                    scores[nid], links[nid] = t, b["link"]
            order = v.get("ORDER", "score")
            if order == "product":
                key = lambda n: (not priority_reasons(role, self.ranked[n]["enrichment"]), -scores[n])  # noqa: E731
            elif order == "link":
                key = lambda n: (links[n] != "direct", -scores[n])  # noqa: E731
            elif order == "product_bonus":
                bonus = v.get("ROLE_BONUS", 0.1)
                key = lambda n: -feed_priority(scores[n], priority_reasons(role, self.ranked[n]["enrichment"]), bonus)  # noqa: E731
            else:
                key = lambda n: -scores[n]  # noqa: E731
            out[(cid, role)] = (sorted(scores, key=key), scores)
        return out

    # --- метрики как в разделе rank
    def metrics(self, v: dict) -> dict:
        feeds = self.feeds(v)
        rows = []
        new_roles = set((self.data.get("spec") or {}).get("new_roles") or [])
        for c in self.cases:
            feed, scores = feeds[(c["company_id"], c["role"])]
            grades = {int(k): g for k, g in c["grades"].items()}
            row = {"id": c["id"], "role": c["role"], "new_role": c["role"] in new_roles, "empty": not feed}
            for split in ("all", "main", "holdout_time"):
                g = grades if split == "all" else {n: x for n, x in grades.items()
                                                   if (self.news[n].get("split") or "main") == split}
                if not g:
                    continue
                order = [n for n in feed if n in g]
                rel = [n for n, x in g.items() if x >= 1]
                hits = [n for n in order if g[n] >= 1]
                row[split] = {"ndcg@5": ndcg([g[n] for n in order], list(g.values()), 5),
                              "ndcg@10": ndcg([g[n] for n in order], list(g.values()), 10),
                              "precision": len(hits) / len(order) if order else 0.0,
                              "recall": len(hits) / len(rel) if rel else 1.0}
            rows.append(row)

        def agg(sel, split="all", k="ndcg@5"):
            xs = [r[split][k] for r in rows if sel(r) and split in r]
            return mean(xs) if xs else None

        out = {
            "ndcg@5": agg(lambda r: True), "ndcg@10": agg(lambda r: True, k="ndcg@10"),
            "precision": agg(lambda r: True, k="precision"), "recall": agg(lambda r: True, k="recall"),
            "main_ndcg@5": agg(lambda r: True, "main"), "holdout_ndcg@5": agg(lambda r: True, "holdout_time"),
            "v2_ndcg@5": agg(lambda r: r["id"].startswith("R")), "demo_ndcg@5": agg(lambda r: r["id"].startswith("D")),
            "new_roles_ndcg@5": agg(lambda r: r["id"].startswith("D") and r["new_role"]),
            "empty_demo_feeds": sum(r["empty"] for r in rows if r["id"].startswith("D")),
            "by_role": {role: agg(lambda r, role=role: r["role"] == role) for role in sorted({r["role"] for r in rows})},
        }
        out.update(self.link_metrics(feeds))
        return out

    def link_metrics(self, feeds: dict) -> dict:
        demo_roles = (self.data.get("spec") or {}).get("demo") or {}
        none_in = none_all = cw_ok = cw_all = 0
        for cid, block in (self.data.get("links") or {}).items():
            roles = demo_roles.get(cid) or []
            for nid_s, lab in block["items"].items():
                nid = int(nid_s)
                if nid_s not in self.frozen["news"]:  # как в бенчмарке: нерелевантные новости пула тоже считаются
                    continue
                in_feed = [r for r in roles if nid in feeds[(cid, r)][1]]
                link = agreed_value(lab["link"])
                if link == "none":
                    none_all += 1
                    none_in += bool(in_feed)
                if agreed_value(lab["company_wide"]) is True and link in ("direct", "conditional"):
                    cw_all += 1
                    cw_ok += len(in_feed) == len(roles)
        return {"none_in_feed_share": round(none_in / none_all, 3) if none_all else 0.0,
                "company_wide_coverage": round(cw_ok / cw_all, 3) if cw_all else 1.0}


def scaled_role_weights(power: float) -> dict:
    """Ролевые множители таблицы в степени power — поверх T.ROLE_WEIGHT_POWER, который role_weight применяет сам
    (power 1 — как в продукте сейчас, 0 — без множителей)."""
    return {r: {f: round(w ** power, 4) for f, w in fw.items()} for r, fw in T.ROLE_FACTOR_WEIGHT.items()}


def semantic_share(share: float) -> dict:
    """Вес semantic у всех ролей = share, остальные компоненты — пропорционально."""
    out = {}
    for role, ws in list(S.ROLE_WEIGHTS.items()) + [("default", S.DEFAULT_WEIGHTS)]:
        rest = sum(ws[:3])
        out[role] = tuple(round(w * (1 - share) / rest, 4) for w in ws[:3]) + (share,)
    return out


GRIDS = {
    "baseline": [{}],
    "order": [{"ORDER": o} for o in ("score", "product", "link", "product_bonus")]
             + [{"ORDER": "product_bonus", "ROLE_BONUS": b} for b in (0.05, 0.15)],
    "threshold": [{"MIN_SCORE": t} for t in (0.15, 0.18, 0.22, 0.26, 0.30)],
    "recency": [{"RECENCY_HALF_LIFE_H": hl, "RECENCY_FLOOR": fl} for hl in (24, 48, 96, 168) for fl in (0.3, 0.5, 0.7)]
               + [{"RECENCY_HALF_LIFE_H": 0}],
    "importance": [{"IMPORTANCE_FLOOR": f} for f in (0.3, 0.4, 0.6, 0.8, 1.0)],
    "trust": [{"TRUST": False}],
    "semantic": [{"ROLE_WEIGHTS": semantic_share(s), "_label": f"вес semantic {s}"} for s in (0.0, 0.1, 0.3, 0.4)]
                + [{"SEMANTIC": (lo, hi)} for lo, hi in ((0.40, 0.60), (0.50, 0.65))],
    "position": [{"POSITION": p} for p in ((1, 0.5, 0.25), (1, 1, 1), (1, 0.85, 0.7), (1, 0, 0))],
    "role_multipliers": [{"ROLE_FACTOR_WEIGHT": scaled_role_weights(p), "_label": f"множители роли в степени {p}"}
                         for p in (0.0, 0.5, 1.5)],
    "conditional": [{"CONDITIONAL_PENALTY": p} for p in (0.5, 0.7, 0.9)],
    "company_wide": [{"COMPANY_WIDE_IMPORTANCE": x} for x in (0.7, 0.9, 1.01)],
}

SHOW = ("ndcg@5", "main_ndcg@5", "holdout_ndcg@5", "v2_ndcg@5", "demo_ndcg@5", "new_roles_ndcg@5", "precision", "recall",
        "empty_demo_feeds", "none_in_feed_share", "company_wide_coverage")


def describe(v: dict) -> str:
    if not v:
        return "база"
    return v.get("_label") or ", ".join(f"{k}={x}" for k, x in v.items())


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", required=True, help="файл в bench/frozen/")
    ap.add_argument("--file", default="benchmark-v3.json")
    ap.add_argument("--grid", default=",".join(GRIDS))
    ap.add_argument("--out", default="lab")
    args = ap.parse_args()
    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    frozen = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
    lab = Lab(data, frozen)
    base = lab.metrics({})
    rows = []
    for name in args.grid.split(","):
        for v in GRIDS[name]:
            m = base if not v else lab.metrics(v)
            rows.append({"group": name, "variant": describe(v), "params": v, **{k: m[k] for k in SHOW},
                         "by_role": m["by_role"]})
    out = BENCH / args.out
    out.mkdir(exist_ok=True)
    stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    (out / f"lab-{stamp}.json").write_text(json.dumps({"frozen": args.frozen, "baseline": base, "rows": rows},
                                                      ensure_ascii=False, indent=1, default=str), encoding="utf-8")
    head = "| группа | вариант | " + " | ".join(SHOW) + " |"
    lines = [head, "|" + "---|" * (len(SHOW) + 2)]
    for r in rows:
        cells = []
        for k in SHOW:
            x, b = r[k], base[k]
            d = "" if x is None or b is None or x == b or isinstance(x, int) else f" ({x - b:+.3f})"
            cells.append(f"{x}{d}")
        lines.append(f"| {r['group']} | {r['variant']} | " + " | ".join(cells) + " |")
    (out / f"lab-{stamp}.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print("\n".join(lines))
    print(f"\nбаза по ролям: {json.dumps(base['by_role'], ensure_ascii=False)}")
    print(f"отчёт: {out / f'lab-{stamp}.md'}")


if __name__ == "__main__":
    main()
