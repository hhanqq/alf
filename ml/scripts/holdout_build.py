"""Сборка bench/benchmark-holdout.json из ноябрьской holdout-разметки (без LLM).

Вход:
  ml/bench/labeling/v4_holdout_rss_candidates.json.gz — 60 RSS-кандидатов, 48 событий,
      144 пары «событие × компания», 25 разборов; голоса A/B + targeted_ai_adjudication.
  bench/holdout-work/x_news.json     — выгрузка прод-БД (news + news_enrichment, 1807 шт.).
  bench/holdout-work/x_profiles.json — выгрузка company_profiles (115 шт., формат main).
  ml/bench/benchmark-v4.json         — источник tool_snapshots corpus/forecasts/market,
      spec.roles, grades (общий банк-корпус, corpus_version 96691c50a2b8a5a7).

Выход: ml/bench/benchmark-holdout.json — «сыроЙ» формат как benchmark-v4.json: прогон через
  python -m scripts.bench --file benchmark-holdout.json --slice v4-dev --only rank,insight,links
  (development_slice отфильтрует по jury_v4.status ∈ {agreed, reviewed_by_ai}).
  rank_lab работает с результатом slice: evaluation_slice="v4-dev".

Чего в файле нет (дыры, см. holdout_build_report.json):
  - эмбеддинги/bge-m3 → relevance в tool_snapshots.cases заглушена (score=0);
    для честного прогона нужен frozen-снимок (TEI-туннель на сервер жюри), затем
    python -m scripts.holdout_build --frozen bench/frozen/rank-<время>.json —
    доливает relevance через app.scoring по косинусам из frozen.
  - 19 кандидатов не нашлись в прод-БД по title → body пустой, enrichment нет
    (content_scope остаётся snippet); в rank-пул не входят, только в news[].
  - classify/dedup/retrieval/chat/impact/research/contracts — пустые разделы.

Сведение меток: поля-метки события — scope, region_codes, markets_gold, event_stage;
пары — link, company_wide, role_grades; разборы — action_mode, bank_position.
Совпадение A/B → status agreed (текстовые поля — из голоса A). Расхождение →
обязано быть решение в targeted_ai_adjudication.decisions, иначе попадает
в unresolved отчёта и status pending (из slice выпадает).

python -m scripts.holdout_build            # сборка benchmark-holdout.json + отчёт
python -m scripts.holdout_build --frozen bench/frozen/rank-XXXX.json   # долив relevance
"""
import argparse
import gzip
import json
import sys
from pathlib import Path

ML = Path(__file__).resolve().parents[1]
REPO = ML.parent
sys.path.insert(0, str(ML))

from app.ranker import parse_time  # noqa: E402
from app.scoring import ScoreInput, SemanticRange, score  # noqa: E402
from scripts.bench_profiles import convert  # noqa: E402

SRC_GZ = ML / "bench" / "labeling" / "v4_holdout_rss_candidates.json.gz"
X_NEWS = REPO / "bench" / "holdout-work" / "x_news.json"
X_PROFILES = REPO / "bench" / "holdout-work" / "x_profiles.json"
V4 = ML / "bench" / "benchmark-v4.json"
OUT = ML / "bench" / "benchmark-holdout.json"
REPORT = ML / "bench" / "labeling" / "holdout_build_report.json"

AS_OF = "2026-11-26T14:51:14+00:00"  # holdout_intake.as_of из spec.jury_v4 benchmark-v4
SEM = SemanticRange(0.45, 0.60)
EVENT_LABEL_FIELDS = ("scope", "region_codes", "markets_gold", "event_stage")
PAIR_LABEL_FIELDS = ("link", "company_wide", "role_grades")
INSIGHT_LABEL_FIELDS = ("action_mode", "bank_position")
ENRICHMENT_KEYS = ("relevant", "event_type", "factors", "okved_sections", "okved_divisions",
                   "countries", "currencies", "commodities", "entities", "key_facts",
                   "importance", "markets", "impact")


def norm_title(t: str) -> str:
    return " ".join((t or "").split()).casefold()


def jload(v):
    """Поля выгрузки прод-БД — JSON-строки для списков/словарей."""
    if isinstance(v, str) and v[:1] in "[{":
        try:
            return json.loads(v)
        except json.JSONDecodeError:
            return v
    return v


