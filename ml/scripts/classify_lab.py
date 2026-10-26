"""Сравнение моделей и промптов разметки на эталоне classify — без разметки всего пула.

Раздел classify бенчмарка берёт разметку из прогона лент (~460 новостей пула); для выбора модели и промпта хватает
эталона (100 новостей): около 3 ₽ на модель вместо 16. Проверки — те же, что в Bench.classify. Ответы сохраняются
в bench/lab/classify-<модель>-<версия>-<время>.json: их можно оценить заново без LLM (--answers).

  python -m scripts.classify_lab --model deepseek/deepseek-v4.1-flash [--max-rub 6] [--concurrency 8]
  python -m scripts.classify_lab --answers lab/classify-....json      # оценка сохранённых ответов
  python -m scripts.classify_lab --frozen rank-<время>.json            # оценка разметки из прогона лент
"""
import argparse
import asyncio
import json
import time
from collections import Counter
from datetime import datetime

from app.classifier import PROMPT_VERSION, Classifier, ClassifyFailed
from app.config import Settings
from app.llm import LLM, Budget
from scripts.bench import BENCH, mean


def check(case: dict, e: dict) -> dict:
    """Как Bench.classify: relevant, главный фактор, обязательные факторы, тип, страны."""
    exp = case.get("proposal") if case.get("status") == "pending" and case.get("proposal") else case
    checks = {}
    if exp["relevant"] is not None:
        checks["relevant"] = e["relevant"] == exp["relevant"]
    if e["relevant"] and exp["relevant"] and exp["main_any"]:
        checks["main_factor"] = bool(e["factors"]) and e["factors"][0] in exp["main_any"]
        checks["factors_must"] = all(f in e["factors"] for f in exp["factors_must"])
        checks["event_type"] = e["event_type"] in exp["event_types"]
        checks["countries"] = all(c in e["countries"] for c in exp["countries"])
    return checks


def report(cases: list[dict], answers: dict, news: dict, title: str) -> dict:
    rows = []
    for c in cases:
        e = answers.get(str(c["news_id"]))
        if e is None:
            rows.append({"id": c["id"], "split": c["split"], "pass": False, "checks": {}, "failed": True})
            continue
        ch = check(c, e)
        rows.append({"id": c["id"], "split": c["split"], "pass": all(ch.values()), "checks": ch,
                     "got": {k: e.get(k) for k in ("relevant", "event_type", "factors", "countries", "importance")},
                     "title": news[c["news_id"]]["title"][:80]})
    keys = sorted({k for r in rows for k in r["checks"]})
    out = {"title": title, "n": len(rows), "pass": mean(r["pass"] for r in rows),
           "by_split": {s: mean(r["pass"] for r in rows if r["split"] == s) for s in ("main", "holdout_time")},
           "checks": {k: mean(r["checks"][k] for r in rows if k in r["checks"]) for k in keys},
           "failed": sum(bool(r.get("failed")) for r in rows), "rows": rows}
    print(f"== {title}: pass {out['pass']} (main {out['by_split']['main']}, holdout {out['by_split']['holdout_time']}),"
          f" failed {out['failed']}")
    print("   ", json.dumps(out["checks"], ensure_ascii=False))
    for r in rows:
        if not r["pass"]:
            bad = [k for k, v in r["checks"].items() if not v] or ["нет ответа"]
            print(f"    {r['id']} {bad} {json.dumps(r.get('got'), ensure_ascii=False)[:150]} | {r.get('title', '')}")
    return out


async def label(model: str, cases: list[dict], news: dict, max_rub: float, concurrency: int) -> tuple[dict, dict]:
    s = Settings()
    llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, concurrency)
    budget = Budget(max_rub)
    clf = Classifier(llm, budget, model, "", s.classify_body_chars)  # без запасной модели: сравниваем одну
    sem = asyncio.Semaphore(concurrency)
    answers, errors = {}, {}

    async def one(c):
        async with sem:
            n = news[c["news_id"]]
            try:
                answers[str(c["news_id"])] = await clf.classify(
                    {k: n.get(k) for k in ("id", "title", "summary", "body", "source", "published_at")})
            except ClassifyFailed as e:
                errors[str(c["news_id"])] = str(e)

    t = time.monotonic()
    await asyncio.gather(*(one(c) for c in cases))
    stats = {"model": model, "prompt_version": PROMPT_VERSION, "cost_rub": round(budget.spent_rub, 3),
             "seconds": round(time.monotonic() - t, 1), "errors": errors}
    return answers, stats


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", default="benchmark-v3.json")
    ap.add_argument("--model", default="")
    ap.add_argument("--answers", default="", help="сохранённые ответы в bench/")
    ap.add_argument("--frozen", default="", help="разметка из прогона лент: bench/frozen/rank-*.json")
    ap.add_argument("--max-rub", type=float, default=6.0)
    ap.add_argument("--concurrency", type=int, default=8)
    args = ap.parse_args()
    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    news = {n["id"]: n for n in data["news"]}
    cases = data["classify"]
    if args.frozen:
        f = json.loads((BENCH / "frozen" / args.frozen).read_text(encoding="utf-8"))
        answers = {k: v["enrichment"] for k, v in f["news"].items() if v.get("enrichment")}
        report(cases, answers, news, f"{args.frozen} ({f.get('rank_prompt_version')})")
        return
    if args.answers:
        saved = json.loads((BENCH / args.answers).read_text(encoding="utf-8"))
        report(cases, saved["answers"], news, f"{saved['stats']['model']} {saved['stats']['prompt_version']}")
        return
    answers, stats = asyncio.run(label(args.model, cases, news, args.max_rub, args.concurrency))
    out = report(cases, answers, news, f"{args.model} {PROMPT_VERSION}")
    print(f"    расход {stats['cost_rub']} ₽, {stats['seconds']} с, ошибок разбора {len(stats['errors'])}")
    stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    path = BENCH / "lab" / f"classify-{args.model.split('/')[-1]}-{PROMPT_VERSION}-{stamp}.json"
    path.parent.mkdir(exist_ok=True)
    path.write_text(json.dumps({"stats": stats, "answers": answers,
                                "summary": {k: v for k, v in out.items() if k != "rows"}},
                               ensure_ascii=False, indent=1), encoding="utf-8")
    print("    ответы:", path.name, "| статусы:", dict(Counter("ok" for _ in answers)))


if __name__ == "__main__":
    main()
