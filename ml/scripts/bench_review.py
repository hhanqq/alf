"""Пакет сверки для команды: локальная страница bench/labeling/review/review.html и перенос решений в бенчмарк.

  python -m scripts.bench_review export [--html bench/labeling/review/review.html]
                                        [--judge-queue judge-queue-….jsonl --judged оценки.jsonl]
      Элементы сверки: расхождения (pending), аудит согласованных меток (audit), кейсы разборов, чата и поиска
      события (case), 20% оценок офлайн-судьи (judge). v3: метка связи «компания × новость» (links) сверяется целиком —
      связь, направление, «важно всей компании» и оценки ролей; ленты D/L из неё отдельно не выгружаются. Страница — один HTML-файл с данными внутри (шаблон scripts/review_template.html),
      открывается в браузере без сети; решения хранятся в браузере и выгружаются кнопкой в decisions-*.json.
  python -m scripts.bench_review apply decisions-a.json [decisions-b.json …]
      Решения → bench/benchmark-v3.json (--file; из нескольких файлов — более позднее по времени): метка становится status
      "resolved" (или меняется по аудиту), кейс — "resolved" (верный), "pending" с комментарием (нужна правка) или
      "dropped" (убрать). Решения по оценкам судьи — в labeling/judge_audit.json.
"""
import argparse
import json
import random
import sys
from pathlib import Path

BENCH = Path(__file__).resolve().parents[1] / "bench"
JUDGE_AUDIT_SHARE = 0.2


def news_view(n: dict) -> dict:
    return {"title": n["title"], "source": n.get("source", ""), "published_at": n["published_at"][:10],
            "summary": (n.get("summary") or "")[:700], "body": (n.get("body") or "")[:1500]}