def prod_enrichment(n: dict) -> dict:
    return {k: jload(n.get(k)) for k in ENRICHMENT_KEYS if n.get(k) is not None}


def merge_record(votes_a: dict, votes_b: dict, label_fields: tuple, decision, reason: str):
    """Свести пару голосов. decision — строка 'A'/'B'/'proposal+markets_B' или None.
    Возвращает (record, jury_status, note)."""
    if decision == "A":
        return votes_a, "reviewed_by_ai", reason
    if decision == "B":
        return votes_b, "reviewed_by_ai", reason
    if decision == "proposal+markets_B":  # E21: стадия proposal у обоих, рынки — из B
        rec = {**votes_a, "markets_gold": votes_b.get("markets_gold"),
               "market_gaps": votes_b.get("market_gaps")}
        return rec, "reviewed_by_ai", reason
    diffs = [f for f in label_fields if votes_a.get(f) != votes_b.get(f)]
    return votes_a, ("agreed" if not diffs else "pending"), ";".join(diffs)


def build() -> tuple[dict, dict]:
    src = json.loads(gzip.open(SRC_GZ, "rt", encoding="utf-8").read())
    x_news = json.loads(X_NEWS.read_text(encoding="utf-8"))
    x_profiles = json.loads(X_PROFILES.read_text(encoding="utf-8"))
    v4 = json.loads(V4.read_text(encoding="utf-8"))
    ann = src["annotation"]
    votes_a, votes_b = ann["votes"]["A"], ann["votes"]["B"]
    decisions = {(d["kind"], d["id"]): d for d in ann["targeted_ai_adjudication"]["decisions"]}
    report = {"source": str(SRC_GZ.relative_to(REPO)), "problems": [], "notes": []}

    # --- матчинг кандидатов к прод-новостям по нормализованному title
    by_title: dict[str, list[dict]] = {}
    for n in x_news:
        by_title.setdefault(norm_title(n["title"]), []).append(n)
    news_match: dict[str, dict] = {}   # candidate_id → prod news
    ambiguous = []
    for c in src["news"]:
        cands = by_title.get(norm_title(c["title"]), [])
        if len(cands) > 1:
            # дубли одной статьи в проде: берём запись с текстом
            full = [n for n in cands if (n.get("body") or "").strip() or (n.get("summary") or "").strip()]
            ambiguous.append({"candidate_id": c["candidate_id"], "title": c["title"][:80],
                              "prod_ids": [n["id"] for n in cands], "chosen": (full or cands)[0]["id"]})
            cands = full or cands
        if cands:
            news_match[c["candidate_id"]] = cands[0]
    report["x_news_matched"] = len(news_match)
    report["x_news_unmatched"] = [c["candidate_id"] for c in src["news"] if c["candidate_id"] not in news_match]
    report["x_news_ambiguous_resolved"] = ambiguous

    # --- id новостей: prod id при совпадении, иначе 800000+index
    nid_of: dict[str, int] = {}
    used_ids = set()
    for i, c in enumerate(src["news"]):
        prod = news_match.get(c["candidate_id"])
        nid = int(prod["id"]) if prod else 800000 + i
        if nid in used_ids:
            report["problems"].append(f"duplicate news id {nid} for {c['candidate_id']}")
        used_ids.add(nid)
        nid_of[c["candidate_id"]] = nid

    # --- события: ростер → группа → кандидат → news id
    groups = {g["id"]: g for g in src["grouping"]["groups"]}
    cand_by_id = {c["candidate_id"]: c for c in src["news"]}
    event_news: dict[str, int] = {}    # E## → news id
    event_group_status = {}
    for r in src["roster"]:
        g = groups[r["group_id"]]
        event_group_status[r["id"]] = g["status"]
        if g["status"] != "eligible_event":
            report["problems"].append(f"{r['id']}: group {g['id']} status={g['status']}")
        event_news[r["id"]] = nid_of[r["candidate_id"]]

    # --- сведение событий
    event_jv: dict[str, dict] = {}
    agreed_events = reviewed_events = 0
    for r in src["roster"]:
        eid = r["id"]
        va, vb = votes_a["events"].get(eid), votes_b["events"].get(eid)
        if va is None or vb is None:
            report["problems"].append(f"{eid}: missing blind vote A={va is None} B={vb is None}")
            continue
        dec = decisions.get(("events", eid))
        rec, jstatus, note = merge_record(va, vb, EVENT_LABEL_FIELDS,
                                          (dec or {}).get("decision"), (dec or {}).get("reason", ""))
        if jstatus == "pending":
            report["problems"].append(f"{eid}: unresolved event diff {note} (нет adjudication)")
            jstatus = "pending"
        elif jstatus == "agreed":
            agreed_events += 1
            if va.get("status") == "needs_review" or vb.get("status") == "needs_review":
                report["problems"].append(f"{eid}: agreed labels but vote status needs_review")
        else:
            reviewed_events += 1
        jv = {"event_id": f"holdout:{eid}", "news_ids": [event_news[eid]], "status": jstatus,
              "scope": rec.get("scope"), "region_codes": rec.get("region_codes") or [],
              "territory": rec.get("territory") or "", "mentions": rec.get("mentions") or [],
              "markets_gold": rec.get("markets_gold") or [], "market_gaps": rec.get("market_gaps") or [],
              "event_stage": rec.get("event_stage"), "evidence": rec.get("evidence") or "",
              "evidence_field": rec.get("evidence_field") or "", "reason": rec.get("reason") or ""}
        if jstatus == "reviewed_by_ai":
            jv["review_reason"] = note
            jv["review_flags"] = ["targeted_ai_adjudication"]
        event_jv[eid] = jv
    report["events"] = {"total": len(src["roster"]), "agreed": agreed_events,
                        "reviewed_by_ai": reviewed_events}

    # --- сведение пар → links + ранговые кейсы
    profiles_conv = {p["company_id"]: convert(p) for p in x_profiles}
    profile_hash = {cid: p["hash"] for cid, p in profiles_conv.items()}
    prof_okved = {cid: (p["features"].get("okved_name") or "") for cid, p in profiles_conv.items()}

    # pair_id → merged record, jury_status
    pair_merged: dict[str, tuple[dict, str]] = {}
    pair_events: dict[str, str] = {}
    for r in src["roster"]:
        for p in r["pairs"]:
            pid = p["id"]
            va, vb = votes_a["pairs"].get(pid), votes_b["pairs"].get(pid)
            if va is None or vb is None:
                report["problems"].append(f"{pid}: missing blind vote")
                continue
            dec = decisions.get(("pairs", pid))
            rec, jstatus, note = merge_record(va, vb, PAIR_LABEL_FIELDS,
                                              (dec or {}).get("decision"), (dec or {}).get("reason", ""))
            if jstatus == "pending":
                report["problems"].append(f"{pid}: unresolved pair diff {note}")
                jstatus = "pending"
            pair_merged[pid] = (rec, jstatus, note)
            pair_events[pid] = r["id"]
    report["pairs"] = {"total": len(pair_merged),
                       "reviewed_by_ai": sum(1 for _, s, _ in pair_merged.values() if s == "reviewed_by_ai")}

    # company → role → [ (event_id, pair record) ]
    comp_role_events: dict[tuple[str, str], list] = {}
    comp_roles: dict[str, set] = {}
    comp_events: dict[str, list] = {}
    for r in src["roster"]:
        for p in r["pairs"]:
            cid = p["company_id"]
            comp_events.setdefault(cid, []).append(r["id"])
            rec, jstatus, _note = pair_merged[p["id"]]
            for role in p["roles"]:
                comp_roles.setdefault(cid, set()).add(role)
                g = (rec.get("role_grades") or {}).get(role)
                if g is None:
                    report["problems"].append(f"{p['id']}: role {role} без role_grades")
                    continue
                comp_role_events.setdefault((cid, role), []).append((r["id"], rec, g))

    missing_profiles = sorted({cid for cid in comp_roles} - set(profiles_conv))
    if missing_profiles:
        report["problems"].append(f"company_id отсутствуют в x_profiles: {missing_profiles}")

    # --- news[]
    news_out = []
    snippet_only = 0
    for c in src["news"]:
        cid_ = c["candidate_id"]
        prod = news_match.get(cid_)
        eid = next((r["id"] for r in src["roster"] if r["candidate_id"] == cid_), None)
        body = (prod or {}).get("body") or ""
        summary = (prod or {}).get("summary") or c.get("summary") or ""
        if not body.strip() and not summary.strip():
            snippet_only += 1
        rec = {"id": nid_of[cid_], "source": c.get("source") or "", "title": c.get("title") or "",
               "summary": summary, "body": body, "url": c.get("url") or "",
               "published_at": (prod or {}).get("published_at") or c.get("published_at"),
               "split": "holdout_time", "synthetic": False, "added_in": "holdout-2026-11",
               "candidate_id": cid_}
        if prod and prod.get("story_id"):
            rec["story_id"] = prod["story_id"]
        if eid and eid in event_jv:
            rec["jury_v4"] = event_jv[eid]
        news_out.append(rec)
    report["news"] = {"total": len(news_out), "with_jury_v4": sum(1 for n in news_out if "jury_v4" in n),
                      "snippet_only": snippet_only,
                      "prod_body": sum(1 for n in news_out if n["body"].strip()),
                      "prod_matched": len(news_match)}

    # --- links
    links: dict[str, dict] = {}
    for cid, roles in comp_roles.items():
        items = {}
        for eid in comp_events[cid]:
            r = next(r for r in src["roster"] if r["id"] == eid)
            for p in r["pairs"]:
                if p["company_id"] != cid:
                    continue
                rec, jstatus, pnote = pair_merged[p["id"]]
                nid = event_news[eid]
                grades = {role: {"status": "agreed", "value": g}
                          for role, g in (rec.get("role_grades") or {}).items()}
                items[str(nid)] = {
                    "link": {"status": "agreed", "value": rec.get("link")},
                    "company_wide": {"status": "agreed", "value": rec.get("company_wide")},
                    "basis": [], "unknown": rec.get("unknown") or [],
                    "grades": grades, "status": jstatus,
                    "jury_v4": {"status": jstatus, "link": rec.get("link"),
                                "company_wide": rec.get("company_wide"),
                                "role_grades": rec.get("role_grades") or {},
                                "role_reasons": rec.get("role_reasons") or {},
                                "basis": rec.get("basis") or "",
                                "profile_fields": rec.get("profile_fields") or [],
                                "unknown": rec.get("unknown") or [],
                                "event_id": f"holdout:{eid}",
                                "profile_hash": profile_hash.get(cid, ""),
                                **({"review_reason": pnote, "review_flags": ["targeted_ai_adjudication"]}
                                   if jstatus == "reviewed_by_ai" else {})}}
        links[cid] = {"about": prof_okved.get(cid, ""), "roles": sorted(roles),
                      "rubric": "link-r2", "items": items}
    report["links"] = {"companies": len(links), "items": sum(len(b["items"]) for b in links.values())}

    # --- rank cases
    rank_cases = []
    pub_at = {n["id"]: parse_time(n["published_at"]) for n in news_out}
    for (cid, role), evs in sorted(comp_role_events.items()):
        evs.sort(key=lambda x: pub_at[event_news[x[0]]])
        pool, grades, why = [], {}, {}
        any_reviewed = False
        for eid, rec, g in evs:
            nid = event_news[eid]
            pool.append(nid)
            grades[str(nid)] = g
            why[str(nid)] = (rec.get("role_reasons") or {}).get(role) or rec.get("basis") or ""
            if pair_merged[f"{eid}:{cid}"][1] == "reviewed_by_ai":  # noqa: PLR2004
                any_reviewed = True
        rank_cases.append({"id": f"H4R-{cid}-{role}", "company_id": cid, "role": role,
                           "pool": pool, "grades": grades, "why": why, "pending": {},
                           "split": "holdout_time", "synthetic": False,
                           "status": "resolved" if any_reviewed else "agreed",
                           "layer": "jury_v4_dev",
                           "jury_v4": {"label_source": "blind_ai_two_pass_adjudication",
                                       "cohort": "holdout_2026_11"}})
    report["rank"] = {"cases": len(rank_cases),
                      "pool_sizes": {c["id"]: len(c["pool"]) for c in rank_cases},
                      "positive_grades": sum(1 for c in rank_cases for g in c["grades"].values() if g >= 1),
                      "total_grades": sum(len(c["grades"]) for c in rank_cases)}

    # --- insight cases + tool_snapshots
    insight_cases = []
    snap_cases = {}
    agreed_ins = reviewed_ins = pending_ins = 0
    for r in src["roster"]:
        ri = r.get("insight")
        if not ri:
            continue
        iid = ri["id"]
        va, vb = votes_a["insights"].get(iid), votes_b["insights"].get(iid)
        if va is None or vb is None:
            report["problems"].append(f"{iid}: missing blind vote")
            continue
        dec = decisions.get(("insights", iid))
        rec, jstatus, note = merge_record(va, vb, INSIGHT_LABEL_FIELDS,
                                          (dec or {}).get("decision"), (dec or {}).get("reason", ""))
        if jstatus == "pending":
            report["problems"].append(f"{iid}: unresolved insight diff {note}")
            pending_ins += 1
            continue  # status pending → development_slice отфильтрует
        if jstatus == "reviewed_by_ai":
            reviewed_ins += 1
        else:
            agreed_ins += 1
        nid = event_news[r["id"]]
        n = next(n for n in news_out if n["id"] == nid)
        prod = news_match.get(n["candidate_id"])
        jv = {"status": jstatus, "mechanism": rec.get("mechanism") or "",
              "action_mode": rec.get("action_mode"),
              "acceptable_actions": rec.get("acceptable_actions") or [],
              "profile_fields": rec.get("profile_fields") or [],
              "unknown": rec.get("unknown") or [],
              "forbidden": rec.get("forbidden") or [],
              "bank_position": rec.get("bank_position") or "unsupported",
              "evidence": rec.get("evidence") or "",
              "evidence_field": rec.get("evidence_field") or "",
              "scenario_fact": ri.get("scenario_fact") or "",
              "profile_hash": profile_hash.get(ri["company_id"], "")}
        if jstatus == "reviewed_by_ai":
            jv["review_reason"] = note
            jv["review_flags"] = ["targeted_ai_adjudication"]
        insight_cases.append({"id": iid, "company_id": ri["company_id"], "role": ri["role"],
                              "news_id": nid, "status": "resolved" if jstatus == "reviewed_by_ai" else "agreed",
                              "split": "holdout_time", "synthetic": False, "in_feed": None,
                              "origin": "holdout_2026_11", "bank_docs_any": [], "must_any": [],
                              "must_not": [], "jury_v4": jv})
        snap_news = {"id": nid, "title": n["title"], "summary": n["summary"], "body": n["body"],
                     "source": n["source"], "url": n["url"], "published_at": n["published_at"]}
        if prod:
            snap_news["enrichment"] = prod_enrichment(prod)
        p = profiles_conv[ri["company_id"]]
        snap_cases[iid] = {"role": ri["role"], "in_feed": None,
                           "relevance_source": "pending_embeddings (frozen snapshot)",
                           "news": snap_news,
                           "profile": {"company_id": ri["company_id"], "text": p["text"],
                                       "features": p["features"]}}
    report["insights"] = {"total": len(insight_cases) + pending_ins, "agreed": agreed_ins,
                          "reviewed_by_ai": reviewed_ins, "pending_unresolved": pending_ins,
                          "snapshots": len(snap_cases)}
    no_text = [c["id"] for c in insight_cases
               if not any((snap_cases[c["id"]]["news"].get(f) or "").strip() for f in ("summary", "body"))]
    if no_text:
        report["problems"].append(f"insight-снимки без summary/body (отфильтруются slice v4-dev): {no_text}")

    # --- profiles[]: все 115 из выгрузки в формате main
    profiles_out = [profiles_conv[p["company_id"]] for p in x_profiles
                    if p["company_id"] in profiles_conv]
    report["profiles"] = {"total": len(profiles_out)}

    data = {
        "version": "4.1-holdout", "as_of": AS_OF,
        "about": ("Holdout-бенчмарк ML: ноябрьский срез 2026-11-23…26 (RSS-интейк, 60 кандидатов → 48 событий, "
                  "144 пары, 25 разборов). Разметка — два слепых ИИ-прохода A/B по рубрике v4 + адресный "
                  "арбитраж targeted_ai_adjudication; люди не участвовали, набор provisional. Формат — как "
                  "benchmark-v4.json: прогон через --slice v4-dev. Эталон news[] частично обогащён выгрузкой "
                  "прод-БД (body/enrichment только в tool_snapshots); эмбеддинги и relevance — отдельный "
                  "frozen-этап (см. holdout_build_report.json)."),
        "grades": v4["grades"], "corpus_version": v4["corpus_version"],
        "spec": {"version": "0.5", "roles": v4["spec"]["roles"], "new_roles": v4["spec"]["new_roles"],
                 "role_titles": v4["spec"]["role_titles"],
                 "demo": {cid: sorted(roles) for cid, roles in comp_roles.items()},
                 "outside_demo": {}, "coverage": {},
                 "jury_v4": {"type": "holdout", "source": "labeling/v4_holdout_rss_candidates.json.gz",
                             "manifest": "labeling/holdout_dev_manifest.json",
                             "window_start": src.get("window_start"), "as_of": src.get("as_of"),
                             "counts": {"events": len(src["roster"]), "pairs": len(pair_merged),
                                        "insights": len(insight_cases) + pending_ins},
                             "note": "holdout-2026-11: provisional blind-AI labels + targeted adjudication"}},
        "pool": sorted(event_news.values()),
        "news": news_out, "profiles": profiles_out,
        "classify": [], "rank": rank_cases, "dedup": [], "retrieval": [],
        "links": links,
        "contracts": {"version": "contracts-r1", "about": "Не заполнено для holdout-среза.",
                      "profiles": {}, "static": [], "scenarios": [],
                      "reasons_forbidden": [], "reasons_allowed_if": ""},
        "insight": insight_cases, "chat": [], "impact": [], "research": [],
        "fallback": {"insight": []},
        "tool_snapshots": {"corpus_version": v4["corpus_version"], "corpus": v4["tool_snapshots"]["corpus"],
                           "forecasts": v4["tool_snapshots"]["forecasts"],
                           "market": v4["tool_snapshots"]["market"],
                           "cases": snap_cases, "fixed_insights": {}, "jury_v4": {}},
        "latency": {"insight": [], "chat": []},
        "review": {"date": "2026-11-28",
                   "by": "два слепых ИИ-прохода A/B + адресный арбитраж (targeted_ai_adjudication); не люди",
                   "items": len(pair_merged) + len(src["roster"]) + len(insight_cases),
                   "note": "provisional; расхождения A/B по меткам закрыты adjudication, текстовые поля — из голоса A"},
    }
    report["counts"] = {"news": len(news_out), "event_news": sum(1 for n in news_out if "jury_v4" in n),
                        "rank_cases": len(rank_cases), "links_items": report["links"]["items"],
                        "insight_cases": len(insight_cases)}
    report["notes"] = [
        "relevance в tool_snapshots.cases — заглушка (отсутствует): нужны эмбеддинги bge-m3. "
        "Для прогона: сгенерировать frozen через bench --slice v4-dev --only rank "
        "(TEI-туннель jury), затем `python -m scripts.holdout_build --frozen bench/frozen/rank-*.json` "
        "доливает relevance по косинусам frozen + prod-enrichment.",
        "in_feed=null у insight-кейсов и снимков: попадание в ленту не предвычислено без скоринга/эмбеддингов.",
        "company_wide=false у всех 144 пар → company_wide_coverage не измеряется (знаменатель 0 → 1.0).",
        "Текстовые поля меток (territory, market_gaps, mechanism, unknown, forbidden, basis) при согласованных "
        "A/B взяты из голоса A — независимые прогоны пишут разный текст по одному решению; структурные поля "
        "(scope, region_codes, markets_gold, event_stage, link, company_wide, role_grades, action_mode, "
        "bank_position) совпали или закрыты adjudication.",
        "x_news совпал по title у 40 из 60 кандидатов (у одного — дубль в проде, взята запись с текстом, id 101533); "
        "20 кандидатов в прод-БД не найдены — body пустой, enrichment нет (snippet-only), "
        "12 новостей вообще без текста (title-only).",
        "Разделы classify/dedup/retrieval/chat/impact/research/contracts/fallback пустые — holdout-срез "
        "ограничен rank+insight+links (--slice v4-dev --only rank,insight).",
        "profiles — все 115 из x_profiles (формат main через bench_profiles.convert); нужны 14 компаний ростера.",
    ]
    return data, report


