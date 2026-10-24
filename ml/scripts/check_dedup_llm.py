"""Проверка второго этапа склейки сюжетов на парах из калибровки: перепечатки и «та же тема, другое событие».

LLM_API_KEY=... python scripts/check_dedup_llm.py [модель]
"""
import asyncio
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from app.config import Settings  # noqa: E402
from app.dedup import SCHEMA, SYSTEM  # noqa: E402
from app.llm import LLM  # noqa: E402
from calibrate_embeddings import DIFFERENT, DUPLICATES  # noqa: E402


async def main():
    s = Settings()
    model = sys.argv[1] if len(sys.argv) > 1 else "google/gemma-4-26b-a4b-it"
    llm = LLM(s.llm_base_url, s.llm_api_key, 60, 8)
    pairs = [(a, b, True) for a, b in DUPLICATES] + [(a, b, False) for a, b in DIFFERENT]

    async def one(a, b):
        raw, u = await llm.chat_json(model, SYSTEM, f"НОВАЯ:\n{b}\n\nКАНДИДАТЫ:\n1. {a}", max_tokens=50, schema=SCHEMA)
        return raw.get("duplicate_of") == 1, u.cost_rub

    res = await asyncio.gather(*(one(a, b) for a, b, _ in pairs))
    ok = sum(got == want for (got, _), (_, _, want) in zip(res, pairs))
    fp = sum(got and not want for (got, _), (_, _, want) in zip(res, pairs))
    fn = sum(not got and want for (got, _), (_, _, want) in zip(res, pairs))
    for (got, _), (a, b, want) in zip(res, pairs):
        if got != want:
            print(f"MISS want={want}: {a[:60]} | {b[:60]}")
    print(f"{model}: верно {ok}/{len(pairs)}, ложных склеек {fp}, пропусков {fn}, "
          f"{sum(c for _, c in res) / len(res):.4f} ₽ за проверку")


asyncio.run(main())
