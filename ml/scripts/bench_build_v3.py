"""Сборка bench/benchmark-v3.json: бенчмарк v2 + проверки спецификации 0.5 (ML-1…ML-11).

Вход — benchmark-v2.json и рабочая папка (--work) отбора и разметки v3:
  ../b2/x_news.json, ../b2/x_profiles.json, ../b2/pool_out.json, ../b2/in.json, ../b2/vecs.npy — выгрузка стенда
      25.10.2026 и прогон текущей системы по пулу v2 (только чтение);
  demo_roles.json, link_pools.json        — демокомпании спецификации, их роли и пулы разметки связи;
  lab/out_link_cal_{A,B}.jsonl, lab/out_link_<company>_{A,B}.jsonl — калибровка и два прохода link-r2;
  lab/adjudication_link*.jsonl            — предложения арбитра по расхождениям (необязательно);
  lab/out_case_review_v3.jsonl            — замечания второго прохода по новым кейсам (необязательно);
  cases_v3.json                           — кейсы разборов, групп согласованности, чата и fallback;
  research.json                           — кейсы поиска публикации.
Плюс labeling/contracts.json (сценарии ранжирования). Профили пересчитываются в формат main (bench_profiles).
Выход: bench/benchmark-v3.json; метки link — в labeling/labels_{a,b}.jsonl (раздел link), κ — в agreement.json.

python -m scripts.bench_build_v3 --work <папка b3>
"""
import argparse
import json
import random
from datetime import datetime, timezone
from pathlib import Path

import numpy as np

from app.ranker import parse_time
from app.scoring import ScoreInput, SemanticRange, score
from app.taxonomy import ROLE_ALIASES
from scripts.bench_build import split_of
from scripts.bench_labels import audit, kappa_report, load_jsonl, merge_link
from scripts.bench_profiles import convert

BENCH = Path(__file__).resolve().parents[1] / "bench"
AUDIT_SHARE = 0.15
SPEC_ROLES = ["owner", "ceo", "cfo", "chief_accountant", "treasurer", "commercial_director", "procurement_head",
              "logistics_head", "foreign_trade_head", "hr_director", "c_level", "other"]
NEW_ROLES = ["commercial_director", "procurement_head", "logistics_head", "foreign_trade_head", "hr_director"]
ROLE_TITLES = {"owner": "Собственник", "ceo": "Генеральный директор", "cfo": "Финансовый директор",
               "chief_accountant": "Главный бухгалтер", "treasurer": "Руководитель казначейства",
               "commercial_director": "Коммерческий директор", "procurement_head": "Руководитель закупок",
               "logistics_head": "Руководитель логистики", "foreign_trade_head": "Руководитель ВЭД",
               "hr_director": "HR-директор",
               "c_level": "Руководитель направления", "other": "Сотрудник"}
COMPANY_ABOUT = {"U_9250": "инфраструктурное строительство", "U_2222": "опт автозапчастей",
                 "U_102920": "опт продуктов", "U_26030": "опт топлива", "U_3263": "грузоперевозки",
                 "U_4909": "теплогенерация без ФТС (вне демо: проверка общего налогового фактора)"}
# Строки раздела 11 спецификации, которые закрывает ML-часть бенчмарка (ML-10).
COVERAGE = {
    "Одна компания, разные роли": ["rank D*", "insight G*"],
    "Одна роль, разные компании": ["rank D* (роли procurement_head, foreign_trade_head, cfo, hr_director, logistics_head)"],
    "Узкое отраслевое изменение": ["contracts K01, K02"],
    "Неизвестные условия": ["contracts K10", "insight no_invented", "rank links (conditional)"],
    "Возможная существенная связь": ["contracts K10", "links conditional + unknown"],
    "Общее существенное событие": ["contracts K03, K11", "rank links company_wide_coverage"],
    "Одинаковое влияние": ["insight G* (S3)", "rubric_link: одинаковые оценки допустимы"],
    "Новая компания или новость": ["rank R* (12 профилей вне демо)", "holdout_time"],
    "Положительное событие без обоснованных рисков": ["insight T* risks_expect=empty"],
    "Негативное событие без обоснованных возможностей": ["insight T* opportunities_expect=empty"],
    "Score и фон": ["impact high_score_risk_not_positive"],
    "Источник существует, но вывод им не поддерживается": ["chat H* planted_not_confirmed", "insight mechanism_refs",
                                                           "судья G2"],
    "Событие отсутствует в загруженном корпусе": ["research Q08–Q10"],
    "Запрос своими словами": ["research Q01–Q04"],
    "Неоднозначный запрос": ["research Q05, Q06"],
    "Нет надёжного подтверждения": ["research Q07, Q11, Q12"],
    "Оптимизация времени ответа": ["insight/chat seconds_p50, seconds_p95, llm_stages_avg_s", "chat short_path"],
    "Качество после ускорения": ["все проверки кодом и судья на том же наборе"],
}


