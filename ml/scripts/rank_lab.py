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

Срез v4-dev: исходные даты и as_of, допуск из scoring.score, порядок сюжетов из product_feed.
Сравнение baseline и oracle_markets меняет только markets у уже размеченных классификатором новостей.
"""
import argparse
import contextlib
import copy
import json
import math
from datetime import datetime
from hashlib import sha256

from app import scoring as S
from app import taxonomy as T
from app.priority import feed_priority, priority_reasons
from app.ranker import parse_time
from app.scoring import ScoreInput, SemanticRange
from scripts.bench import BENCH, agreed_value, mean, ndcg, product_feed, rank_pool_ids
from scripts.bench_v4 import ACCEPTED, development_slice

SEM = SemanticRange(0.45, 0.60)
COMPONENT_KEYS = ("ROLE_FACTOR_WEIGHT", "POSITION", "FTS_WEIGHT", "GENERIC_WEIGHT", "ACTIVITY_INPUT_WEIGHT",
                  "COMPANY_WIDE_IMPORTANCE", "SEMANTIC", "CB_DECISION_COMPANY_WIDE", "FACTOR_NORM",
                  "FOREIGN_MACRO_SUBJECT", "CB_SIGNAL_WEIGHT", "GENERIC_SCOPE", "MIN_SCORE")
SWITCHES = ("CB_DECISION_COMPANY_WIDE", "FACTOR_NORM", "FOREIGN_MACRO_SUBJECT", "CB_SIGNAL_WEIGHT",
            "GENERIC_SCOPE", "MIN_SCORE")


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
    def __init__(self, data: dict, frozen: dict, gold_markets: dict | None = None):
        self.data, self.frozen = data, frozen
        self.v4_dev = data.get("evaluation_slice") == "v4-dev"
        self.gold_markets = gold_markets or {}
        self.news = {n["id"]: n for n in data["news"]}
        self.as_of = parse_time(data["as_of"])
        self.profiles = {p["company_id"]: (p["features"] if isinstance(p["features"], dict)
                                           else json.loads(p["features"])) for p in data["profiles"]}
        self.cases = [c for c in data["rank"] if c.get("status") != "dropped"]
        demo_roles = (data.get("spec") or {}).get("demo") or {}
        self.link_roles = {cid: block["roles"] if self.v4_dev else demo_roles.get(cid) or []
                           for cid, block in (data.get("links") or {}).items()}
        self.pairs = sorted({(c["company_id"], c["role"]) for c in self.cases}
                            | {(cid, r) for cid, roles in self.link_roles.items() for r in roles})
        self.pool = rank_pool_ids(data) if self.v4_dev else list(map(int, frozen["news"]))
        if self.v4_dev:
            if parse_time(frozen["as_of"]) != self.as_of:
                raise ValueError("frozen as_of must match the v4-dev benchmark as_of")
            missing = [nid for nid in self.pool if str(nid) not in frozen["news"]]
            if missing:
                raise ValueError(f"frozen snapshot has no labels for v4-dev news: {missing}")
        self.ranked = {nid: frozen["news"][str(nid)] for nid in self.pool
                       if frozen["news"][str(nid)]["status"] == "ranked"}
        if self.v4_dev:
            for cid in {cid for cid, _ in self.pairs}:
                cosine = frozen["cosine"].get(cid, {})
                missing = [nid for nid in self.ranked if str(nid) not in cosine]
                if missing:
                    raise ValueError(f"frozen snapshot has no cosine for {cid}, v4-dev news: {missing}")
        self._components: dict[str, dict] = {}

    def enrichment(self, nid: int, v: dict) -> dict:
        original = self.ranked[nid]["enrichment"]
        gold_ids = v.get("GOLD_IDS")
        if nid in self.gold_markets and (v.get("MARKETS_SOURCE") == "gold"
                                       or (gold_ids is not None and nid in gold_ids)):
            return {**original, "markets": self.gold_markets[nid]}
        return original

    def gold_link(self, cid: str, nid: int) -> str | None:
        """Эталонная связь компания–новость из links (None — нет метки)."""
        lab = ((self.data.get("links") or {}).get(cid) or {}).get("items", {}).get(str(nid))
        return agreed_value(lab["link"]) if lab else None

    def v4_feeds(self, v: dict) -> dict:
        out = {}
        self._links = {}
        oracle_link = bool(v.get("ORACLE_LINK"))
        with patched(v):  # v4-путь считает S.score напрямую — подмены должны действовать и здесь
            for cid, role in self.pairs:
                scores, links = {}, {}
                for nid in self.ranked:
                    news = self.news[nid]
                    cosine = self.frozen["cosine"][cid][str(nid)]
                    inp = ScoreInput(self.enrichment(nid, v), cosine, float(news.get("trust") or 1),
                                     parse_time(news["published_at"]))
                    breakdown, admitted = S.score(inp, self.profiles[cid], role, self.as_of, SEM)
                    if oracle_link:
                        # Потолок связи: допуск только при эталонной связи не-none.
                        # Порог по score и порядок остаются формульными — меряем цену ошибок link.
                        gold = self.gold_link(cid, nid)
                        if gold is not None:
                            admitted = gold != "none" and breakdown["score"] >= S.MIN_SCORE
                    if admitted:
                        scores[nid] = breakdown["score"]
                        links[nid] = breakdown.get("link")
                self._links[(cid, role)] = links
                out[(cid, role)] = (list(scores), scores)
        return out

    def region_status(self, nid: int, cid: str, v: dict | None = None) -> str:
        """match/mismatch только при доказанной ограниченной территории: scope=limited и есть коды.
        Федеральные, неизвестные и безтерриториальные события сигнала не дают.
        GEO_SOURCE=clf — география из enrichment.geography классификатора (L3),
        иначе — ручная разметка jury_v4."""
        if v and v.get("GEO_SOURCE") == "clf":
            # Классификатор: нет geography или не limited — сигнала нет, к ручной разметке не откатываемся.
            geo = (self.enrichment(nid, v) or {}).get("geography") or {}
            if geo.get("scope") != "limited":
                return "none"
            codes = set(geo.get("region_codes") or [])
        else:
            mark = self.news[nid].get("jury_v4") or {}
            if mark.get("scope") != "limited":
                return "none"
            codes = set(mark.get("region_codes") or [])
        company_code = COMPANY_REGION_CODES.get((self.profiles.get(cid) or {}).get("region"))
        if not codes or not company_code:
            return "unknown"
        return "match" if company_code in codes else "mismatch"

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
        if self.v4_dev:
            return self.v4_feeds(v)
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
            elif order == "product_bonus_direct":
                # H1: ролевой бонус только при подтверждённой связи (link=direct), условная связь бонуса не даёт.
                bonus = v.get("ROLE_BONUS", 0.15)
                key = lambda n: -(feed_priority(scores[n], priority_reasons(role, self.ranked[n]["enrichment"]), bonus)
                                  if links[n] == "direct" else scores[n])  # noqa: E731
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
            if self.v4_dev:
                scores = {nid: scores[nid] for nid in c["pool"] if nid in scores}
                links = self._links.get((c["company_id"], c["role"]), {})
                bonus_direct = bool(v.get("ROLE_BONUS_DIRECT"))
                priorities = {}
                for nid, score in scores.items():
                    reasons = priority_reasons(c["role"], self.enrichment(nid, v))
                    if bonus_direct and links.get(nid) != "direct":
                        reasons = []  # H1: условная связь не даёт ролевого бонуса
                    priorities[nid] = feed_priority(score, reasons)
                if "REGION_MATCH" in v or "REGION_MISMATCH" in v:
                    stages = set(v.get("REGION_MISMATCH_STAGES") or [])
                    for nid in scores:
                        status = self.region_status(nid, c["company_id"], v)
                        if status == "match":
                            priorities[nid] += v.get("REGION_MATCH", 0.0)
                        elif status == "mismatch" and (not stages or
                                (self.news[nid].get("jury_v4") or {}).get("event_stage") in stages):
                            priorities[nid] -= v.get("REGION_MISMATCH", 0.0)
                for key in ("STAGE_ADJ", "STAGE_ADJ_GOLD"):
                    if key not in v:
                        continue
                    adj = v[key]
                    for nid in scores:
                        if key == "STAGE_ADJ_GOLD":
                            stage = (self.news[nid].get("jury_v4") or {}).get("event_stage")
                        else:
                            stage = (self.enrichment(nid, v) or {}).get("event_stage")
                        if stage in adj:
                            priorities[nid] += adj[stage]
                roots = {nid: self.ranked[nid].get("duplicate_of") or nid for nid in scores}
                published_at = {nid: parse_time(self.news[nid]["published_at"]) for nid in scores}
                feed = product_feed(scores, priorities, roots, published_at)
            grades = {int(k): g for k, g in c["grades"].items()}
            if v.get("ORACLE_GRADE"):
                # Тривиальный потолок: сортировка по тем же grade, что и метрика (ожидается ~1.0).
                # Оставлен как sanity-check консистентности пайплайна, не как целевая метрика.
                feed = [n for n, _ in sorted(grades.items(), key=lambda kv: (-kv[1], kv[0]))]
            row = {"id": c["id"], "role": c["role"], "new_role": c["role"] in new_roles, "empty": not feed}
            if self.v4_dev:
                row["company_id"] = c["company_id"]
                row["top5"] = feed[:5]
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
        if self.v4_dev:
            out["empty_feeds"] = sum(row["empty"] for row in rows)
            out["cases"] = rows
        return out

    def link_metrics(self, feeds: dict) -> dict:
        none_in = none_all = cw_ok = cw_all = 0
        pool = set(self.pool)
        for cid, block in (self.data.get("links") or {}).items():
            roles = self.link_roles[cid]
            for nid_s, lab in block["items"].items():
                nid = int(nid_s)
                if nid not in pool:  # нерелевантные новости оценённого пула тоже считаются
                    continue
                in_feed = [r for r in roles if nid in feeds[(cid, r)][1]]
                link = agreed_value(lab["link"])
                if link == "none":
                    none_all += 1
                    none_in += bool(in_feed)
                if agreed_value(lab["company_wide"]) is True and link in ("direct", "conditional"):
                    cw_all += 1
                    cw_ok += len(in_feed) == len(roles)
        result = {"none_in_feed_share": round(none_in / none_all, 3) if none_all else 0.0,
                  "company_wide_coverage": round(cw_ok / cw_all, 3) if cw_all else 1.0}
        if self.v4_dev:
            result["none_pairs"] = none_all
            result["company_wide_pairs"] = cw_all
        return result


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
    "order": [{"ORDER": o} for o in ("score", "product", "link", "product_bonus", "product_bonus_direct")]
             + [{"ORDER": "product_bonus", "ROLE_BONUS": b} for b in (0.05, 0.15)]
             + [{"ORDER": "product_bonus_direct", "ROLE_BONUS": b} for b in (0.15, 0.25)],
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

V4_GRIDS = {"baseline": [{}], "oracle_markets": [{"MARKETS_SOURCE": "gold"}],
            "oracle_grade": [{"ORACLE_GRADE": True}],
            "oracle_link": [{"ORACLE_LINK": True}],
            "region_bonus": [{"REGION_MATCH": b} for b in (0.03, 0.05, 0.10)],
            "region_penalty": [{"REGION_MISMATCH": p} for p in (0.03, 0.05, 0.10)],
            "region_both": [{"REGION_MATCH": b, "REGION_MISMATCH": b} for b in (0.03, 0.05, 0.10)],
            # Штраф только для мер (decision/proposal): наблюдения и прогнозы могут иметь межрегиональные
            # последствия (инцидент в Омске для логистики Татарстана), локальная мера — нет.
            "region_measures": [{"REGION_MISMATCH": p, "REGION_MISMATCH_STAGES": ["decision", "proposal"]}
                                for p in (0.03, 0.05, 0.10)],
            "region_measures_both": [{"REGION_MATCH": b, "REGION_MISMATCH": b,
                                      "REGION_MISMATCH_STAGES": ["decision", "proposal"]}
                                     for b in (0.05, 0.10)],
            # H1: ролевой бонус +0.15 только при link=direct (подтверждённый канал влияния).
            "role_bonus_direct": [{"ROLE_BONUS_DIRECT": True}, {"ROLE_BONUS_DIRECT": True, "REGION_MATCH": 0.05}],
            # L3: та же региональная логика, но scope/коды — из enrichment.geography классификатора.
            "clf_region_measures": [{"GEO_SOURCE": "clf", "REGION_MISMATCH": p,
                                     "REGION_MISMATCH_STAGES": ["decision", "proposal"]}
                                    for p in (0.05, 0.10)],
            "clf_region_both": [{"GEO_SOURCE": "clf", "REGION_MATCH": b, "REGION_MISMATCH": b,
                                 "REGION_MISMATCH_STAGES": ["decision", "proposal"]}
                                for b in (0.05, 0.10)],
            # B: generic-факторы при чужом markets-теге, если geography доказывает широкий охват;
            # и спуск MIN_SCORE (recall 0.71 — порог не тестировался вниз).
            "generic_scope": [{"GENERIC_SCOPE": m} for m in ("or", "fed")],
            "min_score_low": [{"MIN_SCORE": t} for t in (0.08, 0.10, 0.12)],
            "generic_scope_min": [{"GENERIC_SCOPE": m, "MIN_SCORE": t}
                                  for m in ("or", "fed") for t in (0.10, 0.15)],
            # H-R5: event_stage классификатора — штраф прогнозам/ретроспективе, бонус решениям.
            "stage_penalty": [{"STAGE_ADJ": {"forecast": -p, "retrospective": -p}}
                              for p in (0.05, 0.10, 0.20)],
            "stage_both": [{"STAGE_ADJ": {"forecast": -p, "retrospective": -p, "decision": b, "proposal": b}}
                           for p in (0.05, 0.10) for b in (0.0, 0.05)],
            "stage_decision": [{"STAGE_ADJ": {"decision": b}} for b in (0.03, 0.05, 0.10)],
            # H-R5 oracle: потолок stage-aware скоринга на ручных метках жюри
            "stage_gold_pen": [{"STAGE_ADJ_GOLD": {"forecast": -p, "retrospective": -p}}
                               for p in (0.05, 0.10, 0.20)],
            "stage_gold_both": [{"STAGE_ADJ_GOLD": {"forecast": -p, "retrospective": -p, "decision": b, "proposal": b}}
                                for p in (0.05, 0.10) for b in (0.0, 0.05)]}

# Коды субъектов РФ в формате ГИБДД/vehicle (совпадает с region_codes разметки v4: 24 — Красноярский край,
# 50 — Московская область). Сопоставление только для регионов, встречающихся в профилях бенчмарка.
COMPANY_REGION_CODES = {
    "Москва": "77",
    "Московская область": "50",
    "Санкт-Петербург": "78",
    "Башкортостан (Республика)": "02",
    "Республика Башкортостан": "02",
    "Республика Татарстан": "16",
    "Татарстан": "16",
    "Ростовская область": "61",
    "Иркутская область": "38",
    "Челябинская область": "74",
}


def accepted_markets(data: dict, manifest: dict) -> dict[int, list[str]]:
    pending = set(manifest["review_r3"]["targeted_review"]["field_pending"])
    markets = {}
    for news in data["news"]:
        mark = news.get("jury_v4") or {}
        if mark.get("status") not in ACCEPTED or mark.get("market_gaps"):
            continue
        if f"{news['id']}:markets_gold" not in pending and "markets_gold" in mark:
            markets[news["id"]] = mark["markets_gold"]
    return markets


SHOW = ("ndcg@5", "main_ndcg@5", "holdout_ndcg@5", "v2_ndcg@5", "demo_ndcg@5", "new_roles_ndcg@5", "precision", "recall",
        "empty_demo_feeds", "none_in_feed_share", "company_wide_coverage")
V4_SHOW = ("ndcg@5", "precision", "recall", "empty_feeds", "none_in_feed_share", "none_pairs",
           "company_wide_coverage", "company_wide_pairs")


def describe(v: dict) -> str:
    if not v:
        return "база"
    return v.get("_label") or ", ".join(f"{k}={x}" for k, x in v.items())


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", required=True, help="файл в bench/frozen/")
    ap.add_argument("--file", default="benchmark-v3.json")
    ap.add_argument("--slice", choices=("v4-dev",))
    ap.add_argument("--grid", help="группы вариантов через запятую")
    ap.add_argument("--out", default="lab")
    args = ap.parse_args()
    data_bytes = (BENCH / args.file).read_bytes()
    frozen_bytes = (BENCH / "frozen" / args.frozen).read_bytes()
    data, frozen = json.loads(data_bytes), json.loads(frozen_bytes)
    spec = (data.get("spec") or {}).get("jury_v4")
    if spec and not args.slice:
        ap.error("benchmark-v4 requires --slice v4-dev")
    grids = V4_GRIDS if args.slice else GRIDS
    columns = V4_SHOW if args.slice else SHOW
    selected_grids = args.grid.split(",") if args.grid else list(grids)
    if set(selected_grids) - grids.keys():
        ap.error(f"available grids: {', '.join(grids)}")
    gold_markets = {}
    try:
        if args.slice:
            data = development_slice(data, args.slice)
            if "oracle_markets" in selected_grids:
                manifest = json.loads((BENCH / spec["manifest"]).read_bytes())
                gold_markets = accepted_markets(data, manifest)
        lab = Lab(data, frozen, gold_markets)
    except ValueError as exc:
        ap.error(str(exc))
    base = lab.metrics({})
    rows = []
    for name in selected_grids:
        for v in grids[name]:
            m = base if not v else lab.metrics(v)
            row = {"group": name, "variant": describe(v), "params": v, **{k: m[k] for k in columns},
                   "by_role": m["by_role"]}
            if args.slice:
                row["cases"] = m["cases"]
            rows.append(row)
    out = BENCH / args.out
    out.mkdir(exist_ok=True)
    stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    report = {"frozen": args.frozen, "baseline": base, "rows": rows}
    if args.slice:
        oracle_ids = lab.gold_markets.keys() & lab.ranked.keys()
        report.update(file=args.file, slice=args.slice, as_of=data["as_of"],
                      benchmark_sha256=sha256(data_bytes).hexdigest(), frozen_sha256=sha256(frozen_bytes).hexdigest(),
                      rank_prompt_version=frozen.get("rank_prompt_version"),
                      cases=len(lab.cases), pool_news=len(lab.pool), ranked_news=len(lab.ranked),
                      oracle_markets_news=len(oracle_ids),
                      oracle_markets_changed=sum(lab.ranked[nid]["enrichment"].get("markets") != lab.gold_markets[nid]
                                                 for nid in oracle_ids))
    (out / f"lab-{stamp}.json").write_text(json.dumps(report, ensure_ascii=False, indent=1, default=str),
                                         encoding="utf-8")
    head = "| группа | вариант | " + " | ".join(columns) + " |"
    lines = [head, "|" + "---|" * (len(columns) + 2)]
    for r in rows:
        cells = []
        for k in columns:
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