def export(data: dict, judge_queue: Path | None, judged: Path | None) -> dict:
    news = {n["id"]: n for n in data["news"]}
    items, order = [], 0

    def add(**kw):
        nonlocal order
        order += 1
        items.append({"order": order, **kw})

    for c in data["classify"]:
        if c["status"] == "pending" or c.get("audit"):
            kind = "pending" if c["status"] == "pending" else "audit"
            agreed = {k: c[k] for k in ("relevant", "main_any", "factors_must", "event_types", "countries")}
            add(id=f"cls-{c['id']}", kind=kind, section="classify", case=c["id"], body={"news": news_view(news[c["news_id"]])},
                a=c.get("labels", {}).get("a", agreed), b=c.get("labels", {}).get("b"),
                why_a=c.get("note", ""), proposal=c.get("proposal") if kind == "pending" else None,
                proposal_why=c.get("proposal_why", ""))
    for c in data["dedup"]:
        if c["status"] == "pending" or c.get("audit"):
            kind = "pending" if c["status"] == "pending" else "audit"
            add(id=f"dd-{c['id']}", kind=kind, section="dedup", case=c["id"],
                body={"news_1": news_view(news[c["a"]]), "news_2": news_view(news[c["b"]])},
                a=c.get("labels", {}).get("a", {"same": c["same"], "type": c.get("type", "")}), b=c.get("labels", {}).get("b"),
                why_a=c.get("note", ""), proposal=c.get("proposal") if kind == "pending" else None,
                proposal_why=c.get("proposal_why", ""))
    for c in data["rank"]:
        if c.get("layer") == "link-r2":  # ленты D/L — из меток связи, сверяются там (раздел link)
            continue
        for nid, p in c["pending"].items():
            add(id=f"rank-{c['id']}-{nid}", kind="pending", section="rank", case=c["id"], company_id=c["company_id"],
                role=c["role"], body={"news": news_view(news[int(nid)])}, a=p["a"], b=p["b"], why_a=p["why_a"],
                why_b=p["why_b"], proposal=p["proposal"], proposal_why=p["why"])
        for nid in c["audit"]:
            add(id=f"rank-{c['id']}-{nid}", kind="audit", section="rank", case=c["id"], company_id=c["company_id"],
                role=c["role"], body={"news": news_view(news[nid])}, a=c["grades"][str(nid)], why_a=c["why"].get(str(nid), ""))
    chunks = {ch["ref"]: ch for ch in data["tool_snapshots"]["corpus"]}

    def frag(ref, query):
        ch = chunks[ref]
        return {"query": query, "doc_title": ch["doc_title"], "doc_date": ch["published_on"], "page": ch["page"],
                "stale": ch.get("stale", False), "content": " ".join(ch["content"].split())[:2600]}
    for c in data["retrieval"]:
        for p in c["pending"]:
            add(id=f"rt-{c['id']}-{p['ref'].split(':')[1]}", kind="pending", section="retrieval", case=c["id"],
                body=frag(p["ref"], c["query"]), a=p["a"], b=p["b"], why_a=p["why_a"], why_b=p["why_b"],
                proposal=p["proposal"], proposal_why=p.get("why", ""))
        for r in c.get("audit") or []:
            add(id=f"rt-{c['id']}-{r['ref'].split(':')[1]}", kind="audit", section="retrieval", case=c["id"],
                body=frag(r["ref"], c["query"]), a=r["grade"], why_a=r.get("quote", ""))
    for cid, blk in (data.get("links") or {}).items():
        for nid, m in blk["items"].items():
            if m["status"] != "pending" and not m.get("audit"):
                continue
            kind = "pending" if m["status"] == "pending" else "audit"
            add(id=f"link-{cid}-{nid}", kind=kind, section="link", case=cid, company_id=cid,
                role=", ".join(blk["roles"]), body={"news": news_view(news[int(nid)])},
                a=m.get("label_a") if kind == "pending" else link_label(m),
                b=m.get("label_b") if kind == "pending" else None,
                why_a=m["why_a"], why_b=m["why_b"] if kind == "pending" else "",
                proposal=m.get("proposal") if kind == "pending" else None, proposal_why=m.get("proposal_why", ""))
    snaps = data["tool_snapshots"]["cases"]
    for c in data["insight"]:
        sn = snaps[c["id"]]
        checks = json.dumps({k: c[k] for k in ("bank_docs_any", "must_any", "must_not", "risks_expect",
                                               "opportunities_expect", "hint_limitation", "hint_invented", "group") if k in c},
                            ensure_ascii=False, indent=1)
        add(id=f"case-{c['id']}", kind="case", section="insight", case=c["id"], company_id=c["company_id"], role=c["role"],
            headline=f"Разбор: {sn['news']['title']}", body={"news": news_view(sn["news"]), "rubric": c["rubric"],
                                                              "checks": checks, "review": review_text(c.get("review"))})
    for c in data["chat"]:
        sn = snaps[c.get("snapshot") or c["insight"]]
        checks = json.dumps({k: c[k] for k in ("refs_docs_any", "must_any", "must_not", "planted", "llm_calls_max", "hint_any", "hint_not")
                             if k in c}, ensure_ascii=False, indent=1)
        hist = "\n".join(("Пользователь: " if m["role"] == "user" else "Ассистент: ") + m["content"]
                          for m in c.get("history") or [])
        add(id=f"case-{c['id']}", kind="case", section="chat", case=c["id"], company_id=sn["profile"]["company_id"],
            role=sn["role"], headline=f"Вопрос к разбору {c.get('insight_fixed') or c['insight']}",
            body={"question": c["question"], "answer": ("История диалога:\n" + hist) if hist else None,
                  "rubric": c["rubric"], "checks": checks, "review": review_text(c.get("review"))})
    for c in data.get("research") or []:
        exp = c["expected"]
        web = [r["title"] + " — " + r["url"] for r in (c.get("web") or {}).get("results", [])]
        expected = ["Итог: " + ", ".join(exp["outcome_any"])]
        if exp.get("news_ids"):
            expected.append("Ожидаемые новости корпуса: " + "; ".join(
                f"{i}: {news[i]['title'][:70]}" for i in exp["news_ids"] if i in news))
        if exp.get("match_urls"):
            expected.append("Должна подтвердить: " + ", ".join(exp["match_urls"]))
        if exp.get("not_match_urls"):
            expected.append("Не должна стать подтверждением: " + ", ".join(exp["not_match_urls"]))
        add(id=f"case-{c['id']}", kind="case", section="research", case=c["id"],
            headline=f"Поиск события ({c['kind']})",
            body={"question": c["query"], "rubric": expected,
                  "answer": ("Веб-выдача:\n" + "\n".join(web)) if web else None,
                  "review": review_text(c.get("review"))})
    if judge_queue and judged:
        queue = [json.loads(x) for x in judge_queue.read_text(encoding="utf-8").splitlines() if x.strip()]
        marks = {j["item"]: j for j in (json.loads(x) for x in judged.read_text(encoding="utf-8").splitlines() if x.strip())}
        queue = [q for q in queue if q["item"] in marks]
        for q in random.Random(5).sample(queue, round(len(queue) * JUDGE_AUDIT_SHARE)):
            m = marks[q["item"]]
            ans = q["answer"]
            answer = (ans.get("answer", "") + "\n\n" if q["kind"] == "chat" else f"{ans.get('headline', '')}\n\n") + "\n".join(
                f"[{b}] {c['text']}" for b in ("what_happened", "why_it_matters", "risks", "opportunities", "actions", "bank_view",
                                               "claims") for c in ans.get(b) or [])
            scored = [f"{s.get('criterion', '')[:90]} → {s.get('score')}: {s.get('why', '')}" for s in m.get("scores") or []]
            add(id=f"judge-{q['item']}", kind="judge", section=q["kind"], headline=f"Оценка судьи · {q['kind']}",
                body={"news": {"title": q["news"]["title"], "summary": q["news"]["text"][:700], "body": "",
                               "published_at": q["news"]["published_at"]}, "question": ans.get("question"),
                      "answer": answer, "rubric": scored + [f"Критические ошибки по мнению судьи: {'; '.join(m.get('critical') or []) or 'нет'}"]})
    profiles = {p["company_id"]: f"{p['text']}" for p in data["profiles"]}
    return {"items": items, "profiles": profiles}