def fill_relevance(data: dict, frozen_path: Path, report: dict) -> dict:
    """Долить relevance в tool_snapshots.cases по косинусам frozen-снимка (эмбеддинги уже есть)."""
    frozen = json.loads(frozen_path.read_text(encoding="utf-8"))
    as_of = parse_time(data["as_of"])
    filled = skipped = 0
    missing = []
    for case_id, snap in data["tool_snapshots"]["cases"].items():
        cid = snap["profile"]["company_id"]
        nid = snap["news"]["id"]
        cos = (frozen.get("cosine") or {}).get(cid, {}).get(str(nid))
        e = snap["news"].get("enrichment")
        if cos is None or not e:
            skipped += 1
            if cos is None:
                missing.append(f"{cid}:{nid}")
            continue
        n = snap["news"]
        inp = ScoreInput(e, float(cos), 1.0, parse_time(n["published_at"]))
        breakdown, _admitted = score(inp, snap["profile"]["features"], snap["role"], as_of, SEM)
        snap["relevance"] = breakdown
        snap.pop("relevance_source", None)
        filled += 1
    report["relevance_fill"] = {"filled": filled, "skipped": skipped,
                                "missing_cosine_or_enrichment": missing[:50],
                                "frozen": str(frozen_path)}
    return data


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--frozen", default="", help="bench/frozen/rank-*.json: долить relevance в снимки")
    ap.add_argument("--check", action="store_true", help="только проверить существующий файл")
    args = ap.parse_args()

    if args.check:
        data = json.loads(OUT.read_text(encoding="utf-8"))
        _validate(data)
        return

    data, report = build()
    if args.frozen:
        data = fill_relevance(data, Path(args.frozen), report)
    OUT.write_text(json.dumps(data, ensure_ascii=False, indent=1), encoding="utf-8")
    REPORT.write_text(json.dumps(report, ensure_ascii=False, indent=1), encoding="utf-8")
    # Минимальный manifest для rank_lab --slice v4-dev --grid oracle_markets:
    # accepted_markets читает review_r3.targeted_review.field_pending (у нас pending-полей нет).
    manifest = {"type": "holdout_dev", "as_of": AS_OF,
                "review_r3": {"targeted_review": {"field_pending": []}},
                "note": "holdout-2026-11: markets_gold из adjudicated event votes; pending-полей нет"}
    (ML / "bench" / "labeling" / "holdout_dev_manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=1), encoding="utf-8")
    _validate(data)
    print(json.dumps(report["counts"], ensure_ascii=False))
    print(f"проблемы: {len(report['problems'])}")
    for p in report["problems"]:
        print("  !", p)
    print(f"→ {OUT}")
    print(f"→ {REPORT}")


def _validate(data: dict) -> None:
    """Согласованность ссылок: pool/grades/links/insight → существующие news id и profiles."""
    news_ids = {n["id"] for n in data["news"]}
    prof_ids = {p["company_id"] for p in data["profiles"]}
    errs = []
    for c in data["rank"]:
        for nid in c["pool"]:
            if nid not in news_ids:
                errs.append(f"rank {c['id']}: pool news {nid} отсутствует")
        if set(map(str, c["pool"])) != set(c["grades"]):
            errs.append(f"rank {c['id']}: grades не покрывают pool")
        for nid in c["grades"]:
            if int(nid) not in news_ids:
                errs.append(f"rank {c['id']}: grade news {nid} отсутствует")
        if c["company_id"] not in prof_ids:
            errs.append(f"rank {c['id']}: нет профиля {c['company_id']}")
    for cid, block in data["links"].items():
        if cid not in prof_ids:
            errs.append(f"links {cid}: нет профиля")
        for nid in block["items"]:
            if int(nid) not in news_ids:
                errs.append(f"links {cid}: item news {nid} отсутствует")
    for c in data["insight"]:
        if c["news_id"] not in news_ids:
            errs.append(f"insight {c['id']}: news {c['news_id']} отсутствует")
        if c["company_id"] not in prof_ids:
            errs.append(f"insight {c['id']}: нет профиля {c['company_id']}")
        if c["id"] not in data["tool_snapshots"]["cases"]:
            errs.append(f"insight {c['id']}: нет tool_snapshots.cases")
    if errs:
        raise SystemExit("ОШИБКИ валидации:\n" + "\n".join(errs[:50]))
    print(f"валидация ok: news={len(news_ids)} profiles={len(prof_ids)} "
          f"rank={len(data['rank'])} links={len(data['links'])} insight={len(data['insight'])}")


if __name__ == "__main__":
    main()
