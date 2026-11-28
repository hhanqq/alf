"""Переклассификация сохранённого набора новостей текущим промптом и сборка frozen-файла для rank_lab.

Берёт id новостей из market-l1-*.json (84 новости среза v4-dev), прогоняет Classifier
(текущий PROMPT_VERSION), сохраняет сырые ответы и собирает bench/frozen/rank-<ver>-patch.json —
копию существующего frozen с подменённым enrichment при тех же косинусах и дублях.

  python -m scripts.classify_patch --base-rank rank-v7-20261127.json \
      --answers bench/lab/market-l1-20261127-010608.json --out bench/frozen/rank-v7.1-<ts>.json
"""
import argparse
import asyncio
import json
import time
from datetime import datetime
from pathlib import Path

from app.classifier import PROMPT_VERSION, Classifier, ClassifyFailed
from app.config import Settings
from app.llm import LLM, Budget
from scripts.bench import BENCH


async def label(ids: list[int], news: dict, max_rub: float, concurrency: int) -> tuple[dict, dict]:
    s = Settings()
    llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, concurrency)
    budget = Budget(max_rub)
    clf = Classifier(llm, budget, s.classify_model, "", s.classify_body_chars, geo=True)
    sem = asyncio.Semaphore(concurrency)
    answers, errors = {}, {}

    async def one(nid: int):
        async with sem:
            n = news[nid]
            try:
                answers[str(nid)] = await clf.classify(
                    {k: n.get(k) for k in ("id", "title", "summary", "body", "source", "published_at")})
            except ClassifyFailed as e:
                errors[str(nid)] = str(e)

    t = time.monotonic()
    await asyncio.gather(*(one(i) for i in ids))
    stats = {"model": s.classify_model, "prompt_version": PROMPT_VERSION,
             "cost_rub": round(budget.spent_rub, 3), "seconds": round(time.monotonic() - t, 1),
             "errors": errors}
    return answers, stats


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base-rank", required=True, help="файл bench/frozen/ с косинусами и дублями")
    ap.add_argument("--answers", required=True, help="market-l1-*.json с id новостей среза")
    ap.add_argument("--file", default="benchmark-v4.json")
    ap.add_argument("--out", default="", help="куда писать frozen; по умолчанию bench/frozen/rank-<ver>-<ts>.json")
    ap.add_argument("--max-rub", type=float, default=8.0)
    ap.add_argument("--concurrency", type=int, default=8)
    args = ap.parse_args()

    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    news = {n["id"]: n for n in data["news"]}
    saved = json.loads((BENCH / "lab" / args.answers).read_text(encoding="utf-8"))
    ids = sorted(int(k) for k in saved["responses"][saved["versions"][-1]])
    missing = [i for i in ids if i not in news]
    if missing:
        raise SystemExit(f"новостей нет в {args.file}: {missing}")

    answers, stats = asyncio.run(label(ids, news, args.max_rub, args.concurrency))
    stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    lab_path = BENCH / "lab" / f"classify-patch-{PROMPT_VERSION}-{stamp}.json"
    lab_path.write_text(json.dumps({"stats": stats, "answers": answers}, ensure_ascii=False, indent=1),
                        encoding="utf-8")
    print(f"классификация: {len(answers)} ответов, {stats['cost_rub']} ₽, ошибок {len(stats['errors'])} → {lab_path}")

    frozen = json.loads((BENCH / "frozen" / args.base_rank).read_text(encoding="utf-8"))
    patched = missed = 0
    for nid_s, e in answers.items():
        nid = str(nid_s)
        item = frozen["news"].get(nid)
        if item is None:
            missed += 1
            continue
        item["enrichment"] = e
        patched += 1
    frozen["rank_prompt_version"] = PROMPT_VERSION
    frozen["created"] = stamp
    out = Path(args.out) if args.out else BENCH / "frozen" / f"rank-{PROMPT_VERSION}-{stamp}.json"
    out.write_text(json.dumps(frozen, ensure_ascii=False), encoding="utf-8")
    print(f"frozen: пропатчено {patched} новостей, вне пула {missed} → {out}")


if __name__ == "__main__":
    main()
