"""Классификация независимого среза benchmark-v3 (34 rank-кейса, октябрьский пул) двумя версиями промпта.

Пулы v3-кейсов не пересекаются с dev-срезом v4: замер v7 против v7.1 здесь — проверка на данных,
которые не использовались при правке markets-правил. Отличие промптов только в блоке markets:
v7.1 добавляет правила про поручения и кадастровую стоимость (коммит e4b7e07). Для варианта v7
текст SYSTEM восстанавливается удалением этих вставок — сборка зафиксирована assert'ами.

  python -m scripts.classify_independent --variant v7    --out bench/frozen/rank-v3ind-v7-<ts>.json
  python -m scripts.classify_independent --variant v7.1  --out bench/frozen/rank-v3ind-v7.1-<ts>.json
"""
import argparse
import asyncio
import json
import time
from datetime import datetime
from pathlib import Path

import app.classifier as clf_mod
from app.classifier import Classifier, ClassifyFailed
from app.config import Settings
from app.llm import LLM, Budget
from scripts.bench import BENCH

# Вставки rank-v7.1 в SYSTEM (diff e4b7e07). Для v7 они отсутствуют.
V71_INSERTS = [
    # В SYSTEM v7.1 этот блок стоит в середине строки после «деловой. » — якоримся точно.
    "Поручение мониторить, оценить, проверить или проработать ситуацию и призыв к практике — подготовка\n"
    "  решения, а не изменение условий: рынок по ним не ставь, даже если тема поручения — конкретный рынок\n"
    "  (поручение проследить за ценами на газовое оборудование — не изменение рынка оборудования). Рынок\n"
    "  подтверждает названное в тексте изменение самих условий — цен, поставок, доступа, правил — или поручение\n"
    "  ввести обязательные для участников условия (контроль цен, лицензирование, квоты).\n  ",
    """  Если предмет новости — объект недвижимости или его налоговая оценка (кадастровая стоимость, аренда,
  торговые площади), это commercial_realty или housing, а не канал продаж: просьба владельцев ПВЗ не
  облагать налогом кадастровую стоимость — commercial_realty, не ecommerce. Статистика продаж одной
  товарной группы подтверждает только её рынок: падение продаж товаров для ремонта — wood_materials,
  без household, если изменение условий розницы бытовых товаров не названо.
""",
]

PROMPT_LABEL = {"v7": "rank-v7", "v7.1": "rank-v7.1"}


def system_for(variant: str) -> str:
    system = clf_mod.SYSTEM
    if variant == "v7":
        for frag in V71_INSERTS:
            assert system.count(frag) == 1, "фрагмент v7.1 не найден в SYSTEM — сборка v7 невозможна"
            system = system.replace(frag, "")
    return system


async def label(ids: list[int], news: dict, variant: str, max_rub: float, concurrency: int) -> tuple[dict, dict]:
    s = Settings()
    llm = LLM(s.llm_base_url, s.llm_api_key, s.llm_timeout_s, concurrency)
    budget = Budget(max_rub)
    clf_mod.SYSTEM = system_for(variant)
    clf_mod.PROMPT_VERSION = PROMPT_LABEL[variant]
    clf = Classifier(llm, budget, s.classify_model, "", s.classify_body_chars)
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
    stats = {"model": s.classify_model, "prompt_version": PROMPT_LABEL[variant],
             "variant": variant, "cost_rub": round(budget.spent_rub, 3),
             "seconds": round(time.monotonic() - t, 1), "errors": errors}
    return answers, stats


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--variant", choices=sorted(PROMPT_LABEL), required=True)
    ap.add_argument("--file", default="benchmark-v3.json")
    ap.add_argument("--base-rank", default="rank-v7.1-20261127.json",
                    help="frozen-основа: косинусы и компании; новости патчатся ответами")
    ap.add_argument("--out", default="", help="frozen на выходе; по умолчанию bench/frozen/rank-v3ind-<var>-<ts>.json")
    ap.add_argument("--max-rub", type=float, default=20.0)
    ap.add_argument("--concurrency", type=int, default=8)
    args = ap.parse_args()

    data = json.loads((BENCH / args.file).read_text(encoding="utf-8"))
    news = {n["id"]: n for n in data["news"]}
    ids = sorted({int(n) for c in data["rank"] for n in c["pool"]})
    missing = [i for i in ids if i not in news]
    if missing:
        raise SystemExit(f"новостей нет в {args.file}: {missing}")

    answers, stats = asyncio.run(label(ids, news, args.variant, args.max_rub, args.concurrency))
    stamp = datetime.now().strftime("%Y%m%d-%H%M%S")
    lab_path = BENCH / "lab" / f"classify-v3ind-{args.variant}-{stamp}.json"
    lab_path.write_text(json.dumps({"stats": stats, "answers": answers}, ensure_ascii=False, indent=1),
                        encoding="utf-8")
    print(f"классификация {args.variant}: {len(answers)} ответов, {stats['cost_rub']} ₽, "
          f"ошибок {len(stats['errors'])} → {lab_path}")

    frozen = json.loads((BENCH / "frozen" / args.base_rank).read_text(encoding="utf-8"))
    patched = missed = 0
    for nid_s, e in answers.items():
        item = frozen["news"].get(nid_s)
        if item is None:
            missed += 1
            continue
        item["enrichment"] = e
        patched += 1
    frozen["rank_prompt_version"] = PROMPT_LABEL[args.variant]
    frozen["created"] = stamp
    out = Path(args.out) if args.out else BENCH / "frozen" / f"rank-v3ind-{args.variant}-{stamp}.json"
    out.write_text(json.dumps(frozen, ensure_ascii=False), encoding="utf-8")
    print(f"frozen: пропатчено {patched}, вне frozen-новостей {missed} → {out}")


if __name__ == "__main__":
    main()
