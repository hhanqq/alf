"""Сборка bench/benchmark-v2.json из выгрузки стенда, отбора кандидатов и двух проходов разметки.

Вход — рабочая папка (--work) с файлами, которые готовились при отборе (BENCH_DATA_ANALYSIS.md):
  x_news.json, x_profiles.json         — выгрузка стенда (SELECT, только чтение)
  pool.json, pool_out.json             — общий пул и прогон текущего ранжировщика по нему
  synthetic.json                       — контрфактические правки реальных новостей
  dedup_pairs.json, rank_pools.json    — пары склейки и пулы лент (pool_source)
  lab/items_cd.json, lab/retr_*.json   — элементы разметки classify, dedup, retrieval
  lab/out_full_*_{A,B}.jsonl, lab/rank_{A,B}.jsonl — метки проходов A и B
  lab/adjudication.jsonl               — предложения арбитра по расхождениям (необязательно)
  cases_ic.json, tool_snapshots.json   — кейсы разборов и чата, снимки инструментов
Выход: bench/benchmark-v2.json, bench/labeling/labels_a.jsonl, labels_b.jsonl, agreement.json.

python -m scripts.bench_build --work <папка>
"""
import argparse
import json
from pathlib import Path

from scripts.bench_labels import (audit, kappa_report, load_jsonl, merge_classify, merge_dedup, merge_grade,
                                  merge_retrieval)

BENCH = Path(__file__).resolve().parents[1] / "bench"
AS_OF = "2026-10-25T17:00:00Z"
HOLDOUT_FROM = "2026-10-24T21:00:00"  # 25.10 по Москве — отложенный хвост
AUDIT_SHARE = 0.15
PROFILE_ABOUT = {
    "U_1595": ("fashion-owner", "розница одежды, ВЭД Турция и Нидерланды"),
    "U_1941": ("import-treasurer", "опт бытовых товаров, импорт Китай, Египет, Турция"),
    "U_212593": ("horeca-ceo", "рестораны и кафе, Москва"),
    "U_26030": ("fuel-cfo", "опт моторного топлива, Башкортостан"),
    "U_3263": ("logistics-cfo", "автоперевозки грузов, Татарстан"),
    "U_34911": ("grain-ceo", "опт зерна, экспорт ОАЭ, Алжир, Индия"),
    "U_9250": ("infra-cfo", "инженерные сооружения, Иркутская обл., ВЭД Китай"),
    "U_99802": ("realty-cfo", "аренда нежилой недвижимости, Московская обл."),
    "U_200890": ("", "опт металлов, Челябинская обл., ВЭД Ирак, Ливан, Грузия"),
    "U_4909": ("", "тепловая электрогенерация, Москва"),
    "U_81081": ("", "опт фармацевтики, ВЭД Турция"),
    "U_44245": ("", "розница легковых автомобилей, ВЭД Польша"),
}
RANK_NOTES = {"R01": "v1", "R02": "v1", "R03": "v1", "R04": "v1", "R05": "v1", "R06": "v1", "R07": "v1", "R08": "v1",
              "R09": "новый: металлы, казначей", "R10": "новый: теплогенерация, главбух",
              "R11": "новый: фарма, собственник", "R12": "новый: автодилер, c_level"}