def link_label(m: dict) -> dict:
    """Согласованная метка связи в виде одной метки разметчика."""
    return {"link": m["link"].get("value"), "tone": m["tone"].get("value"), "company_wide": m["company_wide"].get("value"),
            "basis": m.get("basis"), "unknown": "; ".join(m.get("unknown") or []),
            "grades": {r: g.get("value") for r, g in m["grades"].items()}}


def set_link(data: dict, cid: str, nid: str, label: dict) -> None:
    """Решение по метке связи → поля метки и оценки ролей в лентах D/L этой компании."""
    m = data["links"][cid]["items"][nid]
    for f in ("link", "tone", "company_wide"):
        m[f] = {"status": "resolved", "value": label[f]}
    m["grades"] = {r: {"status": "resolved", "value": int(g)} for r, g in (label.get("grades") or {}).items()}
    m["status"] = "resolved"
    for c in data["rank"]:
        if c.get("layer") == "link-r2" and c["company_id"] == cid and c["role"] in m["grades"]:
            c["grades"][nid] = m["grades"][c["role"]]["value"]
            c["pending"].pop(nid, None)
            if not c["pending"]:
                c["status"] = "resolved"


def review_text(r: dict | None) -> str:
    if not r or r.get("ok"):
        return ""
    return "\n".join(f"• {i.get('kind')}: {i.get('detail')} → {i.get('fix')}" for i in r.get("issues") or [])