def canon_roles(x):
    """Короткие коды ролей разметки (commercial, procurement, foreign_trade, hr) → коды main (миграция 00021):
    значения и ключи, совпадающие с кодом целиком."""
    if isinstance(x, dict):
        return {ROLE_ALIASES.get(k, k): canon_roles(v) for k, v in x.items()}
    if isinstance(x, list):
        return [canon_roles(v) for v in x]
    return ROLE_ALIASES.get(x, x) if isinstance(x, str) else x


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--work", required=True)
    args = ap.parse_args()
    w = Path(args.work)
    b2 = w.parent / "b2"
    lab = w / "lab"
    rd = lambda p: canon_roles(json.loads(Path(p).read_text(encoding="utf-8")))  # noqa: E731
    lj = lambda p: canon_roles(load_jsonl(p))  # noqa: E731

    v2 = rd(BENCH / "benchmark-v2.json")
    x_news = {n["id"]: n for n in rd(b2 / "x_news.json")}
    x_prof = {p["company_id"]: p for p in rd(b2 / "x_profiles.json")}
    ranked = {r["news_id"]: r for r in rd(b2 / "pool_out.json")["results"]}
    demo = rd(w / "demo_roles.json")["demo"]
    pools = rd(w / "link_pools.json")
    inp = rd(b2 / "in.json")
    vecs = np.load(b2 / "vecs.npy")
    nv = {n["id"]: vecs[i] for i, n in enumerate(inp["news"])}
    pv = {p["company_id"]: vecs[len(inp["news"]) + i] for i, p in enumerate(inp["profiles"])}
    adj = {r["item"]: r for f in sorted(lab.glob("adjudication_link*.jsonl")) for r in lj(f)}

    # --- профили: формат main (basis, generic), те же признаки выгрузки
    old = {p["company_id"]: p for p in v2["profiles"]}
    profiles = []
    for cid in list(old) + [c for c in demo if c not in old]:
        p = convert(x_prof[cid])
        p.update({"login": old.get(cid, {}).get("login", ""), "about": old.get(cid, {}).get("about")
                  or COMPANY_ABOUT.get(cid, "")})
        profiles.append(p)
    prof_by = {p["company_id"]: p for p in profiles}

    # --- новости и пул: v2 + новости пулов разметки связи
    news = list(v2["news"])
    have = {n["id"] for n in news}
    pool = list(v2["pool"])
    for p in pools.values():
        for nid in p["pool"]:
            if nid not in have:
                n = x_news[nid]
                news.append({"id": nid, "source": n["source"], "title": n["title"], "summary": n["summary"],
                             "body": n["body"], "url": n["url"], "published_at": n["published_at"], "trust": n["trust"],
                             "split": split_of(n["published_at"]), "synthetic": False, "added_in": "3.0"})
                have.add(nid)
            if nid not in pool:
                pool.append(nid)

    for n in news:  # сюжет дедупликации стенда — для поиска публикации (research)
        if n["id"] in x_news and x_news[n["id"]].get("story_id"):
            n["story_id"] = x_news[n["id"]]["story_id"]

    # --- разметка связи: калибровка, два прохода, сведение, арбитр, аудит
    agreement = rd(BENCH / "labeling" / "agreement.json")
    ca, cb = lj(lab / "out_link_cal_A.jsonl"), lj(lab / "out_link_cal_B.jsonl")
    agreement["calibration"] = [c for c in agreement["calibration"] if c.get("section") != "link"]
    agreement["calibration"].append({"round": 1, "section": "link", "rubric": "link-r1", **kappa_report("link", ca, cb)})
    labels_a, labels_b, all_a, all_b = [], [], [], []
    links, rank_new = {}, []
    for k, (cid, roles) in enumerate(demo.items(), 1):
        a = {r["item"]: r for r in lj(lab / f"out_link_{cid}_A.jsonl")}
        b = {r["item"]: r for r in lj(lab / f"out_link_{cid}_B.jsonl")}
        all_a += list(a.values())
        all_b += list(b.values())
        labels_a += [{"section": "link", **r} for r in a.values()]
        labels_b += [{"section": "link", **r} for r in b.values()]
        items = {}
        for nid in pools[cid]["pool"]:
            key = f"{cid}:{nid}"
            m = merge_link(a[key], b[key])
            if m["status"] == "pending":
                fields = ("link", "basis", "unknown", "company_wide", "tone", "grades")
                m["label_a"] = {f: a[key].get(f) for f in fields}
                m["label_b"] = {f: b[key].get(f) for f in fields}
                ad = adj.get(key)
                m["proposal"] = ad.get("proposal") if ad else None
                m["proposal_why"] = ad.get("why", "") if ad else "нет предложения арбитра"
            items[str(nid)] = m
        for key in audit([n for n, m in items.items() if m["status"] == "agreed"], AUDIT_SHARE, 300 + k):
            items[key]["audit"] = True
        links[cid] = {"about": COMPANY_ABOUT.get(cid, ""), "roles": roles, "rubric": "link-r2", "items": items}
        # Ленты «компания × роль» из оценок ролей: agreed — метка, pending — предложение арбитра или меньшая оценка.
        demo_case = cid != "U_4909"
        for j, role in enumerate(roles, 1):
            grades, pending, why = {}, {}, {}
            for nid, m in items.items():
                g = m["grades"].get(role, {"status": "agreed", "value": 0})
                if g["status"] == "agreed":
                    grades[nid] = g["value"]
                    why[nid] = m["why_a"]
                else:
                    prop = ((m.get("proposal") or {}).get("grades") or {}).get(role)
                    pending[nid] = {"a": g["a"], "b": g["b"], "why_a": m["why_a"], "why_b": m["why_b"],
                                    "proposal": prop if prop is not None else min(g["a"], g["b"]),
                                    "why": m.get("proposal_why") or "нет предложения арбитра — взята меньшая оценка"}
            aud = sorted(audit(list(grades), AUDIT_SHARE, 400 + 10 * k + j), key=int)
            rank_new.append({"id": f"{'D' if demo_case else 'L'}{len(rank_new) + 1:02d}", "company_id": cid,
                             "role": role, "pool": pools[cid]["pool"], "grades": grades, "why": why,
                             "pending": pending, "audit": [int(x) for x in aud],
                             "pool_source": pools[cid]["pool_source"], "status": "agreed" if not pending else "partial",
                             "split": "main", "synthetic": False, "layer": "link-r2", "demo": demo_case,
                             "note": f"{COMPANY_ABOUT.get(cid, '')}, {ROLE_TITLES[role]}"})
    agreement["full"]["link"] = kappa_report("link", all_a, all_b)
    agreement["full"]["link_by_company"] = {cid: kappa_report("link", [r for r in all_a if r["item"].startswith(cid + ":")],
                                                              [r for r in all_b if r["item"].startswith(cid + ":")])
                                            for cid in demo}

    # --- снимки инструментов новых кейсов: новость с разметкой текущей системы, профиль формата main,
    # релевантность — scoring.score текущей системы для этой роли на момент as_of
    as_of = parse_time(v2["as_of"])
    sem = SemanticRange(0.45, 0.60)

    def snapshot(cid: str, role: str, nid: int) -> dict:
        n = x_news[nid]
        e = ranked[nid]["enrichment"]
        p = prof_by[cid]
        b, ok = score(ScoreInput(e, float(nv[nid] @ pv[cid]), float(n.get("trust") or 1), parse_time(n["published_at"])),
                      p["features"], role, as_of, sem)
        return {"role": role, "in_feed": ok, "relevance_source": "scoring.score при сборке v3",
                "news": {"id": nid, "title": n["title"], "summary": n["summary"], "body": n["body"],
                         "source": n["source"], "url": n["url"], "published_at": n["published_at"], "enrichment": e},
                "profile": {"company_id": cid, "text": p["text"], "features": p["features"]}, "relevance": b}

    snapshots = dict(v2["tool_snapshots"])
    snapshots["cases"] = dict(v2["tool_snapshots"]["cases"])
    cv = rd(w / "cases_v3.json")
    insight = list(v2["insight"])
    for c in cv["insight"]:
        snapshots["cases"][c["id"]] = snapshot(c["company_id"], c["role"], c["news_id"])
        insight.append({"status": "pending", "split": split_of(x_news[c["news_id"]]["published_at"]),
                        "synthetic": False, "in_feed": snapshots["cases"][c["id"]]["in_feed"], "origin": "v3",
                        "bank_docs_any": [], "must_any": [], "must_not": [], **c})
    chat = list(v2["chat"])
    snapshots["fixed_insights"] = cv.get("fixed_insights") or {}
    for c in cv["chat"]:
        if c.get("snapshot") and c["snapshot"] not in snapshots["cases"]:
            s = cv["snapshots"][c["snapshot"]]
            snapshots["cases"][c["snapshot"]] = snapshot(s["company_id"], s["role"], s["news_id"])
        chat.append({"status": "pending", "split": "main", "synthetic": False, "origin": "v3", "must_any": [],
                     "must_not": [], "refs_docs_any": [], **c})

    # --- направление влияния (ML-5): метки links с согласованным направлением, по 10 на направление
    impact, rng = [], random.Random(5)
    pool_v2 = set(v2["pool"])
    for tone in ("risk", "opportunity", "mixed", "unknown"):
        cand = [(cid, int(nid)) for cid, blk in links.items() for nid, m in blk["items"].items()
                if m["tone"].get("value") == tone and m["link"].get("value") in ("direct", "conditional")
                and m["status"] == "agreed" and int(nid) in pool_v2 and int(nid) in ranked]
        for cid, nid in rng.sample(sorted(cand), min(10, len(cand))):
            sid = f"IMP-{cid}-{nid}"
            snapshots["cases"][sid] = snapshot(cid, demo[cid][0], nid)
            impact.append({"id": f"M{len(impact) + 1:02d}", "company_id": cid, "news_id": nid, "tone": tone,
                           "snapshot": sid, "status": "agreed", "split": split_of(x_news[nid]["published_at"]),
                           "synthetic": False})

    research = rd(w / "research.json")
    contracts = rd(BENCH / "labeling" / "contracts.json")
    # Замечания второго прохода (rubric_case_review.md) — к кейсам: люди видят их на странице сверки.
    if (lab / "out_case_review_v3.jsonl").exists():
        review = {r["item"]: r for r in lj(lab / "out_case_review_v3.jsonl")}
        for c in insight + chat + research:
            if c.get("origin") == "v3" or c in research:
                c["review"] = review.get(c["id"])

    data = {
        "version": "3.0", "as_of": v2["as_of"],
        "about": ("Бенчмарк ML v3 = v2 + проверки спецификации 0.5 (docs/specs/team-handoff/product-spec.md): пять "
                  "демокомпаний по четыре роли, разметка связи новости с компанией до роли (link-r2), направление "
                  "влияния для новостного фона, сценарии ранжирования без LLM, контрастные кейсы рисков, группы "
                  "согласованности ролей, многоходовой чат, поиск события по описанию, разбор без LLM. Разметка — "
                  "два независимых прохода субагентов ИИ-ассистента; расхождения и аудит — на проверку людям."),
        "grades": v2["grades"], "corpus_version": v2["corpus_version"],
        "spec": {"version": "0.5", "roles": SPEC_ROLES, "new_roles": NEW_ROLES, "role_titles": ROLE_TITLES,
                 "demo": {c: r for c, r in demo.items() if c != "U_4909"}, "outside_demo": {"U_4909": demo["U_4909"]},
                 "coverage": COVERAGE},
        "pool": pool, "news": news, "profiles": profiles,
        "classify": v2["classify"], "rank": v2["rank"] + rank_new, "dedup": v2["dedup"], "retrieval": v2["retrieval"],
        "links": links, "contracts": contracts, "insight": insight, "chat": chat, "impact": impact,
        "research": research, "fallback": cv.get("fallback") or {}, "tool_snapshots": snapshots,
        # Выборка времени ответа (ML-6): эти кейсы идут строго по одному, без параллельной нагрузки.
        "latency": {"insight": ["T01", "T02", "T03", "T04", "T05"], "chat": ["H01", "H02", "H03", "H04"]},
    }
    data["spec"]["demo_all"] = demo
    (BENCH / "benchmark-v3.json").write_text(json.dumps(data, ensure_ascii=False, indent=1), encoding="utf-8")
    ld = BENCH / "labeling"
    for name, rows in (("labels_a.jsonl", labels_a), ("labels_b.jsonl", labels_b)):
        prev = [r for r in lj(ld / name) if r.get("section") != "link"]
        (ld / name).write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in prev + rows), encoding="utf-8")
    agreement["built_v3"] = datetime.now(timezone.utc).isoformat(timespec="seconds")
    (ld / "agreement.json").write_text(json.dumps(agreement, ensure_ascii=False, indent=1), encoding="utf-8")

    pend = sum(m["status"] == "pending" for b in links.values() for m in b["items"].values())
    aud = sum(bool(m.get("audit")) for b in links.values() for m in b["items"].values())
    print("news", len(news), "pool", len(pool), "profiles", len(profiles))
    print("links", sum(len(b["items"]) for b in links.values()), "pending", pend, "audit", aud)
    print("rank", len(data["rank"]), "new", len(rank_new), "insight", len(insight), "chat", len(chat),
          "impact", len(impact), "research", len(research), "contracts", len(contracts["scenarios"]))
    print(json.dumps(agreement["full"]["link"], ensure_ascii=False))


if __name__ == "__main__":
    main()