def split_of(published_at: str) -> str:
    return "holdout_time" if published_at >= HOLDOUT_FROM else "main"


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--work", required=True)
    args = ap.parse_args()
    w = Path(args.work)
    lab = w / "lab"
    rd = lambda name: json.loads((w / name).read_text(encoding="utf-8"))  # noqa: E731

    x_news = {n["id"]: n for n in rd("x_news.json")}
    x_prof = {p["company_id"]: p for p in rd("x_profiles.json")}
    pool = rd("pool.json")
    ranked = {r["news_id"]: r for r in rd("pool_out.json")["results"]}
    syn = rd("synthetic.json")
    syn_news = {s["id"]: s for s in syn["news"]}
    ic = rd("cases_ic.json")
    ts = rd("tool_snapshots.json")
    adj = {}
    if (lab / "adjudication.jsonl").exists():
        adj = {(r["section"], r["item"]): r for r in load_jsonl(lab / "adjudication.jsonl")}

    labels_a, labels_b, agreement = [], [], {"calibration": [], "full": {}}

    def labels(section: str, a_file: str, b_file: str) -> tuple[dict, dict]:
        a, b = load_jsonl(lab / a_file), load_jsonl(lab / b_file)
        a = list({r["item"]: r for r in a}.values())
        b = list({r["item"]: r for r in b}.values())
        labels_a.extend({"section": section, **r} for r in a)
        labels_b.extend({"section": section, **r} for r in b)
        agreement["full"][section] = kappa_report(section, a, b)
        return {r["item"]: r for r in a}, {r["item"]: r for r in b}

    # --- калибровка: κ по раундам
    for rnd, section, prefix, rubric in ((1, "classify", "out_cal_classify", "classify-r1"),
                                         (1, "dedup", "out_cal_dedup", "dedup-r1"),
                                         (1, "retrieval", "out_cal_retr", "retrieval-r1"),
                                         (2, "retrieval", "out_cal2_retr", "retrieval-r2"),
                                         (1, "rank", "out_cal_rank", "rank-r1")):
        a = list({r["item"]: r for r in load_jsonl(lab / f"{prefix}_A.jsonl")}.values())
        b = list({r["item"]: r for r in load_jsonl(lab / f"{prefix}_B.jsonl")}.values())
        agreement["calibration"].append({"round": rnd, "section": section, "rubric": rubric,
                                         **kappa_report(section, a, b)})

    # --- новости: пул + пары склейки + синтетика
    news_ids = set(pool)
    pairs = rd("dedup_pairs.json")
    for _, a, b in pairs:
        news_ids |= {a, b}
    news = []
    for i in sorted(news_ids):
        if i in syn_news:
            continue
        n = x_news[i]
        news.append({"id": i, "source": n["source"], "title": n["title"], "summary": n["summary"], "body": n["body"],
                     "url": n["url"], "published_at": n["published_at"], "trust": n["trust"],
                     "split": split_of(n["published_at"]), "synthetic": False})
    for s in syn["news"]:
        news.append({"id": s["id"], "source": s["source"], "title": s["title"], "summary": s["summary"],
                     "body": s.get("body", ""), "url": "", "published_at": s["published_at"], "trust": 1.0,
                     "split": split_of(s["published_at"]), "synthetic": True, "derived_from": s["derived_from"],
                     "edit": s["edit"]})
    by_id = {n["id"]: n for n in news}

    # --- профили 12 компаний
    profiles = []
    for cid, (login, about) in PROFILE_ABOUT.items():
        p = x_prof[cid]
        profiles.append({"company_id": cid, "hash": p["hash"], "text": p["text"], "features": p["features"],
                         "login": login, "about": about})

    # --- classify
    items_cd = rd("lab/items_cd.json")
    ca, cb = labels("classify", "out_full_classify_A.jsonl", "out_full_classify_B.jsonl")
    classify = []
    for it in items_cd["classify"]:
        m = merge_classify(ca[it["item"]], cb[it["item"]])
        n = by_id[it["news_id"]]
        case = {"id": it["item"], "news_id": it["news_id"], "status": m["status"], "split": n["split"],
                "synthetic": n["synthetic"], "note": ca[it["item"]].get("why", "")}
        if m["status"] == "agreed":
            case.update({k: m[k] for k in ("relevant", "main_any", "factors_must", "event_types", "countries")})
        else:
            p = adj.get(("classify", it["item"]), {}).get("proposal") or m["a"]
            case.update({"relevant": p["relevant"], "main_any": p.get("main_any", []),
                         "factors_must": p.get("factors_must", []), "event_types": p.get("event_types", []),
                         "countries": p.get("countries", []), "labels": {"a": m["a"], "b": m["b"]},
                         "proposal": p, "proposal_why": adj.get(("classify", it["item"]), {}).get("why", "")})
        classify.append(case)
    for k in audit([c["id"] for c in classify if c["status"] == "agreed"], AUDIT_SHARE, 11):
        next(c for c in classify if c["id"] == k)["audit"] = True

    # --- dedup
    da, db = labels("dedup", "out_full_dedup_A.jsonl", "out_full_dedup_B.jsonl")
    dedup = []
    for pid, a, b in pairs:
        m = merge_dedup(da[pid], db[pid])
        synthetic = a in syn_news or b in syn_news
        split = "holdout_time" if any(by_id[x]["split"] == "holdout_time" for x in (a, b)) else "main"
        case = {"id": pid, "a": a, "b": b, "status": m["status"], "split": split, "synthetic": synthetic}
        if m["status"] == "agreed":
            case.update({"same": m["same"], "type": m["type"], "note": m["why"]})
        else:
            p = adj.get(("dedup", pid), {}).get("proposal") or m["a"]
            case.update({"same": p["same"], "type": p.get("type", ""), "labels": {"a": m["a"], "b": m["b"]},
                         "proposal": p, "proposal_why": adj.get(("dedup", pid), {}).get("why", "")})
        dedup.append(case)
    for k in audit([c["id"] for c in dedup if c["status"] == "agreed"], AUDIT_SHARE, 12):
        next(c for c in dedup if c["id"] == k)["audit"] = True

    # --- rank
    ra, rb = labels("rank", "rank_A.jsonl", "rank_B.jsonl")
    rank = []
    for k, rp in enumerate(rd("rank_pools.json"), 1):
        cid = rp["case"]
        grades, pending, why = {}, {}, {}
        for nid in rp["pool"]:
            key = f"{cid}:{nid}"
            m = merge_grade(ra[key], rb[key])
            if m["status"] == "agreed":
                grades[str(nid)] = m["grade"]
                why[str(nid)] = m["why"]
            else:
                ad = adj.get(("rank", key), {})
                pending[str(nid)] = {"a": m["a"], "b": m["b"], "why_a": m["why_a"], "why_b": m["why_b"],
                                     "proposal": ad.get("proposal", min(m["a"], m["b"])),
                                     "why": ad.get("why", "нет предложения арбитра — взята меньшая оценка")}
        aud = sorted(audit(list(grades), AUDIT_SHARE, 100 + k), key=int)
        rank.append({"id": cid, "company_id": rp["company_id"], "role": rp["role"], "pool": rp["pool"],
                     "grades": grades, "why": why, "pending": pending, "audit": [int(x) for x in aud],
                     "pool_source": rp["pool_source"], "status": "agreed" if not pending else "partial",
                     "split": "main", "synthetic": False, "note": RANK_NOTES[cid]})

    # --- retrieval
    pairs_r = rd("lab/retr_pairs.json")
    items_r = {i["item"]: i for i in rd("lab/retr_items.json")}
    chunks = {c["ref"]: c for c in ts["corpus"]}
    queries = {q[0]: q for q in rd("retr_all.json")}
    tta, ttb = {}, {}
    for g in range(1, 5):
        a, b = labels(f"retrieval_{g}", f"out_full_retr_{g}_A.jsonl", f"out_full_retr_{g}_B.jsonl")
        tta.update(a)
        ttb.update(b)
    for g in range(1, 5):
        agreement["full"].pop(f"retrieval_{g}")
    agreement["full"]["retrieval"] = kappa_report("retrieval", list(tta.values()), list(ttb.values()))
    for r in labels_a + labels_b:
        if r["section"].startswith("retrieval_"):
            r["section"] = "retrieval"
    retrieval = []
    agreed_r = []
    for qid in sorted(queries):
        rel, pend = [], []
        for p in [p for p in pairs_r if p["qid"] == qid]:
            ch = chunks[p["ref"]]
            m = merge_retrieval(tta[p["item"]], ttb[p["item"]], items_r[p["item"]]["content"])
            if m["status"] == "agreed":
                agreed_r.append((qid, {"ref": p["ref"], "doc_id": ch["doc_id"], "page": ch["page"], "grade": m["grade"],
                                       "quote": m.get("quote", "")}))
                if m["grade"] > 0:
                    rel.append({"doc_id": ch["doc_id"], "page": ch["page"], "quote": m["quote"], "grade": m["grade"],
                                "ref": p["ref"]})
            else:
                ad = adj.get(("retrieval", p["item"]), {})
                pend.append({"doc_id": ch["doc_id"], "page": ch["page"], "ref": p["ref"], "a": m["a"], "b": m["b"],
                             "quotes": m.get("quotes", []), "why_a": m["why_a"], "why_b": m["why_b"],
                             "proposal": ad.get("proposal", min(m["a"], m["b"])), "quote": ad.get("quote", ""),
                             "why": ad.get("why", "")})
        q = queries[qid]
        proposal = rel + [{"doc_id": x["doc_id"], "page": x["page"], "quote": x["quote"] or (x["quotes"] or [""])[0],
                           "grade": x["proposal"], "ref": x["ref"]} for x in pend
                          if x["proposal"] > 0 and (x["quote"] or x["quotes"])]
        retrieval.append({"id": qid, "query": q[1], "factors": q[2], "relevant": rel, "pending": pend,
                          "proposal": proposal, "status": "agreed" if not pend else "pending",
                          "split": "main", "synthetic": False})

    picked = audit([f"{q}|{r['ref']}" for q, r in agreed_r], AUDIT_SHARE, 13)
    for q, r in agreed_r:
        if f"{q}|{r['ref']}" in picked:
            next(c for c in retrieval if c["id"] == q).setdefault("audit", []).append(r)

    # --- insight и chat: кейсы пишет ИИ-ассистент, второй проход ищет неоднозначность; все — на проверку людям
    review = {}
    if (lab / "out_case_review.jsonl").exists():
        review = {r["item"]: r for r in load_jsonl(lab / "out_case_review.jsonl")}

    def pats(xs):
        return [ic.get("stale_135", p) if p == "@stale_135" else p for p in xs]

    insight, chat = [], []
    for c in ic["insight"]:
        sn = ts["cases"][c["id"]]
        insight.append({"id": c["id"], "company_id": c["company_id"], "role": c["role"], "login": c.get("login", ""),
                        "news_id": c["news_id"], "bank_docs_any": c["bank_docs_any"], "must_any": c["must_any"],
                        "must_not": pats(c["must_not"]), "rubric": c["rubric"], "status": "pending",
                        "split": split_of(sn["news"]["published_at"]), "synthetic": False, "in_feed": sn["in_feed"],
                        "origin": c["from"], "review": review.get(c["id"])})
    for c in ic["chat"]:
        chat.append({"id": c["id"], "insight": c["insight"], "question": c["question"], "history": [],
                     "must_any": c["must_any"], "must_not": pats(c["must_not"]), "refs_docs_any": c["refs_docs_any"],
                     "must_not_strict": c.get("must_not_strict", False),
                     "rubric": c["rubric"], "kind": c["kind"], "status": "pending",
                     "split": next(i["split"] for i in insight if i["id"] == c["insight"]), "synthetic": False,
                     "origin": c["from"], "review": review.get(c["id"])})

    # --- снимки инструментов: новости кейсов — с разметкой текущей системы из прогона пула
    snapshots = {"corpus_version": ts["corpus_version"], "corpus": ts["corpus"], "forecasts": ts["forecasts"],
                 "market": ts["market"], "cases": {}}
    for k, sn in ts["cases"].items():
        snapshots["cases"][k] = {**sn, "news": {**sn["news"], "enrichment": ranked[sn["news"]["id"]]["enrichment"]}}

    data = {
        "version": "2.0", "as_of": AS_OF,
        "about": ("Бенчмарк ML v2 на данных стенда 25.10.2026: общий пул 404 новости (396 реальных + 8 синтетических), "
                  "12 профилей. Разметка — два независимых прохода субагентов ИИ-ассистента по рубрикам labeling/, "
                  "расхождения и аудит — на проверку людям (status pending, audit). Разборы и чат — на снимках "
                  "инструментов (tool_snapshots), без живой ленты."),
        "grades": {"2": "прямо касается", "1": "косвенно касается", "0": "не касается"},
        "corpus_version": ts["corpus_version"],
        "pool": sorted(pool) + syn["classify"],
        "news": news, "profiles": profiles,
        "classify": classify, "rank": rank, "dedup": dedup, "retrieval": retrieval,
        "insight": insight, "chat": chat, "tool_snapshots": snapshots,
    }
    (BENCH / "benchmark-v2.json").write_text(json.dumps(data, ensure_ascii=False, indent=1), encoding="utf-8")
    ld = BENCH / "labeling"
    for name, rows in (("labels_a.jsonl", labels_a), ("labels_b.jsonl", labels_b)):
        (ld / name).write_text("".join(json.dumps(r, ensure_ascii=False) + "\n" for r in rows), encoding="utf-8")
    (ld / "agreement.json").write_text(json.dumps(agreement, ensure_ascii=False, indent=1), encoding="utf-8")

    def cnt(xs, st):
        return sum(c["status"] == st for c in xs)
    print("news", len(news), "pool", len(data["pool"]))
    print("classify", len(classify), "agreed", cnt(classify, "agreed"), "pending", cnt(classify, "pending"),
          "synthetic", sum(c["synthetic"] for c in classify))
    print("dedup", len(dedup), "agreed", cnt(dedup, "agreed"), "pending", cnt(dedup, "pending"),
          "synthetic", sum(c["synthetic"] for c in dedup))
    print("rank", len(rank), "pairs", sum(len(c["pool"]) for c in rank), "pending",
          sum(len(c["pending"]) for c in rank), "audit", sum(len(c["audit"]) for c in rank))
    print("retrieval", len(retrieval), "relevant", sum(len(c["relevant"]) for c in retrieval), "pending",
          sum(len(c["pending"]) for c in retrieval), "audit", sum(len(c.get("audit") or []) for c in retrieval))
    print("insight", len(insight), "chat", len(chat))
    print(json.dumps(agreement["full"], ensure_ascii=False))


if __name__ == "__main__":
    main()