def apply(data: dict, decisions: list[dict]) -> dict:
    stats = {"applied": 0, "judge": []}
    by_id = {d["item"]: d for d in decisions}
    for c in data["classify"]:
        d = by_id.get(f"cls-{c['id']}")
        if not d:
            continue
        rel = bool(d["choice"])
        src = c.get("proposal") if c.get("proposal", {}).get("relevant") == rel else None
        c["relevant"] = rel
        if not rel:
            c.update(main_any=[], factors_must=[], event_types=[], countries=[])
        elif src:
            c.update({k: src.get(k, c.get(k)) for k in ("main_any", "factors_must", "event_types", "countries")})
        c["status"], c["review_comment"] = "resolved", d.get("comment", "")
        stats["applied"] += 1
    for c in data["dedup"]:
        d = by_id.get(f"dd-{c['id']}")
        if d:
            c["same"], c["status"], c["review_comment"] = bool(d["choice"]), "resolved", d.get("comment", "")
            stats["applied"] += 1
    for c in data["rank"]:
        for nid in list(c["pending"]):
            d = by_id.get(f"rank-{c['id']}-{nid}")
            if d:
                c["grades"][nid] = int(d["choice"])
                c["pending"].pop(nid)
                c.setdefault("resolved", []).append(int(nid))
                stats["applied"] += 1
        for nid in c["audit"]:
            d = by_id.get(f"rank-{c['id']}-{nid}")
            if d and int(d["choice"]) != c["grades"][str(nid)]:
                c["grades"][str(nid)] = int(d["choice"])
                c.setdefault("audit_changed", []).append(nid)
            if d:
                stats["applied"] += 1
        if not c["pending"]:
            c["status"] = "resolved" if c.get("resolved") else c["status"]
    for c in data["retrieval"]:
        for p in list(c["pending"]):
            d = by_id.get(f"rt-{c['id']}-{p['ref'].split(':')[1]}")
            if not d:
                continue
            g = int(d["choice"])
            quote = p.get("quote") or (p.get("quotes") or [""])[0]
            if g > 0 and quote:
                c["relevant"].append({"doc_id": p["doc_id"], "page": p["page"], "quote": quote, "grade": g, "ref": p["ref"]})
            c["pending"].remove(p)
            stats["applied"] += 1
        for r in c.get("audit") or []:
            d = by_id.get(f"rt-{c['id']}-{r['ref'].split(':')[1]}")
            if not d:
                continue
            g = int(d["choice"])
            cur = next((x for x in c["relevant"] if x.get("ref") == r["ref"]), None)
            if g != r["grade"]:
                if g == 0 and cur:
                    c["relevant"].remove(cur)
                elif cur:
                    cur["grade"] = g
                elif r.get("quote"):
                    c["relevant"].append({"doc_id": r["doc_id"], "page": r["page"], "quote": r["quote"], "grade": g,
                                          "ref": r["ref"]})
                else:
                    c.setdefault("needs_quote", []).append(r["ref"])  # повышено с 0: цитату добавит человек
                c.setdefault("audit_changed", []).append(r["ref"])
            stats["applied"] += 1
        if not c["pending"] and c["status"] == "pending":
            c["status"] = "resolved"
    for cid, blk in (data.get("links") or {}).items():
        for nid, m in blk["items"].items():
            d = by_id.get(f"link-{cid}-{nid}")
            if not d:
                continue
            label = {"a": m.get("label_a"), "b": m.get("label_b"), "proposal": m.get("proposal")}.get(d["choice"])
            if label:
                set_link(data, cid, nid, label)
            elif d["choice"] == "fix":
                m["status"] = "pending"
            m["review_comment"] = d.get("comment", "")
            stats["applied"] += 1
    for c in data["insight"] + data["chat"] + (data.get("research") or []):
        d = by_id.get(f"case-{c['id']}")
        if d:
            c["status"] = {"ok": "resolved", "drop": "dropped"}.get(d["choice"], "pending")
            c["review_comment"] = d.get("comment", "")
            stats["applied"] += 1
    stats["judge"] = [d for d in decisions if d["item"].startswith("judge-")]
    return stats


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("cmd", choices=["export", "apply"])
    ap.add_argument("decisions", nargs="*", help="apply: файлы решений decisions-*.json")
    ap.add_argument("--html", default=str(BENCH / "labeling" / "review" / "review.html"),
                    help="export: куда записать локальную страницу сверки")
    ap.add_argument("--file", default="benchmark-v3.json")
    ap.add_argument("--judge-queue")
    ap.add_argument("--judged")
    args = ap.parse_args()
    path = BENCH / args.file
    data = json.loads(path.read_text(encoding="utf-8"))
    if args.cmd == "export":
        out = export(data, Path(args.judge_queue) if args.judge_queue else None, Path(args.judged) if args.judged else None)
        template = (Path(__file__).parent / "review_template.html").read_text(encoding="utf-8")
        payload = json.dumps(out, ensure_ascii=False).replace("</", "<\\/")  # «</script>» в данных не закроет тег
        html = Path(args.html)
        html.parent.mkdir(parents=True, exist_ok=True)
        html.write_text(template.replace('/*REVIEW_DATA*/{"items": [], "profiles": {}}', payload, 1), encoding="utf-8")
        kinds = {}
        for it in out["items"]:
            kinds[it["kind"]] = kinds.get(it["kind"], 0) + 1
        print(f"страница сверки: {html} — {len(out['items'])} элементов {kinds}")
        return
    latest: dict[str, dict] = {}
    for f in args.decisions:
        for d in json.loads(Path(f).read_text(encoding="utf-8")):
            if d["item"] not in latest or (d.get("at") or "") > (latest[d["item"]].get("at") or ""):
                latest[d["item"]] = d
    decisions = list(latest.values())
    stats = apply(data, decisions)
    path.write_text(json.dumps(data, ensure_ascii=False, indent=1), encoding="utf-8")
    (BENCH / "labeling" / "judge_audit.json").write_text(json.dumps(stats["judge"], ensure_ascii=False, indent=1),
                                                         encoding="utf-8")
    print(f"решений применено: {stats['applied']}, по оценкам судьи: {len(stats['judge'])}")


if __name__ == "__main__":
    main()
